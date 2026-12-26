package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// SummaryRow holds the metrics of one segment (total, group or style),
// always with the number of hits, not only percentages.
type SummaryRow struct {
	Hits1  int     `json:"hits1"`
	Hits5  int     `json:"hits5"`
	MRRSum float64 `json:"mrr_sum"`
	Total  int     `json:"total"`
}

// Summary is everything the report of one searcher says: hits at 1 and at 5
// and the MRR@10 mean in total, by group and by style, the latency median
// and p95 in milliseconds, and the vector dimension used. The latency
// pass runs or not independently of the fields (criterion C12), and the
// run metadata travels with the report through SetRun (spec 05, "Metrics
// and report").
type Summary struct {
	Searcher string                `json:"searcher"`
	Total    SummaryRow            `json:"total"`
	ByGroup  map[string]SummaryRow `json:"by_group"`
	ByStyle  map[string]SummaryRow `json:"by_style"`
	Median   float64               `json:"latency_median_ms"`
	P95      float64               `json:"latency_p95_ms"`
	// LatencyMeasured says the latency pass ran: when it did not, the
	// report says latency was "not measured" (criterion C12).
	LatencyMeasured bool `json:"-"`
	Dim             int  `json:"dim"`

	// Questions holds, per question, only its identifier and its rank:
	// never its text (spec 05, "Metrics and report").
	Questions []QuestionRank `json:"questions,omitempty"`

	// Cost is computed from the measured input tokens and the official
	// price per million input tokens passed as a parameter, never as a
	// constant of a key or endpoint. Optional: 0 means "not reported".
	InputTokens        int64   `json:"-"`
	InputUSDPerMillion float64 `json:"-"`
}

// QuestionRank is one question's identifier and its rank in one search. It
// never holds the question's text.
type QuestionRank struct {
	ID    string `json:"id"`
	Ranks int    `json:"ranks"`
}

// Cost returns the input cost in dollars from the measured tokens and the
// price per million passed as a parameter.
func (s Summary) Cost() float64 {
	return float64(s.InputTokens) / 1e6 * s.InputUSDPerMillion
}

// Count returns the number of hits of this segment, the total answerable
// questions of it. Every segment of the report always carries this count,
// not only percentages.
func (r SummaryRow) Count() int {
	return r.Total
}

// segmentRow renders one segment always with its hit counts.
func segmentRow(label string, r SummaryRow) string {
	return fmt.Sprintf("| %s | %d/%d | %d/%d | %.2f | %d |",
		label, r.Hits1, r.Count(), r.Hits5, r.Count(), r.MRRSum, r.Count())
}

// segmentTable renders one segment breakdown (total, group or style) as a
// table: the MRR of every segment is the mean over its questions and the
// hits are always shown as n/total.
func segmentTable(title string, m map[string]SummaryRow, total SummaryRow) string {
	var md strings.Builder
	fmt.Fprintf(&md, "### %s\n\n", title)
	md.WriteString("| Segment | Hits@1 | Hits@5 | MRR@10 | Questions |\n|---|---|---|---|---|\n")
	md.WriteString(segmentRow("total", total))
	md.WriteString("\n")
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		md.WriteString(segmentRow(k, m[k]))
		md.WriteString("\n")
	}
	md.WriteString("\n")
	return md.String()
}

// writeTempFile writes data to a temporary file in dir and returns its path:
// the caller renames it over the final file, so a half-written file never
// replaces a complete one.
func writeTempFile(dir, name string, data []byte) (string, error) {
	f, err := os.CreateTemp(dir, name+".tmp-*")
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return tmp, nil
}

// writeFileAtomic writes data to dir/name through a temporary file and a
// rename: a half-written file never replaces a complete one (spec 05:
// "Both files are written at the end, and only if everything went well").
func writeFileAtomic(dir, name string, data []byte) error {
	tmp, err := writeTempFile(dir, name, data)
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(dir, name)); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// WriteReport writes the benchmark report under dir (the output folder:
// "results" for the repo, or the -out folder): the machine-readable
// "results.json" and the human-readable "summary.md" that describes
// docs/specs/03-measurement.md. It returns the path of summary.md.
//
// The whole report is written only once everything is known: a failed run
// never reaches this function, so earlier results are never changed
// (criterion C10). With no Run and no report document set, results.json
// holds the metrics document alone, which the single-searcher tests use;
// with a Run, results.json is the report of spec 05, carrying run,
// searches, comparisons, crossover, latency and, per question, its
// identifier and its rank in each search. summary.md says the same in
// tables; neither file holds the text of any question or document.
func WriteReport(dir string, summary Summary) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("eval: WriteReport needs an output folder: -models fake needs -out (spec 05)")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}

	var doc map[string]any
	if current.HasRun || current.Report != nil {
		searches := []Summary{summary}
		if current.Report != nil && len(current.Report.Searches) > 0 {
			searches = current.Report.Searches
		}
		doc = map[string]any{
			"run":         current.Run,
			"searches":    searches,
			"comparisons": current.Comparisons,
			"crossover":   current.Crossover,
			"latency":     current.Latency,
		}
	}
	jsonData, err := marshalReport(doc, summary)
	if err != nil {
		return "", err
	}
	if err := writeFileAtomic(dir, "results.json", jsonData); err != nil {
		return "", err
	}
	md, err := renderSummary(doc, summary)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "summary.md")
	if err := writeFileAtomic(dir, "summary.md", []byte(md)); err != nil {
		return "", err
	}
	return path, nil
}

// marshalReport encodes the report document when there is one, and the
// metrics document alone otherwise (the single-searcher shape the
// single-searcher tests pin).
func marshalReport(doc map[string]any, summary Summary) ([]byte, error) {
	if doc == nil {
		return json.MarshalIndent(summary, "", "  ")
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// renderSummary renders summary.md: the same the report says, in tables.
// The searcher line leads, so the fake report starts with "Fake model:
// these figures measure nothing". No question or document text ever gets
// in: only identifiers, ranks and figures.
func renderSummary(doc map[string]any, summary Summary) (string, error) {
	var md strings.Builder
	fmt.Fprintf(&md, "# %s\n\n", summary.Searcher)

	if doc == nil {
		fmt.Fprintf(&md, "## Metrics\n\n%s\n\n", segmentRow("total", summary.Total))
		if len(summary.ByGroup) > 0 {
			md.WriteString(segmentTable("By group", summary.ByGroup, summary.Total))
		}
		if len(summary.ByStyle) > 0 {
			md.WriteString(segmentTable("By style", summary.ByStyle, summary.Total))
		}
		md.WriteString(renderLatency(summary.Median, summary.P95, summary.LatencyMeasured))
		md.WriteString(renderCost(summary))
		fmt.Fprintf(&md, "## Size\n\n%d dimensions in float32: %d bytes per vector, computed.\n",
			summary.Dim, VectorBytes(summary.Dim))
		return md.String(), nil
	}

	md.WriteString("## Run\n\n")
	md.WriteString("| Field | Value |\n|---|---|\n")
	for _, f := range runRows(current.Run) {
		field, value, _ := strings.Cut(f, ": ")
		fmt.Fprintf(&md, "| %s | %s |\n", field, value)
	}
	md.WriteString("\n")

	md.WriteString("## Searches\n\n")
	md.WriteString("| Search | Hits@1 | Hits@5 | MRR@10 | Questions | Latency median (ms) | Latency p95 (ms) | Size (bytes) |\n")
	md.WriteString("|---|---|---|---|---|---|---|---|\n")
	searches := current.Report.Searches
	if len(searches) == 0 {
		searches = []Summary{summary}
	}
	for _, s := range searches {
		fmt.Fprintf(&md, "| %s | %d/%d | %d/%d | %.2f | %d | %s | %s | %d |\n",
			s.Searcher, s.Total.Hits1, s.Total.Count(), s.Total.Hits5, s.Total.Count(),
			s.Total.MRRSum, s.Total.Count(), msOr(s.Median), msOr(s.P95), VectorBytes(s.Dim))
	}
	md.WriteString("\n")
	for _, s := range searches {
		if len(s.ByGroup) > 0 {
			md.WriteString(segmentTable("By group — "+s.Searcher, s.ByGroup, s.Total))
		}
		if len(s.ByStyle) > 0 {
			md.WriteString(segmentTable("By style — "+s.Searcher, s.ByStyle, s.Total))
		}
	}

	comps, _ := doc["comparisons"].([]Comparison)
	if len(comps) > 0 {
		md.WriteString("## Comparisons\n\n")
		md.WriteString("| First | Second | Only first | Only second | Verdict |\n|---|---|---|---|---|\n")
		for _, c := range comps {
			fmt.Fprintf(&md, "| %s | %s | %d | %d | %s |\n", c.First, c.Second, len(c.OnlyFirst), len(c.OnlySecond), c.Verdict)
		}
		md.WriteString("\n")
	}

	if cv, ok := doc["crossover"].(CrossoverResult); ok && cv.Name != "" {
		md.WriteString("## Crossover\n\n")
		fmt.Fprintf(&md, "| Cross | Hits@5 | Worse standalone | Verdict |\n|---|---|---|---|\n")
		fmt.Fprintf(&md, "| %s | %d | %d | %s |\n\n", cv.Name, cv.Hits5, cv.WorstStandalone, cv.Verdict)
	}

	lat, _ := doc["latency"].(*LatencyInfo)
	md.WriteString(renderLatencyDocument(lat))

	cost := current.Cost
	if cost.InputTokens > 0 {
		fmt.Fprintf(&md, "## Cost\n\n%d measured input tokens at $%.2f per million: $%.4f.\n\n",
			cost.InputTokens, cost.InputUSDPerMillion, cost.Cost())
	} else {
		md.WriteString("## Cost\n\ntokens not reported\n\n")
	}
	return md.String(), nil
}

// runRows renders the run metadata as "field: value" rows, only the fields
// the run measured.
func runRows(r RunInfo) []string {
	var out []string
	add := func(field, value string) {
		if value != "" {
			out = append(out, fmt.Sprintf("%s: %s", field, value))
		}
	}
	add("date", r.Date)
	add("commit", r.Commit)
	add("go_version", r.GoVersion)
	add("os", r.OS)
	add("arch", r.Arch)
	add("ollama_version", r.OllamaVersion)
	add("model_digest", r.ModelDigest)
	add("gemini_model", r.GeminiModel)
	add("corpus_sha256", r.CorpusSHA256)
	add("queries_sha256", r.QueriesSHA256)
	return out
}

// msOr renders a latency statistic, saying it was not measured when zero.
func msOr(ms float64) string {
	if ms <= 0 {
		return "not measured"
	}
	return fmt.Sprintf("%.1f", ms)
}

// renderLatency renders the latency section of the single-searcher report.
// The measured flag says the latency pass ran even when both figures are
// zero (criterion C12); zero latency alone means "not measured".
func renderLatency(median, p95 float64, measured bool) string {
	if measured {
		return fmt.Sprintf("## Latency\n\nMedian %.1f ms, p95 %.1f ms.\n\n", median, p95)
	}
	if median <= 0 && p95 <= 0 {
		return "## Latency\n\nnot measured\n\n"
	}
	return fmt.Sprintf("## Latency\n\nMedian %.1f ms, p95 %.1f ms.\n\n", median, p95)
}

// renderLatencyDocument renders the latency section of the full report.
func renderLatencyDocument(l *LatencyInfo) string {
	if l == nil || !l.Measured {
		return "## Latency\n\nnot measured\n\n"
	}
	return fmt.Sprintf("## Latency\n\nMedian %.1f ms, p95 %.1f ms (measured over %d questions).\n\n",
		l.MedianMs, l.P95Ms, l.Samples)
}

// renderCost renders the cost section of the single-searcher report.
func renderCost(s Summary) string {
	if s.InputTokens <= 0 {
		return "## Cost\n\ntokens not reported\n\n"
	}
	if s.InputUSDPerMillion <= 0 {
		return fmt.Sprintf("## Cost\n\n%d measured input tokens; no price given: no cost shown.\n\n", s.InputTokens)
	}
	return fmt.Sprintf("## Cost\n\n%d measured input tokens at $%.2f per million: $%.4f.\n\n",
		s.InputTokens, s.InputUSDPerMillion, s.Cost())
}

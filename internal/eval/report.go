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
	// Questions holds every question with its rank in this search, in
	// question order: identifiers only, never the question text (spec 05).
	Questions []QuestionRank `json:"questions,omitempty"`

	// Cost is computed from the measured input tokens and the official
	// price per million input tokens passed as a parameter, never as a
	// constant of a key or endpoint. Optional: 0 means "not reported".
	InputTokens        int64   `json:"-"`
	InputUSDPerMillion float64 `json:"-"`
}

// QuestionRank is one question's identifier and its rank in each completed
// search: the searcher name -> rank of its answer. It never holds the
// question's text (specs 03 and 05).
type QuestionRank struct {
	ID    string         `json:"id"`
	Ranks map[string]int `json:"ranks"`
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

// SearchEntry is one completed search in the report: the hit counts
// always as n/total (spec 03), the MRR@10 mean, the per-group and per-style
// breakdowns and the vector size in float32 bytes.
type SearchEntry struct {
	Name        string                `json:"name"`
	Hits1       int                   `json:"hits_at_1"`
	Hits5       int                   `json:"hits_at_5"`
	Total       int                   `json:"total"`
	MeanMRR     float64               `json:"mrr_mean"`
	ByGroup     map[string]SummaryRow `json:"by_group"`
	ByStyle     map[string]SummaryRow `json:"by_style"`
	SizeBytes   int                   `json:"size_bytes"`
	MedianMs    float64               `json:"latency_median_ms"`
	P95Ms       float64               `json:"latency_p95_ms"`
	Latency     bool                  `json:"latency_measured"`
	InputTokens int64                 `json:"input_tokens"`
}

// ComparisonEntry is the top 5 comparison of two searches (spec 05): the
// questions only one of them hits, and the verdict of CompareSearchers.
type ComparisonEntry struct {
	First      string   `json:"first"`
	Second     string   `json:"second"`
	OnlyFirst  []string `json:"only_first"`
	OnlySecond []string `json:"only_second"`
	Verdict    string   `json:"verdict"`
}

// CrossoverEntry is the verdict of one cross against the worse of the two
// models run alone at 768 (spec 03).
type CrossoverEntry struct {
	Name            string `json:"name"`
	Hits5           int    `json:"hits_at_5"`
	WorstStandalone int    `json:"worse_standalone_hits_at_5"`
	Verdict         string `json:"verdict"`
}

// BenchReport is the full shape of results.json (spec 05): the run, the
// searches, the comparisons, the crossover, the latency and the rank of
// every question in every search.
type BenchReport struct {
	Models        []string          `json:"models"`
	Notes         []string          `json:"notes"`
	Docs          int               `json:"docs"`
	Queries       int               `json:"queries"`
	GeminiSkipped bool              `json:"gemini_skipped"`
	Run           RunInfo           `json:"run"`
	Searches      []SearchEntry     `json:"searches"`
	Comparisons   []ComparisonEntry `json:"comparisons"`
	Crossovers    []CrossoverEntry  `json:"crossover"`
	// Latency is the "latency" section of results.json (spec 05): when
	// -latency did not run, it says so and never shows an estimate.
	Latency   *LatencyInfo   `json:"latency"`
	Questions []QuestionRank `json:"questions"`
}

// SearchInput is everything one report entry needs from one completed
// searcher, assembled by the caller (main.go).
type SearchInput struct {
	Name     string
	Results  SearchResults
	SizeByte int
	// QuestionRanks holds every question with its rank in this search, in
	// question order (spec 05).
	QuestionRanks []QuestionRank
	MedianMs      float64
	P95Ms         float64
	// Latency is true only when -latency ran and this searcher was timed.
	Latency     bool
	InputTokens int64
}

// ComparisonInput names the two searches of a top 5 comparison.
type ComparisonInput struct {
	First, Second string
}

// ReportOptions carries everything the two report files say (spec 05).
type ReportOptions struct {
	Models        []string
	Notes         []string
	Docs          int
	Queries       int
	GeminiSkipped bool
	Run           RunInfo
	Searches      []SearchInput
	Comparisons   []Comparison
	// ComparisonPairs names, by searcher name, the pairs of searches that
	// the spec's comparison rule compares: each full-size model against
	// BM25, gemma-768 against gemini-3072 and gemma-768 against gemini-768.
	ComparisonPairs [][]string
	Crossovers      []CrossoverResult
	Latency         bool
	Questions       []QuestionRank
}

func buildReport(o ReportOptions) BenchReport {
	rep := BenchReport{
		Models:        o.Models,
		Notes:         o.Notes,
		Docs:          o.Docs,
		Queries:       o.Queries,
		GeminiSkipped: o.GeminiSkipped,
		Run:           o.Run,
		Comparisons:   make([]ComparisonEntry, 0, len(o.Comparisons)),
		Crossovers:    make([]CrossoverEntry, 0, len(o.Crossovers)),
		Latency: &LatencyInfo{
			Measured: o.Latency,
			MedianMs: latencyMedian(o.Searches),
			P95Ms:    latencyP95(o.Searches),
		},
		Questions: o.Questions,
	}
	for _, s := range o.Searches {
		rep.Searches = append(rep.Searches, SearchEntry{
			Name:        s.Name,
			Hits1:       s.Results.Hits1,
			Hits5:       s.Results.Hits5,
			Total:       s.Results.Total.Total,
			MeanMRR:     s.Results.MeanMRR,
			ByGroup:     s.Results.ByGroup,
			ByStyle:     s.Results.ByStyle,
			SizeBytes:   s.SizeByte,
			MedianMs:    s.MedianMs,
			P95Ms:       s.P95Ms,
			Latency:     s.Latency,
			InputTokens: s.InputTokens,
		})
	}
	for _, c := range o.Comparisons {
		rep.Comparisons = append(rep.Comparisons, ComparisonEntry{
			First:      c.First,
			Second:     c.Second,
			OnlyFirst:  c.OnlyFirst,
			OnlySecond: c.OnlySecond,
			Verdict:    c.Verdict,
		})
	}
	for _, x := range o.Crossovers {
		rep.Crossovers = append(rep.Crossovers, CrossoverEntry{
			Name:            x.Name,
			Hits5:           x.Hits5,
			WorstStandalone: x.WorstStandalone,
			Verdict:         x.Verdict,
		})
	}
	// The spec's comparison pairs, when the caller names them and both
	// searches ran: the verdict always comes from Compare.
	if len(o.ComparisonPairs) > 0 {
		byName := make(map[string]SearchResults, len(o.Searches))
		for _, s := range o.Searches {
			byName[s.Name] = s.Results
		}
		for _, pair := range o.ComparisonPairs {
			if len(pair) != 2 {
				continue
			}
			a, ok1 := byName[pair[0]]
			b, ok2 := byName[pair[1]]
			if !ok1 || !ok2 {
				continue
			}
			c := Compare(a, b)
			rep.Comparisons = append(rep.Comparisons, ComparisonEntry{
				First:      c.First,
				Second:     c.Second,
				OnlyFirst:  c.OnlyFirst,
				OnlySecond: c.OnlySecond,
				Verdict:    c.Verdict,
			})
		}
	}
	return rep
}

// WriteBenchReport writes the bench report under dir: the machine-readable
// results.json and the human-readable summary.md that says the same in
// tables (spec 05). It is called at the end, and only after every searcher
// finished: a failed run never reaches it, so earlier results stay as they
// were (criterion C10). Neither file holds the text of a question or a
// document, only identifiers and figures (criterion B4).
func WriteBenchReport(dir string, o ReportOptions) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating %s/: %w", dir, err)
	}
	rep := buildReport(o)
	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return fmt.Errorf("marshalling results.json: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "results.json"), append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("writing results.json: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "summary.md"), []byte(renderSummary(rep)), 0o644); err != nil {
		return fmt.Errorf("writing summary.md: %w", err)
	}
	return nil
}

// renderSummary writes the same as results.json in tables. It carries
// question identifiers, searcher names and figures only: never texts,
// titles, file names or questions (criterion B4).
func renderSummary(rep BenchReport) string {
	var sb strings.Builder
	for _, line := range rep.Notes {
		sb.WriteString(strings.TrimSpace(line) + "\n\n")
	}
	sb.WriteString("# Benchmark summary\n\n")

	sb.WriteString("## Run\n\n")
	sb.WriteString(fmt.Sprintf("- Date: %s\n- Commit: %s\n- Go version: %s\n- OS: %s\n- Arch: %s\n",
		rep.Run.Date, rep.Run.Commit, rep.Run.GoVersion, rep.Run.OS, rep.Run.Arch))
	sb.WriteString(fmt.Sprintf("- Ollama version: %s, model digest: %s\n", rep.Run.OllamaVersion, rep.Run.ModelDigest))
	sb.WriteString(fmt.Sprintf("- Gemini model: %s\n", rep.Run.GeminiModel))
	sb.WriteString(fmt.Sprintf("- corpus.jsonl SHA-256: %s\n- queries.jsonl SHA-256: %s\n", rep.Run.CorpusSHA256, rep.Run.QueriesSHA256))
	sb.WriteString(fmt.Sprintf("- Documents: %d, questions: %d\n\n", rep.Docs, rep.Queries))

	sb.WriteString("## Searches\n\n")
	sb.WriteString("| Search | Hits@1 | Hits@5 | MRR@10 | Questions | Size (bytes) |\n|---|---|---|---|---|---|\n")
	for _, s := range rep.Searches {
		fmt.Fprintf(&sb, "| %s | %d/%d | %d/%d | %.4f | %d | %d |\n",
			s.Name, s.Hits1, s.Total, s.Hits5, s.Total, s.MeanMRR, s.Total, s.SizeBytes)
	}
	sb.WriteString("\n")
	for _, s := range rep.Searches {
		if len(s.ByGroup) == 0 && len(s.ByStyle) == 0 {
			continue
		}
		sb.WriteString("### " + s.Name + "\n\n")
		writeSegmentTable(&sb, "By group", s.ByGroup)
		writeSegmentTable(&sb, "By style", s.ByStyle)
	}

	if len(rep.Comparisons) > 0 {
		sb.WriteString("## Comparisons (top 5)\n\n")
		sb.WriteString("| First | Second | Only first | Only second | Verdict |\n|---|---|---|---|---|\n")
		for _, c := range rep.Comparisons {
			fmt.Fprintf(&sb, "| %s | %s | %s | %s | %s |\n",
				c.First, c.Second, strings.Join(c.OnlyFirst, ", "), strings.Join(c.OnlySecond, ", "), c.Verdict)
		}
		sb.WriteString("\nQuestions: only-first and only-second list question identifiers, never their text.\n\n")
	}

	if len(rep.Crossovers) > 0 {
		sb.WriteString("## Crossover\n\n")
		sb.WriteString("| Cross | Hits@5 | Worse standalone hits@5 | Verdict |\n|---|---|---|---|\n")
		for _, x := range rep.Crossovers {
			fmt.Fprintf(&sb, "| %s | %d | %d | %s |\n", x.Name, x.Hits5, x.WorstStandalone, x.Verdict)
		}
		sb.WriteString("\n")
	}

	sb.WriteString("## Latency\n\n")
	if rep.Latency != nil && rep.Latency.Measured {
		sb.WriteString("| Model at full size | Median (ms) | p95 (ms) |\n|---|---|---|\n")
		for _, s := range rep.Searches {
			if s.Latency {
				fmt.Fprintf(&sb, "| %s | %.1f | %.1f |\n", s.Name, s.MedianMs, s.P95Ms)
			}
		}
		sb.WriteString("\nOne warm-up question, then every question one at a time, without cache.\n\n")
	} else {
		sb.WriteString("Latency was not measured: run with -latency to measure it.\n\n")
	}

	sb.WriteString("## Cost\n\n")
	cost := false
	for _, s := range rep.Searches {
		if s.InputTokens <= 0 {
			continue
		}
		cost = true
		fmt.Fprintf(&sb, "- %s: %d measured input tokens.\n", s.Name, s.InputTokens)
	}
	if !cost {
		sb.WriteString("Tokens not reported: no cost is shown (the count is never estimated).\n")
	}
	sb.WriteString("\n")

	sb.WriteString("## Ranks per question\n\n")
	sb.WriteString("| Question | " + strings.Join(searchNames(rep.Searches), " | ") + " |\n")
	sb.WriteString("|---|" + strings.TrimSuffix(strings.Repeat("---|", len(rep.Searches)), "") + "\n")
	for _, q := range rep.Questions {
		cells := make([]string, len(rep.Searches))
		for i, s := range rep.Searches {
			cells[i] = fmt.Sprintf("%d", q.Ranks[s.Name])
		}
		fmt.Fprintf(&sb, "| %s | %s |\n", q.ID, strings.Join(cells, " | "))
	}
	sb.WriteString("\nIdentifiers and ranks only: no text, title, file name or question appears in this report.\n")
	return sb.String()
}

// searchNames lists the searcher names in order.
// latencyMedian returns the median in milliseconds of the timed
// searches: with one model they are all at full size.
func latencyMedian(searches []SearchInput) float64 {
	var sum float64
	var n int
	for _, s := range searches {
		if s.Latency {
			sum += s.MedianMs
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

// latencyP95 returns the p95 in milliseconds, as the maximum p95 of the
// timed searches.
func latencyP95(searches []SearchInput) float64 {
	var max float64
	for _, s := range searches {
		if s.Latency && s.P95Ms > max {
			max = s.P95Ms
		}
	}
	return max
}

func searchNames(searches []SearchEntry) []string {
	names := make([]string, len(searches))
	for i, s := range searches {
		names[i] = s.Name
	}
	return names
}

// writeSegmentTable writes one by-group or by-style table with hit counts,
// always as n/total (spec 03).
func writeSegmentTable(sb *strings.Builder, title string, seg map[string]SummaryRow) {
	if len(seg) == 0 {
		return
	}
	fmt.Fprintf(sb, "### %s\n\n", title)
	fmt.Fprintf(sb, "| Segment | Hits@1 | Hits@5 | MRR@10 | Questions |\n|---|---|---|---|---|\n")
	keys := make([]string, 0, len(seg))
	for k := range seg {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		row := seg[k]
		fmt.Fprintf(sb, "| %s | %d/%d | %d/%d | %.4f | %d |\n",
			k, row.Hits1, row.Total, row.Hits5, row.Total, row.MRRSum, row.Total)
	}
	sb.WriteString("\n")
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
	md, err := renderSingleSummary(doc, summary)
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

// renderSingleSummary renders summary.md: the same the report says, in tables.
// The searcher line leads, so the fake report starts with "Fake model:
// these figures measure nothing". No question or document text ever gets
// in: only identifiers, ranks and figures.
func renderSingleSummary(doc map[string]any, summary Summary) (string, error) {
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

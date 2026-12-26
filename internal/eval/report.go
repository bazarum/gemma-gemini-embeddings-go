// Package eval: the report written at the end of a successful bench run
// (specs 03, 04 and 05): results.json and summary.md. Neither file ever
// holds the text of a question or a document, only identifiers and figures
// (criterion B4), and both are written only after every searcher finished.
package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// RunInfo is the "run" section of results.json (spec 05): when and with
// which environment the measurement ran. It holds no credential and no
// collection text, only identifiers and digests.
type RunInfo struct {
	Date          string `json:"date"`
	Commit        string `json:"commit"`
	GoVersion     string `json:"go_version"`
	OS            string `json:"os"`
	Processor     string `json:"processor"`
	OllamaVersion string `json:"ollama_version"`
	OllamaDigest  string `json:"ollama_model_digest"`
	GeminiModel   string `json:"gemini_model"`
	CorpusSHA256  string `json:"corpus_sha256"`
	QueriesSHA256 string `json:"queries_sha256"`
}

// QuestionRank is one question with its rank in each completed search
// (spec 05): the identifier and the ranks, never the question text.
type QuestionRank struct {
	ID    string         `json:"id"`
	Ranks map[string]int `json:"ranks"` // searcher name -> rank of its answer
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
	Latency       bool              `json:"latency_measured"`
	Questions     []QuestionRank    `json:"questions"`
}

// SearchInput is everything one report entry needs from one completed
// searcher, assembled by the caller (main.go).
type SearchInput struct {
	Name     string
	Results  SearchResults
	SizeByte int
	MedianMs float64
	P95Ms    float64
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

// buildReport maps the inputs to the JSON shape of results.json.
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
		Latency:       o.Latency,
		Questions:     o.Questions,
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
	sb.WriteString(fmt.Sprintf("- Date: %s\n- Commit: %s\n- Go version: %s\n- OS: %s\n- Processor: %s\n",
		rep.Run.Date, rep.Run.Commit, rep.Run.GoVersion, rep.Run.OS, rep.Run.Processor))
	sb.WriteString(fmt.Sprintf("- Ollama version: %s, model digest: %s\n", rep.Run.OllamaVersion, rep.Run.OllamaDigest))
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
	if rep.Latency {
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

// Summary is everything the report of one searcher says: hits at 1 and at 5
// and the MRR sum in total, by group and by style, the latency median and
// p95 in milliseconds, and the vector dimension used.
type Summary struct {
	Searcher string                `json:"searcher"`
	Total    SummaryRow            `json:"total"`
	ByGroup  map[string]SummaryRow `json:"by_group"`
	ByStyle  map[string]SummaryRow `json:"by_style"`
	Median   float64               `json:"latency_median_ms"`
	P95      float64               `json:"latency_p95_ms"`
	Dim      int                   `json:"dim"`

	// Cost is computed from the measured input tokens and the official
	// price per million input tokens passed as a parameter, never as a
	// constant of a key or endpoint. Optional: 0 means "not reported".
	InputTokens        int64   `json:"-"`
	InputUSDPerMillion float64 `json:"-"`
}

// Cost returns the input cost in dollars from the measured tokens and the
// price per million passed as a parameter.
func (s Summary) Cost() float64 {
	return float64(s.InputTokens) / 1e6 * s.InputUSDPerMillion
}

// WriteReport writes the benchmark results of one searcher under dir (the
// repo's "results/" directory when the author runs the benchmark): the
// machine-readable "results.json" and the human-readable "summary.md" that
// describes docs/specs/03-measurement.md. It returns the path of summary.md.
// The vector size is the float32 byte count, calculated.
func WriteReport(dir string, summary Summary) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}

	jsonData, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "results.json"), append(jsonData, '\n'), 0o644); err != nil {
		return "", err
	}

	var md strings.Builder
	fmt.Fprintf(&md, "# %s\n\n", summary.Searcher)

	fmt.Fprintf(&md, "## Metrics\n\n%s\n\n", row("", summary.Total))
	if len(summary.ByGroup) > 0 {
		md.WriteString("### By group\n\n")
		for _, k := range sortedKeys(summary.ByGroup) {
			fmt.Fprintf(&md, "- %s\n", row(k+": ", summary.ByGroup[k]))
		}
		md.WriteString("\n")
	}
	if len(summary.ByStyle) > 0 {
		md.WriteString("### By style\n\n")
		for _, k := range sortedKeys(summary.ByStyle) {
			fmt.Fprintf(&md, "- %s\n", row(k+": ", summary.ByStyle[k]))
		}
		md.WriteString("\n")
	}

	fmt.Fprintf(&md, "## Latency\n\nMedian %.1f ms, p95 %.1f ms.\n\n", summary.Median, summary.P95)

	if summary.InputTokens > 0 || summary.InputUSDPerMillion > 0 {
		fmt.Fprintf(&md, "## Cost\n\n%d measured input tokens at $%.2f per million: $%.4f.\n\n",
			summary.InputTokens, summary.InputUSDPerMillion, summary.Cost())
	}

	fmt.Fprintf(&md, "## Size\n\n%d dimensions in float32: %d bytes per vector, computed.\n",
		summary.Dim, VectorBytes(summary.Dim))

	path := filepath.Join(dir, "summary.md")
	if err := os.WriteFile(path, []byte(md.String()), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// row renders one segment always with its hit counts.
func row(prefix string, r SummaryRow) string {
	return fmt.Sprintf("%shits@1 %d/%d, hits@5 %d/%d, MRR@10 %.2f",
		prefix, r.Hits1, r.Count(), r.Hits5, r.Count(), r.MRRSum)
}

// sortedKeys returns the map keys in sorted order, for stable reports.
func sortedKeys(m map[string]SummaryRow) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// SummaryRow holds the metrics of one segment (total, group or style),
// always with the number of hits, not only percentages.
type SummaryRow struct {
	Hits1  int     `json:"hits1"`
	Hits5  int     `json:"hits5"`
	MRRSum float64 `json:"mrr_sum"`
	Total  int     `json:"total"`
}

// Count returns the number of hits of this segment, the total answerable
// questions of it. Every segment of the report always carries this count,
// not only percentages.
func (r SummaryRow) Count() int {
	return r.Total
}

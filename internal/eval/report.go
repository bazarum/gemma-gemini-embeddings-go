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
// and the MRR sum in total, by group and by style, the latency median and
// p95 in milliseconds, the vector dimension used, and the run metadata the
// report carries (spec 05, "Metrics and report").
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

	// Run carries the run metadata of results.json: date, commit, go
	// version, os, arch and the sha256 of the corpus and the queries.
	// Empty means the field is left out of the report.
	Run RunInfo `json:"run,omitempty"`

	// Searches, Comparisons, Crossover and Latency carry the rest of the
	// report contract: the per-search entries with the rank of every
	// question, the top 5 comparisons, the crossover verdict and the
	// latency section. They are always present in results.json; empty
	// means the report holds none.
	Searches    []SearchEntry    `json:"searches"`
	Comparisons []Comparison     `json:"comparisons"`
	Crossover   *CrossoverResult `json:"crossover"`
	Latency     *LatencySection  `json:"latency"`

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

// RunInfo is the run metadata of results.json (spec 05, "Metrics and
// report"): when the run happened, from which commit, with which Go, on
// which platform, over which corpus and queries (their sha256).
type RunInfo struct {
	Date          string `json:"date"`
	Commit        string `json:"commit"`
	GoVersion     string `json:"go_version"`
	OS            string `json:"os"`
	Arch          string `json:"arch"`
	CorpusSHA256  string `json:"corpus_sha256"`
	QueriesSHA256 string `json:"queries_sha256"`
}

// SearchEntry is one search of the report: its name and, per question, its
// identifier and its rank. The text of any question or document never
// appears.
type SearchEntry struct {
	Name      string         `json:"name"`
	Questions []QuestionRank `json:"questions"`
}

// QuestionRank is the rank of one question in one search: its identifier
// and its rank, never its text.
type QuestionRank struct {
	ID    string `json:"id"`
	Rank  int    `json:"rank"`
	Group string `json:"group,omitempty"`
	Style string `json:"style,omitempty"`
}

// LatencySection is the latency part of the report: the median and p95 in
// milliseconds, and whether the pass ran at all.
type LatencySection struct {
	Measured bool    `json:"measured"`
	Median   float64 `json:"median_ms"`
	P95      float64 `json:"p95_ms"`
}

// Count returns the number of hits of this segment, the total answerable
// questions of it. Every segment of the report always carries this count,
// not only percentages.
func (r SummaryRow) Count() int {
	return r.Total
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
		md.WriteString("| Group | Hits@1 | Hits@5 | Questions | MRR@10 |\n|---|---|---|---|---|\n")
		for _, k := range sortedKeys(summary.ByGroup) {
			r := summary.ByGroup[k]
			fmt.Fprintf(&md, "| %s | %d/%d | %d/%d | %d | %.2f |\n",
				k, r.Hits1, r.Count(), r.Hits5, r.Count(), r.Count(), r.MRRSum)
		}
		md.WriteString("\n")
	}
	if len(summary.ByStyle) > 0 {
		md.WriteString("### By style\n\n")
		md.WriteString("| Style | Hits@1 | Hits@5 | Questions | MRR@10 |\n|---|---|---|---|---|\n")
		for _, k := range sortedKeys(summary.ByStyle) {
			r := summary.ByStyle[k]
			fmt.Fprintf(&md, "| %s | %d/%d | %d/%d | %d | %.2f |\n",
				k, r.Hits1, r.Count(), r.Hits5, r.Count(), r.Count(), r.MRRSum)
		}
		md.WriteString("\n")
	}

	if summary.LatencyMeasured || summary.Latency != nil {
		fmt.Fprintf(&md, "## Latency\n\nMedian %.1f ms, p95 %.1f ms.\n\n", summary.Median, summary.P95)
	} else {
		md.WriteString("## Latency\n\nLatency not measured: run bench with -latency.\n\n")
	}

	if summary.InputTokens > 0 {
		fmt.Fprintf(&md, "## Cost\n\n%d measured input tokens at $%.2f per million: $%.4f.\n\n",
			summary.InputTokens, summary.InputUSDPerMillion, summary.Cost())
	} else {
		md.WriteString("## Cost\n\ntokens not reported: the cost is never estimated.\n\n")
	}

	fmt.Fprintf(&md, "## Size\n\n%d dimensions in float32: %d bytes per vector, computed.\n",
		summary.Dim, VectorBytes(summary.Dim))

	path := filepath.Join(dir, "summary.md")
	if err := os.WriteFile(path, []byte(md.String()), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

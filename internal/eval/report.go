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

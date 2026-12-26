// Package eval holds the metrics and the report of the benchmark,
// per docs/specs/02-arquitectura.md. No external dependencies.
package eval

import (
	"fmt"
	"math"
	"sort"
)

// Hit reports whether the correct answer, at the given 1-based rank,
// falls within the first k results. Rank 0 means the answer is outside
// the top-k and never hits.
func Hit(rank int, k int) bool {
	return rank > 0 && rank <= k
}

// MRR returns 1/rank if the correct answer is within the first topK
// results, and 0 otherwise. Rank 0 means no hit.
func MRR(rank int, topK int) float64 {
	if !Hit(rank, topK) {
		return 0
	}
	return 1 / float64(rank)
}

// Report renders the results of one searcher: hits at 1 and at 5 and
// the MRR sum, always as counts, with the total number of questions.
func Report(searcher string, hits1 int, hits5 int, mrrSum float64, total int) string {
	return fmt.Sprintf("%s: acierto@1 %d/%d, acierto@5 %d/%d, MRR@10 %.2f (%d preguntas)",
		searcher, hits1, total, hits5, total, mrrSum, total)
}

// SampleReport is the short line for one searcher's sample results, with
// the hit counts always shown, never only percentages.
func SampleReport(searcher string, hits1 int, hits5 int, mrrSum float64, total int) string {
	return fmt.Sprintf("%s: acierto@1 %d/%d, acierto@5 %d/%d, MRR@10 %.2f (%d preguntas)",
		searcher, hits1, total, hits5, total, mrrSum, total)
}

// LatencyStats returns the median and the p95 of the sample. The median is
// the average of the two middle values for even samples; the p95 uses the
// nearest-rank method: index ceil(0.95*n), 1-based. Empty samples return 0.
func LatencyStats(samples []float64) (median float64, p95 float64) {
	if len(samples) == 0 {
		return 0, 0
	}
	sorted := make([]float64, len(samples))
	copy(sorted, samples)
	sort.Float64s(sorted)

	n := len(sorted)
	if n%2 == 1 {
		median = sorted[n/2]
	} else {
		median = (sorted[n/2-1] + sorted[n/2]) / 2
	}

	idx := int(math.Ceil(0.95 * float64(n)))
	if idx < 1 {
		idx = 1
	}
	if idx > n {
		idx = n
	}
	p95 = sorted[idx-1]
	return median, p95
}

// RankRow is the rank of the correct answer for one question: 1-based;
// 0 means the answer is outside the top 10. Group and Style drive the
// per-group and per-style breakdowns.
type RankRow struct {
	Group string
	Style string
	Rank  int
}

// GroupBy splits rows by the key the function returns and computes, for
// each key, the hits at 1 and at 5 and the MRR@10 sum, always as counts.
func GroupBy(rows []RankRow, key func(RankRow) string) map[string]SummaryRow {
	out := make(map[string]SummaryRow)
	for _, r := range rows {
		row := out[key(r)]
		row.Total++
		if Hit(r.Rank, 1) {
			row.Hits1++
		}
		if Hit(r.Rank, 5) {
			row.Hits5++
		}
		row.MRRSum += MRR(r.Rank, 10)
		out[key(r)] = row
	}
	return out
}

// VectorBytes returns the size in bytes of one vector with dim float32
// values, calculated: dim*4.
func VectorBytes(dim int) int {
	return dim * 4
}

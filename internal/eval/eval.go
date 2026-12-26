// Package eval holds the metrics and the report of the benchmark,
// per docs/specs/02-arquitectura.md. No external dependencies.
package eval

// Hit reports whether the correct answer, at the given 1-based rank,
// falls within the first k results.
func Hit(rank int, k int) bool {
	panic("no implementado")
}

// MRR returns 1/rank if the correct answer is within the first topK
// results, and 0 otherwise.
func MRR(rank int, topK int) float64 {
	panic("no implementado")
}

// Report renders the results of one searcher: hits at 1 and at 5 and
// the MRR sum, always as counts, with the total number of questions.
func Report(searcher string, hits1 int, hits5 int, mrrSum float64, total int) string {
	panic("no implementado")
}
// Package vector holds pure vector helpers used by the search and benchmark,
// per docs/specs/02-arquitectura.md. No external dependencies.
package vector

// Normalize returns v scaled to unit length.
func Normalize(v []float32) []float32 {
	panic("no implementado")
}

// Truncate returns the first n dimensions of v.
func Truncate(v []float32, n int) []float32 {
	panic("no implementado")
}

// Cosine returns the cosine similarity between a and b.
func Cosine(a, b []float32) float32 {
	panic("no implementado")
}

// TopK returns the indices of the k highest scores, sorted by score descending.
func TopK(scores []float32, k int) []int {
	panic("no implementado")
}
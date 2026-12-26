// Package vector holds pure vector helpers used by the search and benchmark,
// per docs/specs/02-architecture.md. No external dependencies.
package vector

import (
	"errors"
	"math"
	"sort"
)

// ErrDifferentSize is returned when two vectors compared against each other
// have different lengths (acceptance criterion A3).
var ErrDifferentSize = errors.New("vector: different sizes")

// Normalize returns v scaled to unit length. The result is a fresh slice; the
// input is not modified. A vector with no dimensions, a zero vector, or one
// containing a NaN has no defined direction and yields nil.
func Normalize(v []float32) []float32 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	norm := math.Sqrt(sum)
	if !(norm > 0) { // covers empty, zero-length, and NaN norms
		return nil
	}
	out := make([]float32, len(v))
	for i, x := range v {
		out[i] = float32(float64(x) / norm)
	}
	return out
}

// Truncate returns the first n dimensions of v, re-normalized to unit length
// in the same call (acceptance criterion A2). If v has at most n dimensions
// it is returned re-normalized unchanged; the input is never modified.
func Truncate(v []float32, n int) []float32 {
	if n < 0 {
		n = 0
	}
	if len(v) > n {
		v = v[:n]
	}
	return Normalize(v)
}

// Cosine returns the cosine similarity between a and b. It returns an error,
// never a result, when a and b have different sizes (acceptance criterion A3)
// or when either has no defined direction (empty, zero, or containing NaN).
func Cosine(a, b []float32) (float32, error) {
	if len(a) != len(b) {
		return 0, ErrDifferentSize
	}
	an, bn := Normalize(a), Normalize(b)
	if an == nil || bn == nil {
		return 0, errors.New("vector: cosine undefined for empty, zero, or NaN vectors")
	}
	var dot float64
	for i := range an {
		dot += float64(an[i]) * float64(bn[i])
	}
	return float32(dot), nil
}

// TopK returns the indices of the k highest scores, sorted by score
// descending. Ties are broken by lower index first. If k is greater than the
// number of scores, every index is returned; negative k is treated as 0.
func TopK(scores []float32, k int) []int {
	if k < 0 {
		k = 0
	}
	if k > len(scores) {
		k = len(scores)
	}
	idx := make([]int, len(scores))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(i, j int) bool {
		return scores[idx[i]] > scores[idx[j]]
	})
	return idx[:k]
}

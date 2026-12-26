// Package bm25 holds the BM25 keyword search used as a reference baseline,
// per docs/specs/02-arquitectura.md. No external dependencies.
package bm25

// Search returns the indices of the k highest-scoring documents in corpus
// for query under BM25, sorted by score descending.
func Search(query string, corpus []string, k int) []int {
	panic("no implementado")
}
// Package bm25 holds the BM25 keyword search used as a reference baseline,
// per docs/specs/02-arquitectura.md. No external dependencies.
package bm25

import (
	"math"
	"sort"
	"strings"
)

// BM25 parameters (classic Okapi BM25 defaults).
const (
	k1 = 1.5
	b  = 0.75
)

// tokenizes lowercases the text and splits it into words: a word is any
// maximal run of Unicode letters or digits.
func tokenize(s string) []string {
	var out []string
	var cur strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r > 127 {
			cur.WriteRune(r)
			continue
		}
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// Search returns the indices of the k highest-scoring documents in corpus
// for query under BM25, sorted by score descending. Ties are broken by lower
// index first. Documents with score 0 are never returned; negative k is
// treated as 0.
func Search(query string, corpus []string, k int) []int {
	if k < 0 {
		k = 0
	}
	qTerms := tokenize(query)
	docs := make([][]string, len(corpus))
	tf := make([]map[string]int, len(corpus))
	df := make(map[string]int)
	for i, doc := range corpus {
		toks := tokenize(doc)
		docs[i] = toks
		counts := make(map[string]int, len(toks))
		for _, t := range toks {
			counts[t]++
		}
		for t := range counts {
			if _, seen := df[t]; !seen {
				df[t] = 1
			} else {
				df[t]++
			}
		}
		tf[i] = counts
	}

	avgLen := 0.0
	if len(corpus) > 0 {
		var total int
		for _, toks := range docs {
			total += len(toks)
		}
		avgLen = float64(total) / float64(len(corpus))
	}
	n := float64(len(corpus))

	score := func(i int) float64 {
		var s float64
		dl := float64(len(docs[i]))
		for _, t := range qTerms {
			f, ok := tf[i][t]
			if !ok {
				continue
			}
			idf := math.Log(1 + (n-float64(df[t])+0.5)/(float64(df[t])+0.5))
			s += idf * (float64(f) * (k1 + 1)) / (float64(f) + k1*(1-b+b*dl/avgLen))
		}
		return s
	}

	idx := make([]int, len(corpus))
	for i := range idx {
		idx[i] = i
	}
	scores := make([]float64, len(corpus))
	for i := range corpus {
		scores[i] = score(i)
	}
	sort.SliceStable(idx, func(a, c int) bool {
		return scores[idx[a]] > scores[idx[c]]
	})
	var out []int
	for _, i := range idx {
		if len(out) == k {
			break
		}
		if scores[i] <= 0 {
			break
		}
		out = append(out, i)
	}
	return out
}

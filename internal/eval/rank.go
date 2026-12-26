package eval

import (
	"fmt"
	"sort"

	"gemma-gemini-embeddings-go/internal/vector"
)

// HitByDoc is one ranked search result: a document with its 1-based rank
// and its cosine similarity to the question.
type HitByDoc struct {
	ID    string
	Title string
	Rank  int
	Score float64
}

// RankDocs returns the top k hits of docIDs and docVecs ranked by cosine
// similarity to qv, with vector.Cosine as the only similarity. Ties keep
// the order of the collection, so results are stable and two documents
// with identical vectors never share a rank (criterion C8). Scores are
// returned even when they are not shown, so RankRankOfDoc and RankDocs
// never disagree about the order. Documents whose vector has no defined
// direction are skipped, as the embedders reject them.
func RankDocs(docIDs, docTitles []string, docVecs [][]float32, qv []float32, k int) ([]HitByDoc, error) {
	if k < 0 {
		k = 0
	}
	if len(docIDs) != len(docTitles) || len(docIDs) != len(docVecs) {
		return nil, fmt.Errorf("eval: %d ids, %d titles and %d vectors do not match", len(docIDs), len(docTitles), len(docVecs))
	}
	type scored struct {
		idx   int
		score float64
	}
	all := make([]scored, 0, len(docVecs))
	for i, dv := range docVecs {
		s, err := vector.Cosine(dv, qv)
		if err != nil {
			continue // malformed vectors are rejected by the embedders
		}
		all = append(all, scored{idx: i, score: float64(s)})
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].score > all[j].score })
	if len(all) > k {
		all = all[:k]
	}
	hits := make([]HitByDoc, 0, len(all))
	for pos, s := range all {
		hits = append(hits, HitByDoc{
			ID:    docIDs[s.idx],
			Title: docTitles[s.idx],
			Rank:  pos + 1,
			Score: s.score,
		})
	}
	return hits, nil
}

// RankRankOfDoc returns the 1-based rank of the document with identifier
// answerID among docIDs ranked by cosine similarity to qv, or 0 when the
// identifier is unknown or its vector has no defined direction. The
// position is found by document identifier, never by comparing vectors
// (criterion C8); identical vectors keep distinct ranks.
func RankRankOfDoc(docIDs []string, docVecs [][]float32, qv []float32, answerID string) (int, error) {
	if len(docIDs) != len(docVecs) {
		return 0, fmt.Errorf("eval: %d ids and %d vectors do not match", len(docIDs), len(docVecs))
	}
	hits, err := RankDocs(docIDs, docIDs, docVecs, qv, len(docIDs))
	if err != nil {
		return 0, err
	}
	for _, h := range hits {
		if h.ID == answerID {
			return h.Rank, nil
		}
	}
	return 0, nil
}

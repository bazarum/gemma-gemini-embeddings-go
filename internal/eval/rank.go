package eval

import "gemma-gemini-embeddings-go/internal/vector"

// Scored is the position of a document in the collection and its similarity
// to the question.
type Scored struct {
	Index int
	Score float32
}

// Rank sorts the documents by cosine similarity to the question, best first.
// Ties keep the order of the collection. search and bench both use it.
func Rank(docs [][]float32, question []float32) ([]Scored, error) {
	scores := make([]float32, len(docs))
	for i, d := range docs {
		var err error
		if scores[i], err = vector.Cosine(d, question); err != nil {
			return nil, err
		}
	}
	out := make([]Scored, 0, len(docs))
	for _, i := range vector.TopK(scores, len(scores)) {
		out = append(out, Scored{Index: i, Score: scores[i]})
	}
	return out, nil
}

// rankOf returns the 1-based rank of the answer in order, a list of positions
// in docs from best to worst, or 0 if it is not there. Chunks of the same
// document count once, at the place of the best one.
func rankOf(answer string, docs []Doc, order []int) int {
	seen := map[string]bool{}
	for _, i := range order {
		id := docs[i].key()
		if seen[id] {
			continue
		}
		seen[id] = true
		if id == answer {
			return len(seen)
		}
	}
	return 0
}

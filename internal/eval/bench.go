package eval

import (
	"context"
	"fmt"
	"time"

	"gemma-gemini-embeddings-go/internal/bm25"
	"gemma-gemini-embeddings-go/internal/embed"
	"gemma-gemini-embeddings-go/internal/vector"
)

// crossDims is the size both models have in common for the crossover.
const crossDims = 768

// Doc is one line of the collection. DocID, if set, is the complete document
// this chunk belongs to.
type Doc struct {
	ID, DocID, Title, Text string
}

func (d Doc) key() string {
	if d.DocID != "" {
		return d.DocID
	}
	return d.ID
}

// Embed returns the document as it is sent to a model.
func (d Doc) Embed() embed.Text {
	return embed.Text{ID: d.ID, Title: d.Title, Body: d.Text, Kind: embed.Document}
}

// Question has exactly one right answer: the ID of a complete document.
type Question struct {
	ID, Text, AnswerID, Group, Style string
	Code                             bool
}

// Embed returns the question as it is sent to a model.
func (q Question) Embed() embed.Text {
	kind := embed.Query
	if q.Code {
		kind = embed.CodeQuery
	}
	return embed.Text{ID: q.ID, Body: q.Text, Kind: kind}
}

// Model is a model to measure. Sizes starts with the full one, the only size
// requested: the others are cut from it here.
type Model struct {
	Name     string
	Embedder embed.Embedder
	Sizes    []int
}

// Score is the result of a group of questions. MRR10 is a mean.
type Score struct {
	Hits1     int     `json:"hits_at_1"`
	Hits5     int     `json:"hits_at_5"`
	MRR10     float64 `json:"mrr_at_10"`
	Questions int     `json:"questions"`
}

// Search is one of the searches compared.
type Search struct {
	Name    string           `json:"name"`
	Dims    int              `json:"dimensions,omitempty"`
	Bytes   int              `json:"bytes_per_vector,omitempty"`
	Total   Score            `json:"total"`
	ByGroup map[string]Score `json:"by_group"`
	ByStyle map[string]Score `json:"by_style"`

	ranks []int // one per question, 0 if the answer is not in the results
}

func newSearch(name string, dims int, questions []Question, ranks []int) Search {
	s := Search{Name: name, Dims: dims, Bytes: VectorBytes(dims), ranks: ranks, ByGroup: map[string]Score{}, ByStyle: map[string]Score{}}
	add := func(sc Score, rank int) Score {
		sc.Questions++
		if Hit(rank, 1) {
			sc.Hits1++
		}
		if Hit(rank, 5) {
			sc.Hits5++
		}
		sc.MRR10 += MRR(rank, 10)
		return sc
	}
	mean := func(sc Score) Score {
		if sc.Questions > 0 {
			sc.MRR10 /= float64(sc.Questions)
		}
		return sc
	}
	for i, q := range questions {
		s.Total = add(s.Total, ranks[i])
		s.ByGroup[q.Group] = add(s.ByGroup[q.Group], ranks[i])
		s.ByStyle[q.Style] = add(s.ByStyle[q.Style], ranks[i])
	}
	s.Total = mean(s.Total)
	for _, m := range []map[string]Score{s.ByGroup, s.ByStyle} {
		for k := range m {
			m[k] = mean(m[k])
		}
	}
	return s
}

// Results is what the searches give, before latency and cost.
type Results struct {
	Searches    []Search
	Comparisons []Comparison
	Crossover   []Cross
	Asked       map[string]int         // vectors requested per model, not in the cache
	Docs        map[string][][]float32 // full vectors of the documents per model
}

// ModelError says which model failed.
type ModelError struct {
	Model string
	Err   error
}

func (e *ModelError) Error() string { return e.Model + ": " + e.Err.Error() }
func (e *ModelError) Unwrap() error { return e.Err }

// Run asks each model once for its full vectors and computes every search from
// them: BM25, each model at each size and, with two models, the crossover.
func Run(ctx context.Context, models []Model, docs []Doc, questions []Question, cacheDir string) (*Results, error) {
	r := &Results{Asked: map[string]int{}, Docs: map[string][][]float32{}}
	byName := map[string]Search{}
	add := func(s Search) {
		r.Searches = append(r.Searches, s)
		byName[s.Name] = s
	}
	add(newSearch("bm25", 0, questions, bm25Ranks(docs, questions)))

	texts := make([]embed.Text, 0, len(docs)+len(questions))
	for _, d := range docs {
		texts = append(texts, d.Embed())
	}
	for _, q := range questions {
		texts = append(texts, q.Embed())
	}

	asks := map[string][][]float32{}
	for _, m := range models {
		vectors, asked, err := CachedEmbed(ctx, m.Embedder, m.Sizes[0], texts, cacheDir)
		if err != nil {
			return nil, &ModelError{m.Name, err}
		}
		r.Asked[m.Name] = asked
		r.Docs[m.Name], asks[m.Name] = vectors[:len(docs)], vectors[len(docs):]
		for _, dims := range m.Sizes {
			ranks, err := vectorRanks(docs, questions, r.Docs[m.Name], asks[m.Name], dims)
			if err != nil {
				return nil, &ModelError{m.Name, err}
			}
			add(newSearch(searchName(m.Name, dims), dims, questions, ranks))
		}
	}

	pair := func(a, b string) {
		first, ok1 := byName[a]
		second, ok2 := byName[b]
		if ok1 && ok2 {
			r.Comparisons = append(r.Comparisons, compare(first, second, questions))
		}
	}
	for _, m := range models {
		pair(searchName(m.Name, m.Sizes[0]), "bm25")
	}
	if len(models) != 2 {
		return r, nil
	}

	a, b := models[0], models[1]
	pair(searchName(a.Name, a.Sizes[0]), searchName(b.Name, b.Sizes[0]))
	if a.Sizes[0] != b.Sizes[0] {
		pair(searchName(a.Name, crossDims), searchName(b.Name, crossDims))
	}
	for _, c := range [][2]string{{a.Name, b.Name}, {b.Name, a.Name}} {
		ranks, err := vectorRanks(docs, questions, r.Docs[c[0]], asks[c[1]], crossDims)
		if err != nil {
			return nil, err
		}
		s := newSearch("index-"+c[0]+"-ask-"+c[1], crossDims, questions, ranks)
		add(s)
		r.Crossover = append(r.Crossover, judgeCross(s, byName[searchName(a.Name, crossDims)], byName[searchName(b.Name, crossDims)]))
	}
	return r, nil
}

func searchName(model string, dims int) string { return fmt.Sprintf("%s-%d", model, dims) }

func bm25Ranks(docs []Doc, questions []Question) []int {
	texts := make([]string, len(docs))
	for i, d := range docs {
		texts[i] = d.Title + "\n" + d.Text
	}
	ranks := make([]int, len(questions))
	for i, q := range questions {
		ranks[i] = rankOf(q.AnswerID, docs, bm25.Search(q.Text, texts, len(texts)))
	}
	return ranks
}

func vectorRanks(docs []Doc, questions []Question, docVectors, questionVectors [][]float32, dims int) ([]int, error) {
	cut := make([][]float32, len(docVectors))
	for i, v := range docVectors {
		cut[i] = vector.Truncate(v, dims)
	}
	ranks := make([]int, len(questions))
	for i, q := range questions {
		scored, err := Rank(cut, vector.Truncate(questionVectors[i], dims))
		if err != nil {
			return nil, fmt.Errorf("ranking %s: %w", q.ID, err)
		}
		order := make([]int, len(scored))
		for j, s := range scored {
			order[j] = s.Index
		}
		ranks[i] = rankOf(q.AnswerID, docs, order)
	}
	return ranks, nil
}

// Latency is the time of a whole call with one question.
type Latency struct {
	Model     string  `json:"model"`
	MedianMs  float64 `json:"median_ms"`
	P95Ms     float64 `json:"p95_ms"`
	Questions int     `json:"questions"`
}

// MeasureLatency asks for every question one at a time and never uses the
// cache. The first call is a warm-up and does not count.
func MeasureLatency(ctx context.Context, m Model, questions []Question) (Latency, error) {
	ask := func(q Question) error {
		_, err := m.Embedder.Embed(ctx, []embed.Text{q.Embed()})
		if err != nil {
			return &ModelError{m.Name, err}
		}
		return nil
	}
	if err := ask(questions[0]); err != nil {
		return Latency{}, err
	}
	samples := make([]float64, 0, len(questions))
	for _, q := range questions {
		start := time.Now()
		if err := ask(q); err != nil {
			return Latency{}, err
		}
		samples = append(samples, float64(time.Since(start).Microseconds())/1000)
	}
	median, p95 := LatencyStats(samples)
	return Latency{Model: m.Name, MedianMs: median, P95Ms: p95, Questions: len(samples)}, nil
}

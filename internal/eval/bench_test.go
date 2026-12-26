package eval

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gemma-gemini-embeddings-go/internal/embed"
)

// axisModel is a fake model: each text gets a vector with a single 1, at the
// position axis says. It counts the texts it receives.
type axisModel struct {
	name  string
	dims  int
	axis  func(embed.Text) int
	asked []string
	batch int // texts per batch, 0 for all of them
	fail  int // batch that fails, 0 for none
}

func (m *axisModel) Name() string { return m.name }

func (m *axisModel) Embed(_ context.Context, texts []embed.Text) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, t := range texts {
		m.asked = append(m.asked, t.ID)
		out[i] = make([]float32, m.dims)
		out[i][m.axis(t)] = 1
	}
	return out, nil
}

func (m *axisModel) EmbedBatches(ctx context.Context, texts []embed.Text, received func(int, [][]float32) error) error {
	size := m.batch
	if size == 0 {
		size = len(texts)
	}
	for n, start := 1, 0; start < len(texts); n, start = n+1, start+size {
		if n == m.fail {
			return errors.New("batch failed")
		}
		vectors, _ := m.Embed(ctx, texts[start:min(start+size, len(texts))])
		if err := received(start, vectors); err != nil {
			return err
		}
	}
	return nil
}

func ranksOf(t *testing.T, r *Results, name string) []int {
	t.Helper()
	for _, s := range r.Searches {
		if s.Name == name {
			return s.ranks
		}
	}
	t.Fatalf("no search %q", name)
	return nil
}

func twoModels(a, b *axisModel) []Model {
	return []Model{
		{Name: "gemma", Embedder: a, Sizes: []int{768, 512, 256, 128}},
		{Name: "gemini", Embedder: b, Sizes: []int{3072, 1536, 768, 256, 128}},
	}
}

// Worked out by hand (C7). Documents d1..d4 are on axes 0..3. A document with
// score 0 keeps its place in the collection.
//
//	question  answer  gemma asks axis  gemma rank      gemini asks axis  gemini rank
//	q1        d1      0                1               0                 1
//	q2        d3      0                3 (d1 d2 d3)    2                 1
//	q3        d4      3                1               1                 4 (d2 d1 d3 d4)
func TestHandExample(t *testing.T) {
	docs := []Doc{{ID: "d1", Text: "red"}, {ID: "d2", Text: "green"}, {ID: "d3", Text: "blue"}, {ID: "d4", Text: "black"}}
	questions := []Question{
		{ID: "q1", Text: "red", AnswerID: "d1", Group: "es", Style: "literal"},
		{ID: "q2", Text: "nothing", AnswerID: "d3", Group: "es", Style: "own-words"},
		{ID: "q3", Text: "black", AnswerID: "d4", Group: "code", Style: "literal"},
	}
	axis := func(q1, q2, q3 int) func(embed.Text) int {
		at := map[string]int{"d1": 0, "d2": 1, "d3": 2, "d4": 3, "q1": q1, "q2": q2, "q3": q3}
		return func(t embed.Text) int { return at[t.ID] }
	}
	gemma := &axisModel{name: "a", dims: 768, axis: axis(0, 0, 3)}
	gemini := &axisModel{name: "b", dims: 3072, axis: axis(0, 2, 1)}
	r, err := Run(context.Background(), twoModels(gemma, gemini), docs, questions, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][]int{
		"bm25":                   {1, 0, 1},
		"gemma-768":              {1, 3, 1},
		"gemma-128":              {1, 3, 1},
		"gemini-3072":            {1, 1, 4},
		"gemini-128":             {1, 1, 4},
		"index-gemma-ask-gemini": {1, 1, 4}, // same documents, gemini questions
		"index-gemini-ask-gemma": {1, 3, 1},
	} {
		if got := ranksOf(t, r, name); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: ranks %v, want %v", name, got, want)
		}
	}

	s := r.Searches[1] // gemma-768
	// MRR: (1 + 1/3 + 1) / 3.
	if want := (Score{Hits1: 2, Hits5: 3, MRR10: 7.0 / 9, Questions: 3}); !closeScore(s.Total, want) {
		t.Errorf("total %+v, want %+v", s.Total, want)
	}
	if want := (Score{Hits1: 1, Hits5: 2, MRR10: 2.0 / 3, Questions: 2}); !closeScore(s.ByGroup["es"], want) {
		t.Errorf("group es %+v, want %+v", s.ByGroup["es"], want)
	}
	if want := (Score{Hits1: 2, Hits5: 2, MRR10: 1, Questions: 2}); !closeScore(s.ByStyle["literal"], want) {
		t.Errorf("style literal %+v, want %+v", s.ByStyle["literal"], want)
	}
	if s.Bytes != 3072 {
		t.Errorf("gemma-768 has %d bytes per vector, want 3072", s.Bytes)
	}

	first := r.Comparisons[0]
	if first.First != "gemma-768" || first.Second != "bm25" || !reflect.DeepEqual(first.OnlyFirst, []string{"q2"}) || len(first.OnlySecond) != 0 || first.Verdict != "tie on this sample" {
		t.Errorf("gemma against bm25: %+v", first)
	}
}

func closeScore(a, b Score) bool {
	d := a.MRR10 - b.MRR10
	return a.Hits1 == b.Hits1 && a.Hits5 == b.Hits5 && a.Questions == b.Questions && d < 1e-9 && d > -1e-9
}

// shifted builds 20 documents and 20 questions. Both models are perfect on
// their own, but the second one uses the next axis for everything, so the two
// spaces do not match.
//
// Index gemma, ask gemini: question i finds document i+1 first and its answer
// at rank i+2, so 4 hits in the top 5 (i = 0..3).
// Index gemini, ask gemma: question i finds document i-1 first. The answer is
// at rank 2 for i = 0 and i+1 for the rest, so 5 hits (i = 0..4).
func shifted() (a, b *axisModel, docs []Doc, questions []Question) {
	at := map[string]int{}
	for i := range 20 {
		d, q := fmt.Sprintf("d%02d", i), fmt.Sprintf("q%02d", i)
		at[d], at[q] = i, i
		docs = append(docs, Doc{ID: d, Text: "text of " + d})
		questions = append(questions, Question{ID: q, Text: "question " + q, AnswerID: d, Group: "g", Style: "s"})
	}
	a = &axisModel{name: "a", dims: 768, axis: func(t embed.Text) int { return at[t.ID] }}
	b = &axisModel{name: "b", dims: 3072, axis: func(t embed.Text) int { return (at[t.ID] + 1) % 20 }}
	return a, b, docs, questions
}

// C5: the 12 searches, the comparisons, and a crossover judged with the
// crossed searches and not with the models on their own.
func TestTwelveSearchesAndCrossover(t *testing.T) {
	a, b, docs, questions := shifted()
	r, err := Run(context.Background(), twoModels(a, b), docs, questions, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range r.Searches {
		names = append(names, s.Name)
	}
	want := "bm25 gemma-768 gemma-512 gemma-256 gemma-128 gemini-3072 gemini-1536 gemini-768 gemini-256 gemini-128 index-gemma-ask-gemini index-gemini-ask-gemma"
	if got := strings.Join(names, " "); got != want {
		t.Errorf("searches\n%s\nwant\n%s", got, want)
	}
	var pairs []string
	for _, c := range r.Comparisons {
		pairs = append(pairs, c.First+"/"+c.Second)
	}
	if got, want := strings.Join(pairs, " "), "gemma-768/bm25 gemini-3072/bm25 gemma-768/gemini-3072 gemma-768/gemini-768"; got != want {
		t.Errorf("comparisons %s, want %s", got, want)
	}
	if !reflect.DeepEqual(r.Crossover, []Cross{
		{Name: "index-gemma-ask-gemini", Hits5: 4, Worse: "gemma-768", WorseHits5: 20, Verdict: "don't do it: reindex"},
		{Name: "index-gemini-ask-gemma", Hits5: 5, Worse: "gemma-768", WorseHits5: 20, Verdict: "don't do it: reindex"},
	}) {
		t.Errorf("crossover %+v", r.Crossover)
	}
	// One request per text: every size comes from the same vector.
	if len(a.asked) != 40 || len(b.asked) != 40 {
		t.Errorf("asked %d and %d texts, want 40 and 40", len(a.asked), len(b.asked))
	}
}

func TestOneModelHasNoCrossover(t *testing.T) {
	a, b, docs, questions := shifted()
	r, err := Run(context.Background(), twoModels(a, b)[:1], docs, questions, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Searches) != 5 || len(r.Crossover) != 0 || len(r.Comparisons) != 1 {
		t.Errorf("got %d searches, %d crosses and %d comparisons, want 5, 0 and 1", len(r.Searches), len(r.Crossover), len(r.Comparisons))
	}
}

func TestVerdictLimits(t *testing.T) {
	search := func(name string, hits, total int) Search {
		ranks := make([]int, total)
		for i := range hits {
			ranks[i] = 1
		}
		return newSearch(name, 768, make([]Question, total), ranks)
	}
	for hits, want := range map[int]string{57: "tie on this sample", 55: "tie on this sample", 54: "a ahead"} {
		if got := compare(search("a", 60, 60), search("b", hits, 60), make([]Question, 60)).Verdict; got != want {
			t.Errorf("60 against %d: %q, want %q", hits, got, want)
		}
	}
	if got := compare(search("a", 50, 60), search("b", 60, 60), make([]Question, 60)).Verdict; got != "b ahead" {
		t.Errorf("50 against 60: %q, want b ahead", got)
	}
	// The worse model has 40: 37 works, 36 does not.
	for hits, want := range map[int]string{37: "works on this collection", 36: "don't do it: reindex"} {
		got := judgeCross(search("x", hits, 60), search("a", 50, 60), search("b", 40, 60))
		if got.Verdict != want || got.Worse != "b" {
			t.Errorf("cross with %d hits: %+v, want %q", hits, got, want)
		}
	}
}

// B3: a document with three chunks counts once, at the rank of the best one.
// C8: documents with identical vectors do not share a rank.
func TestChunksAndTies(t *testing.T) {
	docs := []Doc{{ID: "c1", DocID: "long"}, {ID: "other"}, {ID: "c2", DocID: "long"}, {ID: "c3", DocID: "long"}, {ID: "last"}}
	order := []int{1, 3, 0, 2, 4} // other, c3, c1, c2, last
	for answer, want := range map[string]int{"other": 1, "long": 2, "last": 3, "c3": 0, "missing": 0} {
		if got := rankOf(answer, docs, order); got != want {
			t.Errorf("rank of %s = %d, want %d", answer, got, want)
		}
	}
	scored, err := Rank([][]float32{{0, 1}, {1, 0}, {1, 0}}, []float32{1, 0})
	if err != nil {
		t.Fatal(err)
	}
	if scored[0].Index != 1 || scored[1].Index != 2 || scored[2].Index != 0 {
		t.Errorf("order %v, want 1, 2, 0", scored)
	}
}

// B3 in the whole path: the answer is in the third chunk, for BM25 and for a
// model.
func TestBestChunkCounts(t *testing.T) {
	docs := []Doc{{ID: "x", Text: "red"}, {ID: "c1", DocID: "long", Text: "blue"}, {ID: "c2", DocID: "long", Text: "white"}, {ID: "c3", DocID: "long", Text: "green"}}
	questions := []Question{{ID: "q", Text: "green", AnswerID: "long"}}
	at := map[string]int{"x": 0, "c1": 1, "c2": 2, "c3": 3, "q": 3}
	m := &axisModel{name: "a", dims: 768, axis: func(t embed.Text) int { return at[t.ID] }}
	r, err := Run(context.Background(), []Model{{Name: "gemma", Embedder: m, Sizes: []int{768}}}, docs, questions, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range r.Searches {
		if s.ranks[0] != 1 {
			t.Errorf("%s: rank %d, want 1", s.Name, s.ranks[0])
		}
	}
}

// C2 and C3.
func TestCache(t *testing.T) {
	dir := t.TempDir()
	texts := []embed.Text{
		{ID: "1", Title: "One", Body: "first", Kind: embed.Document},
		{ID: "2", Title: "Two", Body: "second", Kind: embed.Document},
		{ID: "3", Body: "third", Kind: embed.Query},
	}
	ask := func(texts []embed.Text, batch, fail int) (string, error) {
		m := &axisModel{name: "m", dims: 4, axis: func(t embed.Text) int { return int(t.ID[0] - '0') }, batch: batch, fail: fail}
		got, asked, err := CachedEmbed(context.Background(), m, 4, texts, dir)
		if err == nil {
			for i, tx := range texts {
				if got[i][tx.ID[0]-'0'] != 1 {
					t.Errorf("text %s got the vector %v", tx.ID, got[i])
				}
			}
		}
		if asked != len(m.asked) {
			t.Errorf("says it asked for %d, the model saw %d", asked, len(m.asked))
		}
		return strings.Join(m.asked, " "), err
	}
	expect := func(what string, texts []embed.Text, want string) {
		t.Helper()
		if got, err := ask(texts, 0, 0); err != nil || got != want {
			t.Errorf("%s: asked for %q (%v), want %q", what, got, err, want)
		}
	}

	if got, err := ask(texts, 2, 2); err == nil || got != "1 2" {
		t.Fatalf("the second batch had to fail after asking for 1 and 2: %q, %v", got, err)
	}
	expect("after the failure", texts, "3")
	expect("nothing changed", texts, "")

	for what, change := range map[string]func(*embed.Text){
		"body":   func(t *embed.Text) { t.Body += "." },
		"title":  func(t *embed.Text) { t.Title += "." },
		"prefix": func(t *embed.Text) { t.Kind = embed.CodeQuery },
	} {
		changed := append([]embed.Text(nil), texts...)
		change(&changed[1])
		expect(what, changed, "2")
	}

	path := cachePath(dir, "m", 4, texts[0])
	for what, data := range map[string][]byte{"wrong size": make([]byte, 8), "empty": {}} {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		expect(what, texts, "1")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

// C12: the warm-up is one more call, and every question counts.
func TestLatencyCountsEveryQuestion(t *testing.T) {
	a, _, _, questions := shifted()
	l, err := MeasureLatency(context.Background(), Model{Name: "gemma", Embedder: a}, questions)
	if err != nil {
		t.Fatal(err)
	}
	if l.Questions != 20 || len(a.asked) != 21 || a.asked[0] != "q00" || a.asked[1] != "q00" {
		t.Errorf("%d samples and %d calls, want 20 and 21", l.Questions, len(a.asked))
	}
}

func TestDimensionCheckLimit(t *testing.T) {
	for cosine, ok := range map[float32]bool{1: true, 0.9991: true, 0.9989: false} {
		r := Report{DimensionCheck: NewDimensionCheck(768, cosine)}
		if r.DimensionCheck.OK != ok || strings.Contains(r.Markdown(), "**Warning:**") == ok {
			t.Errorf("cosine %v: ok = %v, want %v, and a warning only if not", cosine, r.DimensionCheck.OK, ok)
		}
	}
}

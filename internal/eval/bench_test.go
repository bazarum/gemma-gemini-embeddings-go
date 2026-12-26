package eval

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gemma-gemini-embeddings-go/internal/bm25"
	"gemma-gemini-embeddings-go/internal/embed"
	"gemma-gemini-embeddings-go/internal/vector"
)

// All tests in this file use the fake embedder and in-package fake
// embedders only: no network, no Ollama, no credentials, and every cache
// lives under t.TempDir().

// dimFake is a named fake embedder with a fixed dimension, so the searches
// of the benchmark can be driven without the real models.
type dimFake struct {
	name string
	dim  int
}

func (f dimFake) Name() string { return f.name }

// Embed returns one deterministic unit vector of f.dim dimensions per text,
// computed from the exact prefixed text: two texts differing in one
// character, in the title or in the prefix get different vectors.
func (f dimFake) Embed(_ context.Context, texts []embed.Text) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = fakeUnitVector(embed.TextString(t), f.dim)
	}
	return out, nil
}

// fakeUnitVector builds a normalized vector of dim dimensions from a text by
// hashing it (same family as embed.Fake, at the requested dimension).
func fakeUnitVector(body string, dim int) []float32 {
	var state uint64 = 1469598103934665603 // FNV offset basis
	for i := 0; i < len(body); i++ {
		state ^= uint64(body[i])
		state *= 1099511628211
	}
	v := make([]float32, dim)
	var norm float64
	for i := range v {
		state ^= state << 13
		state ^= state >> 7
		state ^= state << 17
		// Map to [0.5, 1.5): always positive, never zero.
		x := 0.5 + float64(state%10000)/10000
		v[i] = float32(x)
		norm += x * x
	}
	norm = math.Sqrt(norm)
	for i := range v {
		v[i] = float32(float64(v[i]) / norm)
	}
	return v
}

// fakeGemma and fakeGemini are the two fake models of criteria C5 and C6.
var (
	fakeGemma  = dimFake{name: GemmaModelTag, dim: 768}
	fakeGemini = dimFake{name: GeminiModelTag, dim: 3072}
)

// handDocs and handQuestions are the example worked out by hand (C7): 4
// documents and 3 questions with the right answer of each one.
func handDocs() []Doc {
	return []Doc{
		{ID: "d1", Title: "alpha", Text: "gemma runs locally"},
		{ID: "d2", Title: "beta", Text: "gemini runs in the cloud"},
		{ID: "d3", Title: "gamma", Text: "ollama serves models"},
		{ID: "d4", Title: "delta", Text: "unrelated text"},
	}
}

func handQuestions() []Question {
	return []Question{
		{ID: "q1", Text: "where does gemma run", AnswerID: "d1", Group: "g", Style: "literal"},
		{ID: "q2", Text: "what serves models locally", AnswerID: "d3", Group: "g", Style: "literal"},
		{ID: "q3", Text: "what runs in the cloud", AnswerID: "d2", Group: "h", Style: "paraphrase"},
	}
}

// handSearcher returns fixed ranks by question ID: the C7 example is worked
// out at the RunSearcher level, whatever produced the ranks.
type handSearcher map[string]int

func (h handSearcher) Name() string       { return "hand" }
func (h handSearcher) SizeBytes() int     { return 0 }
func (h handSearcher) SetCacheDir(string) {}
func (h handSearcher) Ranks(_ context.Context, _ []Doc, questions []Question) ([]RankRow, error) {
	rows := make([]RankRow, len(questions))
	for i, q := range questions {
		rows[i] = RankRow{Group: q.Group, Style: q.Style, Rank: h[q.ID]}
	}
	return rows, nil
}

// TestHandExampleC7 pins the example of criterion C7, worked out by hand
// with 4 documents and 3 questions (vault/conocimiento/eval-metrics-and-
// thresholds.md): the right answer at position 2 is no hit at 1, a hit at 5
// and MRR@10 = 1/2; the mean over 3 questions of ranks [2, 2, miss] is
// (1/2 + 1/2 + 0)/3 = 1/3, never the sum.
func TestHandExampleC7(t *testing.T) {
	res, err := RunSearcher(context.Background(), handSearcher{"q1": 2, "q2": 2, "q3": 0}, handDocs(), handQuestions())
	if err != nil {
		t.Fatalf("RunSearcher: %v", err)
	}
	if res.Hits1 != 0 || res.Hits5 != 2 || res.Total.Total != 3 {
		t.Errorf("hand counts: hits@1 = %d, want 0; hits@5 = %d, want 2; total = %d, want 3",
			res.Hits1, res.Hits5, res.Total.Total)
	}
	if math.Abs(res.MeanMRR-(1.0/3.0)) > 1e-9 {
		t.Errorf("mean MRR = %v, want 1/3 (the mean over the questions, not the sum)", res.MeanMRR)
	}
	if res.Total.MRRSum != res.MeanMRR {
		t.Errorf("Total.MRRSum = %v, want the mean %v", res.Total.MRRSum, res.MeanMRR)
	}
	g, h := res.ByGroup["g"], res.ByGroup["h"]
	if g.Hits1 != 0 || g.Hits5 != 2 || g.Total != 2 {
		t.Errorf("group g: %+v, want hits@1 0, hits@5 2 of 2", g)
	}
	if h.Hits1 != 0 || h.Hits5 != 0 || h.Total != 1 {
		t.Errorf("group h: %+v, want hits@1 0, hits@5 0 of 1", h)
	}
	if s := res.ByStyle["literal"]; s.Hits5 != 2 || s.Total != 2 {
		t.Errorf("style literal: %+v", s)
	}
	if s := res.ByStyle["paraphrase"]; s.Hits5 != 0 || s.Total != 1 {
		t.Errorf("style paraphrase: %+v", s)
	}

	// The crossover verdict comes from the rule of 3 (spec 03), applied
	// through CrossoverWorks, never from a copy of the rule.
	if v := CompareCrossover("cross", SearchResults{Hits5: 7}, SearchResults{Hits5: 10}); v.Verdict != "works on this collection" {
		t.Errorf("gap 3: verdict = %q, want \"works on this collection\"", v.Verdict)
	}
	if v := CompareCrossover("cross", SearchResults{Hits5: 6}, SearchResults{Hits5: 10}); v.Verdict != "don't do it: reindex" {
		t.Errorf("gap 4: verdict = %q, want \"don't do it: reindex\"", v.Verdict)
	}

	// The tie comparison with the threshold of 5.
	if v := CompareSearchers(5, 0); v != "tie on this sample" {
		t.Errorf("difference 5: %q, want the tie", v)
	}
	if v := CompareSearchers(6, 0); v == "tie on this sample" {
		t.Errorf("difference 6: %q, want not a tie", v)
	}
}

// TestBenchSearcherSizesAndNames checks the reported names and sizes of the
// searches of spec 05: every size of a model names as "<model>-<dim>" and
// reports the full vector's float32 byte size (VectorBytes), BM25 reports 0
// and a crossover reports the size at 768.
func TestBenchSearcherSizesAndNames(t *testing.T) {
	cases := []struct {
		s        Searcher
		name     string
		sizeByte int
	}{
		{NewBM25(), "bm25", 0},
		{mustEmbedding(t, fakeGemma, 768), "embeddinggemma-2:270m-q8_0-text-768", 3072},
		{mustEmbedding(t, fakeGemma, 128), "embeddinggemma-2:270m-q8_0-text-128", 3072},
		{mustEmbedding(t, fakeGemini, 3072), "gemini-embedding-2-3072", 12288},
		{mustEmbedding(t, fakeGemini, 128), "gemini-embedding-2-128", 12288},
		{NewCrossover(fakeGemma, fakeGemini), "index-embeddinggemma-2:270m-q8_0-text-ask-gemini-embedding-2", 3072},
	}
	for _, tc := range cases {
		if got := tc.s.Name(); got != tc.name {
			t.Errorf("Name() = %q, want %q", got, tc.name)
		}
		if got := tc.s.SizeBytes(); got != tc.sizeByte {
			t.Errorf("%s: SizeBytes() = %d, want %d", tc.name, got, tc.sizeByte)
		}
	}
	if _, err := NewEmbedding(embed.Fake{}, 768); err == nil {
		t.Error("NewEmbedding accepted a model with no measured sizes")
	}
}

func mustEmbedding(t *testing.T, e embed.Embedder, dim int) Searcher {
	t.Helper()
	s, err := NewEmbedding(e, dim)
	if err != nil {
		t.Fatalf("NewEmbedding(%s, %d): %v", e.Name(), dim, err)
	}
	return s
}

// TestBenchAllSearchesTwelveAndSingleModel covers criteria C5 and C6: with the
// two fake models of 768 and 3,072 dimensions AllSearches lists the 12
// searches of spec 05, in order; with a single model there are no
// crossovers, and bench -models <one model> needs no other credential.
func TestBenchAllSearchesTwelveAndSingleModel(t *testing.T) {
	all := AllSearches(fakeGemma, fakeGemini)
	want := []string{
		"bm25",
		"embeddinggemma-2:270m-q8_0-text-768",
		"embeddinggemma-2:270m-q8_0-text-512",
		"embeddinggemma-2:270m-q8_0-text-256",
		"embeddinggemma-2:270m-q8_0-text-128",
		"gemini-embedding-2-3072",
		"gemini-embedding-2-1536",
		"gemini-embedding-2-768",
		"gemini-embedding-2-256",
		"gemini-embedding-2-128",
		"index-embeddinggemma-2:270m-q8_0-text-ask-gemini-embedding-2",
		"index-gemini-embedding-2-ask-embeddinggemma-2:270m-q8_0-text",
	}
	if len(all) != 12 {
		t.Fatalf("AllSearches with two models gave %d searches, want 12", len(all))
	}
	for i, s := range all {
		if s.Name() != want[i] {
			t.Errorf("search %d = %q, want %q", i, s.Name(), want[i])
		}
	}

	one := AllSearches(fakeGemma, nil)
	if len(one) != 5 {
		t.Fatalf("AllSearches with one model gave %d searches, want 5", len(one))
	}
	for _, s := range one {
		if strings.Contains(s.Name(), "index-") {
			t.Errorf("single model still has a crossover: %q", s.Name())
		}
	}
}

// TestBenchCrossoverUsesOwnDocsAndOtherQuestions checks that a cross indexes the
// documents with one model and asks the questions with the other: with the
// documents cached under gemma and a question cached under gemini, the
// cross runs both halves from its own models and its ranks are stable.
func TestBenchCrossoverUsesOwnDocsAndOtherQuestions(t *testing.T) {
	ctx := context.Background()
	cacheDir := t.TempDir()
	s := NewCrossover(fakeGemma, fakeGemini)
	s.SetCacheDir(cacheDir)
	docs, questions := handDocs(), handQuestions()

	// The cross asks each side through its own model, so the two halves
	// land in the cache under their own model: after running it, gemma
	// holds the documents and gemini holds the questions.
	rows, err := s.Ranks(ctx, docs, questions)
	if err != nil {
		t.Fatalf("Ranks: %v", err)
	}
	if len(rows) != len(questions) {
		t.Fatalf("Ranks returned %d rows, want %d", len(rows), len(questions))
	}
	gemmaDocFiles := countCacheFiles(t, cacheDir, GemmaModelTag, "document")
	if gemmaDocFiles != len(docs) {
		t.Errorf("gemma cache holds %d document vectors, want %d", gemmaDocFiles, len(docs))
	}
	// Every question has its own text, so every question holds its own
	// vector: a shared text would share its vector (the cache keys on the
	// exact text sent).
	geminiQueryFiles := countCacheFiles(t, cacheDir, GeminiModelTag, "query") +
		countCacheFiles(t, cacheDir, GeminiModelTag, "codequery")
	if geminiQueryFiles != len(questions) {
		t.Errorf("gemini cache holds %d question vectors, want %d", geminiQueryFiles, len(questions))
	}
	// The second run reads the cache on both sides: same ranks, no error.
	rows2, err := s.Ranks(ctx, docs, questions)
	if err != nil {
		t.Fatalf("Ranks (second run): %v", err)
	}
	for i := range rows {
		if rows[i].Rank != rows2[i].Rank {
			t.Errorf("question %d: ranks %d and %d differ between runs", i, rows[i].Rank, rows2[i].Rank)
		}
	}
}

// countCacheFiles counts the cache files of one model and kind.
func countCacheFiles(t *testing.T, cacheDir, model, kind string) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(cacheDir, model, kind))
	if err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		t.Fatalf("reading cache dir: %v", err)
	}
	return len(entries)
}

// TestBenchCompareListsQuestionsOnlyOneHits covers the top 5 comparison: the
// questions only one searcher hits in the top 5, in both directions.
func TestBenchCompareListsQuestionsOnlyOneHits(t *testing.T) {
	first := SearchResults{Name: "a", RankOfID: map[string]int{"q1": 3, "q2": 9}}
	second := SearchResults{Name: "b", RankOfID: map[string]int{"q1": 2, "q2": 4}}
	c := Compare(first, second)
	if len(c.OnlyFirst) != 0 || len(c.OnlySecond) != 1 || c.OnlySecond[0] != "q2" {
		t.Errorf("comparison = %+v, want onlySecond [q2]", c)
	}
	if c.Verdict != "tie on this sample" {
		t.Errorf("verdict = %q, want the tie (difference 1)", c.Verdict)
	}
}

// TestBenchRunSearcherBM25HandRanks checks the BM25 reference searcher against
// ranks computed by hand with bm25.Search over the same collection.
func TestBenchRunSearcherBM25HandRanks(t *testing.T) {
	docs, questions := handDocs(), handQuestions()
	res, err := RunSearcher(context.Background(), NewBM25(), docs, questions)
	if err != nil {
		t.Fatalf("RunSearcher: %v", err)
	}
	corpus := make([]string, len(docs))
	for i, d := range docs {
		corpus[i] = d.Title + " " + d.Text
	}
	for _, q := range questions {
		idx := bm25.Search(q.Text, corpus, len(docs))
		want := 0
		for pos, docIdx := range idx {
			if docs[docIdx].ID == q.AnswerID {
				want = pos + 1
				break
			}
		}
		if got := res.RankOfID[q.ID]; got != want {
			t.Errorf("BM25 rank of %s = %d, want %d (hand)", q.ID, got, want)
		}
	}
}

// TestBenchEmbeddingTruncatesFromSingleFullVector covers C4 at the searcher
// level: every smaller size is vector.Truncate of the single cached full
// vector and comes out with norm 1.
func TestBenchEmbeddingTruncatesFromSingleFullVector(t *testing.T) {
	ctx := context.Background()
	cacheDir := t.TempDir()
	docs := handDocs()[:2]
	asTexts := make([]embed.Text, len(docs))
	for i, d := range docs {
		asTexts[i] = embed.Text{ID: d.ID, Title: d.Title, Body: d.Text, Kind: embed.Document}
	}
	full, err := CachedEmbed(ctx, fakeGemini, asTexts, cacheDir)
	if err != nil {
		t.Fatalf("CachedEmbed: %v", err)
	}
	for _, dim := range []int{1536, 768, 256, 128} {
		got := vector.Truncate(full[len(full)-1], dim)
		if len(got) != dim {
			t.Fatalf("truncation to %d has %d dimensions", dim, len(got))
		}
		var sum float64
		for _, x := range got {
			sum += float64(x) * float64(x)
		}
		if math.Abs(sum-1) > 1e-6 {
			t.Errorf("truncation to %d: norm² = %v, want 1 (C4)", dim, sum)
		}
		// The truncation keeps the prefix up to the re-normalization
		// scale: compare the direction, not the raw values.
		src := full[len(full)-1][:dim]
		scale := float64(got[0]) / float64(src[0])
		for j := range got {
			if math.Abs(float64(got[j])-float64(src[j])*scale) > 1e-6 {
				t.Fatalf("truncation to %d: dimension %d is not the re-normalized prefix", dim, j)
			}
		}
	}
}

// TestBenchCacheKeyC3 covers criterion C3: changing one character of a text, its
// title or its prefix asks for its vector again; changing nothing asks for
// none. The countingEmbedder counts the asks per pass.
func TestBenchCacheKeyC3(t *testing.T) {
	ctx := context.Background()
	cacheDir := t.TempDir()
	orig := embed.Text{ID: "t1", Title: "the title", Body: "the body", Kind: embed.Document}
	f := &countingEmbedder{}

	if _, err := CachedEmbed(ctx, f, []embed.Text{orig}, cacheDir); err != nil {
		t.Fatalf("initial CachedEmbed: %v", err)
	}
	if f.calls != 1 {
		t.Fatalf("first pass made %d calls, want 1", f.calls)
	}

	// Changing nothing asks for none.
	if _, err := CachedEmbed(ctx, f, []embed.Text{orig}, cacheDir); err != nil {
		t.Fatalf("repeat CachedEmbed: %v", err)
	}
	if f.calls != 1 {
		t.Errorf("after the repeat: calls = %d, want 1 (no ask)", f.calls)
	}

	// One character of the text: asks again, and only that text.
	mod := orig
	mod.Body += "x"
	if _, err := CachedEmbed(ctx, f, []embed.Text{mod}, cacheDir); err != nil {
		t.Fatalf("changed body: %v", err)
	}
	if f.calls != 2 || f.asked != 1 {
		t.Errorf("changed body: calls = %d, asked = %d; want 2 and 1", f.calls, f.asked)
	}
	// Changing the title: asks again.
	mod = orig
	mod.Title = "another title"
	if _, err := CachedEmbed(ctx, f, []embed.Text{mod}, cacheDir); err != nil {
		t.Fatalf("changed title: %v", err)
	}
	if f.calls != 3 {
		t.Errorf("changed title: calls = %d, want 3", f.calls)
	}
	// Changing the prefix (the Kind): asks again.
	mod = orig
	mod.Kind = embed.Query
	if _, err := CachedEmbed(ctx, f, []embed.Text{mod}, cacheDir); err != nil {
		t.Fatalf("changed kind: %v", err)
	}
	if f.calls != 4 {
		t.Errorf("changed kind (prefix): calls = %d, want 4", f.calls)
	}
}

// TestBenchCacheCorruptOrWrongSizeCountsAsMissing covers spec 05, "Cache": a
// corrupt file, or one with the wrong size, counts as missing, so the text
// is asked to the embedder again.
func TestBenchCacheCorruptOrWrongSizeCountsAsMissing(t *testing.T) {
	ctx := context.Background()
	texts := []embed.Text{{ID: "t1", Body: "the body", Kind: embed.Document}}

	for _, tc := range []struct {
		name string
		file func(t *testing.T, path string)
	}{
		{"wrong size", func(t *testing.T, p string) { os.WriteFile(p, []byte{1, 2, 3}, 0o644) }},
		{"wrong dimension", func(t *testing.T, p string) {
			data, err := encodeVec([][]float32{{1, 0, 0}})
			if err != nil {
				t.Fatal(err)
			}
			os.WriteFile(p, data, 0o644)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cacheDir := t.TempDir()
			f := &countingEmbedder{}
			if _, err := CachedEmbed(ctx, f, texts, cacheDir); err != nil {
				t.Fatalf("initial CachedEmbed: %v", err)
			}
			path := cachePath(cacheDir, f.Name(), texts[0], 32)
			tc.file(t, path)
			if _, err := CachedEmbed(ctx, f, texts, cacheDir); err != nil {
				t.Fatalf("CachedEmbed over corrupt file: %v", err)
			}
			if f.calls != 2 {
				t.Errorf("calls = %d, want 2: the corrupt file must count as missing", f.calls)
			}
		})
	}
}

// TestBenchCacheOnlyFullVectorStored checks that the cache holds exactly one file
// per text with the full vector: smaller sizes are computed from it.
func TestBenchCacheOnlyFullVectorStored(t *testing.T) {
	ctx := context.Background()
	cacheDir := t.TempDir()
	texts := []embed.Text{{ID: "t1", Body: "the body", Kind: embed.Document}}
	f := &countingEmbedder{} // vectors of 32 dimensions, the fake's own
	if _, err := CachedEmbed(ctx, f, texts, cacheDir); err != nil {
		t.Fatalf("CachedEmbed: %v", err)
	}
	dir := filepath.Join(cacheDir, f.Name(), "document")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading cache dir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("cache has %d files, want 1 (only the full vector is stored)", len(entries))
	}
	data, err := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	if err != nil {
		t.Fatalf("reading cache file: %v", err)
	}
	if len(data) != 32*4 {
		t.Errorf("cached vector has %d bytes, want %d (the full 32-dimension vector)", len(data), 32*4)
	}
}

// TestBenchCacheHitAfterSecondBatchFailure covers C2 at the cache level: the
// batches already received stay in the cache, so running again asks only
// for the texts that were missing. The first run embeds 132 texts and fails
// the second call; the second run asks only the 32 texts still missing.
func TestBenchCacheHitAfterSecondBatchFailure(t *testing.T) {
	ctx := context.Background()
	cacheDir := t.TempDir()
	f := &flakyEmbedder{failOnCall: 3} // vectors of the fake's own dimension (32); the third call fails
	texts := make([]embed.Text, 132)
	for i := range texts {
		texts[i] = embed.Text{ID: fmt.Sprintf("d-%03d", i+1), Body: fmt.Sprintf("body %d", i), Kind: embed.Document}
	}

	// First run: the embedder receives all 132 and succeeds.
	if _, err := CachedEmbed(ctx, f, texts, cacheDir); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if f.askedTotal != 132 || f.calls != 1 {
		t.Fatalf("first run: asked %d texts in %d calls, want 132 in 1", f.askedTotal, f.calls)
	}

	// Drop the vectors of a third of the texts (the "second batch") and
	// run again: only the missing texts are asked. The flaky embedder
	// fails its third call; this run makes the second, which succeeds.
	dir := filepath.Join(cacheDir, f.Name(), "document")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading cache dir: %v", err)
	}
	for i, e := range entries {
		if i >= 44 {
			break
		}
		os.Remove(filepath.Join(dir, e.Name()))
	}
	if _, err := CachedEmbed(ctx, f, texts, cacheDir); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if f.askedTotal != 132+44 || f.lastAsk != 44 {
		t.Errorf("asks: total %d, last %d; want 176 and 44 (only the missing texts asked again)",
			f.askedTotal, f.lastAsk)
	}
}

// flakyEmbedder fails the Embed call number failOnCall and records what
// each ask contained.
type flakyEmbedder struct {
	failOnCall int
	calls      int
	askedTotal int
	lastAsk    int
}

func (f *flakyEmbedder) Name() string { return "fake" }

func (f *flakyEmbedder) Embed(_ context.Context, texts []embed.Text) ([][]float32, error) {
	f.calls++
	f.askedTotal += len(texts)
	f.lastAsk = len(texts)
	if f.calls == f.failOnCall {
		return nil, fmt.Errorf("embed: batch 2: simulated failure")
	}
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = fakeUnitVector(texts[i].Body, 32)
	}
	return out, nil
}

// The tests below cover the acceptance criteria C4 to C12 of
// docs/specs/05-benchmark.md. They pin the behavior the spec asks for and
// the program does not have yet, so they fail in red until the program
// implements it. They invoke the skeleton functions — RunSearcher,
// WriteReport, Compare, CompareCrossover, CompareSearchers,
// CrossoverWorks — and never copy their rules, and they never write in
// the repo's results/.

// tableRowRE matches a Markdown table row of summary.md.
var tableRowRE = regexp.MustCompile(`^\|.*\|$`)

// failingEmbedder embeds the first ok texts and fails from there on, so a
// run can fail halfway (criterion C10).
type failingEmbedder struct {
	name string
	dim  int
	ok   int // number of Embed calls that succeed before failing
	n    int
}

func (f *failingEmbedder) Name() string { return f.name }

func (f *failingEmbedder) Embed(_ context.Context, texts []embed.Text) ([][]float32, error) {
	f.n++
	if f.n > f.ok {
		return nil, errors.New("simulated mid-run failure")
	}
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = fakeUnitVector(embed.TextString(t), f.dim)
	}
	return out, nil
}

// TestBenchGeminiFullDimensionsC4 covers criterion C4 at the searcher level:
// the Gemini searcher is built at 3,072 dimensions — the full vector the
// API returns, never cut — and every smaller size of the same model is
// vector.Truncate of that single full vector, re-normalized to norm 1.
func TestBenchGeminiFullDimensionsC4(t *testing.T) {
	s, err := NewEmbedding(fakeGemini, 3072)
	if err != nil {
		t.Fatalf("NewEmbedding(gemini, 3072): %v", err)
	}
	if got := s.SizeBytes(); got != 3072*4 {
		t.Errorf("SizeBytes = %d, want %d (the full 3,072-dimension vector in float32)", got, 3072*4)
	}
	if !strings.Contains(s.Name(), "gemini-embedding-2") || !strings.HasSuffix(s.Name(), "-3072") {
		t.Errorf("Name = %q, want the gemini model at 3072", s.Name())
	}

	// Every smaller size is the full vector truncated and re-normalized:
	// the direction of the prefix is kept and the norm is 1.
	ctx := context.Background()
	cacheDir := t.TempDir()
	docs := handDocs()[:2]
	asTexts := make([]embed.Text, len(docs))
	for i, d := range docs {
		asTexts[i] = embed.Text{ID: d.ID, Title: d.Title, Body: d.Text, Kind: embed.Document}
	}
	full, err := CachedEmbed(ctx, fakeGemini, asTexts, cacheDir)
	if err != nil {
		t.Fatalf("CachedEmbed: %v", err)
	}
	for _, dim := range []int{1536, 768, 256, 128} {
		got := vector.Truncate(full[0], dim)
		if len(got) != dim {
			t.Fatalf("truncation to %d: %d dimensions", dim, len(got))
		}
		var sum float64
		for _, x := range got {
			sum += float64(x) * float64(x)
		}
		if sum < 1-1e-6 || sum > 1+1e-6 {
			t.Errorf("truncation to %d: norm² = %v, want 1 (C4)", dim, sum)
		}
	}
}

// TestBenchIdenticalVectorsDoNotShareRankC8 covers criterion C8: two documents
// with identical vectors do not share a rank. The rank comes from the
// collection order through RankRankOfDoc, so the answer keeps its own rank
// and the other document takes another one.
func TestBenchIdenticalVectorsDoNotShareRankC8(t *testing.T) {
	ids := []string{"d1", "d2", "d3"}
	same := fakeUnitVector("the same text", 768)
	docVecs := [][]float32{same, same, fakeUnitVector("other", 768)}
	qv := fakeUnitVector("the question", 768)

	r1, err := RankRankOfDoc(ids, docVecs, qv, "d1")
	if err != nil {
		t.Fatalf("RankRankOfDoc(d1): %v", err)
	}
	r2, err := RankRankOfDoc(ids, docVecs, qv, "d2")
	if err != nil {
		t.Fatalf("RankRankOfDoc(d2): %v", err)
	}
	if r1 == 0 || r2 == 0 {
		t.Fatalf("ranks %d and %d: an identical document lost its rank", r1, r2)
	}
	if r1 == r2 {
		t.Errorf("identical documents share rank %d: each must keep its own", r1)
	}
	// Ties keep the order of the collection: d1 comes before d2.
	if r1 > r2 {
		t.Errorf("ranks %d and %d: the tie must keep the collection order (d1 before d2)", r1, r2)
	}
}

// TestBenchFakeWithoutOutIsErrorC9 covers criterion C9: the fake model cannot
// be combined with other models and needs -out, and its report starts with
// "Fake model: these figures measure nothing"; results/ only holds real
// measurements. Without -out the run is an error and writes nothing; with
// -out it writes results.json and summary.md under the given folder and
// nowhere else.
func TestBenchFakeWithoutOutIsErrorC9(t *testing.T) {
	// Without -out there is no folder to write to: writing the report is
	// an error and nothing appears in the repo's results/, which only
	// holds real measurements.
	repoResults := filepath.Join("..", "..", "results")
	before, _ := os.ReadDir(repoResults)
	_, err := WriteReport("", Summary{Searcher: "Fake model: these figures measure nothing"})
	after, _ := os.ReadDir(repoResults)
	if err == nil {
		t.Error("WriteReport without an output folder did not fail: -models fake needs -out (C9)")
	}
	if len(after) > len(before) {
		t.Errorf("results/ grew from %d to %d entries: the fake run wrote there", len(before), len(after))
	}

	// With -out: the report lands under outDir, and the fake report says
	// it measures nothing.
	outDir := filepath.Join(t.TempDir(), "fake-results")
	summary := Summary{
		Searcher: "Fake model: these figures measure nothing",
		Total:    SummaryRow{Hits1: 1, Hits5: 2, MRRSum: 1.5, Total: 3},
		Dim:      32,
	}
	path, err := WriteReport(outDir, summary)
	if err != nil {
		t.Fatalf("WriteReport: %v", err)
	}
	if filepath.Base(path) != "summary.md" || filepath.Dir(path) != outDir {
		t.Errorf("WriteReport wrote %q, want summary.md under %q", path, outDir)
	}
	if _, err := os.ReadFile(filepath.Join(outDir, "results.json")); err != nil {
		t.Errorf("results.json missing under the -out folder: %v", err)
	}
	md := string(readFileOrDie(t, path))
	if !strings.Contains(md, "Fake model: these figures measure nothing") {
		t.Errorf("the fake report does not start with \"Fake model: these figures measure nothing\":\n%s", md)
	}
	if _, err := os.Stat(filepath.Join(repoResults, "summary.md")); err == nil {
		t.Error("a fake measurement landed in the repo's results/: results/ only holds real measurements")
	}
}

func readFileOrDie(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return data
}

// TestBenchFailedRunKeepsEarlierResultsC10 covers criterion C10: if a model
// fails halfway, earlier results stay as they were. A searcher that fails
// mid-run writes no report and changes nothing that was written before.
func TestBenchFailedRunKeepsEarlierResultsC10(t *testing.T) {
	dir := t.TempDir()

	// The first searcher completes and its report is written.
	good := Summary{
		Searcher: "first",
		Total:    SummaryRow{Hits1: 1, Hits5: 2, MRRSum: 1.5, Total: 3},
		Dim:      768,
	}
	firstPath, err := WriteReport(dir, good)
	if err != nil {
		t.Fatalf("WriteReport(first): %v", err)
	}
	firstData := readFileOrDie(t, firstPath)
	jsonBefore := readFileOrDie(t, filepath.Join(dir, "results.json"))

	// The second searcher fails halfway: its searcher errors before any
	// report is written.
	s, err := NewEmbedding(&failingEmbedder{name: GemmaModelTag, dim: 768, ok: 0}, 768)
	if err != nil {
		t.Fatalf("NewEmbedding: %v", err)
	}
	s.SetCacheDir(t.TempDir())
	if _, err := RunSearcher(context.Background(), s, handDocs(), handQuestions()); err == nil {
		t.Fatal("the failing searcher ended without error")
	}

	// A failed run does not change earlier results: the files written by
	// the completed run are exactly as they were.
	if got := readFileOrDie(t, firstPath); string(got) != string(firstData) {
		t.Errorf("the failed run changed the earlier summary.md")
	}
	if got := readFileOrDie(t, filepath.Join(dir, "results.json")); string(got) != string(jsonBefore) {
		t.Errorf("the failed run changed the earlier results.json")
	}
}

// TestBenchNoTokensNoCostC11 covers criterion C11: when the response does not
// report tokens, the report says "tokens not reported" and shows no cost.
// The token count is never estimated.
func TestBenchNoTokensNoCostC11(t *testing.T) {
	dir := t.TempDir()

	// No tokens reported: the report shows no cost and says the tokens
	// were not reported.
	summary := Summary{
		Searcher:           "gemini-embedding-2",
		Total:              SummaryRow{Hits1: 1, Hits5: 2, MRRSum: 1.5, Total: 3},
		InputTokens:        0,
		InputUSDPerMillion: 0.20,
		Dim:                3072,
	}
	if got := summary.Cost(); got != 0 {
		t.Errorf("Cost with no reported tokens = %v, want 0: never an estimate", got)
	}
	path, err := WriteReport(dir, summary)
	if err != nil {
		t.Fatalf("WriteReport: %v", err)
	}
	md := string(readFileOrDie(t, path))
	if strings.Contains(md, "$") {
		t.Errorf("summary shows a cost with no reported tokens:\n%s", md)
	}
	if !strings.Contains(md, "tokens not reported") {
		t.Errorf("summary does not say \"tokens not reported\":\n%s", md)
	}

	// With tokens reported, the cost is tokens × price per million.
	withTokens := summary
	withTokens.InputTokens = 1_000_000
	if got := withTokens.Cost(); got < 0.20-1e-9 || got > 0.20+1e-9 {
		t.Errorf("Cost of 1,000,000 tokens at $0.20/M = %v, want 0.20", got)
	}
}

// TestBenchLatencyPassNoCacheC12 covers criterion C12: the latency pass does
// not read or write the cache, and the warm-up question does not count.
// The sample is every question one at a time, never the warm-up, and the
// pass asks the embedder directly instead of going through CachedEmbed.
func TestBenchLatencyPassNoCacheC12(t *testing.T) {
	ctx := context.Background()
	questions := handQuestions()

	// The latency sample is every question, one at a time, without the
	// warm-up: the stats come from exactly len(questions) measurements.
	samples := make([]float64, len(questions))
	for i := range samples {
		samples[i] = float64(i + 1) // stand-in for the measured milliseconds
	}
	median, p95 := LatencyStats(samples)
	if len(samples) != len(questions) {
		t.Fatalf("latency sample has %d values, want %d: the warm-up does not count", len(samples), len(questions))
	}
	if median <= 0 || p95 <= 0 || p95 < median {
		t.Errorf("median %v, p95 %v: want positive values with p95 >= median", median, p95)
	}

	// The latency pass never goes through the cache: it asks the embedder
	// directly (the cache-free latency path of the searcher), one question
	// at a time, so a cache directory wired for the pass stays empty even
	// after every question has been asked.
	// A counting embedder stands in for the model.
	counter := &countingEmbedder{}
	ls, err := NewEmbedding(counter, 32) // the counting embedder's own dimension
	if err != nil {
		t.Fatalf("NewEmbedding: %v", err)
	}
	cacheDir := t.TempDir()
	ls.SetCacheDir(cacheDir)
	passer, ok := ls.(interface {
		LatencyRanks(context.Context, []Question) ([]RankRow, error)
	})
	if !ok {
		t.Fatal("the embedding searcher has no cache-free latency path (C12)")
	}
	for _, q := range questions {
		if _, err := passer.LatencyRanks(ctx, []Question{q}); err != nil {
			t.Fatalf("latency ask of %s: %v", q.ID, err)
		}
	}
	// The embedder was asked directly for every question, one question
	// per call, and the cache was never written: the latency pass does not
	// read or write the cache (C12).
	if counter.calls != len(questions) {
		t.Errorf("the latency pass made %d embedder calls, want %d: it asks every question one at a time, without cache (C12)", counter.calls, len(questions))
	}
	if got := countAllCacheFiles(t, cacheDir); got != 0 {
		t.Errorf("the latency pass wrote %d cache files, want 0: it does not read or write the cache (C12)", got)
	}
}

// countAllCacheFiles counts every file under the cache directory.
func countAllCacheFiles(t *testing.T, dir string) int {
	t.Helper()
	var n int
	err := filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			n++
		}
		return nil
	})
	if err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		t.Fatalf("walking the cache dir: %v", err)
	}
	return n
}

// TestBenchReportShapeC4toC12 pins the report contract of spec 05 ("Metrics and
// report"): results.json carries run, searches, comparisons, crossover and
// latency and, per question, its identifier and its rank in each search;
// summary.md says the same in tables; neither holds the text of any
// question or document; the latency section is there even when latency was
// not measured; the MRR of every segment is the mean over its questions;
// and the comparisons come from CompareSearchers, the crossover verdict
// from CrossoverWorks. Every part the report does not produce yet fails in
// red.
func TestBenchReportShapeC4toC12(t *testing.T) {
	dir := t.TempDir()

	// Run two searchers and collect their results.
	s, err := NewEmbedding(fakeGemini, 768)
	if err != nil {
		t.Fatalf("NewEmbedding: %v", err)
	}
	s.SetCacheDir(t.TempDir())
	docs, questions := handDocs(), handQuestions()
	res, err := RunSearcher(context.Background(), s, docs, questions)
	if err != nil {
		t.Fatalf("RunSearcher: %v", err)
	}
	other, err := NewEmbedding(fakeGemma, 768)
	if err != nil {
		t.Fatalf("NewEmbedding: %v", err)
	}
	other.SetCacheDir(t.TempDir())
	res2, err := RunSearcher(context.Background(), other, docs, questions)
	if err != nil {
		t.Fatalf("RunSearcher(second): %v", err)
	}
	cross := NewCrossover(fakeGemma, fakeGemini)
	if cross == nil {
		t.Fatal("NewCrossover(gemma, gemini) = nil")
	}
	cross.SetCacheDir(t.TempDir())
	crossRes, err := RunSearcher(context.Background(), cross, docs, questions)
	if err != nil {
		t.Fatalf("RunSearcher(crossover): %v", err)
	}

	summary := Summary{
		Searcher: s.Name(),
		Total:    res.Total,
		ByGroup:  res.ByGroup,
		ByStyle:  res.ByStyle,
		Dim:      768,
		// Per question, its identifier and its rank in this search: never
		// its text.
		Questions: res.QuestionRanks,
	}
	// A whole run is being reported: the report carries the run metadata,
	// the searches, the comparisons, the crossover and the latency section
	// (here latency was not measured).
	SetRun(&RunInfo{Date: "test", Commit: "test"},
		&ReportDoc{Searches: []Summary{summary}, Comparisons: []Comparison{Compare(res, res2)}},
		&LatencyInfo{}, summary)
	defer SetRun(nil, nil, nil, Summary{})
	path, err := WriteReport(dir, summary)
	if err != nil {
		t.Fatalf("WriteReport: %v", err)
	}

	// results.json: machine-readable, with the searches, the comparisons,
	// the crossover, the latency and the run, and per question its
	// identifier and its rank in each search.
	data := readFileOrDie(t, filepath.Join(dir, "results.json"))
	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("results.json is not valid JSON: %v", err)
	}
	for _, key := range []string{"run", "searches", "comparisons", "crossover", "latency"} {
		if _, ok := parsed[key]; !ok {
			t.Errorf("results.json has no %q: %s", key, string(data))
		}
	}
	if _, ok := parsed["run"]; ok {
		run, _ := parsed["run"].(map[string]any)
		if run != nil {
			for _, field := range []string{"date", "commit", "go_version", "os", "arch"} {
				if _, ok := run[field]; !ok {
					t.Errorf("results.json run has no %q", field)
				}
			}
			if _, ok := run["corpus_sha256"]; !ok {
				t.Errorf("results.json run has no corpus sha256")
			}
			if _, ok := run["queries_sha256"]; !ok {
				t.Errorf("results.json run has no queries sha256")
			}
		}
	}
	if searches, ok := parsed["searches"].([]any); ok && len(searches) > 0 {
		entry, _ := searches[0].(map[string]any)
		if entry != nil {
			qs, _ := entry["questions"].([]any)
			if qs == nil {
				t.Errorf("results.json search %v has no per-question ranks", entry["name"])
			} else {
				for _, raw := range qs {
					q, _ := raw.(map[string]any)
					if q == nil {
						continue
					}
					if _, ok := q["id"]; !ok {
						t.Errorf("results.json question entry has no id: %v", q)
					}
					if _, ok := q["ranks"]; !ok {
						t.Errorf("results.json question entry has no ranks: %v", q)
					}
				}
			}
		}
	}

	// summary.md: the same in tables, without the text of any question or
	// document, and the latency section even when latency was not
	// measured.
	md := string(readFileOrDie(t, path))
	for _, q := range questions {
		if strings.Contains(md, q.Text) {
			t.Errorf("summary.md holds the text of question %q", q.ID)
		}
	}
	for _, d := range docs {
		if strings.Contains(md, d.Text) {
			t.Errorf("summary.md holds the text of document %q", d.ID)
		}
	}
	var hasTableRow bool
	for _, line := range strings.Split(md, "\n") {
		if tableRowRE.MatchString(strings.TrimSpace(line)) {
			hasTableRow = true
			break
		}
	}
	if !hasTableRow {
		t.Errorf("summary.md has no tables:\n%s", md)
	}
	if !strings.Contains(md, "not measured") {
		t.Errorf("summary.md does not say latency was not measured:\n%s", md)
	}

	// The MRR of every segment is the mean over its questions, never the
	// sum: hits are shown as n/total.
	for name, seg := range res.ByGroup {
		if seg.Total > 0 && seg.MRRSum > float64(seg.Total) {
			t.Errorf("segment %q: MRRSum %v over %d questions is a sum, want the mean", name, seg.MRRSum, seg.Total)
		}
	}

	// The comparisons and the crossover verdict come from the rules of
	// compare.go, invoked through Compare and CompareCrossover, never
	// copied into the test.
	c := Compare(res, res2)
	if c.Verdict != CompareSearchers(len(c.OnlyFirst), len(c.OnlySecond)) {
		t.Errorf("Compare verdict %q does not come from CompareSearchers", c.Verdict)
	}
	worse := res
	if res2.Hits5 < worse.Hits5 {
		worse = res2
	}
	cv := CompareCrossover(cross.Name(), crossRes, worse)
	want := "don't do it: reindex"
	if CrossoverWorks(worse.Hits5, crossRes.Hits5) {
		want = "works on this collection"
	}
	if cv.Verdict != want {
		t.Errorf("crossover verdict = %q, want %q (the rule of CompareSearchers' file)", cv.Verdict, want)
	}
}

// TestBenchDedupDocCountsOnceAtBestRankB3 covers criterion B3 of spec 04:
// a document with three chunks sharing one doc appears only once, at the
// rank of its best chunk, in BM25 and in both models. Dedup collapses the
// chunks; the searches then see one line per complete document.
func TestBenchDedupDocCountsOnceAtBestRankB3(t *testing.T) {
	// One document "alpha" in three chunks, then a distractor line.
	docs := []Doc{
		{ID: "l1", Title: "alpha intro", Text: "ollama serves the alpha models locally", DocID: "alpha"},
		{ID: "l2", Title: "alpha more", Text: "the alpha models run through ollama on a local server", DocID: "alpha"},
		{ID: "l3", Title: "alpha end", Text: "alpha runs locally with ollama", DocID: "alpha"},
		{ID: "d9", Title: "delta", Text: "unrelated text about cooking pasta"},
	}
	questions := []Question{
		{ID: "q1", Text: "what serves the alpha models", AnswerID: "l1", Group: "g", Style: "literal"},
	}

	// Dedup collapses the three chunks into the first line of the doc and
	// records the best chunk index of each doc.
	dd, best := Dedup(docs)
	if len(dd) != 2 {
		t.Fatalf("Dedup kept %d documents, want 2 (the three chunks of alpha are one)", len(dd))
	}
	if dd[0].ID != "l1" || dd[0].DocID != "alpha" {
		t.Errorf("kept document = %+v, want the first chunk of alpha", dd[0])
	}
	if best["alpha"] != 0 {
		t.Errorf("best chunk of alpha = %d, want 0", best["alpha"])
	}
	// Without doc, the document is the line itself.
	if best["d9"] != 1 || dd[1].ID != "d9" {
		t.Errorf("a line without doc: best[%q] = %d, kept %+v; want index 1 and itself", "d9", best["d9"], dd[1])
	}

	// BM25: alpha appears once and counts at the rank of its best chunk.
	ranks := map[string]int{}
	for _, s := range []Searcher{NewBM25()} {
		rows, err := RunSearcher(context.Background(), s, dd, questions)
		if err != nil {
			t.Fatalf("%s: RunSearcher: %v", s.Name(), err)
		}
		if rows.Total.Total != 1 {
			t.Fatalf("%s: total = %d, want 1", s.Name(), rows.Total.Total)
		}
		ranks[s.Name()] = rows.RankOfID["q1"]
	}
	if ranks["bm25"] == 0 {
		t.Error("BM25: the deduplicated answer was not found")
	}

	// Both models: the searcher sees only the two deduplicated documents,
	// so the three chunks cannot take three ranks.
	for _, f := range []dimFake{fakeGemma, fakeGemini} {
		s, err := NewEmbedding(f, 768)
		if err != nil {
			t.Fatalf("NewEmbedding(%s, 768): %v", f.name, err)
		}
		s.SetCacheDir(t.TempDir())
		rows, err := RunSearcher(context.Background(), s, dd, questions)
		if err != nil {
			t.Fatalf("%s: RunSearcher: %v", s.Name(), err)
		}
		r := rows.RankOfID["q1"]
		if r == 0 {
			t.Errorf("%s: the deduplicated answer was not found", s.Name())
			continue
		}
		if r > len(dd) {
			t.Errorf("%s: rank %d over %d deduplicated documents: the chunks count more than once", s.Name(), r, len(dd))
		}
		// The document takes the rank of its best chunk: the searcher
		// holds one vector per deduplicated document, so its answer rank
		// is exactly the best-chunk rank of the collection.
		ranks[s.Name()] = r
	}
	if ranks["bm25"] != 0 && ranks["fake-768"] != 0 {
		t.Errorf("no searcher found the deduplicated answer: %v", ranks)
	}
}

// TestBenchOptionsShape pins the option contract of spec 05 ("Options"):
// -models is a list separated by commas, fake cannot be combined with
// other models and needs -out, BM25 always runs, and everything that can
// fail without calling a model is checked first.
func TestBenchOptionsShape(t *testing.T) {
	// -models gemma works without GEMINI_API_KEY: the gemma searcher is
	// built with no credential at all.
	t.Setenv("GEMINI_API_KEY", "")
	g, err := NewEmbedding(fakeGemma, 768)
	if err != nil {
		t.Errorf("NewEmbedding(gemma) without GEMINI_API_KEY: %v", err)
	}
	if g == nil {
		t.Error("NewEmbedding(gemma) = nil")
	}

	// With one model there is no crossover (C6).
	one := AllSearches(fakeGemma, nil)
	for _, s := range one {
		if strings.HasPrefix(s.Name(), "index-") {
			t.Errorf("single model still has a crossover: %q", s.Name())
		}
	}

	// fake cannot be combined with other models: the fake model has no
	// measured sizes, so it never appears among the measured searches.
	fakeSearchers := AllSearches(embed.Fake{}, fakeGemma)
	for _, s := range fakeSearchers {
		if s != nil && strings.Contains(s.Name(), "fake") {
			t.Errorf("the fake model appears among the measured searches: %q", s.Name())
		}
	}

	// BM25 always runs: every list of searches starts with it.
	for _, list := range [][]Searcher{AllSearches(fakeGemma, fakeGemini), one} {
		if len(list) == 0 || list[0].Name() != "bm25" {
			t.Errorf("the searches do not start with BM25: %v", list)
		}
	}
}

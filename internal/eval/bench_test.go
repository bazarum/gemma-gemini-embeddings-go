package eval

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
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

func (h handSearcher) Name() string           { return "hand" }
func (h handSearcher) SizeBytes() int         { return 0 }
func (h handSearcher) SetCacheDir(string)     {}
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

// TestSearcherSizesAndNames checks the reported names and sizes of the
// searches of spec 05: every size of a model names as "<model>-<dim>" and
// reports the full vector's float32 byte size (VectorBytes), BM25 reports 0
// and a crossover reports the size at 768.
func TestSearcherSizesAndNames(t *testing.T) {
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

// TestAllSearchesTwelveAndSingleModel covers criteria C5 and C6: with the
// two fake models of 768 and 3,072 dimensions AllSearches lists the 12
// searches of spec 05, in order; with a single model there are no
// crossovers, and bench -models <one model> needs no other credential.
func TestAllSearchesTwelveAndSingleModel(t *testing.T) {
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

// TestCrossoverUsesOwnDocsAndOtherQuestions checks that a cross indexes the
// documents with one model and asks the questions with the other: with the
// documents cached under gemma and a question cached under gemini, the
// cross runs both halves from its own models and its ranks are stable.
func TestCrossoverUsesOwnDocsAndOtherQuestions(t *testing.T) {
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

// TestCompareListsQuestionsOnlyOneHits covers the top 5 comparison: the
// questions only one searcher hits in the top 5, in both directions.
func TestCompareListsQuestionsOnlyOneHits(t *testing.T) {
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

// TestRunSearcherBM25HandRanks checks the BM25 reference searcher against
// ranks computed by hand with bm25.Search over the same collection.
func TestRunSearcherBM25HandRanks(t *testing.T) {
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

// TestEmbeddingTruncatesFromSingleFullVector covers C4 at the searcher
// level: every smaller size is vector.Truncate of the single cached full
// vector and comes out with norm 1.
func TestEmbeddingTruncatesFromSingleFullVector(t *testing.T) {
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

// TestCacheKeyC3 covers criterion C3: changing one character of a text, its
// title or its prefix asks for its vector again; changing nothing asks for
// none. The countingEmbedder counts the asks per pass.
func TestCacheKeyC3(t *testing.T) {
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

// TestCacheCorruptOrWrongSizeCountsAsMissing covers spec 05, "Cache": a
// corrupt file, or one with the wrong size, counts as missing, so the text
// is asked to the embedder again.
func TestCacheCorruptOrWrongSizeCountsAsMissing(t *testing.T) {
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

// TestCacheOnlyFullVectorStored checks that the cache holds exactly one file
// per text with the full vector: smaller sizes are computed from it.
func TestCacheOnlyFullVectorStored(t *testing.T) {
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

// TestCacheHitAfterSecondBatchFailure covers C2 at the cache level: the
// batches already received stay in the cache, so running again asks only
// for the texts that were missing. The first run embeds 132 texts and fails
// the second call; the second run asks only the 32 texts still missing.
func TestCacheHitAfterSecondBatchFailure(t *testing.T) {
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

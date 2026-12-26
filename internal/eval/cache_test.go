package eval

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"gemma-gemini-embeddings-go/internal/embed"
)

// countingEmbedder is a fake embed.Embedder with a call counter, defined in
// this file only: no network, no Ollama, no credentials.
type countingEmbedder struct {
	mu      sync.Mutex
	calls   int   // number of Embed invocations
	vectors int64 // number of vectors returned
}

func (f *countingEmbedder) Name() string { return "fake" }

func (f *countingEmbedder) Embed(_ context.Context, texts []embed.Text) ([][]float32, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.vectors += int64(len(texts))
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = []float32{float32(len(texts[i].Body)), 1}
	}
	return out, nil
}

// TestCrossoverRule checks the rule fixed before measuring (spec 03):
// the crossover works if its hits@5 stays at 3 questions or fewer from the
// worse of the two models run alone.
func TestCrossoverRule(t *testing.T) {
	// Worst standalone model: 40 hits@5 (spec 08 example).
	if !CrossoverWorks(40, 37) { // gap 3 -> works
		t.Error("gap of 3 questions must work")
	}
	if CrossoverWorks(40, 36) { // gap 4 -> reindex
		t.Error("gap of 4 questions must not work")
	}
}

func TestCompareSearchers(t *testing.T) {
	// onlyA/onlyB are the questions one searcher alone hits and the other misses.
	if v := CompareSearchers(3, 3); v != "tie on this sample" {
		t.Errorf("difference 0: got %q", v)
	}
	if v := CompareSearchers(5, 0); v != "tie on this sample" {
		t.Errorf("difference 5: got %q", v)
	}
	if v := CompareSearchers(6, 0); v == "tie on this sample" {
		t.Errorf("difference 6: got %q, want not a tie", v)
	}
}

func TestSampleReportCounts(t *testing.T) {
	// Spec 03 example ranking: correct answer at position 2.
	// Calculated by hand: hits@1 = 0, hits@5 = 1, MRR@10 = 1/2 = 0.5.
	const hits1, hits5, total = 0, 1, 60
	r := SampleReport("EmbeddingGemma 2", hits1, hits5, 30.0, total)
	for _, want := range []string{"EmbeddingGemma 2", "0/60", "1/60"} {
		if !strings.Contains(r, want) {
			t.Errorf("sample report missing %q in:\n%s", want, r)
		}
	}
}

func TestLatencyMedianP95(t *testing.T) {
	// Sample of 4: [1,2,3,4] -> median 2.5, p95 4.
	// Calculated by hand: median = average of the two middle values;
	// p95 index = ceil(0.95*4) = 4 -> value 4 (nearest-rank method).
	med, p95 := LatencyStats([]float64{1, 2, 3, 4})
	if med != 2.5 {
		t.Errorf("median: got %v, want 2.5", med)
	}
	if math.Abs(p95-4) > 1e-9 {
		t.Errorf("p95: got %v, want 4", p95)
	}
}

func TestVectorBytesFloat32(t *testing.T) {
	// 768 float32 values -> 768*4 = 3072 bytes, calculated.
	if got := VectorBytes(768); got != 3072 {
		t.Errorf("got %d, want 3072", got)
	}
}

func TestGroupedByGroupAndStyle(t *testing.T) {
	// Ranks are 1-based; Rank 0 means the correct answer is outside the top 10.
	rows := []RankRow{
		{Group: "es-es", Style: "literal", Rank: 1},    // hit@1, hit@5, MRR 1
		{Group: "es-es", Style: "paraphrase", Rank: 3}, // miss@1, hit@5, MRR 1/3
		{Group: "en-en", Style: "literal", Rank: 0},    // no hit, no MRR
	}
	byGroup := GroupBy(rows, func(r RankRow) string { return r.Group })
	byStyle := GroupBy(rows, func(r RankRow) string { return r.Style })
	if byGroup["es-es"].Hits1 != 1 || byGroup["es-es"].Hits5 != 2 || byGroup["es-es"].Total != 2 {
		t.Errorf("group es-es: got %+v", byGroup["es-es"])
	}
	if byGroup["en-en"].Hits1 != 0 || byGroup["en-en"].Hits5 != 0 || byGroup["en-en"].Total != 1 {
		t.Errorf("group en-en: got %+v", byGroup["en-en"])
	}
	if byStyle["literal"].Hits1 != 1 || byStyle["literal"].Hits5 != 1 || byStyle["literal"].Total != 2 {
		t.Errorf("style literal: got %+v", byStyle["literal"])
	}
	if byStyle["paraphrase"].Hits1 != 0 || byStyle["paraphrase"].Hits5 != 1 ||
		math.Abs(byStyle["paraphrase"].MRRSum-1.0/3.0) > 1e-9 || byStyle["paraphrase"].Total != 1 {
		t.Errorf("style paraphrase: got %+v", byStyle["paraphrase"])
	}
}

func TestCacheNoRefetchWithFullCache(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, ".cache")

	texts := []embed.Text{
		{ID: "a", Body: "alpha", Kind: embed.Document},
		{ID: "b", Body: "beta", Kind: embed.Document},
	}
	fake := &countingEmbedder{}

	// First pass: the embedder is asked and the vectors are written.
	if _, err := CachedEmbed(context.Background(), fake, texts, cacheDir); err != nil {
		t.Fatal(err)
	}
	firstCalls := fake.calls
	if firstCalls == 0 {
		t.Fatal("first pass must ask the embedder")
	}

	// Second pass: full cache, no vector is asked again.
	vecs, err := CachedEmbed(context.Background(), fake, texts, cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(vecs) != len(texts) {
		t.Fatalf("got %d vectors, want %d", len(vecs), len(texts))
	}
	if fake.calls != firstCalls {
		t.Errorf("second pass called the embedder again: calls went from %d to %d", firstCalls, fake.calls)
	}

	// The cache lives under a ".cache" directory.
	entries, err := os.ReadDir(cacheDir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("cache dir empty or missing: %v", err)
	}
}

// TestCacheKeyCoversFullText is criterion C3: the cache key covers the
// exact prefixed text, not only the id. Changing one character of a text
// asks for its vector again (one Embed call for one missing text); changing
// nothing asks for none.
func TestCacheKeyCoversFullText(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, ".cache")

	texts := []embed.Text{
		{ID: "a", Body: "alpha", Kind: embed.Document},
		{ID: "b", Body: "beta", Kind: embed.Document},
	}
	fake := &countingEmbedder{}

	if _, err := CachedEmbed(context.Background(), fake, texts, cacheDir); err != nil {
		t.Fatal(err)
	}
	baseCalls := fake.calls

	// Same ID, one character changed in the body: a miss, asked exactly
	// once (only the changed text is missing).
	changed := []embed.Text{
		{ID: "a", Body: "alphx", Kind: embed.Document},
		{ID: "b", Body: "beta", Kind: embed.Document},
	}
	if _, err := CachedEmbed(context.Background(), fake, changed, cacheDir); err != nil {
		t.Fatal(err)
	}
	if fake.calls != baseCalls+1 {
		t.Errorf("changed text: embedder calls went from %d to %d, want exactly one more", baseCalls, fake.calls)
	}

	// No change at all: no vector is asked again.
	if _, err := CachedEmbed(context.Background(), fake, texts, cacheDir); err != nil {
		t.Fatal(err)
	}
	if fake.calls != baseCalls+1 {
		t.Errorf("unchanged texts: embedder calls went to %d, want %d", fake.calls, baseCalls+1)
	}

	// Same body under the other Kind (the prefix changes): also a miss.
	asQuery := []embed.Text{{ID: "a", Body: "alphx", Kind: embed.Query}}
	if _, err := CachedEmbed(context.Background(), fake, asQuery, cacheDir); err != nil {
		t.Fatal(err)
	}
	if fake.calls != baseCalls+2 {
		t.Errorf("changed kind: embedder calls went to %d, want %d", fake.calls, baseCalls+2)
	}
}

func TestReportWriter(t *testing.T) {
	dir := t.TempDir()

	summary := Summary{
		Searcher: "EmbeddingGemma 2",
		Total:    SummaryRow{Hits1: 30, Hits5: 45, MRRSum: 38.5, Total: 60},
		ByGroup: map[string]SummaryRow{
			"es-es": {Hits1: 10, Hits5: 15, MRRSum: 13.0, Total: 15},
		},
		ByStyle: map[string]SummaryRow{
			"literal":    {Hits1: 20, Hits5: 28, MRRSum: 24.0, Total: 30},
			"paraphrase": {Hits1: 10, Hits5: 17, MRRSum: 14.5, Total: 30},
		},
		Median: 120.0,
		P95:    340.0,
		Dim:    768,
	}

	path, err := WriteReport(dir, summary)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	for _, want := range []string{"30/60", "45/60", "es-es", "literal", "paraphrase"} {
		if !strings.Contains(s, want) {
			t.Errorf("report missing %q in:\n%s", want, s)
		}
	}
	// Latency: median and p95 appear.
	if !strings.Contains(s, "120") || !strings.Contains(s, "340") {
		t.Errorf("report missing median/p95:\n%s", s)
	}
	// Size in bytes calculated with float32: 768*4 = 3072.
	if !strings.Contains(s, "3072") {
		t.Errorf("report missing float32 byte size:\n%s", s)
	}

	// results/ of the repo stays empty: nothing was written there.
	if _, err := os.Stat(filepath.Join("results")); err == nil {
		if entries, _ := os.ReadDir(filepath.Join("results")); len(entries) > 0 {
			t.Error("results/ must stay empty")
		}
	}
}

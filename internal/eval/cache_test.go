package eval

import (
	"context"
	"errors"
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
	asked   int   // number of texts asked in the last Embed call
}

func (f *countingEmbedder) Name() string { return "fake" }

func (f *countingEmbedder) Embed(_ context.Context, texts []embed.Text) ([][]float32, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.vectors += int64(len(texts))
	f.asked = len(texts)
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = fakeUnitVector(t.Body, 32)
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
		Median:          120.0,
		P95:             340.0,
		LatencyMeasured: true,
		Dim:             768,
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

// dimFakeEmbedder is a test embedder with a fixed dimension, a configurable
// batch size and an optional failure on the Nth Embed call. It declares its
// requested dimension through DimEmbedder and its batch size through
// BatchEmbedder, so the cache knows both before asking. No network, no
// Ollama, no credentials.
type dimFakeEmbedder struct {
	mu        sync.Mutex
	name      string
	dim       int
	batchSize int
	failCall  int // 0 means never fail; otherwise fail on this Embed call
	calls     int
}

func (f *dimFakeEmbedder) Name() string { return f.name }

func (f *dimFakeEmbedder) RequestedDim() int { return f.dim }

func (f *dimFakeEmbedder) BatchSize() int { return f.batchSize }

func (f *dimFakeEmbedder) Embed(_ context.Context, texts []embed.Text) ([][]float32, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.failCall > 0 && f.calls == f.failCall {
		return nil, errors.New("simulated embedder failure")
	}
	out := make([][]float32, len(texts))
	for i := range texts {
		v := make([]float32, f.dim)
		for j := range v {
			v[j] = float32(i) + float32(j)/float32(f.dim)
		}
		out[i] = v
	}
	return out, nil
}

// TestCacheRefetchesWrongSizeAndCorruptFiles checks the cache rule of
// spec 05: a stored entry is a hit only when the dimension in its file name
// times 4 equals the file size. A file with the wrong size (a multiple of 4
// but not dim*4) and a file whose bytes are not decodable (not a multiple
// of 4) both count as missing and are asked again, never returned as an
// error.
func TestCacheRefetchesWrongSizeAndCorruptFiles(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, ".cache")

	texts := []embed.Text{
		{ID: "a", Body: "alpha", Kind: embed.Document},
		{ID: "b", Body: "beta", Kind: embed.Document},
	}
	const dim = 32
	fake := &dimFakeEmbedder{name: "fake", dim: dim}

	// First pass: the embedder is asked and one .vec file of dim*4 bytes is
	// written per text.
	first, err := CachedEmbed(context.Background(), fake, texts, cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != len(texts) {
		t.Fatalf("got %d vectors, want %d", len(first), len(texts))
	}
	for i, v := range first {
		if len(v) != dim {
			t.Errorf("vector %d has dimension %d, want %d", i, len(v), dim)
		}
	}

	// Locate the two cache files and corrupt them: one with the wrong size
	// (a multiple of 4 but not dim*4), the other with bytes that are not a
	// multiple of 4 (undecodable).
	docDir := filepath.Join(cacheDir, "fake", "document")
	entries, err := os.ReadDir(docDir)
	if err != nil || len(entries) != len(texts) {
		t.Fatalf("cache dir has %d entries, want %d (err %v)", len(entries), len(texts), err)
	}
	var wrongSizePath, undecodablePath string
	for _, e := range entries {
		p := filepath.Join(docDir, e.Name())
		info, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() == int64(dim*4) {
			// First good file becomes the wrong-size one; the second becomes
			// the undecodable one.
			if wrongSizePath == "" {
				wrongSizePath = p
			} else {
				undecodablePath = p
			}
		}
	}
	if wrongSizePath == "" || undecodablePath == "" {
		t.Fatalf("could not locate both cache files (wrong=%q undec=%q)", wrongSizePath, undecodablePath)
	}
	// Wrong size: a multiple of 4 but not dim*4 (8 bytes, while a full
	// vector is 32*4 = 128 bytes).
	if err := os.WriteFile(wrongSizePath, make([]byte, 8), 0o644); err != nil {
		t.Fatal(err)
	}
	// Undecodable: 3 bytes, not a multiple of 4.
	if err := os.WriteFile(undecodablePath, make([]byte, 3), 0o644); err != nil {
		t.Fatal(err)
	}

	// Second pass: exactly those two texts are asked again, and the returned
	// vectors match the first pass.
	callsBefore := fake.calls
	second, err := CachedEmbed(context.Background(), fake, texts, cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if fake.calls != callsBefore+1 {
		t.Errorf("embedder calls went from %d to %d, want exactly one more (both texts refetched)", callsBefore, fake.calls)
	}
	if len(second) != len(texts) {
		t.Fatalf("got %d vectors, want %d", len(second), len(texts))
	}
	for i := range texts {
		if len(second[i]) != dim {
			t.Errorf("vector %d has dimension %d, want %d", i, len(second[i]), dim)
		}
		for j := range second[i] {
			if second[i][j] != first[i][j] {
				t.Errorf("vector %d differs at %d after refetch", i, j)
			}
		}
	}

	// Third pass: the cache is whole again, nothing is asked.
	callsAfter := fake.calls
	if _, err := CachedEmbed(context.Background(), fake, texts, cacheDir); err != nil {
		t.Fatal(err)
	}
	if fake.calls != callsAfter {
		t.Errorf("third pass called the embedder again: %d -> %d", callsAfter, fake.calls)
	}
}

// TestCacheFailedBatchKeepsEarlierVectors checks the request rule of
// spec 05: batches already received stay in the cache, so a run that fails
// on a later batch leaves the vectors of the earlier batches on disk and
// the next run continues from there. The embedder fails on its second
// Embed call; the first batch's vectors must be usable on the next run.
func TestCacheFailedBatchKeepsEarlierVectors(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, ".cache")

	// Four texts, batch size 2: the first Embed call covers texts 0 and 1,
	// the second (failing) call covers texts 2 and 3.
	texts := []embed.Text{
		{ID: "a", Body: "alpha", Kind: embed.Document},
		{ID: "b", Body: "beta", Kind: embed.Document},
		{ID: "c", Body: "gamma", Kind: embed.Document},
		{ID: "d", Body: "delta", Kind: embed.Document},
	}
	const dim = 32
	fake := &dimFakeEmbedder{name: "fake", dim: dim, batchSize: 2, failCall: 2}

	// First run: the second Embed call fails, so the run ends with an error.
	_, err := CachedEmbed(context.Background(), fake, texts, cacheDir)
	if err == nil {
		t.Fatal("expected the failed batch to end the run with an error")
	}
	if fake.calls != 2 {
		t.Errorf("embedder calls = %d, want 2 (first batch ok, second failed)", fake.calls)
	}

	// The first batch's vectors (texts 0 and 1) must be on disk.
	docDir := filepath.Join(cacheDir, "fake", "document")
	entries, err := os.ReadDir(docDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Errorf("cache has %d files, want 2 (the first batch)", len(entries))
	}

	// Second run: the embedder no longer fails; only the two missing texts
	// (2 and 3) are asked, and the first batch comes from the cache.
	fake.failCall = 0
	fake.calls = 0
	vecs, err := CachedEmbed(context.Background(), fake, texts, cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(vecs) != len(texts) {
		t.Fatalf("got %d vectors, want %d", len(vecs), len(texts))
	}
	if fake.calls != 1 {
		t.Errorf("second run made %d Embed calls, want 1 (only the missing batch)", fake.calls)
	}
	for i, v := range vecs {
		if len(v) != dim {
			t.Errorf("vector %d has dimension %d, want %d", i, len(v), dim)
		}
	}
}

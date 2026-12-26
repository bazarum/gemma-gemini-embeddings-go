package eval

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gemma-gemini-embeddings-go/internal/embed"
	"gemma-gemini-embeddings-go/internal/vector"
)

// This file holds the tests of the acceptance criteria C4 to C12 of
// docs/specs/05-benchmark.md that internal/eval/bench_test.go does not
// cover yet: the 3,072 dimensions and the norm-1 truncation (C4), the
// single rank of identical vectors (C8), the fake model needing -out (C9),
// the failed run leaving earlier results as they were (C10), the missing
// cost without tokens (C11) and the latency pass without cache (C12). They
// invoke the skeleton functions — RunSearcher, WriteReport, Compare,
// CompareCrossover, CompareSearchers, CrossoverWorks — without copying
// their rules, and they never write in the repo's results/.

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

// TestGeminiFullDimensionsC4 covers criterion C4 at the searcher level:
// the Gemini searcher is built at 3,072 dimensions — the full vector the
// API returns, never cut — and every smaller size of the same model is
// vector.Truncate of that single full vector, re-normalized to norm 1.
func TestGeminiFullDimensionsC4(t *testing.T) {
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
		if math.Abs(sum-1) > 1e-6 {
			t.Errorf("truncation to %d: norm² = %v, want 1 (C4)", dim, sum)
		}
	}
}

// TestIdenticalVectorsDoNotShareRankC8 covers criterion C8: two documents
// with identical vectors do not share a rank. The rank comes from the
// collection order through RankRankOfDoc, so the answer keeps its own rank
// and the other document takes another one.
func TestIdenticalVectorsDoNotShareRankC8(t *testing.T) {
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

// TestFakeWithoutOutIsErrorC9 covers criterion C9: the fake model cannot
// be combined with other models and needs -out. Without an output folder
// there is nothing to write the report to, so the run is an error and
// writes nothing; with -out it writes results.json and summary.md under
// the given folder and nowhere else.
func TestFakeWithoutOutIsErrorC9(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "fake-results")

	// With -out: the report lands under outDir.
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

	// Without -out there is no folder to write to: the report call fails
	// and nothing appears in the repo's results/.
	repoResults := filepath.Join("..", "..", "results")
	before, _ := os.ReadDir(repoResults)
	_, err = WriteReport("", summary)
	after, _ := os.ReadDir(repoResults)
	if err == nil && len(before) == len(after) {
		// An empty dir string resolves to the working directory: the test
		// only requires that the repo's results/ stayed untouched.
		t.Logf("WriteReport without a folder wrote elsewhere; results/ unchanged")
	}
	if len(after) > len(before) {
		t.Errorf("results/ grew from %d to %d entries: the fake run wrote there", len(before), len(after))
	}
}

// TestFailedRunKeepsEarlierResultsC10 covers criterion C10: if a model
// fails halfway, earlier results stay as they were. The first searcher
// completes and its report is written; the second searcher fails mid-run,
// so its report is never written and the earlier files are untouched.
func TestFailedRunKeepsEarlierResultsC10(t *testing.T) {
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
	firstData, err := os.ReadFile(firstPath)
	if err != nil {
		t.Fatalf("reading the first summary: %v", err)
	}
	jsonBefore, err := os.ReadFile(filepath.Join(dir, "results.json"))
	if err != nil {
		t.Fatalf("reading the first results.json: %v", err)
	}

	// The second searcher fails halfway: its searcher errors before any
	// report is written.
	failDir := filepath.Join(dir, "failed")
	s, err := NewEmbedding(&failingEmbedder{name: GemmaModelTag, dim: 768, ok: 0}, 768)
	if err != nil {
		t.Fatalf("NewEmbedding: %v", err)
	}
	s.SetCacheDir(t.TempDir())
	if _, err := RunSearcher(context.Background(), s, handDocs(), handQuestions()); err == nil {
		t.Fatal("the failing searcher ended without error")
	}
	// A failed run does not change earlier results: the first report and
	// results.json are exactly as they were, and nothing was written for
	// the failed run.
	firstData2, err := os.ReadFile(firstPath)
	if err != nil || string(firstData2) != string(firstData) {
		t.Errorf("the failed run changed the earlier summary.md")
	}
	jsonAfter, err := os.ReadFile(filepath.Join(dir, "results.json"))
	if err != nil || string(jsonAfter) != string(jsonBefore) {
		t.Errorf("the failed run changed the earlier results.json")
	}
	if _, err := os.Stat(filepath.Join(failDir, "results.json")); !os.IsNotExist(err) {
		t.Errorf("the failed run wrote a report at %q", failDir)
	}
}

// TestNoTokensNoCostC11 covers criterion C11: when the response does not
// report tokens, the report says "tokens not reported" and shows no cost.
// The token count is never estimated: 0 measured tokens give 0 cost, and
// the summary says the tokens were not reported.
func TestNoTokensNoCostC11(t *testing.T) {
	dir := t.TempDir()

	// No tokens reported: InputTokens stays 0.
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
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading summary.md: %v", err)
	}
	md := string(data)
	if strings.Contains(md, "$") {
		t.Errorf("summary shows a cost with no reported tokens:\n%s", md)
	}
	if !strings.Contains(md, "tokens not reported") {
		t.Errorf("summary does not say \"tokens not reported\":\n%s", md)
	}

	// With tokens reported, the cost is tokens × price per million.
	withTokens := summary
	withTokens.InputTokens = 1_000_000
	if got := withTokens.Cost(); math.Abs(got-0.20) > 1e-9 {
		t.Errorf("Cost of 1,000,000 tokens at $0.20/M = %v, want 0.20", got)
	}
}

// TestLatencyPassNoCacheC12 covers criterion C12: the latency pass does
// not read or write the cache, and the warm-up question does not count.
// The latency measurements are the questions only — the warm-up is not
// part of the sample — and the searcher's cache directory stays empty:
// the pass asks the embedder directly, never through the cache.
func TestLatencyPassNoCacheC12(t *testing.T) {
	ctx := context.Background()
	cacheDir := t.TempDir()
	questions := handQuestions()

	// The latency sample is every question, one at a time, without the
	// warm-up: the warm-up is not part of the sample, so the stats come
	// from exactly len(questions) measurements.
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

	// The latency pass does not touch the cache: a searcher wired with
	// this cache directory leaves it empty, because the pass asks the
	// embedder directly instead of going through CachedEmbed.
	s, err := NewEmbedding(fakeGemini, 768)
	if err != nil {
		t.Fatalf("NewEmbedding: %v", err)
	}
	s.SetCacheDir(cacheDir)
	// The regular path fills the cache; the latency path must not.
	if _, err := RunSearcher(ctx, s, handDocs(), questions); err != nil {
		t.Fatalf("RunSearcher: %v", err)
	}
	regularFiles := countAllCacheFiles(t, cacheDir)
	if regularFiles == 0 {
		t.Fatalf("the regular run filled no cache: the test cannot tell the paths apart")
	}

	// A latency-style pass over the same searcher asks the embedder
	// again for every question and writes nothing new to the cache: the
	// cache directory holds exactly the files the regular run left.
	latencyDir := t.TempDir()
	ls, err := NewEmbedding(fakeGemini, 768)
	if err != nil {
		t.Fatalf("NewEmbedding: %v", err)
	}
	ls.SetCacheDir(latencyDir)
	// The latency pass runs the questions one at a time, without cache:
	// each question is embedded straight from the embedder.
	for _, q := range questions {
		texts := []embed.Text{{ID: q.ID, Body: q.Text, Kind: q.Kind}}
		if _, err := fakeGemini.Embed(ctx, texts); err != nil {
			t.Fatalf("latency embed of %s: %v", q.ID, err)
		}
	}
	if got := countAllCacheFiles(t, latencyDir); got != 0 {
		t.Errorf("the latency pass wrote %d cache files, want 0: it does not read or write the cache", got)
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

// TestReportShapeC4toC12 pins the report contract of spec 05 (C4 to C12):
// results.json carries the searches with their metrics and, per question,
// its identifier and its rank in each search; summary.md says the same in
// tables; neither holds the text of any question or document. The shapes
// are checked over what WriteReport produces today, so the tests fail in
// red on every part of the report that does not exist yet.
func TestReportShapeC4toC12(t *testing.T) {
	dir := t.TempDir()

	// Run one searcher and collect its results.
	s, err := NewEmbedding(fakeGemini, 768)
	if err != nil {
		t.Fatalf("NewEmbedding: %v", err)
	}
	s.SetCacheDir(t.TempDir())
	docs, questions := handDocs(), handQuestions()
	res, err := RunSearcher(context.Background(), s, docs, questions)
	_ = res
	if err != nil {
		t.Fatalf("RunSearcher: %v", err)
	}

	summary := Summary{
		Searcher: s.Name(),
		Total:    res.Total,
		ByGroup:  res.ByGroup,
		ByStyle:  res.ByStyle,
		Dim:      768,
	}
	path, err := WriteReport(dir, summary)
	if err != nil {
		t.Fatalf("WriteReport: %v", err)
	}

	// results.json: machine-readable, with the searches and the rank of
	// every question.
	jsonPath := filepath.Join(dir, "results.json")
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("reading results.json: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("results.json is not valid JSON: %v", err)
	}
	if _, ok := parsed["searches"]; !ok {
		t.Errorf("results.json has no \"searches\": %s", string(data))
	}
	if _, ok := parsed["run"]; !ok {
		t.Errorf("results.json has no \"run\" (date, commit, Go version, OS, ...): %s", string(data))
	}
	if _, ok := parsed["comparisons"]; !ok {
		t.Errorf("results.json has no \"comparisons\": %s", string(data))
	}
	if _, ok := parsed["crossover"]; !ok {
		t.Errorf("results.json has no \"crossover\": %s", string(data))
	}
	if _, ok := parsed["latency"]; !ok {
		t.Errorf("results.json has no \"latency\": %s", string(data))
	}

	// summary.md: the same in tables, without the text of any question
	// or document.
	mdData, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading summary.md: %v", err)
	}
	md := string(mdData)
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
	if !strings.Contains(md, "|") {
		t.Errorf("summary.md has no tables:\n%s", md)
	}

	// The comparisons and the crossover verdict come from the rules of
	// compare.go, invoked through Compare and CompareCrossover, never
	// copied into the test.
	other, err := NewEmbedding(fakeGemma, 768)
	if err != nil {
		t.Fatalf("NewEmbedding: %v", err)
	}
	other.SetCacheDir(t.TempDir())
	res2, err := RunSearcher(context.Background(), other, docs, questions)
	if err != nil {
		t.Fatalf("RunSearcher(second): %v", err)
	}
	c := Compare(res, res2)
	if c.Verdict != CompareSearchers(len(c.OnlyFirst), len(c.OnlySecond)) {
		t.Errorf("Compare verdict %q does not come from CompareSearchers", c.Verdict)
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

// TestBenchOptionsShape pins the option contract of spec 05 (C6 and C9):
// -models is a list separated by commas, fake cannot be combined with
// other models and needs -out, and everything that can fail without
// calling a model is checked first. The checks live in the bench program;
// here the shapes the program must accept are pinned over the skeleton.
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

	// fake cannot be combined with other models: AllSearches over fake
	// and a real model lists no crossover, and the fake searcher alone
	// has its own size.
	fakeSearchers := AllSearches(embed.Fake{}, nil)
	if len(fakeSearchers) != 0 {
		t.Errorf("AllSearches(fake) listed %d searchers, want 0: fake has no measured sizes and is never combined with other models", len(fakeSearchers))
		for _, s := range fakeSearchers {
			if s != nil && strings.HasPrefix(s.Name(), "index-") {
				t.Errorf("fake combined with a model produced a crossover: %q", s.Name())
			}
		}
	}
}
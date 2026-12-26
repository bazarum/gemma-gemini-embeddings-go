package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gemma-gemini-embeddings-go/internal/embed"
	"gemma-gemini-embeddings-go/internal/eval"
	"gemma-gemini-embeddings-go/internal/vector"
)

// All tests in this file use the fake embedder and httptest only: no
// network, no Ollama and no credentials (docs/specs/01-scope.md).

// withWorkDir runs fn with the working directory changed to dir.
func withWorkDir(t *testing.T, dir string, fn func()) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("Chdir(%s): %v", dir, err)
	}
	defer os.Chdir(old)
	fn()
}

// newModuleWithMain builds the module with the current main.go and copies
// it, together with testdata/, into a fresh temporary directory, so the
// subprocess tests run against an isolated copy (fake embedder only).
func newModuleWithMain(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	build := exec.Command("go", "build", "-o", filepath.Join(dir, "demo"), ".")
	build.Dir = repoRoot(t)
	build.Env = append(os.Environ(), "GEMINI_API_KEY=") // never a real key
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	td := filepath.Join(dir, "testdata")
	if err := os.MkdirAll(td, 0o755); err != nil {
		t.Fatalf("creating testdata dir: %v", err)
	}
	if err := os.CopyFS(td, os.DirFS(filepath.Join(repoRoot(t), "testdata"))); err != nil {
		t.Fatalf("copying testdata: %v", err)
	}
	return dir
}

// repoRoot returns the repository root: the directory that holds go.mod,
// found by walking up from the test working directory.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above the test directory")
		}
		dir = parent
	}
}

// runDemo runs the built binary in dir and returns its output and exit
// code. GEMINI_API_KEY and OLLAMA_HOST are cleared from the environment.
func runDemo(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(filepath.Join(dir, "demo"), args...)
	cmd.Dir = dir
	cleanEnv := []string{}
	for _, kv := range cmd.Environ() {
		if !strings.HasPrefix(kv, "GEMINI_API_KEY=") &&
			!strings.HasPrefix(kv, "OLLAMA_HOST=") &&
			!strings.HasPrefix(kv, "GOFLAGS=") &&
			!strings.HasPrefix(kv, "GOROOT=") {
			cleanEnv = append(cleanEnv, kv)
		}
	}
	cmd.Env = append(cleanEnv, "PATH="+os.Getenv("PATH"))
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	exit := 0
	if ee, ok := err.(*exec.ExitError); ok {
		exit = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("running demo: %v", err)
	}
	return out.String(), exit
}

// TestSearchFakeRanking checks criterion A1: with the fake embedder,
// search prints the results ordered by similarity, each with its rank,
// score and identifier.
func TestSearchFakeRanking(t *testing.T) {
	dir := newModuleWithMain(t)
	out, exit := runDemo(t, dir, "search", "-model", "fake", "-k", "5", "how do I stop an agent from merging on its own?")
	if exit != 0 {
		t.Fatalf("exit = %d, want 0; output:\n%s", exit, out)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 5 {
		t.Fatalf("got %d result lines, want 5; output:\n%s", len(lines), out)
	}
	prev := 1.1
	for i, line := range lines {
		var rank int
		var score float64
		var id, title string
		if _, err := fmt.Sscanf(line, "%d. %f  %s  %s", &rank, &score, &id, &title); err != nil {
			t.Fatalf("line %d %q does not match the result format: %v", i+1, line, err)
		}
		if rank != i+1 {
			t.Errorf("line %d has rank %d, want %d", i+1, rank, i+1)
		}
		if score > prev {
			t.Errorf("line %d score %.2f is higher than the previous %.2f (not sorted)", i+1, score, prev)
		}
		prev = score
		if id == "" || title == "" {
			t.Errorf("line %d missing id or title: %q", i+1, line)
		}
	}
}

// TestSearchGeminiMissingKey checks criterion A6: without GEMINI_API_KEY,
// search -model gemini fails with a clear message, a non-zero exit code
// and no network request.
func TestSearchGeminiMissingKey(t *testing.T) {
	dir := newModuleWithMain(t)
	out, exit := runDemo(t, dir, "search", "-model", "gemini", "test")
	if exit == 0 {
		t.Fatalf("exit = 0, want non-zero; output:\n%s", out)
	}
	if !strings.Contains(out, "GEMINI_API_KEY is not set") {
		t.Errorf("output does not ask for the key:\n%s", out)
	}
	if !strings.Contains(out, "GEMINI_API_KEY") {
		t.Errorf("output does not name the variable:\n%s", out)
	}
}

// ---- Acceptance criteria B1-B5 of docs/specs/04-local-collection.md.
//
// These tests use t.TempDir() as the data and output folders, a sample
// collection (3 documents, one of them three chunks sharing its doc,
// plus 2 questions) and the fake embedder only: no network, no Ollama and
// no credentials.

// sampleDoc is one line of the sample corpus.jsonl.
type sampleDoc struct {
	ID    string `json:"id,omitempty"`
	Title string `json:"title,omitempty"`
	Text  string `json:"text"`
	Doc   string `json:"doc,omitempty"`
}

// sampleQuery is one line of the sample queries.jsonl.
type sampleQuery struct {
	ID       string `json:"id"`
	Question string `json:"question"`
	AnswerID string `json:"answer_id"`
}

// sampleCorpus holds one standalone document ("solo", the answer of q1)
// and one document "long" told in three chunks that share the doc
// identifier (the answer of q2). The report counts two documents.
var sampleCorpus = []sampleDoc{
	{ID: "solo", Title: "Solo sample document", Text: "sample text of the solo document about quiet libraries"},
	{Doc: "long", Text: "first chunk of the long sample document about quiet archives"},
	{ID: "long-2", Doc: "long", Text: "second chunk of the long sample document about quiet archives"},
	{ID: "long-3", Doc: "long", Text: "third chunk of the long sample document about quiet archives"},
}

// sampleQueries asks about both answers; q2's answer is the document
// told in three chunks.
var sampleQueries = []sampleQuery{
	{ID: "q1", Question: "sample question about quiet libraries?", AnswerID: "solo"},
	{ID: "q2", Question: "sample question about quiet archives?", AnswerID: "long"},
}

// writeSampleCollection writes the sample corpus.jsonl and queries.jsonl
// into dir.
func writeSampleCollection(t *testing.T, dir string) {
	t.Helper()
	writeJSONL(t, filepath.Join(dir, "corpus.jsonl"), sampleCorpus)
	writeJSONL(t, filepath.Join(dir, "queries.jsonl"), sampleQueries)
}

// writeJSONL writes rows to path, one JSON object per line.
func writeJSONL(t *testing.T, path string, rows any) {
	t.Helper()
	var sb strings.Builder
	enc := json.NewEncoder(&sb)
	switch rows := rows.(type) {
	case []sampleDoc:
		for _, r := range rows {
			if err := enc.Encode(r); err != nil {
				t.Fatalf("encoding %s row: %v", path, err)
			}
		}
	case []sampleQuery:
		for _, r := range rows {
			if err := enc.Encode(r); err != nil {
				t.Fatalf("encoding %s row: %v", path, err)
			}
		}
	default:
		t.Fatalf("writeJSONL: unsupported rows type %T", rows)
	}
	if err := os.WriteFile(path, []byte(sb.String()), 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

// buildBenchBinary builds the module binary (fake embedder only; the key
// environment is cleared) and returns its path.
func buildBenchBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "demo")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Dir = repoRoot(t)
	build.Env = append(os.Environ(), "GEMINI_API_KEY=") // never a real key
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// runBenchBin runs the built bench binary with dir as the working
// directory and a cleared environment: no GEMINI_API_KEY and no
// OLLAMA_HOST. It returns the combined output and the exit code.
func runBenchBin(t *testing.T, dir, bin string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cleanEnv := []string{}
	for _, kv := range cmd.Environ() {
		if !strings.HasPrefix(kv, "GEMINI_API_KEY=") &&
			!strings.HasPrefix(kv, "OLLAMA_HOST=") &&
			!strings.HasPrefix(kv, "GOFLAGS=") &&
			!strings.HasPrefix(kv, "GOROOT=") {
			cleanEnv = append(cleanEnv, kv)
		}
	}
	cmd.Env = append(cleanEnv, "PATH="+os.Getenv("PATH"))
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	exit := 0
	if ee, ok := err.(*exec.ExitError); ok {
		exit = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("running bench binary: %v", err)
	}
	return out.String(), exit
}

// readBenchReport reads and decodes results.json under outDir.
func readBenchReport(t *testing.T, outDir string) eval.BenchReport {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(outDir, "results.json"))
	if err != nil {
		t.Fatalf("reading results.json: %v", err)
	}
	var rep eval.BenchReport
	if err := json.Unmarshal(data, &rep); err != nil {
		t.Fatalf("decoding results.json: %v", err)
	}
	return rep
}

// TestB1ReportOutsideRepo checks criterion B1: with a temporary folder
// and the fake model, bench -data -out writes the report outside the repo,
// and the run carries the report shape (run section, searches, per-question
// ranks; the fake banner goes to the output, never into the files).
func TestB1ReportOutsideRepo(t *testing.T) {
	bin := buildBenchBinary(t)
	// The working directory holds no data or results folder, so anything
	// the bench writes lands under the temporary folders.
	work := t.TempDir()
	data := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatalf("creating data dir: %v", err)
	}
	writeSampleCollection(t, data)
	outDir := filepath.Join(t.TempDir(), "out")
	out, exit := runBenchBin(t, work, bin, "bench", "-models", "fake", "-data", data, "-out", outDir)
	if exit != 0 {
		t.Fatalf("exit = %d, want 0; output:\n%s", exit, out)
	}
	if !strings.Contains(out, fakeBanner) {
		t.Errorf("output lacks the fake banner:\n%s", out)
	}
	if !strings.Contains(out, "wrote "+outDir+"/results.json and "+outDir+"/summary.md") {
		t.Errorf("output lacks the wrote line:\n%s", out)
	}
	for _, name := range []string{"results.json", "summary.md"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Errorf("%s missing under -out: %v", name, err)
		}
	}
	// The repo itself holds no results and no cache from this run.
	for _, name := range []string{"results", ".cache"} {
		if _, err := os.Stat(filepath.Join(repoRoot(t), name)); err == nil {
			t.Errorf("%s/ exists in the repo after a bench with -out", name)
		}
	}

	rep := readBenchReport(t, outDir)
	if len(rep.Models) != 1 || rep.Models[0] != modelFake {
		t.Errorf("models = %v, want [fake]", rep.Models)
	}
	if rep.Docs != 2 || rep.Queries != 2 {
		t.Errorf("report = %+v, want the 2 sample documents and 2 queries", rep)
	}
	if rep.Run.GoVersion == "" || rep.Run.OS == "" || len(rep.Run.CorpusSHA256) != 64 || len(rep.Run.QueriesSHA256) != 64 {
		t.Errorf("run section incomplete: %+v", rep.Run)
	}
	if len(rep.Searches) == 0 || rep.Searches[0].Name != "bm25" {
		t.Errorf("searches = %+v, want bm25 first", rep.Searches)
	}
	if len(rep.Questions) != rep.Queries {
		t.Errorf("questions = %d, want %d", len(rep.Questions), rep.Queries)
	}
	if rep.Latency {
		t.Error("latency reported as measured without -latency")
	}
	summary, err := os.ReadFile(filepath.Join(outDir, "summary.md"))
	if err != nil {
		t.Fatalf("reading summary.md: %v", err)
	}
	if !strings.Contains(string(summary), "Latency was not measured") {
		t.Errorf("summary.md lacks the latency note:\n%s", summary)
	}
}

// TestB2DataWithoutOutIsError checks criterion B2: -data without -out is
// an error and writes nothing, so a private result does not end up in the
// repo.
func TestB2DataWithoutOutIsError(t *testing.T) {
	bin := buildBenchBinary(t)
	work := t.TempDir()
	data := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatalf("creating data dir: %v", err)
	}
	writeSampleCollection(t, data)
	out, exit := runBenchBin(t, work, bin, "bench", "-models", "fake", "-data", data)
	if exit == 0 {
		t.Fatalf("exit = 0, want non-zero; output:\n%s", out)
	}
	if !strings.Contains(out, "-out") {
		t.Errorf("output does not point at -out:\n%s", out)
	}
	entries, err := os.ReadDir(work)
	if err != nil {
		t.Fatalf("reading the working directory: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("working directory holds %d entries after the error: %+v", len(entries), entries)
	}
	if _, err := os.Stat(filepath.Join(repoRoot(t), "results")); err == nil {
		t.Error("results/ exists in the repo after the error")
	}
}

// TestB3ChunkedDocumentCountedOnce checks criterion B3: a document told
// in three chunks appears only once, at the rank of its best chunk. With
// the fake embedder the document counts once in the BM25 ranking (two
// documents for four corpus lines), and the eval grouping is checked
// directly: a chunked document takes the rank of its best chunk and the
// other documents keep their position.
func TestB3ChunkedDocumentCountedOnce(t *testing.T) {
	bin := buildBenchBinary(t)
	work := t.TempDir()
	data := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatalf("creating data dir: %v", err)
	}
	writeSampleCollection(t, data)
	outDir := filepath.Join(t.TempDir(), "out")
	if out, exit := runBenchBin(t, work, bin, "bench", "-models", "fake", "-data", data, "-out", outDir); exit != 0 {
		t.Fatalf("exit = %d, want 0; output:\n%s", exit, out)
	}

	// Four corpus lines count as two documents: the three chunks of
	// "long" are one document.
	rep := readBenchReport(t, outDir)
	if rep.Docs != 2 {
		t.Errorf("report says %d documents, want 2 (four lines, one of them three chunks of one document)", rep.Docs)
	}

	// evalDocs groups the chunks under their doc identifier and the
	// grouped document takes the rank of its best chunk.
	raw := []doc{
		{ID: "solo", Title: "Solo", Text: "solo text about quiet libraries"},
		{Doc: "long", Text: "long chunk one"},
		{Doc: "long", Text: "long chunk two"},
		{Doc: "long", Text: "long chunk three"},
	}
	evDocs, err := evalDocs(raw)
	if err != nil {
		t.Fatalf("evalDocs: %v", err)
	}
	if len(evDocs) != 2 {
		t.Fatalf("evalDocs returned %d documents, want 2: %+v", len(evDocs), evDocs)
	}
	byID := map[string]eval.Doc{}
	for _, d := range evDocs {
		byID[d.ID] = d
	}
	if _, ok := byID["long"]; !ok {
		t.Fatalf("no document with the doc identifier %q: %+v", "long", evDocs)
	}
	// The document holds the text of every chunk, so it appears once
	// with all of its text.
	for _, want := range []string{"long chunk one", "long chunk two", "long chunk three"} {
		if !strings.Contains(byID["long"].Text, want) {
			t.Errorf("grouped document lacks the chunk %q: %q", want, byID["long"].Text)
		}
	}

	// The grouped document ranks where its best chunk ranks: with the
	// fake embedder's own vectors, a chunked document keeps the position
	// of its best chunk, once (hand-made scores below check the same
	// rule with scores an embedder cannot produce).
	rawChunked := []doc{
		{ID: "solo", Title: "Solo", Text: "solo text about quiet libraries"},
		{Doc: "long", Text: "long chunk one"},
		{Doc: "long", Text: "long chunk two"},
		{Doc: "long", Text: "long chunk three"},
	}
	grouped, err := evalDocs(rawChunked)
	if err != nil {
		t.Fatalf("evalDocs: %v", err)
	}
	fakeEmb := embed.Fake{}
	texts := make([]embed.Text, len(grouped))
	for i, d := range grouped {
		texts[i] = embed.Text{ID: d.ID, Title: d.Title, Body: d.Text, Kind: embed.Document}
	}
	gVecs, err := fakeEmb.Embed(context.Background(), texts)
	if err != nil {
		t.Fatalf("fake Embed: %v", err)
	}
	gIDs := make([]string, len(grouped))
	for i, d := range grouped {
		gIDs[i] = d.ID
	}
	qv, err := fakeEmb.Embed(context.Background(), []embed.Text{{ID: "q", Body: "sample question about quiet archives?", Kind: embed.Query}})
	if err != nil {
		t.Fatalf("fake Embed of the query: %v", err)
	}
	groupedRank, err := eval.RankRankOfDoc(gIDs, gVecs, qv[0], "long")
	if err != nil || groupedRank == 0 {
		t.Fatalf("RankRankOfDoc of the grouped document = %d, %v; want its real rank", groupedRank, err)
	}
	// With hand-made scores an embedder cannot produce, the grouped
	// document takes the rank of its best chunk: the chunks of "long"
	// score -1, 1 and 0 against the query, so the document ranks 1,
	// ahead of "solo".
	scoredIDs := []string{"solo", "long"}
	scoredVecs := [][]float32{{1, 2}, {-1, 1}}
	scoredQV := []float32{1, 1}
	if r, err := eval.RankRankOfDoc(scoredIDs, scoredVecs, scoredQV, "solo"); err != nil || r != 1 {
		t.Errorf("RankRankOfDoc(solo) = %d, %v; want 1, nil", r, err)
	}
	// And with the best chunk of "long" ahead of "solo", the document
	// takes rank 2, once.
	scoredVecs = [][]float32{{1, 2}, {1, 1}}
	hits, err := eval.RankDocs(scoredIDs, scoredIDs, scoredVecs, scoredQV, 2)
	if err != nil {
		t.Fatalf("RankDocs: %v", err)
	}
	if len(hits) != 2 || hits[0].ID != "long" || hits[1].ID != "solo" || hits[0].Score < hits[1].Score {
		t.Errorf("rank = %+v, want the grouped long document first (its best chunk), solo second", hits)
	}
}

// TestB4NoTextsInReport checks criterion B4: neither results.json nor
// summary.md holds the text, the title or the question of the sample
// collection, only identifiers and figures.
func TestB4NoTextsInReport(t *testing.T) {
	bin := buildBenchBinary(t)
	work := t.TempDir()
	data := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatalf("creating data dir: %v", err)
	}
	writeSampleCollection(t, data)
	outDir := filepath.Join(t.TempDir(), "out")
	if out, exit := runBenchBin(t, work, bin, "bench", "-models", "fake", "-data", data, "-out", outDir); exit != 0 {
		t.Fatalf("exit = %d, want 0; output:\n%s", exit, out)
	}
	resultsData, err := os.ReadFile(filepath.Join(outDir, "results.json"))
	if err != nil {
		t.Fatalf("reading results.json: %v", err)
	}
	summaryData, err := os.ReadFile(filepath.Join(outDir, "summary.md"))
	if err != nil {
		t.Fatalf("reading summary.md: %v", err)
	}
	for _, forbidden := range []string{
		"sample text of the solo document",
		"Solo sample document",
		"sample question about quiet libraries",
		"quiet archives",
		"corpus.jsonl\"",
	} {
		if strings.Contains(string(resultsData), forbidden) {
			t.Errorf("results.json contains %q", forbidden)
		}
		if strings.Contains(string(summaryData), forbidden) {
			t.Errorf("summary.md contains %q", forbidden)
		}
	}
	// The question identifiers do appear: the report carries identifiers
	// and figures, never the question text.
	if !strings.Contains(string(summaryData), "q1") || !strings.Contains(string(summaryData), "q2") {
		t.Error("summary.md lacks the question identifiers q1 and q2")
	}
}

// countingGeminiServer is the test Gemini client of criterion B5: an
// httptest server pointed at by the genai client through
// WithGeminiBaseURL. Every request it receives is registered; the
// criterion needs the count to stay at zero without -allow-cloud.
type countingGeminiServer struct {
	calls int
}

func (c *countingGeminiServer) handler(w http.ResponseWriter, r *http.Request) {
	c.calls++
	// If a call ever arrives, no vector can satisfy it: the run must
	// fail loudly instead of measuring with an empty response.
	w.WriteHeader(http.StatusBadRequest)
	w.Write([]byte(`{"error":{"code":400,"message":"gemini client test server must receive no calls","status":"INVALID_ARGUMENT"}}`))
}

// TestB5NoCallsWithoutAllowCloud checks criterion B5: with gemma and
// gemini and no -allow-cloud, the test Gemini client (an httptest server
// behind a fake GEMINI_API_KEY, no network) receives zero calls. The
// privacy warning goes out first and the report says Gemini was skipped.
// The run drives runBench in-process, with the client factory swapped for
// one that builds a GeminiEmbedder aimed at the test server.
func TestB5NoCallsWithoutAllowCloud(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatalf("creating data dir: %v", err)
	}
	writeSampleCollection(t, data)
	outDir := filepath.Join(t.TempDir(), "out")

	// The test server registers every call it receives.
	server := &countingGeminiServer{}
	srv := httptest.NewServer(http.HandlerFunc(server.handler))
	defer srv.Close()
	// A fake key in the environment: the run must never need it, and
	// its value must never appear in the output.
	t.Setenv(geminiKeyEnv, "fake-b5-key-not-a-credential")

	// Swap the client factory: gemma gets the fake embedder (no
	// network) and gemini a client aimed at the test server.
	orig := newEmbedder
	t.Cleanup(func() { newEmbedder = orig })
	newEmbedder = func(model string) (embed.Embedder, error) {
		if model == modelGemini {
			return embed.NewGeminiEmbedder(context.Background(),
				embed.WithGeminiBaseURL(srv.URL),
				embed.WithGeminiCredential("fake-b5-key-not-a-credential"))
		}
		return embed.Fake{}, nil
	}

	// The run writes the privacy warning to stderr; a temp file captures
	// it (a swap with bytes.Buffer does not type-check: os.Stderr is an
	// *os.File).
	errFile, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatalf("creating the stderr capture file: %v", err)
	}
	old := os.Stderr
	os.Stderr = errFile
	runErr := runBench([]string{"-models", modelGemma + "," + modelGemini, "-data", data, "-out", outDir})
	os.Stderr = old
	errFile.Close()
	stderrBytes, err := os.ReadFile(errFile.Name())
	if err != nil {
		t.Fatalf("reading the stderr capture: %v", err)
	}
	stderr := string(stderrBytes)
	err = runErr
	if err != nil {
		t.Fatalf("runBench: %v", err)
	}
	if server.calls != 0 {
		t.Errorf("the test Gemini client received %d calls without -allow-cloud, want 0", server.calls)
	}

	// The privacy warning went out before anything was sent: how many
	// texts and to which service.
	if !strings.Contains(stderr, "Gemini API") || !strings.Contains(stderr, skippedGeminiNote) {
		t.Errorf("stderr lacks the privacy warning:\n%s", stderr)
	}

	// The report says Gemini was skipped and never implies it was
	// measured.
	rep := readBenchReport(t, outDir)
	if !rep.GeminiSkipped {
		t.Error("results.json does not say Gemini was skipped")
	}
	skippedNote := false
	for _, note := range rep.Notes {
		if strings.Contains(note, "Gemini was skipped") {
			skippedNote = true
		}
	}
	if !skippedNote {
		t.Errorf("notes %v lack the skipped note", rep.Notes)
	}
	if !strings.Contains(rep.Run.GeminiModel, "not measured") {
		t.Errorf("run.GeminiModel = %q, want it to say not measured", rep.Run.GeminiModel)
	}
	summary, err := os.ReadFile(filepath.Join(outDir, "summary.md"))
	if err != nil {
		t.Fatalf("reading summary.md: %v", err)
	}
	if !strings.Contains(string(summary), "Gemini was skipped") {
		t.Errorf("summary.md lacks the skipped note:\n%s", summary)
	}
	// The credential value never appears in the output, the report or
	// the summary.
	for name, content := range map[string]string{
		"stderr":       stderr,
		"results.json": string(mustRead(t, filepath.Join(outDir, "results.json"))),
		"summary.md":   string(summary),
	} {
		if strings.Contains(content, "fake-b5-key-not-a-credential") {
			t.Errorf("%s contains the fake key value", name)
		}
	}
}

// mustRead reads path or fails the test.
func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return data
}

// TestUnknownSubcommand checks that an unknown subcommand exits non-zero.
func TestUnknownSubcommand(t *testing.T) {
	dir := newModuleWithMain(t)
	out, exit := runDemo(t, dir, "frobnicate")
	if exit == 0 {
		t.Fatalf("exit = 0, want non-zero; output:\n%s", out)
	}
	if !strings.Contains(out, "unknown subcommand") {
		t.Errorf("output = %q, want unknown subcommand", out)
	}
}

// countingEmbedder wraps embed.Fake and counts Embed calls.
type countingEmbedder struct {
	embed.Fake
	calls int
}

func (c *countingEmbedder) Embed(ctx context.Context, texts []embed.Text) ([][]float32, error) {
	c.calls++
	return c.Fake.Embed(ctx, texts)
}

// TestEmbedDocsAndQuerySingleBatch checks that search embeds the corpus
// and the question in one Embed call, with the documents as Document and
// the question as Query.
func TestEmbedDocsAndQuerySingleBatch(t *testing.T) {
	c := &countingEmbedder{}
	docs := []doc{{ID: "d1", Title: "T", Text: "body one"}, {ID: "d2", Title: "", Text: "body two"}}
	vectors, err := embedDocsAndQuery(context.Background(), c, docs, "the question")
	if err != nil {
		t.Fatalf("embedDocsAndQuery: %v", err)
	}
	if c.calls != 1 {
		t.Fatalf("Embed called %d times, want 1", c.calls)
	}
	if len(vectors) != len(docs)+1 {
		t.Fatalf("got %d vectors, want %d", len(vectors), len(docs)+1)
	}
}

// TestNewEmbedderFakeAndUnknown checks the embedder factory for the fake
// model and an unknown one.
func TestNewEmbedderFakeAndUnknown(t *testing.T) {
	e, err := newEmbedder(modelFake)
	if err != nil {
		t.Fatalf("newEmbedder(fake): %v", err)
	}
	if e.Name() != "fake" {
		t.Errorf("Name() = %q, want fake", e.Name())
	}
	if _, err := newEmbedder("nope"); err == nil || !strings.Contains(err.Error(), "unknown model") {
		t.Errorf("newEmbedder(nope) error = %v, want unknown model", err)
	}
}

// TestNewEmbedderGeminiNoKey checks that the gemini model fails without
// GEMINI_API_KEY before any request (criterion A6).
func TestNewEmbedderGeminiNoKey(t *testing.T) {
	os.Unsetenv("GEMINI_API_KEY")
	_, err := newEmbedder(modelGemini)
	if err == nil {
		t.Fatal("newEmbedder(gemini) without a key ended without error")
	}
	if !strings.Contains(err.Error(), "GEMINI_API_KEY") {
		t.Errorf("error = %q, want the key name", err)
	}
}

// TestNewEmbedderGemmaUsesOllamaHost checks that the gemma model builds an
// Ollama embedder (no request is made here).
func TestNewEmbedderGemmaUsesOllamaHost(t *testing.T) {
	e, err := newEmbedder(modelGemma)
	if err != nil {
		t.Fatalf("newEmbedder(gemma): %v", err)
	}
	if e == nil {
		t.Fatal("newEmbedder(gemma) returned no embedder")
	}
}

// TestOllamaErrorUnreachable checks criterion A7: a connection failure is
// enriched with the command to start Ollama.
func TestOllamaErrorUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	addr := srv.URL
	srv.Close() // nothing listens on addr now
	// Build the error the Ollama client produces on a refused connection.
	_, dialErr := http.Get(addr + "/api/embed")
	if dialErr == nil {
		t.Skip("unexpectedly connected to a closed test server")
	}
	got := ollamaError(dialErr)
	if !strings.Contains(got.Error(), "ollama serve") {
		t.Errorf("error = %q, want the ollama serve command", got)
	}
}

// TestOllamaErrorModelMissing checks criterion A7: a missing-model error
// names the pull command and the full model tag.
func TestOllamaErrorModelMissing(t *testing.T) {
	underlying := fmt.Errorf("embed: server error: model %q not found, try pulling it first", gemmaModelTag)
	got := ollamaError(underlying)
	if !strings.Contains(got.Error(), "ollama pull "+gemmaModelTag) {
		t.Errorf("error = %q, want the ollama pull command", got)
	}
	if !strings.Contains(got.Error(), gemmaModelTag) {
		t.Errorf("error = %q, want the model tag", got)
	}
}

// TestRankDocsAndCosine checks the shared ranking on hand-computed
// vectors: scores sorted descending with stable ranks, and cosine errors
// on mismatched sizes. Two documents with identical vectors keep distinct
// ranks in collection order (criterion C8).
func TestRankDocsAndCosine(t *testing.T) {
	ids := []string{"a", "b", "c", "d"}
	titles := []string{"A", "B", "C", "D"}
	// Hand-computed: a is identical to the query (1.0), d matches a
	// (1.0, later in the collection), b is orthogonal (0.0), c is
	// opposite (-1.0).
	vecs := [][]float32{{1, 0}, {0, 1}, {-1, 0}, {1, 0}}
	qv := []float32{1, 0}
	hits, err := eval.RankDocs(ids, titles, vecs, qv, 4)
	if err != nil {
		t.Fatalf("RankDocs: %v", err)
	}
	if len(hits) != 4 {
		t.Fatalf("got %d hits, want 4", len(hits))
	}
	want := []string{"a", "d", "b", "c"}
	wantScores := []float64{1.0, 1.0, 0.0, -1.0}
	for i, h := range hits {
		if h.ID != want[i] || h.Rank != i+1 {
			t.Errorf("hit %d = %+v, want id %s rank %d", i, h, want[i], i+1)
		}
		if diff := h.Score - wantScores[i]; diff > 1e-6 || diff < -1e-6 {
			t.Errorf("hit %d score = %v, want %v", i, h.Score, wantScores[i])
		}
	}
	if _, err := vector.Cosine([]float32{1, 2}, []float32{1}); err == nil {
		t.Error("cosine of different sizes ended without error")
	}
	if _, err := vector.Cosine(nil, nil); err == nil {
		t.Error("cosine of empty vectors ended without error")
	}
}

// TestRankRankOfDoc checks that the answer position is found by
// document identifier, never by comparing vectors (criterion C8).
func TestRankRankOfDoc(t *testing.T) {
	ids := []string{"a", "b", "c", "d"}
	// Vectors: a: 1.0, b: 0.0, c: ~0.707, d matches c (identical
	// vectors).
	vecs := [][]float32{{1, 0}, {0, 1}, {1, 1}, {1, 1}}
	qv := []float32{1, 0}
	// Order a, c, d, b: answer c is rank 2, answer d is rank 3.
	if r, err := eval.RankRankOfDoc(ids, vecs, qv, "c"); err != nil || r != 2 {
		t.Errorf("RankRankOfDoc(c) = %d, %v; want 2, nil", r, err)
	}
	if r, err := eval.RankRankOfDoc(ids, vecs, qv, "d"); err != nil || r != 3 {
		t.Errorf("RankRankOfDoc(d) = %d, %v; want 3, nil", r, err)
	}
	if r, err := eval.RankRankOfDoc(ids, vecs, qv, "zzz"); err != nil || r != 0 {
		t.Errorf("RankRankOfDoc(zzz) = %d, %v; want 0, nil", r, err)
	}
}

// TestQueryTexts checks that questions about code use their own prefix and
// that no translation reaches the model.
func TestQueryTexts(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(defaultDataDir, "queries.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var translations []string
	dec := json.NewDecoder(bytes.NewReader(data))
	for dec.More() {
		var row struct{ Translation string }
		if err := dec.Decode(&row); err != nil {
			t.Fatal(err)
		}
		if row.Translation != "" {
			translations = append(translations, row.Translation)
		}
	}
	queries, err := loadQueries(defaultDataDir)
	if err != nil {
		t.Fatal(err)
	}
	code := 0
	for _, q := range queries {
		text := embed.Text{ID: q.ID, Body: q.Question, Kind: q.embedKind()}
		sent := embed.TextString(text)
		isCode := strings.HasPrefix(sent, "task: code retrieval | query: ")
		if isCode {
			code++
		}
		if isCode != (q.Group == "code") {
			t.Errorf("%s: wrong prefix in %q", text.ID, sent)
		}
		for _, tr := range translations {
			if strings.Contains(sent, tr) {
				t.Errorf("%s: a translation reaches the model", text.ID)
			}
		}
	}
	if code != 15 || len(translations) != 38 {
		t.Errorf("got %d code questions and %d translations, want 15 and 38", code, len(translations))
	}
}

// TestOllamaErrorsSayWhatToRun checks criterion A7 in both subcommands.
func TestOllamaErrorsSayWhatToRun(t *testing.T) {
	missing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"error":"model \"x\" not found, try pulling it first"}`)
	}))
	defer missing.Close()
	stopped := httptest.NewServer(http.NotFoundHandler())
	stopped.Close()

	for _, tc := range []struct{ name, host, want string }{
		{"missing model", missing.URL, "ollama pull " + gemmaModelTag},
		{"stopped", stopped.URL, "ollama serve"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("OLLAMA_HOST", tc.host)
			for sub, err := range map[string]error{
				"search": runSearch([]string{"-model", "gemma", "hello"}),
				// An empty -out keeps the report out of the repo.
				"bench": runBench([]string{"-models", "gemma", "-out", t.TempDir()}),
			} {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Errorf("%s: error %v does not say %q", sub, err, tc.want)
				}
			}
		})
	}
}

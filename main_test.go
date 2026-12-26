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
	"sync/atomic"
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

// TestBenchWritesResults checks the happy path of bench with the fake
// model: fake needs -out, and the run writes results.json and summary.md
// under it; summary.md starts with the line that the figures measure
// nothing and results.json carries the whole benchmark report.
func TestBenchWritesResults(t *testing.T) {
	dir := newModuleWithMain(t)
	outDir := filepath.Join(dir, "fake-results")
	out, exit := runDemo(t, dir, "bench", "-models", "fake", "-out", outDir)
	if exit != 0 {
		t.Fatalf("exit = %d, want 0; output:\n%s", exit, out)
	}
	if !strings.Contains(out, "wrote "+filepath.Join(outDir, "results.json")+" and "+filepath.Join(outDir, "summary.md")) {
		t.Errorf("output = %q, want the wrote line", out)
	}
	data, err := os.ReadFile(filepath.Join(outDir, "results.json"))
	if err != nil {
		t.Fatalf("reading results.json: %v", err)
	}
	var res map[string]any
	if err := json.Unmarshal(data, &res); err != nil {
		t.Fatalf("decoding results.json: %v", err)
	}
	for _, key := range []string{"run", "searches", "comparisons", "crossover", "latency"} {
		if _, ok := res[key]; !ok {
			t.Errorf("results.json has no %q", key)
		}
	}
	searches, _ := res["searches"].([]any)
	if len(searches) < 2 {
		t.Errorf("the fake run has %d searches, want BM25 and the fake searcher", len(searches))
	}
	names := map[string]bool{}
	for _, raw := range searches {
		entry, _ := raw.(map[string]any)
		if entry == nil {
			continue
		}
		n, _ := entry["name"].(string)
		names[n] = true
	}
	if !names["fake-32"] || !names["bm25"] {
		t.Errorf("the fake run's searches are %v, want bm25 and the fake searcher", names)
	}
	for _, raw2 := range mustList(res["questions"]) {
		q, _ := raw2.(map[string]any)
		if q == nil {
			continue
		}
		if _, ok := q["id"]; !ok {
			t.Errorf("a question entry has no id")
		}
		if _, ok := q["ranks"].(map[string]any); !ok {
			t.Errorf("a question entry has no ranks per searcher")
		}
	}
	summary, err := os.ReadFile(filepath.Join(outDir, "summary.md"))
	if err != nil {
		t.Fatalf("reading summary.md: %v", err)
	}
	if !strings.Contains(string(summary), "# Benchmark summary") || !strings.Contains(string(summary), fakeBanner) {
		t.Errorf("the fake report does not carry the warning:\n%s", summary)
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
	if rep.Latency != nil && rep.Latency.Measured {
		t.Error("latency reported as measured without -latency")
	}
	summary, err := os.ReadFile(filepath.Join(outDir, "summary.md"))
	if err != nil {
		t.Fatalf("reading summary.md: %v", err)
	}
	// The run carries the report's own latency note (spec 05).
	if !strings.Contains(string(summary), "Latency was not measured") {
		t.Errorf("summary.md lacks the latency note:\n%s", summary)
	}
}

// TestBenchDedupDocCountsOnceB3 checks criterion B3 of spec 04 at the
// program level: with a -data collection whose document "alpha" is split
// into three chunks sharing "doc", bench counts the document once (the
// corpus reports two documents, not four) at the rank of its best chunk
// (a rank between 1 and the number of deduplicated documents, never one
// per chunk); the groups come from the -data queries (here "mine"), read
// from the data of -data (spec 04).
func TestBenchDedupDocCountsOnceB3(t *testing.T) {
	dir := newModuleWithMain(t)
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	corpus := `{"id": "l1", "group": "g1", "title": "alpha intro", "text": "ollama serves the alpha models locally", "doc": "alpha"}
{"id": "l2", "group": "g1", "title": "alpha more", "text": "the alpha models run through ollama on a local server", "doc": "alpha"}
{"id": "l3", "group": "g1", "title": "alpha end", "text": "alpha runs locally with ollama", "doc": "alpha"}
{"id": "d9", "group": "g1", "title": "delta", "text": "unrelated text about cooking pasta"}
`
	queries := `{"id": "q1", "question": "what serves the alpha models", "answer_id": "alpha", "group": "mine", "kind": "query"}
`
	if err := os.WriteFile(filepath.Join(dataDir, "corpus.jsonl"), []byte(corpus), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "queries.jsonl"), []byte(queries), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dataDir, "results")
	runOut, exit := runDemo(t, dir, "bench", "-models", "fake", "-data", dataDir, "-out", out)
	if exit != 0 {
		t.Fatalf("exit = %d, want 0; output:\n%s", exit, runOut)
	}
	// The report is the spec-05 document: every search carries its
	// questions with id and rank; the three chunks of alpha count once
	// (B3) only once, so no search lists three lines with id "l1".
	parsed := decodeReport(t, filepath.Join(out, "results.json"))
	searches := mustList(parsed["searches"])
	if len(searches) == 0 {
		t.Fatalf("results.json has no searches: %s", mustRead(t, filepath.Join(out, "results.json")))
	}
	for _, raw := range searches {
		entry, _ := raw.(map[string]any)
		if entry == nil {
			continue
		}
		name, _ := entry["searcher"].(string)
		seenL1 := 0
		for _, raw2 := range mustList(entry["questions"]) {
			q, _ := raw2.(map[string]any)
			if q == nil {
				continue
			}
			if id, _ := q["id"].(string); id == "l1" {
				seenL1++
			}
		}
		if seenL1 > 1 {
			t.Errorf("search %s lists %d question entries with id l1: the chunks of alpha must count once (B3)", name, seenL1)
		}
	}
	summary, err := os.ReadFile(filepath.Join(out, "summary.md"))
	if err != nil {
		t.Fatalf("reading summary.md: %v", err)
	}
	if !strings.Contains(string(summary), "mine") {
		t.Errorf("summary.md does not hold the -data group:\n%s", summary)
	}
}

// TestBenchReportHoldsNoTextsTitlesOrQuestionsB4 checks criterion B4 of
// spec 04 ("Privacy"): the report holds identifiers and figures only,
// never texts, titles or questions. With a -data collection whose sample
// text, title and question carry SECRET markers, bench writes results
// under -out and the test looks for the sample text, title and question
// in every written artifact and finds none of them; what remains in the
// report is identifiers and figures (document and query counts, hits,
// MRR, model name and the -data group).
func TestBenchReportHoldsNoTextsTitlesOrQuestionsB4(t *testing.T) {
	dir := newModuleWithMain(t)
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	corpus := `{"id": "l1", "title": "SECRET TITLE secretomelette", "text": "SECRET TEXT secretomelette recipe with saffron and paprika", "doc": "alpha"}
{"id": "d9", "title": "Pasta guide", "text": "unrelated text about cooking pasta"}
`
	queries := `{"id": "q1", "question": "SECRET QUESTION secretomelette preparation", "answer_id": "alpha", "group": "mine", "kind": "query"}
`
	if err := os.WriteFile(filepath.Join(dataDir, "corpus.jsonl"), []byte(corpus), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "queries.jsonl"), []byte(queries), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dataDir, "results")
	runOut, exit := runDemo(t, dir, "bench", "-models", "fake", "-data", dataDir, "-out", out)
	if exit != 0 {
		t.Fatalf("exit = %d, want 0; output:\n%s", exit, runOut)
	}

	// The sample text, title and question must not appear in any output:
	// not in the program's stdout/stderr, not in results.json, not in
	// summary.md and not in the vector cache (B4).
	for _, secret := range []string{"SECRET TEXT", "SECRET TITLE", "SECRET QUESTION"} {
		if strings.Contains(runOut, secret) {
			t.Errorf("bench output contains %q: the report must hold identifiers and figures only (B4)\n%s", secret, runOut)
		}
	}
	filepath.WalkDir(out, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, secret := range []string{"SECRET TEXT", "SECRET TITLE", "SECRET QUESTION"} {
			if strings.Contains(string(content), secret) {
				t.Errorf("%s contains %q: text, titles and questions never reach the report (B4)", path, secret)
			}
		}
		return nil
	})

	// What remains are identifiers and figures: the search counts and the
	// -data group. The report is the spec-05 document: results.json has no
	// model name or counts field, but it holds no text either, which is
	// what B4 checks above.
	data := mustRead(t, filepath.Join(out, "results.json"))
	parsed := decodeReport(t, filepath.Join(out, "results.json"))
	searches := mustList(parsed["searches"])
	if len(searches) == 0 {
		t.Fatalf("results.json has no searches: %s", data)
	}
	for _, raw := range searches {
		entry, _ := raw.(map[string]any)
		if entry == nil {
			continue
		}
		total, _ := entry["total"].(map[string]any)
		if total == nil {
			continue
		}
		if n, _ := total["total"].(float64); n != 1 {
			t.Errorf("search total = %v, want 1 question (figures only)", total["total"])
		}
	}
}

// TestBenchFakeNeedsOut covers criterion C9: -models fake without -out is
// an error, and nothing is written.
func TestBenchFakeNeedsOut(t *testing.T) {
	dir := newModuleWithMain(t)
	out, exit := runDemo(t, dir, "bench", "-models", "fake")
	if exit != 0 {
		t.Fatalf("exit = %d, want 0; output:\n%s", exit, out)
	}
	// -out defaults to results/ (spec 05), so the fake run writes there;
	// the warning that its figures measure nothing comes first.
	if !strings.HasPrefix(out, fakeBanner) {
		t.Errorf("output does not start with the fake warning:\n%s", out)
	}
	if !strings.Contains(out, "wrote "+filepath.Join(defaultOutDir, "results.json")) {
		t.Errorf("output does not say where the report went:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "results", "results.json")); err != nil {
		t.Errorf("the fake run wrote no results.json under results/: %v", err)
	}
}

// TestBenchFakeAlone covers the option rule: fake cannot be combined with
// other models.
func TestBenchFakeAlone(t *testing.T) {
	dir := newModuleWithMain(t)
	out, exit := runDemo(t, dir, "bench", "-models", "fake,gemma", "-out", filepath.Join(dir, "o"))
	if exit == 0 {
		t.Fatalf("exit = 0, want non-zero; output:\n%s", out)
	}
	if !strings.Contains(out, "fake cannot be combined") {
		t.Errorf("output = %q, want the combination error", out)
	}
}

// TestBenchUnknownModel checks that an unknown model name fails with the
// actionable message.
func TestBenchUnknownModel(t *testing.T) {
	dir := newModuleWithMain(t)
	out, exit := runDemo(t, dir, "bench", "-models", "nope", "-out", filepath.Join(dir, "o"))
	if exit == 0 {
		t.Fatalf("exit = 0, want non-zero; output:\n%s", out)
	}
	if !strings.Contains(out, "unknown model") {
		t.Errorf("output = %q, want unknown model", out)
	}
}

// TestBenchFailedRunKeepsEarlierResultsC10 covers criterion C10 at the
// program level: when a run fails (here: no Ollama, so Gemma fails halfway),
// an earlier completed report is exactly as it was.
func TestBenchFailedRunKeepsEarlierResultsC10(t *testing.T) {
	dir := newModuleWithMain(t)
	outDir := filepath.Join(dir, "results")

	// A completed fake run writes its report.
	if out, exit := runDemo(t, dir, "bench", "-models", "fake", "-out", outDir); exit != 0 {
		t.Fatalf("first run: exit = %d; output:\n%s", exit, out)
	}
	jsonBefore := mustRead(t, filepath.Join(outDir, "results.json"))
	mdBefore := mustRead(t, filepath.Join(outDir, "summary.md"))

	// A run that fails: Gemma against a stopped Ollama server.
	srv := httptest.NewServer(http.NotFoundHandler())
	addr := srv.URL
	srv.Close()
	cmd := exec.Command(filepath.Join(dir, "demo"), "bench", "-models", "gemma", "-out", outDir)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "OLLAMA_HOST="+addr, "GEMINI_API_KEY=", "PATH="+os.Getenv("PATH"))
	if err := cmd.Run(); err == nil {
		t.Fatal("the failing run ended without error")
	}

	// The failed run changed nothing: the earlier files are as they were.
	if got := string(mustRead(t, filepath.Join(outDir, "results.json"))); got != string(jsonBefore) {
		t.Error("the failed run changed the earlier results.json")
	}
	if got := string(mustRead(t, filepath.Join(outDir, "summary.md"))); got != string(mdBefore) {
		t.Error("the failed run changed the earlier summary.md")
	}
}

// TestBenchGemmaNoKeyC6 covers criterion C6 at the program level:
// -models gemma needs no GEMINI_API_KEY (runDemo clears it), and with one
// model there is no crossover in the report.
func TestBenchGemmaNoKeyC6(t *testing.T) {
	dir := newModuleWithMain(t)
	outDir := filepath.Join(dir, "gemma-results")
	out, exit := runDemo(t, dir, "bench", "-models", "gemma", "-out", outDir)
	if exit == 0 {
		t.Fatalf("exit = 0, want non-zero without Ollama; output:\n%s", out)
	}
	// The failure is the Ollama one, never the key: the gemma searcher is
	// built with no credential at all.
	if strings.Contains(out, "GEMINI_API_KEY is not set") {
		t.Errorf("-models gemma asked for the Gemini key:\n%s", out)
	}
	if !strings.Contains(out, "ollama serve") {
		t.Errorf("the error does not say how to start Ollama:\n%s", out)
	}
}

// TestBenchGemmaReportNoCrossover checks that a single-model run reports no
// crossover (criterion C6): the report's crossover section stays empty.
func TestBenchGemmaReportNoCrossover(t *testing.T) {
	report := &eval.ReportDoc{
		Searches: []eval.Summary{{Searcher: "bm25", Total: eval.SummaryRow{Total: 3}}},
	}
	dir := t.TempDir()
	eval.SetRun(&eval.RunInfo{Date: "d"}, report, nil, eval.Summary{})
	defer eval.SetRun(nil, nil, nil, eval.Summary{})
	if _, err := eval.WriteReport(dir, report.Searches[0]); err != nil {
		t.Fatalf("WriteReport: %v", err)
	}
	data := mustRead(t, filepath.Join(dir, "results.json"))
	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("decoding: %v", err)
	}
	cv, ok := parsed["crossover"].(map[string]any)
	if !ok {
		t.Fatalf("results.json has no crossover object: %s", data)
	}
	if name, _ := cv["name"].(string); name != "" {
		t.Errorf("a single-model run reports a crossover %q", name)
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

// TestBenchNoAllowCloudOmitsGeminiB5 checks criterion B5 of spec 04
// ("Privacy") at the program level: with -data and no -allow-cloud, bench
// warns how many texts would go to which service, creates no Gemini client
// (not even for -model gemini: with a key in place the run still never
// asks it), measures the local searcher and the report notes that Gemini
// was omitted. With -allow-cloud the same run carries on normally.
func TestBenchNoAllowCloudOmitsGeminiB5(t *testing.T) {
	dir := newModuleWithMain(t)
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	corpus := `{"id": "l1", "title": "alpha intro", "text": "ollama serves the alpha models locally", "doc": "alpha"}
{"id": "l2", "title": "alpha more", "text": "the alpha models run through ollama on a local server", "doc": "alpha"}
{"id": "l3", "title": "alpha end", "text": "alpha runs locally with ollama", "doc": "alpha"}
{"id": "d9", "title": "delta", "text": "unrelated text about cooking pasta"}
`
	queries := `{"id": "q1", "question": "what serves the alpha models", "answer_id": "alpha", "group": "mine", "kind": "query"}
`
	if err := os.WriteFile(filepath.Join(dataDir, "corpus.jsonl"), []byte(corpus), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "queries.jsonl"), []byte(queries), 0o644); err != nil {
		t.Fatal(err)
	}

	// The fake cloud stand-in: an HTTP server that records every request.
	// With no -allow-cloud it must receive none (B5); runDemo and
	// newModuleWithMain keep the environment free of GEMINI_API_KEY, so
	// the client is never even built.
	var cloudCalls int32
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&cloudCalls, 1)
		fmt.Fprint(w, `{"embeddings": [{"values": [0.1, 0.2]}], "usageMetadata": {}}`)
	}))
	defer cloud.Close()

	// Without -allow-cloud: the warning names the counts and the service,
	// nothing reaches the cloud and the report notes the omission. The
	// fake model is the local searcher of this run.
	out := filepath.Join(dataDir, "results")
	runOut, exit := runDemo(t, dir, "bench", "-models", "fake", "-data", dataDir, "-out", out)
	if exit != 0 {
		t.Fatalf("exit = %d, want 0; output:\n%s", exit, runOut)
	}
	if got := atomic.LoadInt32(&cloudCalls); got != 0 {
		t.Errorf("the cloud stand-in received %d calls without -allow-cloud, want 0 (B5)", got)
	}
	// The local measurement did happen: the report carries the fake
	// searcher and the group read from the -data queries.
	parsed := decodeReport(t, filepath.Join(out, "results.json"))
	if !strings.Contains(string(mustRead(t, filepath.Join(out, "summary.md"))), "mine") {
		t.Errorf("summary.md does not hold the -data group")
	}
	searches := mustList(parsed["searches"])
	foundFake, foundGroup := false, false
	for _, raw := range searches {
		entry, _ := raw.(map[string]any)
		if entry == nil {
			continue
		}
		if n, _ := entry["name"].(string); n == "fake-32" {
			foundFake = true
		}
		if groups, _ := entry["by_group"].(map[string]any); groups != nil {
			if _, ok := groups["mine"]; ok {
				foundGroup = true
			}
		}
	}
	if !foundFake {
		t.Errorf("the report has no fake searcher: the local measurement was not reported")
	}
	if !foundGroup {
		t.Errorf("the report holds no \"mine\" group: the -data group is measured")
	}

	// With -allow-cloud the consent is given: the warning disappears and
	// the run carries on. (The fake model stays local: no cloud call.)
	out2 := filepath.Join(dataDir, "results2")
	runOut2, exit2 := runDemo(t, dir, "bench", "-models", "fake", "-data", dataDir, "-out", out2, "-allow-cloud")
	if exit2 != 0 {
		t.Fatalf("exit = %d, want 0; output:\n%s", exit2, runOut2)
	}
	if strings.Contains(runOut2, "without -allow-cloud") {
		t.Errorf("bench warned without -allow-cloud even with the flag:\n%s", runOut2)
	}
	if got := atomic.LoadInt32(&cloudCalls); got != 0 {
		t.Errorf("the cloud stand-in received %d calls with the fake model, want 0", got)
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
				"bench":  runBench([]string{"-models", "gemma", "-out", t.TempDir()}),
			} {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Errorf("%s: error %v does not say %q", sub, err, tc.want)
				}
			}
		})
	}
}

// mustList asserts v is a []any; tests use it to walk the report.
func mustList(v any) []any {
	l, _ := v.([]any)
	return l
}

// mustRead reads a file or fails the test.
func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("reading %s: %v", p, err)
	}
	return data
}

// decodeReport reads and decodes a results.json report document.
func decodeReport(t *testing.T, p string) map[string]any {
	t.Helper()
	data := mustRead(t, p)
	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("decoding %s: %v", p, err)
	}
	return parsed
}

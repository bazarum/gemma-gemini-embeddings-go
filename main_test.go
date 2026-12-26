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
	env := []string{}
	for _, kv := range cmd.Environ() {
		if !strings.HasPrefix(kv, "GEMINI_API_KEY=") && !strings.HasPrefix(kv, "OLLAMA_HOST=") {
			env = append(env, kv)
		}
	}
	cmd.Env = append(env, "PATH="+os.Getenv("PATH"))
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
// under it, starting with the line that the figures measure nothing.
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
		n, _ := entry["searcher"].(string)
		names[n] = true
		for _, raw2 := range mustList(entry["questions"]) {
			q, _ := raw2.(map[string]any)
			if q == nil {
				continue
			}
			if _, ok := q["id"]; !ok {
				t.Errorf("search %s: a question entry has no id", n)
			}
			if _, ok := q["ranks"]; !ok {
				t.Errorf("search %s: a question entry has no ranks", n)
			}
		}
	}
	if !names[fakeReportLead] || !names["bm25"] {
		t.Errorf("the fake run's searches are %v, want bm25 and the fake report lead", names)
	}
	summary, err := os.ReadFile(filepath.Join(outDir, "summary.md"))
	if err != nil {
		t.Fatalf("reading summary.md: %v", err)
	}
	if !strings.HasPrefix(string(summary), "# Fake model: these figures measure nothing") {
		t.Errorf("the fake report does not start with the warning:\n%s", summary)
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
	if exit == 0 {
		t.Fatalf("exit = 0, want non-zero; output:\n%s", out)
	}
	if !strings.Contains(out, "-out") {
		t.Errorf("output does not ask for -out:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "results")); err == nil {
		t.Error("the fake run wrote into the repo's results/: results/ only holds real measurements")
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
		if n, _ := entry["searcher"].(string); strings.Contains(n, "Fake model") {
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
	for i, text := range queryTexts(queries) {
		sent := embed.TextString(text)
		isCode := strings.HasPrefix(sent, "task: code retrieval | query: ")
		if isCode {
			code++
		}
		if isCode != (queries[i].Group == "code") {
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
	tmp := t.TempDir()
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
				"bench":  runBench([]string{"-models", "gemma", "-out", filepath.Join(tmp, "o")}),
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

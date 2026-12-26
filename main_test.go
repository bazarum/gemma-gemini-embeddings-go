package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"gemma-gemini-embeddings-go/internal/embed"
)

// All tests in this file use the fake embedder and httptest only: no
// network, no Ollama and no credentials (docs/specs/01-scope.md).

// builtDemo compiles the program once for every test that runs it.
var builtDemo = sync.OnceValues(func() ([]byte, error) {
	dir, err := os.MkdirTemp("", "demo")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	bin := filepath.Join(dir, "demo")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		return nil, fmt.Errorf("go build: %w\n%s", err, out)
	}
	return os.ReadFile(bin)
})

// newModuleWithMain puts the program and a copy of testdata/ in a new
// temporary directory.
func newModuleWithMain(t *testing.T) string {
	t.Helper()
	bin, err := builtDemo()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "demo"), bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(dir, "testdata"), os.DirFS("testdata")); err != nil {
		t.Fatal(err)
	}
	return dir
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
		text := q.Embed()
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
	workDir(t) // the cache of a real measurement would answer instead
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

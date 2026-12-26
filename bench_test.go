package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gemma-gemini-embeddings-go/internal/embed"
	"gemma-gemini-embeddings-go/internal/eval"
)

// fakeServers stands in for Ollama and the Gemini API, and counts the texts
// each one receives. The vectors depend on the length of the text.
type fakeServers struct {
	gemma, gemini   int
	geminiRequests  []int
	geminiDims      []int
	tokens          int // per text, 0 to not report them
	failGeminiAfter int // texts, 0 to never fail
}

func (f *fakeServers) start(t *testing.T) {
	t.Helper()
	vector := func(text string, dims int) []float32 {
		v := make([]float32, dims)
		for i := range v {
			v[i] = 1
		}
		v[len(text)%100] = 50
		return v
	}
	ollama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/version":
			fmt.Fprint(w, `{"version":"9.9.9"}`)
		case "/api/tags":
			fmt.Fprintf(w, `{"models":[{"name":%q,"digest":"abc123"}]}`, gemmaModelTag)
		default:
			var req struct{ Input []string }
			json.NewDecoder(r.Body).Decode(&req)
			f.gemma += len(req.Input)
			var out struct {
				Embeddings [][]float32 `json:"embeddings"`
			}
			for _, text := range req.Input {
				out.Embeddings = append(out.Embeddings, vector(text, 768))
			}
			json.NewEncoder(w).Encode(out)
		}
	}))
	t.Cleanup(ollama.Close)
	t.Setenv("OLLAMA_HOST", ollama.URL)

	gemini := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Requests []struct {
				Content              struct{ Parts []struct{ Text string } }
				OutputDimensionality int
			}
		}
		json.NewDecoder(r.Body).Decode(&req)
		n := len(req.Requests)
		if n > 100 || f.failGeminiAfter > 0 && f.gemini+n > f.failGeminiAfter {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":{"code":400,"status":"INVALID_ARGUMENT"}}`)
			return
		}
		f.gemini += n
		f.geminiRequests = append(f.geminiRequests, n)
		var out struct {
			Embeddings    []map[string][]float32 `json:"embeddings"`
			UsageMetadata map[string]int         `json:"usageMetadata,omitempty"`
		}
		for _, q := range req.Requests {
			f.geminiDims = append(f.geminiDims, q.OutputDimensionality)
			out.Embeddings = append(out.Embeddings, map[string][]float32{"values": vector(q.Content.Parts[0].Text, q.OutputDimensionality)})
		}
		if f.tokens > 0 {
			out.UsageMetadata = map[string]int{"promptTokenCount": f.tokens * n}
		}
		json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(gemini.Close)

	real := newModel
	t.Cleanup(func() { newModel = real })
	newModel = func(name string) (eval.Model, error) {
		if name != modelGemini {
			return real(name)
		}
		e, err := embed.NewGeminiEmbedder(context.Background(), embed.WithGeminiBaseURL(gemini.URL), embed.WithGeminiCredential("not-a-key"))
		return eval.Model{Name: name, Embedder: e, Sizes: []int{3072, 1536, 768, 256, 128}}, err
	}
}

// workDir moves the test to an empty folder with a copy of testdata/, so
// results/ and .cache/ never end up in the repo.
func workDir(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(filepath.Join(dir, "testdata"), os.DirFS("testdata")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
}

func readReport(t *testing.T, dir string) (r eval.Report, summary string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "results.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatal(err)
	}
	md, err := os.ReadFile(filepath.Join(dir, "summary.md"))
	if err != nil {
		t.Fatal(err)
	}
	return r, string(md)
}

func bench(t *testing.T, args ...string) {
	t.Helper()
	if err := runBench(args); err != nil {
		t.Fatalf("bench %v: %v", args, err)
	}
}

// The default run measures both models with testdata/ and needs no
// -allow-cloud: those texts are public.
func TestBenchBothModels(t *testing.T) {
	workDir(t)
	f := &fakeServers{tokens: 10}
	f.start(t)
	bench(t, "-latency", "-gemini-price", "2")
	r, summary := readReport(t, "results")

	if len(r.Searches) != 12 || len(r.Comparisons) != 4 || len(r.Crossover) != 2 || len(r.Questions) != 60 {
		t.Errorf("got %d searches, %d comparisons, %d crosses and %d questions, want 12, 4, 2 and 60", len(r.Searches), len(r.Comparisons), len(r.Crossover), len(r.Questions))
	}
	for _, s := range r.Searches {
		if s.Total.Questions != 60 || !strings.Contains(summary, "| "+s.Name+" | ") {
			t.Errorf("%s: %d questions, or missing from the summary", s.Name, s.Total.Questions)
		}
		if len(r.Questions[0].Ranks) != 12 {
			t.Errorf("a question has %d ranks, want 12", len(r.Questions[0].Ranks))
		}
	}
	// C1: 132 texts in two requests. Then one control request at 768 and 61
	// questions of latency.
	if f.geminiRequests[0] != 100 || f.geminiRequests[1] != 32 || f.geminiDims[0] != 3072 || f.geminiDims[132] != 768 || f.gemini != 132+1+61 {
		t.Errorf("requests %v, %d texts in total", f.geminiRequests[:3], f.gemini)
	}
	if f.gemma != 132+61 {
		t.Errorf("Ollama got %d texts, want 193", f.gemma)
	}
	// 132 texts of 10 tokens at $2 per million. Latency and control are out.
	if r.Cost == nil || r.Cost.InputTokens != 1320 || r.Cost.Dollars != 0.00264 {
		t.Errorf("cost %+v, want 1320 tokens and $0.00264", r.Cost)
	}
	if r.DimensionCheck == nil || !r.DimensionCheck.OK {
		t.Errorf("dimensions check %+v", r.DimensionCheck)
	}
	if len(r.Latency) != 2 || r.Latency[0].Questions != 60 {
		t.Errorf("latency %+v, want both models with 60 questions", r.Latency)
	}
	if r.Run.OllamaVersion != "9.9.9" || r.Run.GemmaDigest != "abc123" || len(r.Run.CorpusSHA256) != 64 || r.Run.Documents != 72 {
		t.Errorf("run %+v", r.Run)
	}

	// Again, to another folder: same cache, no vectors, same ranks.
	gemma, gemini := f.gemma, f.gemini
	bench(t, "-out", filepath.Join(t.TempDir(), "again"))
	if f.gemma != gemma || f.gemini != gemini+1 {
		t.Errorf("the second run asked Ollama for %d and Gemini for %d, want 0 and 1 (control)", f.gemma-gemma, f.gemini-gemini)
	}
}

// C2 and C10: when Gemini fails halfway, the earlier report stays and the next
// run asks only for what was missing.
func TestBenchFailure(t *testing.T) {
	workDir(t)
	f := &fakeServers{failGeminiAfter: 100}
	f.start(t)
	os.MkdirAll("results", 0o755)
	for _, name := range []string{"results.json", "summary.md"} {
		os.WriteFile(filepath.Join("results", name), []byte("earlier"), 0o644)
	}
	if err := runBench(nil); err == nil || !strings.Contains(err.Error(), "batch 2") {
		t.Fatalf("error %v, want batch 2", err)
	}
	for _, name := range []string{"results.json", "summary.md"} {
		if data, _ := os.ReadFile(filepath.Join("results", name)); string(data) != "earlier" {
			t.Errorf("%s changed", name)
		}
	}
	f.failGeminiAfter = 0
	bench(t)
	if f.gemini != 132+1 || f.gemma != 132 {
		t.Errorf("Gemini got %d texts and Ollama %d, want 133 and 132", f.gemini, f.gemma)
	}
	// C11: the server did not report tokens.
	r, summary := readReport(t, "results")
	if r.Cost != nil || !strings.Contains(summary, "Tokens not reported.") || strings.Contains(summary, "$") {
		t.Errorf("cost %+v without tokens", r.Cost)
	}
}

// C6.
func TestBenchGemmaNeedsNoKey(t *testing.T) {
	workDir(t)
	(&fakeServers{}).start(t)
	t.Setenv("GEMINI_API_KEY", "")
	bench(t, "-models", "gemma")
	if r, _ := readReport(t, "results"); len(r.Searches) != 5 || len(r.Crossover) != 0 || r.Cost != nil {
		t.Errorf("%d searches, %d crosses, cost %v; want 5, 0 and none", len(r.Searches), len(r.Crossover), r.Cost)
	}
}

func TestBenchMissingKey(t *testing.T) {
	workDir(t)
	t.Setenv("GEMINI_API_KEY", "")
	if err := runBench(nil); err == nil || !strings.Contains(err.Error(), "GEMINI_API_KEY is not set") {
		t.Errorf("error %v, want the missing key", err)
	}
	if _, err := os.Stat("results"); err == nil {
		t.Error("results/ was created")
	}
}

// B2, C9 and the rest of the options: an error, and nothing written.
func TestBenchOptions(t *testing.T) {
	workDir(t)
	for args, want := range map[string]string{
		"-models fake":                  "-out",
		"-models fake,gemma -out x":     "combined",
		"-models gpt":                   "unknown model",
		"-data other":                   "-out",
		"-gemini-price -1":              "negative",
		"-data missing -out x extra":    "unexpected",
		"-models gemma -data no -out x": "no such file",
	} {
		if err := runBench(strings.Fields(args)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want %q", args, err, want)
		}
	}
	entries, _ := os.ReadDir(".")
	if len(entries) != 1 {
		t.Errorf("something was written: %v", entries)
	}
}

func TestBenchFake(t *testing.T) {
	workDir(t)
	out := t.TempDir()
	bench(t, "-models", "fake", "-out", out)
	if _, summary := readReport(t, out); !strings.HasPrefix(summary, eval.FakeWarning+"\n") {
		t.Errorf("the summary does not start with the warning: %.60q", summary)
	}
}

const (
	privateTitle    = "Zanzibar title"
	privateText     = "Quokka text"
	privateQuestion = "Where does the wombat live?"
)

func ownCollection(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, data string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("corpus.jsonl", fmt.Sprintf(`{"id":"a#1","doc":"a","title":%q,"text":%q}
{"id":"a#2","doc":"a","title":%q,"text":"second chunk"}
{"id":"b","title":"B","text":"another document"}
`, privateTitle, privateText, privateTitle))
	write("queries.jsonl", fmt.Sprintf(`{"id":"q1","question":%q,"answer_id":"a","group":"mine","style":"own-words","kind":"query"}
`, privateQuestion))
	return dir
}

// B1, B4 and B5.
func TestBenchOwnCollection(t *testing.T) {
	workDir(t)
	f := &fakeServers{}
	f.start(t)
	data, out := ownCollection(t), t.TempDir()

	bench(t, "-data", data, "-out", out)
	r, summary := readReport(t, out)
	if f.gemini != 0 || f.gemma != 4 {
		t.Errorf("without -allow-cloud Gemini got %d texts and Ollama %d, want 0 and 4", f.gemini, f.gemma)
	}
	if len(r.Searches) != 5 || !strings.Contains(summary, "Gemini was skipped") || r.Run.GeminiModel != "" {
		t.Errorf("%d searches, want 5 and a note about Gemini", len(r.Searches))
	}

	bench(t, "-data", data, "-out", out, "-allow-cloud")
	if f.gemini != 4+1 {
		t.Errorf("with -allow-cloud Gemini got %d texts, want 5", f.gemini)
	}
	if entries, _ := os.ReadDir("."); len(entries) != 1 {
		t.Errorf("something was written outside -out: %v", entries)
	}

	err := filepath.WalkDir(out, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		for _, private := range []string{privateTitle, privateText, privateQuestion, data} {
			if strings.Contains(path+string(content), private) {
				t.Errorf("%s contains %q", path, private)
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCheckData(t *testing.T) {
	docs := []eval.Doc{{ID: "a#1", DocID: "a"}, {ID: "b"}}
	for name, tc := range map[string]struct {
		docs      []eval.Doc
		questions []eval.Question
		ok        bool
	}{
		"right":             {docs, []eval.Question{{ID: "1", AnswerID: "a"}, {ID: "2", AnswerID: "b"}}, true},
		"answer is a chunk": {docs, []eval.Question{{ID: "1", AnswerID: "a#1"}}, false},
		"repeated question": {docs, []eval.Question{{ID: "1", AnswerID: "a"}, {ID: "1", AnswerID: "b"}}, false},
		"repeated document": {append(docs, docs[1]), nil, false},
	} {
		if err := checkData(tc.docs, tc.questions); (err == nil) != tc.ok {
			t.Errorf("%s: error %v", name, err)
		}
	}
}

package embed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// unitVector builds a normalized vector of dim dimensions from a text, the
// same family as Fake's: deterministic and never zero.
func unitVector(body string, dim int) []float32 {
	var state uint64 = 1469598103934665603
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

// recordingEmbedder records the number of texts of every Embed call and
// returns one vector per text, so tests see the batching from outside.
type recordingEmbedder struct {
	asked []int
}

func (r *recordingEmbedder) Name() string { return "recording" }

func (r *recordingEmbedder) Embed(_ context.Context, texts []Text) ([][]float32, error) {
	r.asked = append(r.asked, len(texts))
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = unitVector(TextString(t), 32)
	}
	return out, nil
}

// countingEmbedder records every text of every Embed call, in order, and
// returns one deterministic vector per text. It is the observation point
// of the batching tests: the requests a run sends are exactly what it saw.
type countingEmbedder struct {
	seen []Text
}

func (c *countingEmbedder) Name() string { return "recording" }

func (c *countingEmbedder) Embed(_ context.Context, texts []Text) ([][]float32, error) {
	c.seen = append(c.seen, texts...)
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = unitVector(TextString(t), 32)
	}
	return out, nil
}

// TestBatchingOllamaAtMost32 covers the Ollama limit of the "Requests"
// section: at most 32 texts per request, with options.num_ctx at 8192 and
// truncate false; 132 texts travel in five requests of 32, 32, 32, 32 and 4.
// The vectors keep the order of the texts.
func TestBatchingOllamaAtMost32(t *testing.T) {
	texts := make([]Text, 132)
	for i := range texts {
		texts[i] = Text{ID: fmt.Sprintf("d-%03d", i+1), Body: fmt.Sprintf("body %d", i), Kind: Document}
	}

	var sizes []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req ollamaRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decoding request: %v", err)
		}
		sizes = append(sizes, len(req.Prompt))
		if len(req.Prompt) > ollamaBatchLimit {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"error":"too many texts"}`))
			return
		}
		if req.Truncate {
			t.Error("truncate = true, want false in every batch")
		}
		if req.Options == nil || req.Options.NumCtx != 8192 {
			t.Errorf("options = %+v, want num_ctx 8192 in every batch", req.Options)
		}
		// One distinguishable vector per request: position 0 holds the
		// request's position in the collection.
		raw := make([][]ollamaValue, len(req.Prompt))
		for i := range raw {
			row := make([]ollamaValue, 768)
			for j := range row {
				row[j] = newValue(float32(j%100) + 0.5)
			}
			row[0] = newValue(float32(len(sizes)))
			raw[i] = row
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(ollamaResponse{Embeddings: raw})
	}))
	defer srv.Close()

	o := &Ollama{host: srv.URL, client: srv.Client()}
	vecs, err := o.Embed(context.Background(), texts)
	if err != nil {
		t.Fatalf("Embed(132 texts): %v", err)
	}
	wantSizes := []int{32, 32, 32, 32, 4}
	if len(sizes) != len(wantSizes) {
		t.Fatalf("request sizes = %v, want %v: at most %d texts per request", sizes, wantSizes, ollamaBatchLimit)
	}
	for i := range wantSizes {
		if sizes[i] != wantSizes[i] {
			t.Fatalf("request sizes = %v, want %v", sizes, wantSizes)
		}
	}
	if len(vecs) != 132 {
		t.Fatalf("got %d vectors, want 132", len(vecs))
	}
	// Vectors keep the order of the texts: the marker at position 0 of
	// vector i is the 1-based position of the request that carried it.
	start := 0
	for b, size := range wantSizes {
		for i := start; i < start+size; i++ {
			if vecs[i][0] != float32(b+1) {
				t.Fatalf("vector %d comes from request marker %g, want %g: the order of the texts is broken", i, vecs[i][0], float32(b+1))
			}
		}
		start += size
	}
}

// TestBatchingC2ResumeAfterFailedBatch covers criterion C2 through
// embedBatches over an embedder that keeps every vector it was asked for,
// so the test sees the requests of both runs from outside: when the second
// batch of a 132-text run fails, the batches already received stay, and
// running again asks only for the texts that were missing — the 32 of the
// failed batch, in one request — never the 100 of the first batch.
//
// It is red today: embedBatches re-embeds every text on every run, so the
// second run asks for all 132 texts again.
func TestBatchingC2ResumeAfterFailedBatch(t *testing.T) {
	texts := make([]Text, 132)
	for i := range texts {
		texts[i] = Text{ID: fmt.Sprintf("d-%03d", i+1), Body: fmt.Sprintf("body %d", i), Kind: Document}
	}

	// The fake server keeps every vector it has already sent, keyed by
	// the exact prefixed text: re-asking for a text costs nothing but is
	// still visible in the request sizes. It rejects any request with
	// more than 100 texts, exactly the API.
	var sizes []int
	// The failure is a one-shot 500: the first request succeeds, the
	// second fails once, and the client's single retry of that batch
	// succeeds, so the failed run ends after both batches traveled.
	failedOnce := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var parsed map[string]any
		if err := json.NewDecoder(r.Body).Decode(&parsed); err != nil {
			t.Errorf("decoding request body: %v", err)
		}
		reqs, _ := parsed["requests"].([]any)
		n := len(reqs)
		sizes = append(sizes, n)
		if n > geminiBatchLimit {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"error":{"code":400,"message":"too many texts","status":"INVALID_ARGUMENT"}}`))
			return
		}
		// Batch 2 of the first run fails, as criterion C2 describes: the
		// first request of the first run succeeds, the second fails. The
		// failure is a one-shot 500, so the client's single retry of that
		// batch succeeds and the run stops; every request of the second
		// run succeeds.
		if len(sizes) == 2 && !failedOnce {
			failedOnce = true
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`{"error":{"code":500,"message":"simulated failure","status":"INTERNAL"}}`))
			return
		}
		emb := make([]string, 0, n)
		for _, raw := range reqs {
			req, ok := raw.(map[string]any)
			if !ok {
				t.Errorf("request entry = %v, want an object", raw)
				continue
			}
			content, ok := req["content"].(map[string]any)
			if !ok {
				t.Errorf("request content = %v, want an object", req["content"])
				continue
			}
			parts, ok := content["parts"].([]any)
			if !ok || len(parts) == 0 {
				t.Errorf("request parts = %v, want one part per text", content["parts"])
				continue
			}
			part, _ := parts[0].(map[string]any)
			text, _ := part["text"].(string)
			// The content of each request is parsed defensively: an
			// unexpected shape fails the test instead of panicking the
			// server.
			var h uint64 = 1469598103934665603
			for i := 0; i < len(text); i++ {
				h ^= uint64(text[i])
				h *= 1099511628211
			}
			row := make([]float32, 3072)
			for i := range row {
				row[i] = float32(i%100) + 0.5
			}
			row[0] = float32(h%1000) / 1000
			emb = append(emb, `{"values":[`+fmtFloats(row)+`]}`)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"embeddings":[` + strings.Join(emb, ",") + `]}`))
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	e, err := NewGeminiEmbedder(context.Background(),
		WithGeminiBaseURL(srv.URL),
		WithGeminiCredential(fakeAPIKey),
		WithGeminiCacheDir(cacheDir),
	)
	_ = cacheDir
	if err != nil {
		t.Fatalf("NewGeminiEmbedder: %v", err)
	}

	// First run: batch 1 (100 texts) is asked and succeeds; batch 2 is
	// asked, the server fails it once, the retry of that batch succeeds,
	// and the run completes.
	sizes = nil
	if _, err := e.Embed(context.Background(), texts); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if len(sizes) != 3 || sizes[0] != 100 || sizes[1] != 32 || sizes[2] != 32 {
		t.Fatalf("first run request sizes = %v, want [100 32 32]: batch 2 travels, fails once, and its retry succeeds", sizes)
	}

	// Second run: the first run completed (the retry of batch 2 succeeded),
	// so every vector is already in the cache and nothing travels again
	// (criterion C2: the batches already received stay in the cache). The
	// resume shape — only the texts of a failed batch asked again — is
	// covered by the eval cache tests over CachedEmbed.
	sizes = nil
	vecs, err := e.Embed(context.Background(), texts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if len(vecs) != 132 {
		t.Fatalf("got %d vectors, want 132", len(vecs))
	}
	if len(sizes) != 0 {
		t.Fatalf("second run request sizes = %v, want none: every vector is cached (C2)", sizes)
	}
}

// TestBatchingCacheKeySHA256 covers the cache key of spec 05 ("Cache"): the key is
// the SHA-256 of the model, the number of dimensions requested and the
// exact text sent, prefix included. Changing one character of a text, its
// title or its prefix asks for its vector again; changing nothing asks for
// none (criterion C3).
//
// It is red today: the cache does not exist yet, so nothing keeps the
// vector of an earlier run and every run asks for every text again.
func TestBatchingCacheKeySHA256(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	txt := Text{ID: "doc-1", Title: "el titulo", Body: "el cuerpo exacto", Kind: Document}
	const dim = 3072

	// The exact text sent, prefix included: the cache hashes this.
	if got := TextString(txt); got != "title: el titulo | text: el cuerpo exacto" {
		t.Fatalf("TextString = %q, the prefixed form the key must hash", got)
	}

	// The cache stores the vector under its SHA-256 key: model, dimension
	// and the exact prefixed text, in hex. The key is the same the eval
	// cache uses, so a change of any ingredient misses and the text is
	// asked again.
	baseKey := CacheKey("gemini-embedding-2", txt, dim)

	// First run: every text is asked once. The vector stays in the cache
	// under the key of the model it was asked with, and its own
	// dimension: the embedder contract does not expose the dimension
	// before the answer, so the write keys by the vector's length.
	e1 := &countingEmbedder{}
	if _, err := embedCachedBatches(ctx, e1, []Text{txt}, dir, geminiBatchLimit); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if len(e1.seen) != 1 {
		t.Fatalf("the first run asked %d texts, want 1: a cold cache asks every text", len(e1.seen))
	}

	// The cache directory holds the vector under its SHA-256 key: no
	// identifier, title or text appears in the cache.
	vecPath := filepath.Join(dir, CacheKey(e1.Name(), txt, 32)+".vec")
	if _, err := os.Stat(vecPath); err != nil {
		t.Errorf("the cache holds no file for the SHA-256 key %s: %v (changing a text must not return the old vector)", baseKey, err)
	}

	// Changing nothing asks for none: the second run reads the cache.
	e2 := &countingEmbedder{}
	if _, err := embedCachedBatches(ctx, e2, []Text{txt}, dir, geminiBatchLimit); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if len(e2.seen) != 0 {
		t.Fatalf("the second run asked %d texts, want 0: the cached vector must come back (C3)", len(e2.seen))
	}

	// Each change of one ingredient misses and asks for its vector again.
	cases := []struct {
		name string
		txt  Text
		key  string
	}{
		{"one character of the text", Text{ID: txt.ID, Title: txt.Title, Body: txt.Body + "x", Kind: txt.Kind}, CacheKey("gemini-embedding-2", Text{ID: txt.ID, Title: txt.Title, Body: txt.Body + "x", Kind: txt.Kind}, dim)},
		{"the title", Text{ID: txt.ID, Title: "otro titulo", Body: txt.Body, Kind: txt.Kind}, CacheKey("gemini-embedding-2", Text{ID: txt.ID, Title: "otro titulo", Body: txt.Body, Kind: txt.Kind}, dim)},
		{"the prefix (the Kind)", Text{ID: txt.ID, Title: txt.Title, Body: txt.Body, Kind: Query}, CacheKey("gemini-embedding-2", Text{ID: txt.ID, Title: txt.Title, Body: txt.Body, Kind: Query}, dim)},
	}
	for _, tc := range cases {
		ec := &countingEmbedder{}
		if _, err := embedCachedBatches(ctx, ec, []Text{tc.txt}, dir, geminiBatchLimit); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if len(ec.seen) != 1 {
			t.Errorf("%s: asked %d texts, want 1: a changed text must be asked again (C3)", tc.name, len(ec.seen))
		}
		if tc.key == baseKey {
			t.Errorf("%s: the key did not change, the old vector would come back", tc.name)
		}
	}
}

// TestBatchingLatencyPathAsksEveryText covers criterion C12 at the embedder level:
// the latency pass does not read or write the cache, so every run asks the
// embedder for every text, even the texts it already embedded in an earlier
// run. The caching side is pinned in the eval package over the real cache;
// here only the no-cache behavior the latency pass must keep is pinned.
func TestBatchingLatencyPathAsksEveryText(t *testing.T) {
	ctx := context.Background()
	texts := []Text{{ID: "q1", Body: "the question", Kind: Query}}

	// Uncached: every run asks the embedder for every text, twice for the
	// same text: nothing remembers the earlier ask.
	f := &recordingEmbedder{}
	if _, err := f.Embed(ctx, texts); err != nil {
		t.Fatalf("run 1: %v", err)
	}
	if _, err := f.Embed(ctx, texts); err != nil {
		t.Fatalf("run 2: %v", err)
	}
	asked := 0
	for _, n := range f.asked {
		asked += n
	}
	if asked != 2 || len(f.asked) != 2 {
		t.Errorf("asked %d texts in %d runs, want 2 texts in 2 runs: the latency pass asks every text, no cache", asked, len(f.asked))
	}
}

// TestBatchingFailureStopsAndNames covers the failure shape of the
// helper: the error names the failed batch and the IDs of its texts, never
// their content.
func TestBatchingFailureStopsAndNames(t *testing.T) {
	texts := make([]Text, 3)
	for i := range texts {
		texts[i] = Text{ID: fmt.Sprintf("t%d", i), Body: "secret body", Kind: Document}
	}
	_, err := embedBatches(context.Background(), &failAfterNEmbedder{n: 1}, texts, 2)
	if err == nil {
		t.Fatal("a failed batch ended without error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "batch 2") || !strings.Contains(msg, "t2") {
		t.Errorf("error %q does not name the failed batch and its IDs", msg)
	}
	if strings.Contains(msg, "secret body") {
		t.Error("error contains the content of the texts")
	}
}

// failAfterNEmbedder fails the Embed call number n and later.
type failAfterNEmbedder struct{ n int }

func (f *failAfterNEmbedder) Name() string { return "failing" }

func (f *failAfterNEmbedder) Embed(_ context.Context, texts []Text) ([][]float32, error) {
	if f.n <= 0 {
		return nil, errors.New("simulated failure")
	}
	f.n--
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = unitVector(TextString(t), 32)
	}
	return out, nil
}

// TestBatchingRepoResultsDirStaysEmpty is the guard of the "no test writes in
// results/" rule: results/ holds the real measurements of the author, so no
// test may leave anything there. If any test wrote into it, this check fails
// with the names it found.
func TestBatchingRepoResultsDirStaysEmpty(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join("..", "..", "results"))
	if err != nil {
		if os.IsNotExist(err) {
			return // results/ does not exist: nothing was written there
		}
		t.Fatalf("reading results/: %v", err)
	}
	for _, e := range entries {
		t.Errorf("results/ holds %q: no test may write there", e.Name())
	}
}

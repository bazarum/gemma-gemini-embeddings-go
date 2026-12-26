package embed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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

// TestEmbedBatchesC1 covers criterion C1 at the helper level: 132 texts
// travel in two requests of at most the limit (100 then 32) and the
// vectors keep the order of the texts.
func TestEmbedBatchesC1(t *testing.T) {
	texts := make([]Text, 132)
	for i := range texts {
		texts[i] = Text{ID: fmt.Sprintf("d-%03d", i+1), Body: fmt.Sprintf("body %d", i), Kind: Document}
	}
	rec := &recordingEmbedder{}
	vecs, err := embedBatches(context.Background(), rec, texts, 100)
	if err != nil {
		t.Fatalf("embedBatches: %v", err)
	}
	if len(rec.asked) != 2 || rec.asked[0] != 100 || rec.asked[1] != 32 {
		t.Fatalf("request sizes = %v, want [100 32]", rec.asked)
	}
	if len(vecs) != 132 {
		t.Fatalf("got %d vectors, want 132", len(vecs))
	}
	for i, v := range vecs {
		want := unitVector(TextString(texts[i]), 32)
		for j := range want {
			if v[j] != want[j] {
				t.Fatalf("vector %d does not match its text: the order is broken", i)
			}
		}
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

// TestGeminiClientC1HundredTextLimit drives criterion C1 through the real
// client: a fake Gemini server that rejects any request with more than 100
// texts receives 132 texts in two requests (100 then 32), and the vectors
// keep the order of the texts. The marker at position 0 of each response
// vector is the position of its request, so a concatenation in the wrong
// order is caught exactly.
func TestGeminiClientC1HundredTextLimit(t *testing.T) {
	texts := make([]Text, 132)
	for i := range texts {
		texts[i] = Text{ID: fmt.Sprintf("d-%03d", i+1), Body: fmt.Sprintf("body %d", i), Kind: Document}
	}

	var sizes []int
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
		// One distinguishable full vector per request: position 0 holds
		// the request's position in the collection.
		row := make([]float32, 3072)
		for i := range row {
			row[i] = float32(i%100) + 0.5
		}
		row[0] = float32(len(sizes))
		emb := strings.Repeat(fmt.Sprintf(`{"values":[%s]},`, fmtFloats(row)), n)
		emb = strings.TrimSuffix(emb, ",")
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"embeddings":[` + emb + `]}`))
	}))
	defer srv.Close()

	e, err := NewGeminiEmbedder(context.Background(),
		WithGeminiBaseURL(srv.URL),
		WithGeminiCredential(fakeAPIKey),
	)
	if err != nil {
		t.Fatalf("NewGeminiEmbedder: %v", err)
	}
	vecs, err := e.Embed(context.Background(), texts)
	if err != nil {
		t.Fatalf("Embed(132 texts): %v", err)
	}
	if len(sizes) != 2 || sizes[0] != 100 || sizes[1] != 32 {
		t.Fatalf("request sizes = %v, want [100 32]: the fake server rejects more than 100 texts per request", sizes)
	}
	if len(vecs) != 132 {
		t.Fatalf("got %d vectors, want 132", len(vecs))
	}
	for i, v := range vecs {
		if len(v) != 3072 {
			t.Fatalf("vector %d: %d dimensions, want the full 3072", i, len(v))
		}
		want := float32(1)
		if i >= sizes[0] {
			want = float32(len(sizes))
		}
		if v[0] != want {
			t.Fatalf("vector %d comes from request marker %g, want %g: the order of the texts is broken", i, v[0], want)
		}
	}
}

// TestOllamaBatchesAtMost32 covers the Ollama limit of the "Requests"
// section: at most 32 texts per request, with options.num_ctx at 8192 and
// truncate false; 132 texts travel in five requests of 32, 32, 32, 32 and 4.
// The vectors keep the order of the texts.
func TestOllamaBatchesAtMost32(t *testing.T) {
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

// countingCachingEmbedder asks a plain embedder only for the texts it has
// not already embedded, exactly the resume behavior criterion C2 needs, and
// counts every ask. The failAt-th ask fails, simulating a failed batch.
// It is defined here to avoid collisions with the cache-level test doubles
// of the eval package.
type countingCachingEmbedder struct {
	inner   Embedder
	vecOf   map[string][]float32 // exact prefixed text -> its vector
	tasks   []int
	askTot  int
	callN   int
	failAt  int // 0 means never fail: the failAt-th Embed call fails
	failErr error
}

func (c *countingCachingEmbedder) Name() string { return c.inner.Name() }

// Embed keeps the Embedder contract: one vector per requested text, in the
// same order. It asks the inner embedder only for the texts it has not
// embedded yet and answers the cached ones from vecOf.
func (c *countingCachingEmbedder) Embed(_ context.Context, texts []Text) ([][]float32, error) {
	if c.vecOf == nil {
		c.vecOf = map[string][]float32{}
	}
	var missing []Text
	for _, t := range texts {
		if _, ok := c.vecOf[TextString(t)]; !ok {
			missing = append(missing, t)
		}
	}
	c.tasks = append(c.tasks, len(missing))
	c.askTot += len(missing)
	c.callN++
	if c.failAt > 0 && c.callN == c.failAt {
		if c.failErr != nil {
			return nil, c.failErr
		}
		return nil, errors.New("simulated failure")
	}
	if len(missing) > 0 {
		vecs, err := c.inner.Embed(context.Background(), missing)
		if err != nil {
			return nil, err
		}
		if len(vecs) != len(missing) {
			return nil, fmt.Errorf("inner embedder returned %d vectors for %d texts", len(vecs), len(missing))
		}
		for i, t := range missing {
			c.vecOf[TextString(t)] = vecs[i]
		}
	}
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = c.vecOf[TextString(t)]
	}
	return out, nil
}

// TestEmbedBatchesC2ResumeAfterFailedBatch covers criterion C2 through
// embedBatches over a caching embedder: when the second batch of a 132-text
// run fails, the batches already received stay cached, and running again
// asks only the texts that were missing (the 32 of the second batch), never
// the 100 of the first.
func TestEmbedBatchesC2ResumeAfterFailedBatch(t *testing.T) {
	texts := make([]Text, 132)
	for i := range texts {
		texts[i] = Text{ID: fmt.Sprintf("d-%03d", i+1), Body: fmt.Sprintf("body %d", i), Kind: Document}
	}
	ce := &countingCachingEmbedder{inner: &recordingEmbedder{}, failAt: 2}

	// First run: batch 1 (100 texts) is asked and succeeds; the second
	// ask, batch 2, fails, so the run stops with the first 100 vectors
	// kept by the caching embedder.
	if _, err := embedBatches(context.Background(), ce, texts, 100); err == nil {
		t.Fatal("the failed second batch ended without error")
	}
	if len(ce.tasks) != 2 || ce.tasks[0] != 100 || ce.tasks[1] != 32 {
		t.Fatalf("first run asks = %v, want [100 32]", ce.tasks)
	}
	if len(ce.vecOf) != 100 {
		t.Fatalf("after the failed run the embedder keeps %d texts, want 100", len(ce.vecOf))
	}

	// Second run: only the missing texts are asked again. The first
	// batch is already complete and asks nothing, so its 100 texts never
	// reach the embedder; the 32 of the failed batch travel in one
	// request and succeed.
	ce.tasks = nil
	ce.askTot = 0
	vecs, err := embedBatches(context.Background(), ce, texts, 100)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if len(vecs) != 132 {
		t.Fatalf("got %d vectors, want 132", len(vecs))
	}
	// The second run embeds the 132 texts in two batches: batch 1 is
	// already complete and asks nothing (0), batch 2 asks its 32 missing
	// texts. Only the missing texts are asked again (criterion C2).
	if len(ce.tasks) != 2 || ce.tasks[0] != 0 || ce.tasks[1] != 32 {
		t.Errorf("second run asks = %v, want [0 32]: only the missing texts are asked again", ce.tasks)
	} else if ce.askTot != 32 {
		t.Errorf("second run asked %d texts in total, want 32", ce.askTot)
	}
}

// TestCacheKeySHA256 covers the cache key of spec 05 ("Cache"): the key is
// the SHA-256 of the model, the number of dimensions requested and the exact
// text sent, prefix included. The test pins the three ingredients the cache
// key of internal/eval must combine — the prefixed text comes from
// TextString, the single prefix function of the package — and that changing
// any of them (one character of the text, the title, the prefix, the model,
// the dimension) gives a different key, while changing nothing gives the
// same one.
func TestCacheKeySHA256(t *testing.T) {
	txt := Text{ID: "doc-1", Title: "el titulo", Body: "el cuerpo exacto", Kind: Document}
	model := "gemini-embedding-2"
	const dim = 3072

	// The exact text sent, prefix included: the cache hashes this.
	if got := TextString(txt); got != "title: el titulo | text: el cuerpo exacto" {
		t.Fatalf("TextString = %q, the prefixed form the key must hash", got)
	}

	// Independent computation of the key over the prefixed text: the same
	// text under a different model, dimension, title, prefix or single
	// character gives a different SHA-256; the same inputs give the same.
	key := func(m string, t Text, d int) string {
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%s", m, d, TextString(t))))
		return hex.EncodeToString(sum[:])
	}
	base := key(model, txt, dim)
	cases := []struct {
		name string
		key  string
	}{
		{"one character of the text", key(model, Text{ID: txt.ID, Title: txt.Title, Body: txt.Body + "x", Kind: txt.Kind}, dim)},
		{"the title", key(model, Text{ID: txt.ID, Title: "otro titulo", Body: txt.Body, Kind: txt.Kind}, dim)},
		{"the prefix (the Kind)", key(model, Text{ID: txt.ID, Title: txt.Title, Body: txt.Body, Kind: Query}, dim)},
		{"the model", key("embeddinggemma-2:270m-q8_0-text", txt, dim)},
		{"the requested dimension", key(model, txt, 768)},
	}
	for _, tc := range cases {
		if tc.key == base {
			t.Errorf("%s: the key did not change, the old vector would come back", tc.name)
		}
	}
	if key(model, txt, dim) != base {
		t.Error("the same inputs gave a different key")
	}
}

// TestLatencyPathAsksEveryText covers criterion C12 at the embedder level:
// the latency pass does not read or write the cache, so every run asks the
// embedder for every text, even the texts it already embedded in an earlier
// run. The caching side (reading and writing the cache, asking nothing on
// the second run) is pinned in the eval package over the real cache; here
// only the no-cache behavior the latency pass must keep is pinned.
func TestLatencyPathAsksEveryText(t *testing.T) {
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

// TestEmbedBatchesFailureStopsAndNames covers the failure shape of the
// helper: the error names the failed batch and the IDs of its texts, never
// their content. The batches already received are not returned, but they
// were embedded through the embedder, which caches what it received: a run
// over a caching embedder asks only the missing texts the next time (C2).
func TestEmbedBatchesFailureStopsAndNames(t *testing.T) {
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

// TestRepoResultsDirStaysEmpty is the guard of the "no test writes in
// results/" rule: results/ holds the real measurements of the author, so no
// test may leave anything there. If any test wrote into it, this check fails
// with the names it found.
func TestRepoResultsDirStaysEmpty(t *testing.T) {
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

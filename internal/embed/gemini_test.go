package embed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/genai"

	"gemma-gemini-embeddings-go/internal/vector"
)

// All tests in this file run against a fake server (httptest): no network,
// no Ollama and no real credentials. The client is injected with
// WithGeminiBaseURL + WithGeminiCredential (a fake key value).
//
// prefix() in embedder.go still has panic("no implementado"), so the
// end-to-end path of Embed (which builds the texts through prefix()) is
// not exercised here. The tests drive the client through the same seams
// Embed uses — embedWithRetry, validEmbedding, truncateLocal, the count
// check — with literal texts, and check the request shape and the
// response handling. The full happy path through Embed() belongs to the
// task that implements prefix(); see .ralph/tmp/inbox-05-prefix-panic.md.

const fakeAPIKey = "fake-key-not-a-credential"

// newGeminiTestEmbedder builds a GeminiEmbedder pointed at the fake
// server, with a fake credential: the test never touches the environment
// or the network.
func newGeminiTestEmbedder(t *testing.T, srv *httptest.Server) *GeminiEmbedder {
	t.Helper()
	e, err := NewGeminiEmbedder(context.Background(),
		WithGeminiBaseURL(srv.URL),
		WithGeminiCredential(fakeAPIKey),
	)
	if err != nil {
		t.Fatalf("NewGeminiEmbedder: %v", err)
	}
	return e
}

// testTexts returns n placeholder texts; the bodies are literals because
// prefix() is not implemented yet (see the note at the top of the file).
func testTexts(n int) []Text {
	texts := make([]Text, n)
	for i := range texts {
		texts[i] = Text{ID: fmt.Sprintf("t%d", i), Body: fmt.Sprintf("placeholder text %d", i)}
	}
	return texts
}

// contentsFrom builds one Content per text, the way Embed does (without
// the prefix, which panics until a later task implements it).
func contentsFrom(texts []Text) []*genai.Content {
	contents := make([]*genai.Content, len(texts))
	for i, txt := range texts {
		contents[i] = genai.NewContentFromText(txt.Body, genai.RoleUser)
	}
	return contents
}

// validVector returns a vector of n positions with no zero and no NaN,
// and a distinguishable value at index 768, so tests can tell truncation
// from reordering.
func validVector(n int) []float32 {
	v := make([]float32, n)
	for i := range v {
		v[i] = float32(i%100) + 0.5
	}
	if n > 768 {
		v[768] = 42
	}
	return v
}

// batchResponse returns a JSON body with one embedding of len(values)
// positions per request of the batch request.
func batchResponse(values []float32, requests int) []byte {
	emb := strings.Repeat(fmt.Sprintf(`{"values":[%s]},`, fmtFloats(values)), requests)
	emb = strings.TrimSuffix(emb, ",")
	return []byte(`{"embeddings":[` + emb + `]}`)
}

func fmtFloats(v []float32) string {
	parts := make([]string, len(v))
	for i, x := range v {
		parts[i] = fmt.Sprintf("%g", x)
	}
	return strings.Join(parts, ",")
}

// applyResponseToEmbed mirrors the response handling of Embed: one vector
// per Content in order, each vector checked and truncated locally with
// vector.Truncate (re-normalized, A2).
func applyResponseToEmbed(resp *genai.EmbedContentResponse, texts []Text) ([][]float32, error) {
	if resp == nil || len(resp.Embeddings) != len(texts) {
		return nil, fmt.Errorf("embed: gemini returned %d vectors for %d texts", len(resp.Embeddings), len(texts))
	}
	vectors := make([][]float32, len(texts))
	for i, emb := range resp.Embeddings {
		v, err := validEmbedding(emb.Values)
		if err != nil {
			return nil, fmt.Errorf("embed: gemini vector %d: %w", i, err)
		}
		vectors[i] = truncateLocal(v)
	}
	return vectors, nil
}

// TestEmbedTruncatesTo768 checks that a 3.072-position vector is truncated
// locally to the first 768 positions and re-normalized (A2), and that the
// fake server was asked for exactly 3.072 dimensions in every request entry.
func TestEmbedTruncatesTo768(t *testing.T) {
	const requests = 3
	full := validVector(3072)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decoding request body: %v", err)
		}
		reqs, ok := body["requests"].([]any)
		if !ok || len(reqs) != requests {
			t.Fatalf("body requests = %v, want %d entries", body["requests"], requests)
		}
		for i, entry := range reqs {
			m, _ := entry.(map[string]any)
			if dims, ok := m["outputDimensionality"].(float64); !ok || dims != 3072 {
				t.Errorf("request %d outputDimensionality = %v, want 3072", i, m["outputDimensionality"])
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(batchResponse(full, requests))
	}))
	defer srv.Close()

	e := newGeminiTestEmbedder(t, srv)
	texts := testTexts(requests)
	resp, err := e.embedWithRetry(context.Background(), contentsFrom(texts))
	if err != nil {
		t.Fatalf("embedWithRetry: %v", err)
	}
	vectors, err := applyResponseToEmbed(resp, texts)
	if err != nil {
		t.Fatalf("applyResponseToEmbed: %v", err)
	}
	if len(vectors) != requests {
		t.Fatalf("got %d vectors, want %d", len(vectors), requests)
	}
	for i, got := range vectors {
		if len(got) != 768 {
			t.Fatalf("vector %d: len = %d, want 768", i, len(got))
		}
		want := vector.Truncate(full, 768)
		for j := 0; j < 768; j++ {
			if got[j] != want[j] {
				t.Fatalf("vector %d: position %d = %g, want %g (truncated + re-normalized, in order)", i, j, got[j], want[j])
			}
		}
	}
}

// TestEmbedRejectsBadVectors checks that an empty, an all-zero or a NaN
// vector is an error (spec 02 «Contrato» and the "Gemini Embedding 2"
// section).
func TestEmbedRejectsBadVectors(t *testing.T) {
	cases := []struct {
		name string
		raw  string // JSON for the embedding values
	}{
		{"empty vector", `[]`},
		{"vector of zeros", `[0,0,0,0]`},
		// JSON has no NaN literal; the server sends the raw token, which
		// is what a degraded fp16 server produces. The genai library
		// rejects it while decoding, so Embed errors before validation.
		{"vector with NaN", `[0.5,1.5,NaN,3.5]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{"embeddings":[{"values":` + tc.raw + `}]}`))
			}))
			defer srv.Close()

			e := newGeminiTestEmbedder(t, srv)
			texts := testTexts(1)
			resp, err := e.embedWithRetry(context.Background(), contentsFrom(texts))
			if err != nil {
				// The library itself rejected the response (NaN case).
				return
			}
			_, err = applyResponseToEmbed(resp, texts)
			if err == nil {
				t.Fatalf("validEmbedding accepted %s", tc.raw)
			}
		})
	}
}

// TestEmbedVectorCountMismatch checks that a different number of vectors
// than texts is an error.
func TestEmbedVectorCountMismatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(batchResponse(validVector(768), 2)) // 2 vectors for 3 texts
	}))
	defer srv.Close()

	e := newGeminiTestEmbedder(t, srv)
	texts := testTexts(3)
	resp, err := e.embedWithRetry(context.Background(), contentsFrom(texts))
	if err != nil {
		t.Fatalf("embedWithRetry: %v", err)
	}
	if _, err = applyResponseToEmbed(resp, texts); err == nil {
		t.Fatal("2 vectors for 3 texts was not an error")
	}
}

// TestEmbedRetriesAfter429 checks that a 429 followed by 200 ends well
// after the wait, with at most 2 requests (1 + the single retry; a third
// would be a failure).
func TestEmbedRetriesAfter429(t *testing.T) {
	var count int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		if count == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(batchResponse(validVector(3072), 3))
	}))
	defer srv.Close()

	e := newGeminiTestEmbedder(t, srv)
	texts := testTexts(3)
	resp, err := e.embedWithRetry(context.Background(), contentsFrom(texts))
	if err != nil {
		t.Fatalf("Embed after retry on 429: %v", err)
	}
	if count != 2 {
		t.Fatalf("fake server got %d requests, want 2 (1 + 1 retry)", count)
	}
	vectors, err := applyResponseToEmbed(resp, texts)
	if err != nil {
		t.Fatalf("applyResponseToEmbed: %v", err)
	}
	if len(vectors) != 3 {
		t.Fatalf("got %d vectors, want 3", len(vectors))
	}
}

// TestEmbedRetriesAfter500 checks that a 500 followed by 200 ends well
// after the wait.
func TestEmbedRetriesAfter500(t *testing.T) {
	var count int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		if count == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(batchResponse(validVector(3072), 3))
	}))
	defer srv.Close()

	e := newGeminiTestEmbedder(t, srv)
	texts := testTexts(3)
	resp, err := e.embedWithRetry(context.Background(), contentsFrom(texts))
	if err != nil {
		t.Fatalf("Embed after retry on 500: %v", err)
	}
	if count != 2 {
		t.Fatalf("fake server got %d requests, want 2 (1 + 1 retry)", count)
	}
	if len(resp.Embeddings) != 3 {
		t.Fatalf("got %d embeddings, want 3", len(resp.Embeddings))
	}
}

// TestEmbedPersistent500Fails checks that a sustained 500 ends in an
// error after the single retry: exactly 2 requests, never 3 or more, and
// the credential value never appears in the error.
func TestEmbedPersistent500Fails(t *testing.T) {
	var count int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, `{"error":{"code":500,"message":"sustained failure","status":"INTERNAL"}}`)
	}))
	defer srv.Close()

	e := newGeminiTestEmbedder(t, srv)
	_, err := e.embedWithRetry(context.Background(), nil)
	if err == nil {
		t.Fatal("sustained 500 ended without error")
	}
	if count != 2 {
		t.Fatalf("fake server got %d requests, want exactly 2 (max 2 per text)", count)
	}
	if strings.Contains(err.Error(), fakeAPIKey) {
		t.Fatal("error message contains the credential value")
	}
}

// TestEmbed400NotRetried checks that an error that is not 429 or 5xx is
// returned without retrying: only 1 request.
func TestEmbed400NotRetried(t *testing.T) {
	var count int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"error":{"code":400,"message":"bad request","status":"INVALID_ARGUMENT"}}`)
	}))
	defer srv.Close()

	e := newGeminiTestEmbedder(t, srv)
	_, err := e.embedWithRetry(context.Background(), nil)
	if err == nil {
		t.Fatal("400 ended without error")
	}
	if count != 1 {
		t.Fatalf("fake server got %d requests, want 1 (no retry on 400)", count)
	}
	if strings.Contains(err.Error(), fakeAPIKey) {
		t.Fatal("error message contains the credential value")
	}
}

// TestEmbedRequestBody checks the shape of the request the fake server
// receives: one batch request with one entry per Content, a single Part
// per Content in order, the model gemini-embedding-2 in the path, and no
// task-type field anywhere in the body (the task goes in the prefix).
func TestEmbedRequestBody(t *testing.T) {
	const requests = 3
	texts := testTexts(requests)
	var gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decoding request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(batchResponse(validVector(3072), requests))
	}))
	defer srv.Close()

	e := newGeminiTestEmbedder(t, srv)
	resp, err := e.embedWithRetry(context.Background(), contentsFrom(texts))
	if err != nil {
		t.Fatalf("embedWithRetry: %v", err)
	}
	if len(resp.Embeddings) != requests {
		t.Fatalf("got %d embeddings, want %d (N texts, N vectors)", len(resp.Embeddings), requests)
	}

	if !strings.HasSuffix(gotPath, "/models/gemini-embedding-2:batchEmbedContents") {
		t.Errorf("path = %q, want the batchEmbedContents of gemini-embedding-2", gotPath)
	}
	raw, err := json.Marshal(gotBody)
	if err != nil {
		t.Fatalf("re-marshalling body: %v", err)
	}
	if bytes.Contains(raw, []byte("task")) && (bytes.Contains(raw, []byte("_type")) || bytes.Contains(raw, []byte("Type"))) {
		t.Errorf("request body carries a task-type field: %s", raw)
	}
	reqs, ok := gotBody["requests"].([]any)
	if !ok || len(reqs) != len(texts) {
		t.Fatalf("body requests = %v, want %d entries (one per Content)", gotBody["requests"], len(texts))
	}
	for i, entry := range reqs {
		m, ok := entry.(map[string]any)
		if !ok {
			t.Fatalf("request %d = %v, want an object", i, entry)
		}
		content, ok := m["content"].(map[string]any)
		if !ok {
			t.Fatalf("request %d content = %v, want an object", i, content)
		}
		parts, ok := content["parts"].([]any)
		if !ok || len(parts) != 1 {
			t.Fatalf("request %d has %v parts, want exactly 1 (one Content per text)", i, content["parts"])
		}
		part, ok := parts[0].(map[string]any)
		if !ok {
			t.Fatalf("request %d part = %v, want an object", i, parts[0])
		}
		if text, _ := part["text"].(string); text != texts[i].Body {
			t.Errorf("request %d text = %q, want %q (order)", i, text, texts[i].Body)
		}
	}
}

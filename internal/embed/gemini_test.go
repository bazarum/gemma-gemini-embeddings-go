package embed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/genai"

	"gemma-gemini-embeddings-go/internal/vector"
)

// All tests in this file run against a fake server (httptest): no network,
// no Ollama and no real credentials. The client is injected with
// WithGeminiBaseURL + WithGeminiCredential (a fake key value); the one test
// that reads the environment uses t.Setenv with a fake value.
//
// The tests drive the client through the same seams Embed uses —
// embedWithRetry, validEmbedding, the count check — with
// literal texts, and check the request shape and the response handling.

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

// testTexts returns n texts with IDs and bodies; Embed sends each one as
// the single Part of its own Content, with the prefix of its Kind.
func testTexts(n int) []Text {
	texts := make([]Text, n)
	for i := range texts {
		texts[i] = Text{ID: fmt.Sprintf("t%d", i), Body: fmt.Sprintf("placeholder text %d", i), Kind: Query}
	}
	return texts
}

// contentsFrom builds one Content per text, the way Embed does.
func contentsFrom(texts []Text) []*genai.Content {
	contents := make([]*genai.Content, len(texts))
	for i, txt := range texts {
		contents[i] = genai.NewContentFromText(textWithPrefix(txt), genai.RoleUser)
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

// embedAndApply calls Embed (the public contract) and fails the test on
// an unexpected error, so the end-to-end path — one prefixed Content per
// text, retry, validation with the ID, local truncation — is exercised.
func embedAndApply(t *testing.T, e *GeminiEmbedder, texts []Text) [][]float32 {
	t.Helper()
	vectors, err := e.Embed(context.Background(), texts)
	if err != nil {
		t.Fatalf("Embed: %v", err)
	}
	return vectors
}

// new3072RequestServer serves a fake server that checks every request
// entry asks for outputDimensionality 3,072 and answers each request with
// `requests` embeddings equal to full.
func new3072RequestServer(t *testing.T, requests int, full []float32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
}

// TestEmbedReturnsFull3072Vectors checks that Embed returns the 3,072-
// position vector the API sent, unchanged: no local cut to 768 happens
// inside the client. The fake server was asked for exactly 3,072
// dimensions in every request entry.
func TestEmbedReturnsFull3072Vectors(t *testing.T) {
	const requests = 3
	full := validVector(3072)
	srv := new3072RequestServer(t, requests, full)
	defer srv.Close()

	e := newGeminiTestEmbedder(t, srv)
	vectors := embedAndApply(t, e, testTexts(requests))
	if len(vectors) != requests {
		t.Fatalf("got %d vectors, want %d", len(vectors), requests)
	}
	for i, got := range vectors {
		if len(got) != 3072 {
			t.Fatalf("vector %d: len = %d, want 3072 (the full vector comes back unchanged)", i, len(got))
		}
		for j := range got {
			if got[j] != full[j] {
				t.Fatalf("vector %d: position %d = %g, want %g (unchanged, in order)", i, j, got[j], full[j])
			}
		}
	}
}

// TestEmbedTruncatedVariantIsUnitLength covers criterion C4: callers
// that need fewer dimensions truncate the returned vector with
// vector.Truncate, and the truncated vector has norm 1 within 1e-6.
func TestEmbedTruncatedVariantIsUnitLength(t *testing.T) {
	const requests = 3
	full := validVector(3072)
	srv := new3072RequestServer(t, requests, full)
	defer srv.Close()

	e := newGeminiTestEmbedder(t, srv)
	vectors := embedAndApply(t, e, testTexts(requests))
	for i, got := range vectors {
		trunc := vector.Truncate(got, 768)
		if len(trunc) != 768 {
			t.Fatalf("vector %d: truncated len = %d, want 768", i, len(trunc))
		}
		var sum float64
		for _, x := range trunc {
			sum += float64(x) * float64(x)
		}
		if d := math.Abs(sum - 1); d > 1e-6 {
			t.Fatalf("vector %d: truncated vector has norm 1 within 1e-6 (sum of squares = %g)", i, sum)
		}
	}
}

// TestEmbedRejectsBadVectors checks that an empty or an all-zero vector
// is an error and that the error carries the ID of the text (A4).
func TestEmbedRejectsBadVectors(t *testing.T) {
	cases := []struct {
		name string
		raw  string // JSON for the embedding values
	}{
		{"empty vector", `[]`},
		{"vector of zeros", `[0,0,0,0]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{"embeddings":[{"values":` + tc.raw + `}]}`))
			}))
			defer srv.Close()

			e := newGeminiTestEmbedder(t, srv)
			texts := []Text{{ID: "doc-42", Body: "a document", Kind: Document}}
			_, err := e.Embed(context.Background(), texts)
			if err == nil {
				t.Fatalf("Embed accepted %s", tc.raw)
			}
			if !strings.Contains(err.Error(), "doc-42") {
				t.Errorf("error %q does not carry the text ID", err.Error())
			}
		})
	}
}

// TestEmbedVectorValidationRejectsWithoutNetwork checks A4 at the
// validation seam itself: an empty, an all-zero or a NaN vector is an
// error. NaN can only be exercised here: JSON has no NaN literal (a
// degraded fp16 server sends the raw token), and the genai library
// rejects it while decoding the response, before validEmbedding runs, so
// through Embed the failure is a decode error rather than one carrying
// the ID.
func TestEmbedVectorValidationRejectsWithoutNetwork(t *testing.T) {
	cases := []struct {
		name string
		v    []float32
	}{
		{"empty vector", []float32{}},
		{"vector of zeros", []float32{0, 0, 0, 0}},
		{"vector with NaN", []float32{0.5, 1.5, float32(math.NaN()), 3.5}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := validEmbedding(tc.v); err == nil {
				t.Fatalf("validEmbedding accepted %s", tc.name)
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
	if _, err := e.Embed(context.Background(), texts); err == nil {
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
	vectors := embedAndApply(t, e, texts)
	if count != 2 {
		t.Fatalf("fake server got %d requests, want 2 (1 + 1 retry)", count)
	}
	if len(vectors) != 3 {
		t.Fatalf("got %d vectors, want 3", len(vectors))
	}
	for i, v := range vectors {
		if len(v) != 3072 {
			t.Fatalf("vector %d: len = %d, want the full 3072", i, len(v))
		}
	}
}

// TestEmbedRetriesAfter500 checks that a 500 followed by 200 ends well
// after the wait, with at most 2 requests.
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
	vectors := embedAndApply(t, e, texts)
	if count != 2 {
		t.Fatalf("fake server got %d requests, want 2 (1 + 1 retry)", count)
	}
	if len(vectors) != 3 {
		t.Fatalf("got %d vectors, want 3", len(vectors))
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
	_, err := e.Embed(context.Background(), testTexts(1))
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
	_, err := e.Embed(context.Background(), testTexts(1))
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
// per Content in order carrying the prefixed text, the model
// gemini-embedding-2 in the path, and no task-type field anywhere in the
// body (the task goes in the prefix, never as a request field).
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
	embedAndApply(t, e, texts)

	if !strings.HasSuffix(gotPath, "/models/gemini-embedding-2:batchEmbedContents") {
		t.Errorf("path = %q, want the batchEmbedContents of gemini-embedding-2", gotPath)
	}
	raw, err := json.Marshal(gotBody)
	if err != nil {
		t.Fatalf("re-marshalling body: %v", err)
	}
	// No field whose name carries a task type: the only occurrence of
	// "task" is inside the prefix text ("task: search result | ..."),
	// never as a request field.
	for _, key := range []string{"task_type", "taskType", "tasktype"} {
		if bytes.Contains(raw, []byte(key)) {
			t.Errorf("request body fixes %q: %s", key, raw)
		}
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
		if _, fixed := m["taskType"]; fixed {
			t.Errorf("request %d fixes a taskType field", i)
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
		want := textWithPrefix(texts[i])
		if text, _ := part["text"].(string); text != want {
			t.Errorf("request %d text = %q, want %q (prefixed, in order)", i, text, want)
		}
	}
}

// TestEmbedSendsAtMost100TextsPerRequest checks C1 at the client level:
// 132 texts travel in two requests (100 then 32), the vectors keep the
// order of the texts, and a request with more than 100 texts is rejected.
// The fake server rejects a request with more than geminiBatchLimit texts,
// so the old unbatched behavior fails. Each response marks its vectors
// with the position of its request in the collection, so the concatenation
// order is checked exactly.
func TestEmbedSendsAtMost100TextsPerRequest(t *testing.T) {
	texts := testTexts(132)
	var sizes []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var parsed map[string]any
		if err := json.NewDecoder(r.Body).Decode(&parsed); err != nil {
			t.Errorf("decoding request body: %v", err)
		}
		n := len(parsed["requests"].([]any))
		sizes = append(sizes, n)
		if n > geminiBatchLimit {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"code":400,"message":"too many texts","status":"INVALID_ARGUMENT"}}`)
			return
		}
		// One distinguishable full vector per request: position 0 holds
		// the request's position in the collection, the rest the pattern.
		emb := strings.Repeat(fmt.Sprintf(`{"values":[%d,%s]},`, len(sizes), fmtFloats(validVector(3072)[1:])), n)
		emb = strings.TrimSuffix(emb, ",")
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"embeddings":[`+emb+`]}`)
	}))
	defer srv.Close()

	e := newGeminiTestEmbedder(t, srv)
	vectors := embedAndApply(t, e, texts)

	if len(sizes) != 2 || sizes[0] != 100 || sizes[1] != 32 {
		t.Fatalf("request sizes = %v, want [100 32]", sizes)
	}
	if len(vectors) != 132 {
		t.Fatalf("got %d vectors, want 132", len(vectors))
	}
	// Vectors keep the order of the texts: the marker at position 0 of
	// vector i is 1 for the first request and 2 for the second.
	for i, got := range vectors {
		if len(got) != 3072 {
			t.Fatalf("vector %d: len = %d, want the full 3072", i, len(got))
		}
		want := float32(1)
		if i >= sizes[0] {
			want = 2
		}
		if got[0] != want {
			t.Fatalf("vector %d comes from request marker %g, want %g: order broken", i, got[0], want)
		}
	}
}

// TestEmbedBatchFailureNamesBatchAndIDs checks that a failed batch raises
// an error naming the 1-based batch number and the IDs of its texts, and
// never their content.
func TestEmbedBatchFailureNamesBatchAndIDs(t *testing.T) {
	var count int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		if count == 1 {
			w.Header().Set("Content-Type", "application/json")
			w.Write(batchResponse(validVector(3072), 100))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, `{"error":{"code":500,"message":"batch boom","status":"INTERNAL"}}`)
	}))
	defer srv.Close()

	e := newGeminiTestEmbedder(t, srv)
	texts := make([]Text, 132)
	for i := range texts {
		texts[i] = Text{ID: fmt.Sprintf("d-%03d", i+1), Body: fmt.Sprintf("secret body %d", i), Kind: Document}
	}
	_, err := e.Embed(context.Background(), texts)
	if err == nil {
		t.Fatal("failed second batch ended without error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "batch 2") {
		t.Errorf("error %q does not name the failed batch", msg)
	}
	if !strings.Contains(msg, "d-101") || !strings.Contains(msg, "d-132") {
		t.Errorf("error %q does not carry the IDs of the second batch", msg)
	}
	if strings.Contains(msg, "secret body") {
		t.Error("error contains the content of the texts")
	}
	if strings.Contains(msg, fakeAPIKey) {
		t.Error("error contains the credential value")
	}
}

// TestEmbedAccumulatesUsageMetadata checks that the input tokens come only
// from usageMetadata and accumulate across batches (spec 05, cost):
// 40 tokens per batch give 80 after 2 batches; with no usageMetadata the
// count stays 0 (the report then says "tokens not reported"), never an
// estimate.
func TestEmbedAccumulatesUsageMetadata(t *testing.T) {
	embeddings := func(n int, usage bool) string {
		emb := strings.TrimSuffix(strings.Repeat(`{"values":[1,2,3]},`, n), ",")
		u := ""
		if usage {
			u = `,"usageMetadata":{"promptTokenCount":40}`
		}
		return `{"embeddings":[` + emb + `]` + u + `}`
	}

	newSrv := func(usage bool) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var parsed map[string]any
			if err := json.NewDecoder(r.Body).Decode(&parsed); err != nil {
				t.Errorf("decoding request body: %v", err)
			}
			n := len(parsed["requests"].([]any))
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, embeddings(n, usage))
		}))
	}

	// 2 batches (101 texts) with 40 tokens per response: 80 in total.
	srv := newSrv(true)
	defer srv.Close()
	e := newGeminiTestEmbedder(t, srv)
	if got := e.InputTokens(); got != 0 {
		t.Fatalf("InputTokens before Embed = %d, want 0", got)
	}
	embedAndApply(t, e, testTexts(101))
	if got := e.InputTokens(); got != 80 {
		t.Errorf("InputTokens after 2 batches of 40 = %d, want 80 (accumulated)", got)
	}

	// No usageMetadata: the count stays 0.
	srv = newSrv(false)
	defer srv.Close()
	e = newGeminiTestEmbedder(t, srv)
	embedAndApply(t, e, testTexts(3))
	if got := e.InputTokens(); got != 0 {
		t.Errorf("InputTokens without usageMetadata = %d, want 0", got)
	}
}

// TestEmbedEnvKeyNotInErrors fixes a fake credential in the
// GEMINI_API_KEY environment (t.Setenv, no option override), builds the
// client the way production does, drives it into a 500 and checks that
// the fake key value appears in neither the error nor the library's own
// failure. The real key never touches this test.
func TestEmbedEnvKeyNotInErrors(t *testing.T) {
	const fakeEnvKey = "fake-env-key-never-real"
	t.Setenv("GEMINI_API_KEY", fakeEnvKey)

	var count int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, `{"error":{"code":500,"message":"sustained failure","status":"INTERNAL"}}`)
	}))
	defer srv.Close()

	// No WithGeminiCredential: the client must read the environment.
	e, err := NewGeminiEmbedder(context.Background(), WithGeminiBaseURL(srv.URL))
	if err != nil {
		t.Fatalf("NewGeminiEmbedder: %v", err)
	}
	_, err = e.Embed(context.Background(), testTexts(1))
	if err == nil {
		t.Fatal("sustained 500 ended without error")
	}
	if strings.Contains(err.Error(), fakeEnvKey) {
		t.Fatal("Embed error contains the GEMINI_API_KEY value")
	}
	if count != 2 {
		t.Fatalf("fake server got %d requests, want exactly 2 (max 2 per text)", count)
	}

	// The constructor error path too: a missing key names the variable,
	// never a value.
	t.Setenv("GEMINI_API_KEY", "")
	_, err = NewGeminiEmbedder(context.Background())
	if err == nil {
		t.Fatal("missing key ended without error")
	}
	if strings.Contains(err.Error(), fakeEnvKey) || !strings.Contains(err.Error(), "GEMINI_API_KEY") {
		t.Errorf("missing-key error = %q, want the variable name and no value", err.Error())
	}
}

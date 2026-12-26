package embed

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestOllamaEmbed drives the Ollama client against an httptest server, so no
// real Ollama instance or network access is ever needed.
func TestOllamaEmbed(t *testing.T) {
	const model = "embeddinggemma-2:270m-q8_0-text"

	texts := []Text{{
		ID:   "q1",
		Body: "how do I install Go?",
		Kind: Query,
	}}
	goodVec := make([]float32, 768)
	goodVec[0] = 0.5

	newServer := func(t *testing.T, handler http.HandlerFunc) (*Ollama, func()) {
		t.Helper()
		srv := httptest.NewServer(handler)
		o := &Ollama{host: srv.URL, client: srv.Client()}
		return o, srv.Close
	}

	t.Run("N texts give N vectors in order", func(t *testing.T) {
		texts := []Text{
			{ID: "a", Body: "primero", Kind: Query},
			{ID: "b", Title: "titulo", Body: "segundo", Kind: Document},
			{ID: "c", Body: "tercero", Kind: CodeQuery},
		}
		// One distinct, valid vector per text; dimension 0 encodes the index.
		vecs := make([][]float32, len(texts))
		for i := range vecs {
			v := make([]float32, 768)
			v[0] = float32(i + 1)
			vecs[i] = v
		}
		o, done := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			raw := make([][]ollamaValue, len(vecs))
			for i, v := range vecs {
				row := make([]ollamaValue, len(v))
				for j, x := range v {
					row[j] = newValue(x)
				}
				raw[i] = row
			}
			json.NewEncoder(w).Encode(ollamaResponse{Embeddings: raw})
		})
		defer done()

		got, err := o.Embed(context.Background(), texts)
		if err != nil {
			t.Fatalf("Embed: unexpected error: %v", err)
		}
		if len(got) != len(texts) {
			t.Fatalf("got %d vectors, want %d", len(got), len(texts))
		}
		for i, v := range got {
			if len(v) != 768 || v[0] != float32(i+1) {
				t.Errorf("vector %d out of order: got %v at dimension 0", i, v[0])
			}
		}
	})

	t.Run("correct request with model and truncate false", func(t *testing.T) {
		var gotModel string
		var gotTruncate bool
		var gotInput []string
		o, done := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/api/embed" {
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			}
			var req ollamaRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode request: %v", err)
			}
			gotModel, gotTruncate, gotInput = req.Model, req.Truncate, req.Prompt
			w.Header().Set("Content-Type", "application/json")
			row := make([]ollamaValue, len(goodVec))
			for j, x := range goodVec {
				row[j] = newValue(x)
			}
			json.NewEncoder(w).Encode(ollamaResponse{Embeddings: [][]ollamaValue{row}})
		})
		defer done()

		vectors, err := o.Embed(context.Background(), texts)
		if err != nil {
			t.Fatalf("Embed: unexpected error: %v", err)
		}
		if len(vectors) != 1 || len(vectors[0]) != 768 {
			t.Fatalf("got %d vectors, want 1 vector of 768 dimensions", len(vectors))
		}
		if vectors[0][0] != 0.5 {
			t.Errorf("vector mismatch: got %v at dimension 0", vectors[0][0])
		}
		if gotModel != model {
			t.Errorf("model = %q, want %q", gotModel, model)
		}
		if gotTruncate {
			t.Error("truncate = true, want false")
		}
		want := "task: search result | query: how do I install Go?"
		if len(gotInput) != 1 || gotInput[0] != want {
			t.Errorf("input = %q, want %q", gotInput, want)
		}
	})

	t.Run("errors name the text ID", func(t *testing.T) {
		texts := []Text{
			{ID: "good", Body: "valid text", Kind: Query},
			{ID: "bad", Body: "text with a broken vector", Kind: Query},
		}
		good := make([]float32, 768)
		good[0] = 0.5
		goodJSON, err := json.Marshal(good)
		if err != nil {
			t.Fatalf("marshal good vector: %v", err)
		}

		tests := []struct {
			name string
			body string // full JSON response body
		}{
			{
				// Two vectors for two texts; the second ("bad") is empty.
				name: "empty vector",
				body: `{"embeddings":[` + string(goodJSON) + `,[]]}`,
			},
			{
				name: "zero vector",
				body: `{"embeddings":[` + string(goodJSON) + `,` + zeroJSON(768) + `]}`,
			},
			{
				// Go's JSON encoder writes NaN as null, which is invalid JSON,
				// so this response is written with a raw NaN literal.
				name: "vector with NaN",
				body: `{"embeddings":[` + string(goodJSON) + `,[NaN]]}`,
			},
			{
				name: "vector count differs",
				body: `{"embeddings":[` + string(goodJSON) + `]}`,
			},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				o, done := newServer(t, func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					io.WriteString(w, tc.body)
				})
				defer done()

				vec, err := o.Embed(context.Background(), texts)
				if err == nil {
					t.Fatalf("Embed: expected error, got nil (vectors: %d)", len(vec))
				}
				if vec != nil {
					t.Errorf("Embed returned %d vectors alongside the error, want none", len(vec))
				}
				switch tc.name {
				case "vector count differs":
					if !strings.Contains(err.Error(), "1 vectors") || !strings.Contains(err.Error(), "2 texts") {
						t.Errorf("error = %q, want it to report the vector/text counts", err)
					}
				default:
					if !strings.Contains(err.Error(), "bad") {
						t.Errorf("error = %q, want it to name the text ID %q", err, "bad")
					}
				}
			})
		}
	})
	t.Run("33 texts in two batches with num_ctx 8192 and truncate false", func(t *testing.T) {
		texts := make([]Text, 33)
		for i := range texts {
			texts[i] = Text{ID: fmt.Sprintf("d-%03d", i), Body: fmt.Sprintf("body %d", i), Kind: Document}
		}
		var sizes []int
		o, done := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			var req ollamaRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode request: %v", err)
			}
			sizes = append(sizes, len(req.Prompt))
			if req.Truncate {
				t.Error("truncate = true, want false in every batch")
			}
			if req.Options == nil || req.Options.NumCtx != 8192 || req.Options.NumBatch != 8192 {
				t.Errorf("options = %+v, want num_ctx and num_batch 8192 in every batch", req.Options)
			}
			w.Header().Set("Content-Type", "application/json")
			raw := make([][]ollamaValue, len(req.Prompt))
			for i := range raw {
				row := make([]ollamaValue, 768)
				for j := range row {
					row[j] = newValue(0.5)
				}
				raw[i] = row
			}
			json.NewEncoder(w).Encode(ollamaResponse{Embeddings: raw})
		})
		defer done()

		got, err := o.Embed(context.Background(), texts)
		if err != nil {
			t.Fatalf("Embed: unexpected error: %v", err)
		}
		if len(sizes) != 2 || sizes[0] != 32 || sizes[1] != 1 {
			t.Fatalf("request sizes = %v, want [32 1]", sizes)
		}
		if len(got) != 33 {
			t.Fatalf("got %d vectors, want 33", len(got))
		}
		for i, v := range got {
			if len(v) != 768 || v[0] != 0.5 {
				t.Errorf("vector %d wrong length or value: %d dims, %v at dimension 0", i, len(v), v[0])
			}
		}
	})

	t.Run("failed batch error names the batch and the IDs, never the content", func(t *testing.T) {
		texts := make([]Text, 33)
		for i := range texts {
			texts[i] = Text{ID: fmt.Sprintf("d-%03d", i), Body: fmt.Sprintf("secret body %d", i), Kind: Document}
		}
		o, done := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			io.WriteString(w, `{"error":"model not pulled"}`)
		})
		defer done()

		_, err := o.Embed(context.Background(), texts)
		if err == nil {
			t.Fatal("failed batch ended without error")
		}
		msg := err.Error()
		if !strings.Contains(msg, "batch 1") {
			t.Errorf("error %q does not name the failed batch", msg)
		}
		if !strings.Contains(msg, "d-000") || !strings.Contains(msg, "d-031") {
			t.Errorf("error %q does not carry the IDs of the first batch", msg)
		}
		if strings.Contains(msg, "secret body") {
			t.Error("error contains the content of the texts")
		}
	})
}

// zeroJSON returns a JSON array of n zeros.
func zeroJSON(n int) string {
	return "[" + strings.TrimRight(strings.Repeat("0,", n), ",") + "]"
}

// TestOllamaNumberNonStandardLiterals checks that the number decoder
// accepts ordinary JSON numbers and the quoted forms restoreNonStandardNumbers
// produces for the non-standard literals Ollama emits (NaN, Infinity,
// -Infinity). The raw (invalid JSON) literals are covered end to end by
// TestOllamaEmbed's NaN case.
func TestOllamaNumberNonStandardLiterals(t *testing.T) {
	for _, tc := range []struct {
		lit  string
		want float32
	}{
		{`"NaN"`, float32(math.NaN())},
		{`"Infinity"`, float32(math.Inf(1))},
		{`"-Infinity"`, float32(math.Inf(-1))},
		{"0.5", 0.5},
		{"0", 0},
	} {
		var resp ollamaResponse
		if err := json.Unmarshal([]byte(`{"embeddings":[[`+tc.lit+`]]}`), &resp); err != nil {
			t.Errorf("unmarshal %s: %v", tc.lit, err)
			continue
		}
		n := resp.Embeddings[0][0]
		got, err := n.Float32()
		if err != nil {
			t.Errorf("float32 of %s: %v", tc.lit, err)
			continue
		}
		if math.IsNaN(float64(tc.want)) {
			if !math.IsNaN(float64(got)) {
				t.Errorf("unmarshal %s: got %v, want NaN", tc.lit, got)
			}
		} else if got != tc.want {
			t.Errorf("unmarshal %s: got %v, want %v", tc.lit, got, tc.want)
		}
	}
}

func TestOllamaName(t *testing.T) {
	o := NewOllama()
	if o.Name() != "embeddinggemma-2:270m-q8_0-text" {
		t.Errorf("Name() = %q, want %q", o.Name(), "embeddinggemma-2:270m-q8_0-text")
	}
}

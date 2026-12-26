package embed

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestOllamaEmbed drives the Ollama client against an httptest server, so no
// real Ollama instance or network access is ever needed.
func TestOllamaEmbed(t *testing.T) {
	const model = "embeddinggemma-2:270m-q8_0-text"

	texts := []Text{{
		ID:   "q1",
		Body: "¿cómo se instala Go?",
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
			json.NewEncoder(w).Encode(ollamaResponse{Embeddings: [][]float32{goodVec}})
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
		want := "task: search result | query: ¿cómo se instala Go?"
		if len(gotInput) != 1 || gotInput[0] != want {
			t.Errorf("input = %q, want %q", gotInput, want)
		}
	})

	tests := []struct {
		name string
		resp ollamaResponse
	}{
		{"empty vector", ollamaResponse{Embeddings: [][]float32{{}}}},
		{"zero vector", ollamaResponse{Embeddings: [][]float32{make([]float32, 768)}}},
		{
			"vector with NaN",
			ollamaResponse{Embeddings: [][]float32{[]float32{0.1, float32(math.NaN()), 0.3}}},
		},
		{
			"vector count differs",
			ollamaResponse{Embeddings: [][]float32{
				[]float32{0.1, 0.2},
				[]float32{0.3, 0.4},
			}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			o, done := newServer(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(tc.resp)
			})
			defer done()

			if _, err := o.Embed(context.Background(), texts); err == nil {
				t.Fatal("Embed: expected error, got nil")
			}
		})
	}
}

func TestOllamaName(t *testing.T) {
	o := NewOllama()
	if o.Name() != "embeddinggemma-2:270m-q8_0-text" {
		t.Errorf("Name() = %q, want %q", o.Name(), "embeddinggemma-2:270m-q8_0-text")
	}
}
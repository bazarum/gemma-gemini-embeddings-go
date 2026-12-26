package embed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"time"
)

// ollamaModel is the full model tag, so results are repeatable.
const ollamaModel = "embeddinggemma-2:270m-q8_0-text"

// Ollama is an Embedder backed by a local Ollama server.
type Ollama struct {
	host   string
	client *http.Client
}

// compile-time check that Ollama satisfies the contract.
var _ Embedder = (*Ollama)(nil)

// NewOllama builds an Ollama client. The base URL is http://localhost:11434
// unless OLLAMA_HOST overrides it.
func NewOllama() *Ollama {
	host := os.Getenv("OLLAMA_HOST")
	if host == "" {
		host = "http://localhost:11434"
	}
	return &Ollama{host: host, client: &http.Client{Timeout: 2 * time.Minute}}
}

// Name implements Embedder.
func (o *Ollama) Name() string { return ollamaModel }

type ollamaRequest struct {
	Model    string   `json:"model"`
	Prompt   []string `json:"input"`
	Truncate bool     `json:"truncate"`
}

type ollamaResponse struct {
	Embeddings [][]float32 `json:"embeddings"`
	Error      string      `json:"error"`
}

// Embed implements Embedder: it serializes each text with the package prefix
// function, POSTs /api/embed with truncate:false, and validates every vector.
func (o *Ollama) Embed(ctx context.Context, texts []Text) ([][]float32, error) {
	prompts := make([]string, len(texts))
	for i, t := range texts {
		prompts[i] = TextString(t)
	}
	body, err := json.Marshal(ollamaRequest{Model: ollamaModel, Prompt: prompts, Truncate: false})
	if err != nil {
		return nil, fmt.Errorf("embed: serialize request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.host+"/api/embed", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("embed: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := o.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("embed: POST /api/embed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("embed: POST /api/embed: unexpected status %d", resp.StatusCode)
	}
	var out ollamaResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("embed: decode response: %w", err)
	}
	if out.Error != "" {
		return nil, fmt.Errorf("embed: server error: %s", out.Error)
	}
	if len(out.Embeddings) != len(texts) {
		return nil, fmt.Errorf("embed: got %d vectors for %d texts", len(out.Embeddings), len(texts))
	}
	// Each vector is checked against the text it belongs to, so the error
	// names that text's ID (A4 of docs/specs/01-objetivo.md).
	for i, vec := range out.Embeddings {
		id := texts[i].ID
		if len(vec) == 0 {
			return nil, fmt.Errorf("embed: text %q: vector is empty", id)
		}
		for j, v := range vec {
			if math.IsNaN(float64(v)) {
				return nil, fmt.Errorf("embed: text %q: vector has NaN at dimension %d", id, j)
			}
		}
		allZero := true
		for _, v := range vec {
			if v != 0 {
				allZero = false
			}
		}
		if allZero {
			return nil, fmt.Errorf("embed: text %q: vector is all zeros", id)
		}
	}
	return out.Embeddings, nil
}

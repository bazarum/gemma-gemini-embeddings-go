package embed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"time"
)

// ollamaValue holds one decoded JSON number as raw JSON, accepting the
// non-standard literals Infinity, -Infinity and NaN, which Ollama emits for
// broken vectors and encoding/json rejects.
//
// UnmarshalJSON has a pointer receiver on this named type: the decoder only
// calls a custom Unmarshaler through a pointer to a named type, so that is
// the shape used here. The JSON lives in a plain (unexported) field: an
// embedded json.Number makes the decoder treat the type as a number and
// skip the custom method.
type ollamaValue struct {
	raw json.Number
}

func (n *ollamaValue) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		// A quoted literal restored by restoreNonStandardNumbers.
		switch s {
		case "Infinity":
			n.raw = json.Number(fmt.Sprint(math.Inf(1)))
			return nil
		case "-Infinity":
			n.raw = json.Number(fmt.Sprint(math.Inf(-1)))
			return nil
		case "NaN":
			n.raw = json.Number(fmt.Sprint(math.NaN()))
			return nil
		}
		return fmt.Errorf("invalid number %q", s)
	}
	n.raw = json.Number(b)
	return nil
}

// Float32 converts the decoded value to a float32.
func (n ollamaValue) Float32() (float32, error) {
	v, err := strconv.ParseFloat(string(n.raw), 32)
	return float32(v), err
}

// MarshalJSON writes the stored JSON verbatim, so encoding a value produces
// a JSON number, not a string.
func (n ollamaValue) MarshalJSON() ([]byte, error) {
	return []byte(string(n.raw)), nil
}

// newValue builds a decoded number from a float32 value.
func newValue(v float32) ollamaValue {
	return ollamaValue{raw: json.Number(strconv.FormatFloat(float64(v), 'g', -1, 32))}
}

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
	Embeddings [][]ollamaValue `json:"embeddings"`
	Error      string          `json:"error"`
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
		// Ollama explains the failure in the "error" field, for example that
		// the model has not been pulled.
		var fail ollamaResponse
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if json.Unmarshal(data, &fail) == nil && fail.Error != "" {
			return nil, fmt.Errorf("embed: POST /api/embed: status %d: %s", resp.StatusCode, fail.Error)
		}
		return nil, fmt.Errorf("embed: POST /api/embed: unexpected status %d", resp.StatusCode)
	}
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("embed: read response: %w", err)
	}
	// NaN, Infinity and -Infinity are not valid JSON, so they are restored
	// to quoted strings before decoding; ollamaValue turns the strings back
	// into float values (see restoreNonStandardNumbers).
	var out ollamaResponse
	if err := json.Unmarshal(restoreNonStandardNumbers(respBody), &out); err != nil {
		return nil, fmt.Errorf("embed: decode response: %w", err)
	}
	if out.Error != "" {
		return nil, fmt.Errorf("embed: server error: %s", out.Error)
	}
	if len(out.Embeddings) != len(texts) {
		return nil, fmt.Errorf("embed: got %d vectors for %d texts", len(out.Embeddings), len(texts))
	}
	// Each vector is checked against the text it belongs to, so the error
	// names that text's ID (A4 of docs/specs/01-scope.md).
	vectors := make([][]float32, len(out.Embeddings))
	for i, raw := range out.Embeddings {
		id := texts[i].ID
		vec := make([]float32, len(raw))
		for j, f := range raw {
			v, err := f.Float32()
			if err != nil {
				return nil, fmt.Errorf("embed: text %q: invalid number at dimension %d", id, j)
			}
			vec[j] = v
		}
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
		vectors[i] = vec
	}
	return vectors, nil
}

// restoreNonStandardNumbers rewrites a JSON body so the non-standard
// literals Ollama may emit for broken vectors (NaN, Infinity, -Infinity)
// become JSON strings, which ollamaValue turns back into float values.
// Numeric content is never touched: only the literals, matched outside
// string values.
func restoreNonStandardNumbers(body []byte) []byte {
	out := make([]byte, 0, len(body))
	inString := false
	for i := 0; i < len(body); i++ {
		c := body[i]
		if inString {
			out = append(out, c)
			if c == '\\' && i+1 < len(body) {
				i++
				out = append(out, body[i])
			} else if c == '"' {
				inString = false
			}
			continue
		}
		switch {
		case c == '"':
			inString = true
			out = append(out, c)
		case bytes.HasPrefix(body[i:], []byte("-Infinity")):
			out = append(out, `"-Infinity"`...)
			i += len("-Infinity") - 1
		case bytes.HasPrefix(body[i:], []byte("Infinity")):
			out = append(out, `"Infinity"`...)
			i += len("Infinity") - 1
		case bytes.HasPrefix(body[i:], []byte("NaN")):
			out = append(out, `"NaN"`...)
			i += len("NaN") - 1
		default:
			out = append(out, c)
		}
	}
	return out
}

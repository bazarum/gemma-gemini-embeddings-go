package embed

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"time"

	"google.golang.org/genai"
)

// Gemini client configuration, per the "Gemini Embedding 2" section of
// docs/specs/02-architecture.md.
const (
	// geminiModel is the embedding model, with its full tag so results
	// can be repeated.
	geminiModel = "gemini-embedding-2"
	// geminiEnvKey is the environment variable holding the credential.
	// Its value is never written in the repo, the output or the errors.
	geminiEnvKey = "GEMINI_API_KEY"
	// geminiRequestedDims is the dimensionality requested from the API.
	// Embed returns the full vector, once, exactly as the API sent it
	// (spec 05, "Searches"); callers that need fewer dimensions truncate
	// it with vector.Truncate.
	geminiRequestedDims = 3072
	// geminiBatchLimit is the maximum number of texts per request: the
	// API rejects more (spec 05, "Requests").
	geminiBatchLimit = 100
)

// GeminiEmbedder embeds texts with Gemini Embedding 2 through the
// google.golang.org/genai client. It satisfies Embedder.
type GeminiEmbedder struct {
	client *genai.Client

	// cacheDir, when set, keeps the vectors of every batch under their
	// SHA-256 cache key (spec 05, "Cache"): a failed run keeps the
	// vectors its successful batches already stored, and running again
	// asks only for the texts that were missing (criterion C2).
	cacheDir string

	// inputTokens accumulates the input tokens reported in
	// usageMetadata across every batch Embed has sent. Zero means the
	// responses never reported any (spec 05: the report then says
	// "tokens not reported"; the count is never estimated).
	inputTokens int64
}

// geminiOptions lets a caller point the client at a fake server instead of
// the real API, so tests run without network or credentials.
type geminiOptions struct {
	// baseURL overrides the API endpoint; empty means the default.
	baseURL string
	// apiKey overrides the key read from the environment; empty means
	// the environment value. The key value never appears in errors.
	apiKey string
	// cacheDir points the client's vector cache at a directory; empty
	// means no cache.
	cacheDir string
}

// GeminiOption customizes a GeminiEmbedder for tests.
type GeminiOption func(*geminiOptions)

// WithGeminiBaseURL points the client at baseURL, for example an httptest
// server.
func WithGeminiBaseURL(baseURL string) GeminiOption {
	return func(o *geminiOptions) { o.baseURL = baseURL }
}

// WithGeminiCredential sets the credential used by the client instead of
// reading the environment; tests pass a fake value.
func WithGeminiCredential(key string) GeminiOption {
	return func(o *geminiOptions) { o.apiKey = key }
}

// WithGeminiCacheDir points the client's vector cache at dir: the batches
// already received stay there, so a failed run keeps them and running again
// asks only for the texts that were missing (criterion C2).
func WithGeminiCacheDir(dir string) GeminiOption {
	return func(o *geminiOptions) { o.cacheDir = dir }
}

// NewGeminiEmbedder builds a Gemini Embedding 2 client. The credential is
// read from the GEMINI_API_KEY environment variable unless an option
// overrides it; its value is never stored in an error message. opts allow
// injecting a fake server for tests.
func NewGeminiEmbedder(ctx context.Context, opts ...GeminiOption) (*GeminiEmbedder, error) {
	var o geminiOptions
	for _, opt := range opts {
		opt(&o)
	}
	apiKey := o.apiKey
	if apiKey == "" {
		apiKey = os.Getenv(geminiEnvKey)
	}
	if apiKey == "" {
		return nil, fmt.Errorf("embed: %s not set in the environment", geminiEnvKey)
	}
	cfg := &genai.ClientConfig{
		APIKey:  apiKey,
		Backend: genai.BackendGeminiAPI,
		HTTPOptions: genai.HTTPOptions{
			// Retry is owned by Embed (one retry with wait on 429 or
			// 5xx), so the library must not retry on its own.
			RetryOptions: &genai.HTTPRetryOptions{Attempts: ptr(int32(1))},
		},
	}
	if o.baseURL != "" {
		cfg.HTTPOptions.BaseURL = o.baseURL
	}
	client, err := genai.NewClient(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("embed: gemini client: %w", sanitizeGeminiErr(err))
	}
	return &GeminiEmbedder{client: client, cacheDir: o.cacheDir}, nil
}

// NewGeminiEmbedderFromClient wraps an already built genai client. It is
// the seam for injecting a fake server in tests.
func NewGeminiEmbedderFromClient(client *genai.Client) *GeminiEmbedder {
	return &GeminiEmbedder{client: client}
}

// Name returns the model identifier.
func (e *GeminiEmbedder) Name() string { return geminiModel }

// Embed returns one vector of geminiRequestedDims (3,072) dimensions per
// text, in the same order, exactly as the API sent it, without truncation
// (spec 05, "Searches"): code that needs fewer dimensions calls
// vector.Truncate. The texts travel in batches of at most geminiBatchLimit,
// each batch in its own request; the vectors of a batch keep the order of
// its texts. Each text is sent as the single Part of its own Content, with
// the prefix from the "Prefixes" section: the task goes in the prefix, never
// as a task-type field of the request. A failed batch raises an error naming
// the batch and the IDs of its texts, never their content. 429 and 5xx
// responses get a single retry with a wait; if it fails again the error is
// returned. The input tokens of every batch are accumulated from
// usageMetadata; when the responses do not report them the count stays 0.
func (e *GeminiEmbedder) Embed(ctx context.Context, texts []Text) ([][]float32, error) {
	if e.cacheDir != "" {
		return embedCachedBatches(ctx, e, texts, e.cacheDir, geminiBatchLimit)
	}
	return embedBatches(ctx, e, texts, geminiBatchLimit)
}

// embedBatch sends one batch of at most geminiBatchLimit texts in a single
// request and validates its vectors. A failure is reported with the 1-based
// batch number and the IDs of its texts.
func (e *GeminiEmbedder) embedBatch(ctx context.Context, batch int, texts []Text) ([][]float32, error) {
	contents := make([]*genai.Content, len(texts))
	for i, t := range texts {
		contents[i] = genai.NewContentFromText(textWithPrefix(t), genai.RoleUser)
	}
	resp, err := e.embedWithRetry(ctx, contents)
	if err != nil {
		return nil, batchErr(batch, texts, sanitizeGeminiErr(err))
	}
	if resp == nil || len(resp.Embeddings) != len(texts) {
		return nil, batchErr(batch, texts, fmt.Errorf("gemini returned %d vectors for %d texts", vectorsOf(resp), len(texts)))
	}
	if resp.UsageMetadata != nil {
		e.inputTokens += int64(resp.UsageMetadata.PromptTokenCount)
	}
	vectors := make([][]float32, len(texts))
	for i, emb := range resp.Embeddings {
		v, err := validEmbedding(emb.Values)
		if err != nil {
			return nil, batchErr(batch, texts, fmt.Errorf("gemini vector %d (%s): %w", i, texts[i].ID, err))
		}
		vectors[i] = v
	}
	return vectors, nil
}

// vectorsOf counts the embeddings of a response, tolerating a nil response.
func vectorsOf(resp *genai.EmbedContentResponse) int {
	if resp == nil {
		return 0
	}
	return len(resp.Embeddings)
}

// InputTokens returns the input tokens reported in usageMetadata by every
// batch sent through Embed, accumulated across batches. It is 0 when the
// responses never reported any; callers must not treat 0 as an estimate.
func (e *GeminiEmbedder) InputTokens() int64 {
	return e.inputTokens
}

// embedWithRetry sends the whole batch in a single request (the Gemini API
// maps EmbedContent onto batchEmbedContents), retrying exactly once with a
// wait on 429 or 5xx responses. A response carrying an error status counts
// as a failed attempt even when the transport succeeded, so the retry sees
// it too.
func (e *GeminiEmbedder) embedWithRetry(ctx context.Context, contents []*genai.Content) (*genai.EmbedContentResponse, error) {
	dims := int32(geminiRequestedDims)
	cfg := &genai.EmbedContentConfig{OutputDimensionality: &dims}
	resp, err := e.sendEmbedRequest(ctx, contents, cfg)
	if err == nil {
		return resp, nil
	}
	if !isRetryableGeminiErr(err) {
		return nil, sanitizeGeminiErr(err)
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(geminiRetryDelay):
	}
	resp, err = e.sendEmbedRequest(ctx, contents, cfg)
	if err != nil {
		return nil, sanitizeGeminiErr(err)
	}
	return resp, nil
}

// sendEmbedRequest makes one EmbedContent request and turns an error status
// in the response into an error, so a 5xx response is retryable like a
// transport failure.
func (e *GeminiEmbedder) sendEmbedRequest(ctx context.Context, contents []*genai.Content, cfg *genai.EmbedContentConfig) (*genai.EmbedContentResponse, error) {
	resp, err := e.client.Models.EmbedContent(ctx, geminiModel, contents, cfg)
	if err != nil {
		return nil, err
	}
	// A response that carries no embeddings while the texts are there is
	// a failed attempt (a 5xx body the library swallowed): the retry sees
	// it like a transport failure.
	if resp != nil && len(resp.Embeddings) == 0 && len(contents) > 0 {
		return nil, fmt.Errorf("gemini returned no embeddings for %d texts", len(contents))
	}
	return resp, nil
}

// validEmbedding rejects empty, all-zero and NaN vectors. The caller adds
// the ID of the text to the error, so the vector error carries it (A4).
func validEmbedding(v []float32) ([]float32, error) {
	if len(v) == 0 {
		return nil, errors.New("empty vector")
	}
	allZero := true
	for _, x := range v {
		if math.IsNaN(float64(x)) {
			return nil, errors.New("vector contains NaN")
		}
		if x != 0 {
			allZero = false
		}
	}
	if allZero {
		return nil, errors.New("vector of zeros")
	}
	return v, nil
}

// textWithPrefix returns the text to send for t: the full prefixed text.
// The prefix comes from TextString, the single prefix function of the
// package (prefix.go), so the literals of the "Prefixes" section live in
// exactly one place.
func textWithPrefix(t Text) string {
	return TextString(t)
}

// isRetryableGeminiErr reports whether err came from a 429 or 5xx response.
func isRetryableGeminiErr(err error) bool {
	var apiErr genai.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	switch {
	case apiErr.Code == 429:
		return true
	case apiErr.Code >= 500 && apiErr.Code < 600:
		return true
	}
	return false
}

// sanitizeGeminiErr formats a library error for our output. The key value
// never travels in a message: only the status and the library's own error
// code are kept.
func sanitizeGeminiErr(err error) error {
	var apiErr genai.APIError
	if errors.As(err, &apiErr) {
		return fmt.Errorf("gemini API error: status %s (code %d)", apiErr.Status, apiErr.Code)
	}
	return err
}

// geminiRetryDelay is the wait before the single retry on 429 or 5xx.
const geminiRetryDelay = 250 * time.Millisecond

func ptr[T any](v T) *T { return &v }

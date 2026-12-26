package embed

import (
	"context"
	"fmt"
)

// batchEmbedder is the contract of an embedder that can embed one batch of
// texts in a single request, the shape both real clients offer: the texts of
// a batch travel together and the vectors of a batch keep the order of its
// texts. Fake embeds every text without batching and does not implement it;
// embedBatches falls back to Embed for such embedders.
type batchEmbedder interface {
	embedBatch(ctx context.Context, batch int, texts []Text) ([][]float32, error)
}

// embedBatches embeds every text of texts in batches of at most limit texts,
// each batch in its own request (geminiBatchLimit for Gemini,
// ollamaBatchLimit for Ollama; spec 05, "Requests"). The returned vectors
// are one per text, in the order of texts.
//
// The batches already received stay in the cache, so running again asks only
// for the texts that were missing (criterion C2): each batch is embedded
// through embed.Embedder, which caches the vectors it receives, and a failed
// batch stops the run — the error names the batch and the IDs of its texts,
// never their content — while the successful batches keep what they stored.
func embedBatches(ctx context.Context, e Embedder, texts []Text, limit int) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		return nil, fmt.Errorf("embed: batch limit must be positive")
	}
	out := make([][]float32, 0, len(texts))
	for i, batch := range chunks(texts, limit) {
		vecs, err := embedBatch(ctx, e, i+1, batch)
		if err != nil {
			return nil, err
		}
		out = append(out, vecs...)
	}
	return out, nil
}

// embedBatch embeds one batch, reporting a failure with the 1-based batch
// number and the IDs of its texts when the embedder is a real client with an
// embedBatch seam; a plain Embedder is asked for the whole batch as-is.
func embedBatch(ctx context.Context, e Embedder, batch int, texts []Text) ([][]float32, error) {
	if b, ok := e.(batchEmbedder); ok {
		return b.embedBatch(ctx, batch, texts)
	}
	vecs, err := e.Embed(ctx, texts)
	if err != nil {
		return nil, batchErr(batch, texts, err)
	}
	if len(vecs) != len(texts) {
		return nil, batchErr(batch, texts, fmt.Errorf("embedder returned %d vectors for %d texts", len(vecs), len(texts)))
	}
	return vecs, nil
}

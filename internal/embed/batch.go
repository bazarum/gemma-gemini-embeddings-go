package embed

import (
	"context"
	"fmt"
	"strings"
)

// chunks splits texts into consecutive batches of at most size texts. A nil
// or empty slice yields no batches; size must be positive.
func chunks[T any](texts []T, size int) [][]T {
	if size <= 0 {
		panic("embed: chunk size must be positive")
	}
	var out [][]T
	for i := 0; i < len(texts); i += size {
		end := i + size
		if end > len(texts) {
			end = len(texts)
		}
		out = append(out, texts[i:end])
	}
	return out
}

// batchErr reports a failed batch: the 1-based batch number and the IDs of
// its texts, never their content. The underlying failure is kept with %w.
//
// The message has the shape "embed: batch 2 (texts d-011, d-012): <cause>".
func batchErr(batch int, texts []Text, cause error) error {
	ids := make([]string, len(texts))
	for i, t := range texts {
		ids[i] = t.ID
	}
	if cause != nil {
		return fmt.Errorf("embed: batch %d (texts %s): %w", batch, strings.Join(ids, ", "), cause)
	}
	return fmt.Errorf("embed: batch %d (texts %s)", batch, strings.Join(ids, ", "))
}

// sendFunc sends one batch in a single request. batch is 1-based.
type sendFunc func(ctx context.Context, batch int, texts []Text) ([][]float32, error)

// embedBatches sends texts in batches of at most limit and passes on each one
// as it arrives. It stops at the first batch that fails.
func embedBatches(ctx context.Context, texts []Text, limit int, send sendFunc, received func(int, [][]float32) error) error {
	start := 0
	for i, batch := range chunks(texts, limit) {
		vectors, err := send(ctx, i+1, batch)
		if err != nil {
			return err
		}
		if err := received(start, vectors); err != nil {
			return err
		}
		start += len(batch)
	}
	return nil
}

// embedAll is Embed for a BatchEmbedder: every vector, in the order of texts.
func embedAll(ctx context.Context, e BatchEmbedder, texts []Text) ([][]float32, error) {
	out := make([][]float32, 0, len(texts))
	err := e.EmbedBatches(ctx, texts, func(_ int, vectors [][]float32) error {
		out = append(out, vectors...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

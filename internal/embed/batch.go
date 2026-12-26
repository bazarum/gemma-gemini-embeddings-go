package embed

import (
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

package embed

import (
	"errors"
	"strings"
	"testing"
)

// TestChunks checks that chunks splits texts into consecutive batches of at
// most size, keeps the order and covers every text exactly once.
func TestChunks(t *testing.T) {
	texts := make([]Text, 33)
	for i := range texts {
		texts[i] = Text{ID: string(rune('a'+i%26)) + string(rune('0'+i/26))}
	}
	got := chunks(texts, 32)
	if len(got) != 2 {
		t.Fatalf("got %d batches, want 2", len(got))
	}
	if len(got[0]) != 32 {
		t.Errorf("batch 1 has %d texts, want 32", len(got[0]))
	}
	if len(got[1]) != 1 {
		t.Errorf("batch 2 has %d texts, want 1", len(got[1]))
	}
	if got[0][0].ID != texts[0].ID || got[1][0].ID != texts[32].ID {
		t.Error("batches do not keep the order of the texts")
	}

	// Exact multiple: no empty trailing batch.
	if b := chunks(texts[:32], 32); len(b) != 1 || len(b[0]) != 32 {
		t.Errorf("exact multiple gave %d batches, want 1 of 32", len(b))
	}
	// Empty and nil inputs give no batches.
	if b := chunks([]Text(nil), 100); len(b) != 0 {
		t.Errorf("nil input gave %d batches, want 0", len(b))
	}
	// A single text is one batch.
	if b := chunks(texts[:1], 100); len(b) != 1 || b[0][0].ID != texts[0].ID {
		t.Errorf("single text gave %d batches, want 1", len(b))
	}
	// Size larger than the input is one batch.
	if b := chunks(texts, 100); len(b) != 1 || len(b[0]) != 33 {
		t.Errorf("size 100 with 33 texts gave %d batches, want 1 of 33", len(b))
	}
}

// TestBatchErr checks the error format: the 1-based batch number and the IDs
// of its texts, never their content, with the underlying cause wrapped.
func TestBatchErr(t *testing.T) {
	texts := []Text{
		{ID: "d-011", Body: "secret body eleven"},
		{ID: "d-012", Body: "secret body twelve"},
	}
	cause := errors.New("status 400 (code 400)")
	err := batchErr(2, texts, cause)
	msg := err.Error()
	for _, want := range []string{"batch 2", "d-011", "d-012"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q does not mention %q", msg, want)
		}
	}
	if strings.Contains(msg, "secret body") {
		t.Errorf("error %q contains the content of the texts", msg)
	}
	if !errors.Is(err, cause) {
		t.Errorf("error %q does not wrap the cause %v", msg, cause)
	}

	// Without a cause the message still names the batch and the IDs.
	msg = batchErr(1, texts, nil).Error()
	if !strings.Contains(msg, "batch 1") || !strings.Contains(msg, "d-011") {
		t.Errorf("error without cause = %q, want the batch and the IDs", msg)
	}
}

package embed

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
)

// unitVector builds a normalized vector of dim dimensions from a text, the
// same family as Fake's: deterministic and never zero.
func unitVector(body string, dim int) []float32 {
	var state uint64 = 1469598103934665603
	for i := 0; i < len(body); i++ {
		state ^= uint64(body[i])
		state *= 1099511628211
	}
	v := make([]float32, dim)
	var norm float64
	for i := range v {
		state ^= state << 13
		state ^= state >> 7
		state ^= state << 17
		x := 0.5 + float64(state%10000)/10000
		v[i] = float32(x)
		norm += x * x
	}
	norm = math.Sqrt(norm)
	for i := range v {
		v[i] = float32(float64(v[i]) / norm)
	}
	return v
}

// recordingEmbedder records the number of texts of every Embed call and
// returns one vector per text, so tests see the batching from outside.
type recordingEmbedder struct {
	asked []int
}

func (r *recordingEmbedder) Name() string { return "recording" }

func (r *recordingEmbedder) Embed(_ context.Context, texts []Text) ([][]float32, error) {
	r.asked = append(r.asked, len(texts))
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = unitVector(TextString(t), 32)
	}
	return out, nil
}

// TestEmbedBatchesC1 covers criterion C1 at the helper level: 132 texts
// travel in two requests of at most the limit (100 then 32) and the
// vectors keep the order of the texts.
func TestEmbedBatchesC1(t *testing.T) {
	texts := make([]Text, 132)
	for i := range texts {
		texts[i] = Text{ID: fmt.Sprintf("d-%03d", i+1), Body: fmt.Sprintf("body %d", i), Kind: Document}
	}
	rec := &recordingEmbedder{}
	vecs, err := embedBatches(context.Background(), rec, texts, 100)
	if err != nil {
		t.Fatalf("embedBatches: %v", err)
	}
	if len(rec.asked) != 2 || rec.asked[0] != 100 || rec.asked[1] != 32 {
		t.Fatalf("request sizes = %v, want [100 32]", rec.asked)
	}
	if len(vecs) != 132 {
		t.Fatalf("got %d vectors, want 132", len(vecs))
	}
	for i, v := range vecs {
		want := unitVector(TextString(texts[i]), 32)
		for j := range want {
			if v[j] != want[j] {
				t.Fatalf("vector %d does not match its text: the order is broken", i)
			}
		}
	}
}

// failAfterNEmbedder fails the Embed call number n and later.
type failAfterNEmbedder struct{ n int }

func (f *failAfterNEmbedder) Name() string { return "failing" }

func (f *failAfterNEmbedder) Embed(_ context.Context, texts []Text) ([][]float32, error) {
	if f.n <= 0 {
		return nil, errors.New("simulated failure")
	}
	f.n--
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = unitVector(TextString(t), 32)
	}
	return out, nil
}

// TestEmbedBatchesFailureStopsAndNames covers the failure shape of the
// helper: the error names the failed batch and the IDs of its texts, never
// their content. The batches already received are not returned, but they
// were embedded through the embedder, which caches what it received: a run
// over a caching embedder asks only the missing texts the next time (C2).
func TestEmbedBatchesFailureStopsAndNames(t *testing.T) {
	texts := make([]Text, 3)
	for i := range texts {
		texts[i] = Text{ID: fmt.Sprintf("t%d", i), Body: "secret body", Kind: Document}
	}
	_, err := embedBatches(context.Background(), &failAfterNEmbedder{n: 1}, texts, 2)
	if err == nil {
		t.Fatal("a failed batch ended without error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "batch 2") || !strings.Contains(msg, "t2") {
		t.Errorf("error %q does not name the failed batch and its IDs", msg)
	}
	if strings.Contains(msg, "secret body") {
		t.Error("error contains the content of the texts")
	}
}

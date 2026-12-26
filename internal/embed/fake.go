package embed

import (
	"context"
	"crypto/sha256"
	"math"
)

// fakeDim is the fixed dimension of the vectors produced by Fake.
const fakeDim = 32

// fakeName is the name reported by Fake.
const fakeName = "fake"

// Compile-time check that Fake implements Embedder.
var _ Embedder = Fake{}

// Fake is a test embedder: it produces a deterministic vector per text from a
// hash of the text body, with no randomness, no network and no credentials.
// It does not batch: Embed sees all the texts at once and the contract
// (Embedder, Text, Kind) stays intact.
type Fake struct{}

// Name returns the name of this embedder.
func (Fake) Name() string { return fakeName }

// Embed returns one deterministic, normalized vector per text, in the same
// order. It returns an error if the number of vectors does not match the
// number of texts.
func (Fake) Embed(_ context.Context, texts []Text) ([][]float32, error) {
	vectors := make([][]float32, 0, len(texts))
	for _, t := range texts {
		vectors = append(vectors, fakeVector(t.Body))
	}
	if len(vectors) != len(texts) {
		return nil, errFakeCountMismatch
	}
	return vectors, nil
}

// errFakeCountMismatch signals a mismatch between vectors and texts.
var errFakeCountMismatch = errFakeCount("number of vectors does not match the number of texts")

// errFakeCount reports an invalid number of vectors for the given texts.
type errFakeCount string

func (e errFakeCount) Error() string { return "embed: " + string(e) }

// fakeVector builds a deterministic vector from body by hashing it and mapping
// each hash byte to a positive float, then normalizing the vector to norm 1.
func fakeVector(body string) []float32 {
	sum := sha256.Sum256([]byte(body))
	v := make([]float32, fakeDim)
	var norm float64
	for i := range v {
		// Read two bytes per component so values are spread across the range.
		hi := uint16(sum[i%len(sum)])
		lo := uint16(sum[(i+1)%len(sum)])
		bits := hi<<8 | lo
		// Map to [0.5, 1.5): always positive, never zero.
		v[i] = float32(0.5 + float64(bits)/float64(math.MaxUint16))
		norm += float64(v[i]) * float64(v[i])
	}
	norm = math.Sqrt(norm)
	for i := range v {
		v[i] = float32(float64(v[i]) / norm)
	}
	return v
}

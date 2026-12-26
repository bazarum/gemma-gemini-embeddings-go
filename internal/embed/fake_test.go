package embed

import (
	"context"
	"math"
	"reflect"
	"testing"
)

func TestFakeName(t *testing.T) {
	if got := (Fake{}).Name(); got != "fake" {
		t.Errorf("Fake.Name() = %q, want %q", got, "fake")
	}
}

func TestFakeEmbedOneVectorPerTextInOrder(t *testing.T) {
	texts := []Text{
		{ID: "q1", Body: "how to boil water", Kind: Query},
		{ID: "c1", Body: "func main", Kind: CodeQuery},
		{ID: "d1", Title: "kettle", Body: "a kettle boils water", Kind: Document},
	}
	f := Fake{}
	got, err := f.Embed(context.Background(), texts)
	if err != nil {
		t.Fatalf("Embed returned error: %v", err)
	}
	if len(got) != len(texts) {
		t.Fatalf("Embed returned %d vectors for %d texts, want %d", len(got), len(texts), len(texts))
	}
	// The order must match the input order: each vector must equal the
	// vector produced when its text is embedded alone.
	for i, text := range texts {
		solo, err := f.Embed(context.Background(), []Text{text})
		if err != nil {
			t.Fatalf("Embed of single text %d returned error: %v", i, err)
		}
		if !reflect.DeepEqual(got[i], solo[0]) {
			t.Errorf("vector %d does not match the vector of text %d (order mismatch)", i, i)
		}
	}
}

func TestFakeEmbedDeterministic(t *testing.T) {
	texts := []Text{
		{ID: "q1", Body: "same input", Kind: Query},
		{ID: "d1", Body: "another input", Kind: Document},
	}
	f := Fake{}
	first, err := f.Embed(context.Background(), texts)
	if err != nil {
		t.Fatalf("first Embed returned error: %v", err)
	}
	second, err := f.Embed(context.Background(), texts)
	if err != nil {
		t.Fatalf("second Embed returned error: %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Error("Embed is not deterministic: two calls with the same texts returned different vectors")
	}
}

func TestFakeEmbedConstantDimension(t *testing.T) {
	texts := []Text{
		{ID: "q1", Body: "short", Kind: Query},
		{ID: "d1", Body: "a much longer document body than the previous one", Kind: Document},
	}
	got, err := (Fake{}).Embed(context.Background(), texts)
	if err != nil {
		t.Fatalf("Embed returned error: %v", err)
	}
	for i, v := range got {
		if len(v) != fakeDim {
			t.Errorf("vector %d has dimension %d, want %d", i, len(v), fakeDim)
		}
	}
}

func TestFakeEmbedNormalizedWithoutZerosOrNaN(t *testing.T) {
	texts := []Text{
		{ID: "q1", Body: "alpha", Kind: Query},
		{ID: "c1", Body: "beta", Kind: CodeQuery},
		{ID: "d1", Title: "gamma", Body: "gamma document", Kind: Document},
	}
	got, err := (Fake{}).Embed(context.Background(), texts)
	if err != nil {
		t.Fatalf("Embed returned error: %v", err)
	}
	const tolerance = 1e-6
	for i, v := range got {
		var sumSq float64
		for j, x := range v {
			if math.IsNaN(float64(x)) {
				t.Errorf("vector %d component %d is NaN", i, j)
				continue
			}
			if x == 0 {
				t.Errorf("vector %d component %d is zero", i, j)
			}
			if x <= 0 {
				t.Errorf("vector %d component %d is not positive: %v", i, j, x)
			}
			sumSq += float64(x) * float64(x)
		}
		if norm := math.Sqrt(sumSq); math.Abs(norm-1) > tolerance {
			t.Errorf("vector %d has norm %v, want 1 (tolerance %v)", i, norm, tolerance)
		}
	}
}

func TestFakeEmbedNoTextsNoVectors(t *testing.T) {
	got, err := (Fake{}).Embed(context.Background(), nil)
	if err != nil {
		t.Fatalf("Embed(nil) returned error: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("Embed(nil) returned %d vectors, want 0", len(got))
	}
	got, err = (Fake{}).Embed(context.Background(), []Text{})
	if err != nil {
		t.Fatalf("Embed(empty) returned error: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("Embed(empty) returned %d vectors, want 0", len(got))
	}
}

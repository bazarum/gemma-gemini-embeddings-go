package vector

import (
	"errors"
	"math"
	"testing"
)

func TestNormalizeUnitLength(t *testing.T) {
	// Hand-computed: norm([3,4]) = 5, so Normalize gives [0.6, 0.8].
	got := Normalize([]float32{3, 4})
	want := []float32{0.6, 0.8}
	for i := range want {
		if math.Abs(float64(got[i]-want[i])) > 1e-6 {
			t.Fatalf("Normalize([3,4]) = %v, want %v", got, want)
		}
	}
}

func TestNormalizeInvalid(t *testing.T) {
	nan := float32(math.NaN())
	for name, v := range map[string][]float32{
		"empty":    {},
		"zero":     {0, 0, 0},
		"with NaN": {1, nan, 2},
	} {
		if got := Normalize(v); got != nil {
			t.Errorf("Normalize(%s) = %v, want nil", name, got)
		}
	}
}

func TestTruncateRenormalizes(t *testing.T) {
	// Hand-computed: first two dims of [6,8,12] are [6,8], norm 10,
	// so Truncate([6,8,12], 2) = [0.6, 0.8], NOT [6, 8] (A2).
	v := []float32{6, 8, 12}
	got := Truncate(v, 2)
	want := []float32{0.6, 0.8}
	for i := range want {
		if math.Abs(float64(got[i]-want[i])) > 1e-6 {
			t.Fatalf("Truncate([6,8,12], 2) = %v, want %v", got, want)
		}
	}
	// If the re-normalization step were removed, Truncate(v, n) would
	// differ from Normalize(Truncate(v, n)); assert the identity.
	for _, n := range []int{0, 1, 2, 3, 10} {
		tr := Truncate(v, n)
		norm := Normalize(tr)
		if len(tr) == 0 {
			if tr != nil {
				t.Fatalf("Truncate(v, %d) not empty", n)
			}
			continue
		}
		for i := range tr {
			if math.Abs(float64(tr[i]-norm[i])) > 1e-6 {
				t.Fatalf("Truncate(v, %d) = %v not normalized (Normalize = %v)", n, tr, norm)
			}
		}
	}
}

func TestCosineHandComputed(t *testing.T) {
	cases := []struct {
		name string
		a, b []float32
		want float32
	}{
		{"identical", []float32{1, 2, 3}, []float32{1, 2, 3}, 1},
		{"orthogonal", []float32{1, 0}, []float32{0, 1}, 0},
		{"opposite", []float32{1, 0}, []float32{-1, 0}, -1},
		{"45 degrees", []float32{1, 1}, []float32{1, 0}, float32(math.Sqrt2 / 2)},
	}
	for _, c := range cases {
		got, err := Cosine(c.a, c.b)
		if err != nil {
			t.Errorf("Cosine(%s): %v", c.name, err)
			continue
		}
		if math.Abs(float64(got-c.want)) > 1e-6 {
			t.Errorf("Cosine(%s) = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCosineDifferentSizeIsErrorNoResult(t *testing.T) {
	// A3: different sizes yield an error and no result value.
	got, err := Cosine([]float32{1, 2, 3}, []float32{1, 2})
	if !errors.Is(err, ErrDifferentSize) {
		t.Fatalf("Cosine with different sizes: err = %v, want ErrDifferentSize", err)
	}
	if got != 0 {
		t.Fatalf("Cosine with different sizes returned result %v, want none", got)
	}
	got, err = Cosine([]float32{}, []float32{1})
	if !errors.Is(err, ErrDifferentSize) || got != 0 {
		t.Fatalf("Cosine empty vs one element: got %v, err %v", got, err)
	}
}

func TestCosineInvalidVectors(t *testing.T) {
	nan := float32(math.NaN())
	cases := []struct {
		name string
		a, b []float32
	}{
		{"zero vs unit", []float32{0, 0}, []float32{1, 0}},
		{"unit vs NaN", []float32{1, 0}, []float32{nan, 0}},
	}
	for _, c := range cases {
		if got, err := Cosine(c.a, c.b); err == nil {
			t.Errorf("Cosine(%s) = %v, want error", c.name, got)
		}
	}
}

func TestTopKHandComputed(t *testing.T) {
	// Hand-computed: scores [0.1, 0.9, 0.5, 0.9], k=3.
	// Highest is 0.9 at indices 1 and 3 (tie, lower index first),
	// then 0.5 at index 2. Expected order: [1, 3, 2].
	got := TopK([]float32{0.1, 0.9, 0.5, 0.9}, 3)
	want := []int{1, 3, 2}
	if len(got) != len(want) {
		t.Fatalf("TopK k=3 returned %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("TopK k=3 returned %v, want %v", got, want)
		}
	}
}

func TestTopKEffects(t *testing.T) {
	scores := []float32{5, 1, 3}
	if got := TopK(scores, 0); len(got) != 0 {
		t.Errorf("TopK k=0 returned %v, want empty", got)
	}
	if got := TopK(scores, -1); len(got) != 0 {
		t.Errorf("TopK k=-1 returned %v, want empty", got)
	}
	// k larger than the slice returns every index sorted.
	want := []int{0, 2, 1}
	if got := TopK(scores, 10); len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("TopK k=10 returned %v, want %v", got, want)
	}
	if got := TopK(nil, 3); len(got) != 0 {
		t.Errorf("TopK on nil returned %v, want empty", got)
	}
}

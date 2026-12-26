// Table tests for the eval metrics. Every expected value is worked out by
// hand and shown next to its case. Standard library only: no network, no
// models and no external data.
package eval

import "testing"

func TestHit(t *testing.T) {
	tests := []struct {
		name    string
		rank, k int
		want    bool
	}{
		{"rank 1 counts at 1", 1, 1, true},
		{"rank 2 does not count at 1", 2, 1, false},
		{"rank 2 counts in the top 5", 2, 5, true},
		{"rank 5 is the last one that counts", 5, 5, true},
		{"rank 6 is outside the top 5", 6, 5, false},
		{"rank 0 means not found", 0, 5, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Hit(tc.rank, tc.k); got != tc.want {
				t.Errorf("Hit(%d, %d) = %v, want %v", tc.rank, tc.k, got, tc.want)
			}
		})
	}
}

func TestMRR(t *testing.T) {
	tests := []struct {
		name string
		rank int
		want float64
	}{
		{"rank 1: 1/1", 1, 1},
		{"rank 2: 1/2", 2, 0.5},
		{"rank 10, the limit: 1/10", 10, 0.1},
		{"rank 11 is outside", 11, 0},
		{"rank 0 means not found", 0, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := MRR(tc.rank, 10); got != tc.want {
				t.Errorf("MRR(%d, 10) = %v, want %v", tc.rank, got, tc.want)
			}
		})
	}
}

func TestLatencyStats(t *testing.T) {
	sixty := make([]float64, 60)
	for i := range sixty {
		sixty[i] = float64(i + 1)
	}
	tests := []struct {
		name        string
		samples     []float64
		median, p95 float64
	}{
		// Sorted: 10, 20, 30, 40, 100. Middle value 30; p95 is position
		// ceil(0.95*5) = 5, so 100.
		{"five samples, unsorted", []float64{100, 30, 10, 40, 20}, 30, 100},
		// Middle values 30 and 31; p95 is position ceil(0.95*60) = 57.
		{"sixty questions", sixty, 30.5, 57},
		{"no samples", nil, 0, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			median, p95 := LatencyStats(tc.samples)
			if median != tc.median || p95 != tc.p95 {
				t.Errorf("got median %v and p95 %v, want %v and %v", median, p95, tc.median, tc.p95)
			}
		})
	}
}

func TestVectorBytes(t *testing.T) {
	for dims, want := range map[int]int{1: 4, 128: 512, 768: 3072, 3072: 12288} {
		if got := VectorBytes(dims); got != want {
			t.Errorf("VectorBytes(%d) = %d, want %d", dims, got, want)
		}
	}
}

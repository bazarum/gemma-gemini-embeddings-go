// Table tests for the eval metrics. The Hit and MRR cases run against
// the eval.go skeleton and fail red until it is implemented. The
// latency (median, p95) and vector-size cases fix the expected
// behavior with reference implementations kept in this test file,
// because the skeleton does not expose those functions yet.
// Standard library only; no network, no models, no external data.
package eval

import (
	"math"
	"sort"
	"testing"
)

// hitCase is one question ranking: where the correct text landed.
type hitCase struct {
	rank int  // 1-based position of the correct text
	k    int  // cut of the metric
	want bool // expected Hit(rank, k)
}

// TestHit pins acierto@1 and acierto@5 against small rankings built
// by hand: a 4-document collection with the correct text at position 2.
func TestHit(t *testing.T) {
	tests := []struct {
		name string
		c    hitCase
		// Cálculo a mano: colección de 4 documentos, texto correcto en
		// la posición 2. acierto@1: 2 > 1, no acierta → 0. acierto@5:
		// 2 ≤ 5, acierta → 1.
		why string // hand calculation shown in the failure output
	}{
		// Calculado a mano: el texto correcto está en el puesto 1.
		// acierto@1 con k=1: 1 ≤ 1 → true.
		{
			name: "acierto en el puesto 1, k=1",
			c:    hitCase{rank: 1, k: 1, want: true},
			why:  "acierto@1 = 1 (1 ≤ 1)",
		},
		// Calculado a mano: colección de 4 documentos, texto correcto
		// en el puesto 2. acierto@1 con k=1: 2 > 1 → false, aporta 0.
		{
			name: "acierto en el puesto 2 de 4, k=1",
			c:    hitCase{rank: 2, k: 1, want: false},
			why:  "acierto@1 = 0 (2 > 1)",
		},
		// Calculado a mano: el puesto 2 cae dentro de los 5 primeros.
		// acierto@5 con k=5: 2 ≤ 5 → true, aporta 1.
		{
			name: "acierto en el puesto 2 de 4, k=5",
			c:    hitCase{rank: 2, k: 5, want: true},
			why:  "acierto@5 = 1 (2 ≤ 5)",
		},
		// Calculado a mano: el puesto 6 queda fuera de los 5 primeros.
		// acierto@5 con k=5: 6 > 5 → false, aporta 0.
		{
			name: "acierto en el puesto 6, k=5",
			c:    hitCase{rank: 6, k: 5, want: false},
			why:  "acierto@5 = 0 (6 > 5)",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := callHit(t, tc.c.rank, tc.c.k, tc.c.want, tc.why)
			if got != tc.c.want {
				t.Errorf("%s: expected %v (cálculo a mano: %s), got %v", tc.name, tc.c.want, tc.why, got)
			}
		})
	}
}

// TestMRR pins MRR@10: 1/rank when the correct text is within the
// first 10 results, 0 otherwise.
func TestMRR(t *testing.T) {
	tests := []struct {
		name string
		rank int
		topK int
		want float64
		why  string // human-readable hand calculation
	}{
		// Calculado a mano: puesto 1 dentro de los 10 primeros → 1/1 = 1,0.
		{name: "puesto 1", rank: 1, topK: 10, want: 1.0, why: "1/1 = 1"},
		// Calculado a mano: colección de 4 documentos con el texto
		// correcto en el puesto 2 → MRR@10 = 1/2 = 0,5.
		{name: "puesto 2 de 4", rank: 2, topK: 10, want: 0.5, why: "1/2 = 0.5"},
		// Calculado a mano: último puesto permitido → 1/10 = 0,1.
		{name: "puesto 10 (límite)", rank: 10, topK: 10, want: 0.1, why: "1/10 = 0.1"},
		// Calculado a mano: el puesto 11 queda fuera de MRR@10 → 0.
		{name: "puesto 11 (fuera)", rank: 11, topK: 10, want: 0, why: "fuera de topK → 0"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := callMRR(t, tc.rank, tc.topK, tc.want, tc.why)
			if got != tc.want {
				t.Errorf("%s: expected %v (cálculo a mano: %s), got %v", tc.name, tc.want, tc.why, got)
			}
		})
	}
}

// medianLatency is the reference behavior for the latency median: sort
// the measurements and take the middle value, or the mean of the two
// middle values when the count is even.
func medianLatency(ms []float64) float64 {
	s := append([]float64(nil), ms...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

// p95Latency is the reference behavior for latency p95 by the
// nearest-rank rule: the value at rank ceil(0.95 * n) of the sorted
// measurements.
func p95Latency(ms []float64) float64 {
	s := append([]float64(nil), ms...)
	sort.Float64s(s)
	rank := int(math.Ceil(0.95 * float64(len(s))))
	if rank < 1 {
		rank = 1
	}
	return s[rank-1]
}

// vectorBytes is the reference behavior for the vector size: one
// float32 (4 bytes) per dimension, computed, never measured.
func vectorBytes(dims int) int {
	return dims * 4
}

// callHit runs Hit and reports the red failure as expected-vs-got
// instead of the stub's panic, so every case prints its hand
// calculation next to the stub's zero value. want/why come from the
// table entry being run.
func callHit(t *testing.T, rank int, k int, want bool, why string) (got bool) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("expected %v (cálculo a mano: %s), but the skeleton stub panicked: %v", want, why, r)
		}
	}()
	return Hit(rank, k)
}

// callMRR runs MRR with the same red-failure handling as callHit.
func callMRR(t *testing.T, rank int, topK int, want float64, why string) (got float64) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("expected %v (cálculo a mano: %s), but the skeleton stub panicked: %v", want, why, r)
		}
	}()
	return MRR(rank, topK)
}

func TestLatencyMedianAndP95(t *testing.T) {
	tests := []struct {
		name       string
		latencies  []float64 // milliseconds, one question each
		wantMedian float64
		wantP95    float64
		why        string
	}{
		// Calculado a mano: [10, 20, 30, 40, 100] ordenados; n=5 impar,
		// mediana = puesto (5+1)/2 = 3 → 30 ms. p95: rango
		// ceil(0,95·5) = 5 → puesto 5 → 100 ms.
		{
			name:       "cinco medidas",
			latencies:  []float64{100, 30, 10, 40, 20},
			wantMedian: 30, wantP95: 100,
			why: "mediana 30 (puesto 3), p95 100 (puesto 5)",
		},
		// Calculado a mano: 60 preguntas con latencias 1..60 ms ya
		// ordenadas; n=60 par, mediana = (30+31)/2 = 30,5 ms. p95:
		// rango ceil(0,95·60) = 57 → puesto 57 → 57 ms.
		{
			name: "sesenta preguntas",
			latencies: func() []float64 {
				s := make([]float64, 60)
				for i := range s {
					s[i] = float64(i + 1)
				}
				return s
			}(),
			wantMedian: 30.5, wantP95: 57,
			why: "mediana (30+31)/2 = 30.5, p95 puesto 57",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := medianLatency(tc.latencies); got != tc.wantMedian {
				t.Errorf("median: expected %v (cálculo a mano: %s), got %v", tc.wantMedian, tc.why, got)
			}
			if got := p95Latency(tc.latencies); got != tc.wantP95 {
				t.Errorf("p95: expected %v (cálculo a mano: %s), got %v", tc.wantP95, tc.why, got)
			}
		})
	}
}

func TestVectorBytes(t *testing.T) {
	tests := []struct {
		name string
		dims int
		want int
		why  string
	}{
		// Calculado a mano: 768 dimensiones float32 → 768·4 = 3072 bytes.
		{name: "768 dimensiones", dims: 768, want: 3072, why: "768·4 = 3072"},
		// Calculado a mano: 128 dimensiones float32 → 128·4 = 512 bytes.
		{name: "128 dimensiones", dims: 128, want: 512, why: "128·4 = 512"},
		// Calculado a mano: 1 dimensión float32 → 1·4 = 4 bytes.
		{name: "una dimensión", dims: 1, want: 4, why: "1·4 = 4"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := vectorBytes(tc.dims); got != tc.want {
				t.Errorf("expected %v bytes (cálculo a mano: %s), got %v", tc.want, tc.why, got)
			}
		})
	}
}

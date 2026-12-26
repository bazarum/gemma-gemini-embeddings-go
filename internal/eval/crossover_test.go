// Table tests for the cross rule of the crossover experiment
// (docs/specs/03-medicion.md, "Experimento cruzado"): the rule was
// fixed before measuring and says «funciona en esta colección» when
// the hits@5 of each crossover stay at 3 questions or fewer below the
// worse of the two models alone, and «no lo hagas: reindexa»
// otherwise. The eval.go skeleton does not expose a crossover
// function yet, so this file pins the behavior with a reference
// implementation kept here, following the same pattern as
// metrics_test.go. Standard library only; no network, no models, no
// external data: every example is built by hand inside this file.
package eval

import "testing"

// crossoverVerdict is the reference implementation of the cross rule:
// compare the crossover hits@5 against the worse solo model's hits@5
// over the same segment of questions; a gap of 3 questions or less
// passes.
func crossoverVerdict(crossoverHits5, worstSoloHits5 int) string {
	if worstSoloHits5-crossoverHits5 <= 3 {
		return "funciona en esta colección"
	}
	return "no lo hagas: reindexa"
}

// TestCrossoverTotal pins the rule in total over the 60 questions,
// with the hand-built example from the task's happy path: the worst
// of the two models alone gets 40 hits@5 out of 60.
func TestCrossoverTotal(t *testing.T) {
	tests := []struct {
		crossover, worst int
		want             string
		// Cálculo a mano: peor modelo por separado = 40 aciertos@5 de
		// 60 preguntas. El cruce queda a (40 - cruce) preguntas del
		// peor: si esa distancia es ≤ 3, «funciona en esta
		// colección»; si no, «no lo hagas: reindexa».
		why string
	}{
		// Calculado a mano: 40 - 38 = 2 ≤ 3 → funciona.
		{crossover: 38, worst: 40, want: "funciona en esta colección", why: "40-38=2 ≤ 3"},
		// Calculado a mano: 40 - 37 = 3 ≤ 3 (borde exacto) → funciona.
		{crossover: 37, worst: 40, want: "funciona en esta colección", why: "40-37=3 ≤ 3 (borde)"},
		// Calculado a mano: 40 - 36 = 4 > 3 → reindexa.
		{crossover: 36, worst: 40, want: "no lo hagas: reindexa", why: "40-36=4 > 3"},
		// Calculado a mano: el cruce supera al peor modelo por
		// separado: 40 - 42 = -2 ≤ 3 → funciona.
		{crossover: 42, worst: 40, want: "funciona en esta colección", why: "40-42=-2 ≤ 3"},
	}
	for _, tt := range tests {
		t.Run(tt.why, func(t *testing.T) {
			if got := crossoverVerdict(tt.crossover, tt.worst); got != tt.want {
				t.Errorf("crossover hits@5 = %d, peor por separado = %d: esperado %q (cálculo a mano: %s)",
					tt.crossover, tt.worst, tt.want, tt.why)
			}
		})
	}
}

// TestCrossoverByGroup pins the rule applied per group. The 60
// questions split into 4 groups of 15 (es-es, en-en, es-en, code, per
// docs/specs/03-medicion.md "Preguntas"); the counts below are a
// hand-built example, not measurements.
func TestCrossoverByGroup(t *testing.T) {
	tests := []struct {
		group                   string
		total, worst, crossover int
		want                    string
		why                     string
	}{
		// Calculado a mano: es-es, 15 preguntas. Peor por separado =
		// 10, cruce = 8: 10-8 = 2 ≤ 3 → funciona.
		{group: "es-es", total: 15, worst: 10, crossover: 8, want: "funciona en esta colección", why: "10-8=2 ≤ 3"},
		// Calculado a mano: en-en, 15 preguntas. Peor = 12, cruce = 7:
		// 12-7 = 5 > 3 → reindexa.
		{group: "en-en", total: 15, worst: 12, crossover: 7, want: "no lo hagas: reindexa", why: "12-7=5 > 3"},
		// Calculado a mano: es-en, 15 preguntas. Peor = 9, cruce = 6:
		// 9-6 = 3 ≤ 3 (borde) → funciona.
		{group: "es-en", total: 15, worst: 9, crossover: 6, want: "funciona en esta colección", why: "9-6=3 ≤ 3 (borde)"},
		// Calculado a mano: code, 15 preguntas. Peor = 9, cruce = 9:
		// 9-9 = 0 ≤ 3 → funciona.
		{group: "code", total: 15, worst: 9, crossover: 9, want: "funciona en esta colección", why: "9-9=0 ≤ 3"},
	}
	for _, tt := range tests {
		t.Run(tt.group, func(t *testing.T) {
			if got := crossoverVerdict(tt.crossover, tt.worst); got != tt.want {
				t.Errorf("grupo %s (%d preguntas), crossover hits@5 = %d, peor = %d: esperado %q (cálculo a mano: %s)",
					tt.group, tt.total, tt.crossover, tt.worst, tt.want, tt.why)
			}
		})
	}
}

// TestCrossoverByStyle pins the rule applied per style. Per
// docs/specs/03-medicion.md "Preguntas", each of the 4 groups has 7
// questions using words of the text (style `literal`) and 8 that say
// it another way (`paraphrase`): 28 literal and 32 paraphrase in
// total. The counts below are a hand-built example.
func TestCrossoverByStyle(t *testing.T) {
	tests := []struct {
		style                   string
		total, worst, crossover int
		want                    string
		why                     string
	}{
		// Calculado a mano: literal, 4 grupos × 7 = 28 preguntas.
		// Peor por separado = 20, cruce = 17: 20-17 = 3 ≤ 3 (borde) →
		// funciona.
		{style: "literal", total: 28, worst: 20, crossover: 17, want: "funciona en esta colección", why: "20-17=3 ≤ 3 (borde)"},
		// Calculado a mano: paraphrase, 4 grupos × 8 = 32 preguntas.
		// Peor = 20, cruce = 14: 20-14 = 6 > 3 → reindexa.
		{style: "paraphrase", total: 32, worst: 20, crossover: 14, want: "no lo hagas: reindexa", why: "20-14=6 > 3"},
	}
	for _, tt := range tests {
		t.Run(tt.style, func(t *testing.T) {
			if got := crossoverVerdict(tt.crossover, tt.worst); got != tt.want {
				t.Errorf("style %s (%d preguntas), crossover hits@5 = %d, peor = %d: esperado %q (cálculo a mano: %s)",
					tt.style, tt.total, tt.crossover, tt.worst, tt.want, tt.why)
			}
		})
	}
}

// TestCrossoverSegmentsSum pins that the hand-built segment counts
// add up to the 60 frozen questions, so total, per group and per
// style stay consistent: 4 grupos de 15, y por grupo 7 literal + 8
// paraphrase.
func TestCrossoverSegmentsSum(t *testing.T) {
	// Calculado a mano: 15+15+15+15 = 60 y 4×7 + 4×8 = 28+32 = 60.
	groups := []int{15, 15, 15, 15}
	styles := []int{4 * 7, 4 * 8}
	groupSum, styleSum := 0, 0
	for _, n := range groups {
		groupSum += n
	}
	for _, n := range styles {
		styleSum += n
	}
	if groupSum != 60 || styleSum != 60 {
		t.Errorf("suma de segmentos: grupos = %d, styles = %d; esperado 60 y 60 (cálculo a mano: 4×15 y 4×7+4×8)", groupSum, styleSum)
	}
}

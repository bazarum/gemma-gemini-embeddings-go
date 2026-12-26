package eval

import "testing"

// TestCrossoverWorks pins the rule set before measuring in
// docs/specs/03-measurement.md: a crossed run works on this collection if its
// top 5 hits are within 3 questions of the worse model on its own.
func TestCrossoverWorks(t *testing.T) {
	tests := []struct {
		name           string
		worst, crossed int
		want           bool
	}{
		{"2 below", 40, 38, true},
		{"3 below, the limit", 40, 37, true},
		{"4 below", 40, 36, false},
		{"better than the worse model", 40, 42, true},
		{"same hits", 9, 9, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CrossoverWorks(tc.worst, tc.crossed); got != tc.want {
				t.Errorf("CrossoverWorks(%d, %d) = %v, want %v", tc.worst, tc.crossed, got, tc.want)
			}
		})
	}
}

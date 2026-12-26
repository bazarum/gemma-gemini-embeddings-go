package eval

// crossoverMaxGap is the rule fixed before measuring (docs/specs/03-medicion.md):
// the crossover works if its hits@5 stays at 3 questions or fewer from the
// worse of the two models run alone.
const crossoverMaxGap = 3

// compareTieMaxGap: two searchers tie on this sample when the number of
// questions only one of them hits differs by 5 or fewer.
const compareTieMaxGap = 5

// CrossoverWorks reports whether a crossed run (one searcher indexing with a
// model and querying with the other) stays at 3 questions or fewer from the
// worse of the two models run alone, in hits@5.
func CrossoverWorks(worstStandaloneHits5 int, crossoverHits5 int) bool {
	return crossoverHits5 >= worstStandaloneHits5-crossoverMaxGap
}

// CompareSearchers compares two searchers by the questions each one alone
// hits and the other misses: onlyFirst and onlySecond. When the difference
// is 5 or fewer it reports a tie on this sample ("empate en esta muestra");
// otherwise it reports "not a tie".
func CompareSearchers(onlyFirst int, onlySecond int) string {
	gap := onlyFirst - onlySecond
	if gap < 0 {
		gap = -gap
	}
	if gap <= compareTieMaxGap {
		return "empate en esta muestra"
	}
	return "not a tie"
}

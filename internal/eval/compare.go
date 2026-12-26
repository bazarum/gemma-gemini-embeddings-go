package eval

// Rules fixed before measuring (docs/specs/03-measurement.md).
const (
	crossoverMaxGap = 3 // hits a cross may be below the worse model
	tieMaxGap       = 5 // questions of difference that still count as a tie
)

// Comparison counts the questions only one of two searches gets in the top 5.
type Comparison struct {
	First      string   `json:"first"`
	Second     string   `json:"second"`
	OnlyFirst  []string `json:"only_first"`
	OnlySecond []string `json:"only_second"`
	Verdict    string   `json:"verdict"`
}

func compare(a, b Search, questions []Question) Comparison {
	c := Comparison{First: a.Name, Second: b.Name, OnlyFirst: []string{}, OnlySecond: []string{}}
	for i, q := range questions {
		hitA, hitB := Hit(a.ranks[i], 5), Hit(b.ranks[i], 5)
		switch {
		case hitA && !hitB:
			c.OnlyFirst = append(c.OnlyFirst, q.ID)
		case hitB && !hitA:
			c.OnlySecond = append(c.OnlySecond, q.ID)
		}
	}
	switch gap := len(c.OnlyFirst) - len(c.OnlySecond); {
	case gap > tieMaxGap:
		c.Verdict = a.Name + " ahead"
	case -gap > tieMaxGap:
		c.Verdict = b.Name + " ahead"
	default:
		c.Verdict = "tie on this sample"
	}
	return c
}

// Cross compares a crossed search with the worse of the two models on its own.
type Cross struct {
	Name       string `json:"name"`
	Hits5      int    `json:"hits_at_5"`
	Worse      string `json:"worse_model"`
	WorseHits5 int    `json:"worse_model_hits_at_5"`
	Verdict    string `json:"verdict"`
}

func judgeCross(cross, a, b Search) Cross {
	worse := a
	if b.Total.Hits5 < a.Total.Hits5 {
		worse = b
	}
	c := Cross{Name: cross.Name, Hits5: cross.Total.Hits5, Worse: worse.Name, WorseHits5: worse.Total.Hits5, Verdict: "don't do it: reindex"}
	if c.Hits5 >= c.WorseHits5-crossoverMaxGap {
		c.Verdict = "works on this collection"
	}
	return c
}

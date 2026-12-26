package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// FakeWarning opens the report of the fake model.
const FakeWarning = "Fake model: these figures measure nothing"

// RunInfo says when, where and with what the measurement was made.
type RunInfo struct {
	Date          string `json:"date"`
	Commit        string `json:"commit"`
	Go            string `json:"go"`
	OS            string `json:"os"`
	Processor     string `json:"processor"`
	OllamaVersion string `json:"ollama_version,omitempty"`
	GemmaDigest   string `json:"gemma_digest,omitempty"`
	GeminiModel   string `json:"gemini_model,omitempty"`
	CorpusSHA256  string `json:"corpus_sha256"`
	QueriesSHA256 string `json:"queries_sha256"`
	Documents     int    `json:"documents"`
}

// Cost comes from the tokens the API reports, never from an estimate.
type Cost struct {
	InputTokens     int64   `json:"input_tokens"`
	PricePerMillion float64 `json:"dollars_per_million"`
	Dollars         float64 `json:"dollars"`
}

// NewCost returns nil when the API did not report tokens.
func NewCost(tokens int64, price float64) *Cost {
	if tokens <= 0 {
		return nil
	}
	return &Cost{InputTokens: tokens, PricePerMillion: price, Dollars: float64(tokens) / 1e6 * price}
}

// DimensionCheck compares a vector cut here with one requested short.
type DimensionCheck struct {
	Dims   int     `json:"dimensions"`
	Cosine float32 `json:"cosine"`
	OK     bool    `json:"ok"`
}

// NewDimensionCheck accepts a cosine of 0.999 or more.
func NewDimensionCheck(dims int, cosine float32) *DimensionCheck {
	return &DimensionCheck{Dims: dims, Cosine: cosine, OK: cosine >= 0.999}
}

// QuestionRanks is the rank of the answer in each search. 0 means it is not in
// the results.
type QuestionRanks struct {
	ID    string         `json:"id"`
	Ranks map[string]int `json:"ranks"`
}

// Report is results.json. It has identifiers and figures, never texts.
type Report struct {
	Notes          []string        `json:"notes,omitempty"`
	Run            RunInfo         `json:"run"`
	Searches       []Search        `json:"searches"`
	Comparisons    []Comparison    `json:"comparisons"`
	Crossover      []Cross         `json:"crossover"`
	Latency        []Latency       `json:"latency"`
	Cost           *Cost           `json:"cost"`
	CostNote       string          `json:"cost_note,omitempty"`
	DimensionCheck *DimensionCheck `json:"dimension_check,omitempty"`
	Questions      []QuestionRanks `json:"questions"`
}

// SetResults copies the results of the searches into the report.
func (r *Report) SetResults(res *Results, questions []Question) {
	r.Searches, r.Comparisons, r.Crossover = res.Searches, res.Comparisons, res.Crossover
	for i, q := range questions {
		ranks := map[string]int{}
		for _, s := range res.Searches {
			ranks[s.Name] = s.ranks[i]
		}
		r.Questions = append(r.Questions, QuestionRanks{ID: q.ID, Ranks: ranks})
	}
}

// Write saves results.json and summary.md in dir. Call it only when everything
// went well: until then, earlier results stay as they were.
func (r *Report) Write(dir string) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(dir, "results.json"), append(data, '\n')); err != nil {
		return err
	}
	return writeFile(filepath.Join(dir, "summary.md"), []byte(r.Markdown()))
}

// Markdown says the same as results.json, in tables.
func (r *Report) Markdown() string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	table := func(header ...string) {
		line("| %s |", strings.Join(header, " | "))
		line("|%s", strings.Repeat("---|", len(header)))
	}

	for _, n := range r.Notes {
		line("%s\n", n)
	}
	line("# Results\n")
	line("%d documents and %d questions. Hits are the questions whose right answer is in the first result or in the top 5.\n", r.Run.Documents, len(r.Questions))
	table("Search", "Hits@1", "Hits@5", "MRR@10", "Bytes per vector")
	for _, s := range r.Searches {
		size := "—"
		if s.Bytes > 0 {
			size = fmt.Sprint(s.Bytes)
		}
		line("| %s | %s | %.3f | %s |", s.Name, hits(s.Total), s.Total.MRR10, size)
	}

	segments := func(title string, of func(Search) map[string]Score) {
		names := map[string]bool{}
		for _, s := range r.Searches {
			for n := range of(s) {
				names[n] = true
			}
		}
		sorted := make([]string, 0, len(names))
		for n := range names {
			sorted = append(sorted, n)
		}
		sort.Strings(sorted)
		line("\n## %s\n\nEach cell: hits@1, hits@5 and MRR@10.\n", title)
		table(append([]string{"Search"}, sorted...)...)
		for _, s := range r.Searches {
			cells := []string{s.Name}
			for _, n := range sorted {
				sc := of(s)[n]
				cells = append(cells, fmt.Sprintf("%d/%d · %d/%d · %.3f", sc.Hits1, sc.Questions, sc.Hits5, sc.Questions, sc.MRR10))
			}
			line("| %s |", strings.Join(cells, " | "))
		}
	}
	segments("By group", func(s Search) map[string]Score { return s.ByGroup })
	segments("By style", func(s Search) map[string]Score { return s.ByStyle })

	line("\n## Comparisons\n\nQuestions only one of the two gets in the top 5. A difference of 5 or less is a tie.\n")
	table("First", "Second", "Only first", "Only second", "Verdict")
	for _, c := range r.Comparisons {
		line("| %s | %s | %d | %d | %s |", c.First, c.Second, len(c.OnlyFirst), len(c.OnlySecond), c.Verdict)
	}

	if len(r.Crossover) > 0 {
		line("\n## Crossover\n\nIndex with one model, ask with the other. It works if it is within 3 hits of the worse model on its own.\n")
		table("Search", "Hits@5", "Worse model", "Its hits@5", "Verdict")
		for _, c := range r.Crossover {
			line("| %s | %d | %s | %d | %s |", c.Name, c.Hits5, c.Worse, c.WorseHits5, c.Verdict)
		}
	}

	line("\n## Latency\n")
	if len(r.Latency) == 0 {
		line("Not measured.")
	} else {
		line("One question at a time, without cache, after a warm-up. Gemini includes the network.\n")
		table("Model", "Median (ms)", "p95 (ms)", "Questions")
		for _, l := range r.Latency {
			line("| %s | %.1f | %.1f | %d |", l.Model, l.MedianMs, l.P95Ms, l.Questions)
		}
	}

	line("\n## Cost\n")
	if r.Cost == nil {
		line("%s", r.CostNote)
	} else {
		line("Gemini: %d input tokens at $%.2f per million, $%.6f.", r.Cost.InputTokens, r.Cost.PricePerMillion, r.Cost.Dollars)
	}

	if d := r.DimensionCheck; d != nil {
		line("\n## Dimensions check\n")
		if !d.OK {
			line("**Warning:** cutting the vector here is not the same as asking for a short one.\n")
		}
		line("Cosine between a Gemini vector cut to %d here and the same text requested at %d: %.6f.", d.Dims, d.Dims, d.Cosine)
	}

	line("\n## Run\n")
	table("Field", "Value")
	for _, f := range [][2]string{
		{"Date", r.Run.Date}, {"Commit", r.Run.Commit}, {"Go", r.Run.Go}, {"System", r.Run.OS}, {"Processor", r.Run.Processor},
		{"Ollama", r.Run.OllamaVersion}, {"EmbeddingGemma 2 digest", r.Run.GemmaDigest}, {"Gemini model", r.Run.GeminiModel},
		{"corpus.jsonl SHA-256", r.Run.CorpusSHA256}, {"queries.jsonl SHA-256", r.Run.QueriesSHA256},
	} {
		if f[1] != "" {
			line("| %s | %s |", f[0], f[1])
		}
	}

	line("\n## Rank of the right answer\n\nA dash means it is not in the results.\n")
	header := []string{"Question"}
	for _, s := range r.Searches {
		header = append(header, s.Name)
	}
	table(header...)
	for _, q := range r.Questions {
		cells := []string{q.ID}
		for _, s := range r.Searches {
			cell := "—"
			if rank := q.Ranks[s.Name]; rank > 0 {
				cell = fmt.Sprint(rank)
			}
			cells = append(cells, cell)
		}
		line("| %s |", strings.Join(cells, " | "))
	}
	return b.String()
}

func hits(s Score) string {
	return fmt.Sprintf("%d/%d | %d/%d", s.Hits1, s.Questions, s.Hits5, s.Questions)
}

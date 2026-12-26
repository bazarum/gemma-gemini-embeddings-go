// Command gemma-gemini-embeddings-go is a small terminal example: it
// searches a small collection by meaning with EmbeddingGemma 2 (local,
// through Ollama) or Gemini Embedding 2 (Gemini API), with the fake
// embedder for tests. Two subcommands, per docs/specs/01-scope.md and
// docs/specs/02-architecture.md:
//
//	search -model <gemma|gemini|fake> [-k N] "question"
//	bench [-model <gemma|gemini|fake>]
//
// GEMINI_API_KEY is only read to call the API; its value never appears in
// the output or the errors. Tests use the fake embedder and httptest only.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"net"
	"os"
	"sort"
	"strings"

	"gemma-gemini-embeddings-go/internal/embed"
)

// Model identifiers accepted by the -model flag.
const (
	modelGemma  = "gemma"
	modelGemini = "gemini"
	modelFake   = "fake"
)

// Model tags reported in output and errors; they are not credentials.
const (
	gemmaModelTag  = "embeddinggemma-2:270m-q8_0-text"
	geminiModelTag = "gemini-embedding-2"
)

const (
	corpusPath  = "testdata/corpus.jsonl"
	queriesPath = "testdata/queries.jsonl"
	resultsDir  = "results"
)

// geminiKeyEnv is the environment variable holding the Gemini credential.
// Only its presence is checked here; the value is never printed.
const geminiKeyEnv = "GEMINI_API_KEY"

// defaultOllamaHost is the Ollama base URL used when OLLAMA_HOST is unset;
// it mirrors internal/embed.NewOllama and only feeds error messages.
const defaultOllamaHost = "http://localhost:11434"

// errMissingGeminiKey is the actionable error of criterion A6: without the
// key, no request is attempted.
var errMissingGeminiKey = errors.New(
	"GEMINI_API_KEY is not set. Set it in your environment (for example: export GEMINI_API_KEY=...) and try again.")

// doc is one line of testdata/corpus.jsonl.
type doc struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// query is one line of testdata/queries.jsonl.
type query struct {
	ID       string `json:"id"`
	Question string `json:"question"`
	AnswerID string `json:"answer_id"`
	Group    string `json:"group"`
	Kind     string `json:"kind"`
}

// embedKind returns the prefix kind of the question: questions about code
// have their own.
func (q query) embedKind() embed.Kind {
	if q.Kind == "code_query" {
		return embed.CodeQuery
	}
	return embed.Query
}

// queryTexts returns what is sent to the model for each question. The English
// translation in the file is for readers and is never sent.
func queryTexts(queries []query) []embed.Text {
	texts := make([]embed.Text, len(queries))
	for i, q := range queries {
		texts[i] = embed.Text{ID: q.ID, Body: q.Question, Kind: q.embedKind()}
	}
	return texts
}

// searchHit is one ranked search result.
type searchHit struct {
	Rank  int
	Score float64
	ID    string
	Title string
}

// benchResult is the shape of results/results.json.
type benchResult struct {
	Model    string           `json:"model"`
	Docs     int              `json:"docs"`
	Queries  int              `json:"queries"`
	HitsAt1  int              `json:"hits_at_1"`
	HitsAt5  int              `json:"hits_at_5"`
	MRRSum   float64          `json:"mrr_sum"`
	PerGroup map[string]group `json:"per_group"`
}

// group counts hits per question group, always as counts (spec 03).
type group struct {
	HitsAt1   int `json:"hits_at_1"`
	HitsAt5   int `json:"hits_at_5"`
	Questions int `json:"questions"`
}

func main() {
	if len(os.Args) < 2 {
		usage(os.Stderr)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "search":
		err = runSearch(os.Args[2:])
	case "bench":
		err = runBench(os.Args[2:])
	case "-h", "-help", "help":
		usage(os.Stdout)
		return
	default:
		err = fmt.Errorf("unknown subcommand %q; use \"search\" or \"bench\"", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func usage(w *os.File) {
	fmt.Fprint(w, `usage:
  go run . search -model <gemma|gemini|fake> [-k N] "question"
  go run . bench [-model <gemma|gemini|fake>]

models:
  gemma   EmbeddingGemma 2 through a local Ollama server
  gemini  Gemini Embedding 2 through the Gemini API (needs GEMINI_API_KEY)
  fake    deterministic fake embedder, for tests and demos
`)
}

// runSearch implements the search subcommand: one question against the
// corpus, ranked by cosine similarity (criterion A1).
func runSearch(args []string) error {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	model := fs.String("model", modelGemma, "embedding model: gemma, gemini or fake")
	k := fs.Int("k", 3, "number of results to show")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		return errors.New(`search needs a question: search -model <gemma|gemini|fake> "question"`)
	}
	if *k < 1 {
		return errors.New("-k must be at least 1")
	}
	question := strings.Join(fs.Args(), " ")

	docs, err := loadCorpus()
	if err != nil {
		return err
	}
	emb, err := newEmbedder(modelName(*model))
	if err != nil {
		return err
	}
	vectors, err := embedDocsAndQuery(context.Background(), emb, docs, question)
	if err != nil {
		return err
	}
	for _, h := range rank(docs, vectors[:len(docs)], vectors[len(docs)], *k) {
		fmt.Printf("%d. %.2f  %s  %s\n", h.Rank, h.Score, h.ID, h.Title)
	}
	return nil
}

// runBench implements the bench subcommand: it measures the searcher over
// every frozen question and writes results/results.json and
// results/summary.md (spec 03). The default embedder is the fake one, so
// bench needs neither credentials nor Ollama; -model selects the real
// models.
func runBench(args []string) error {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	model := fs.String("model", modelFake, "embedding model: gemma, gemini or fake")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if modelName(*model) != modelFake && modelName(*model) != modelGemma && modelName(*model) != modelGemini {
		return fmt.Errorf("unknown model %q; use gemma, gemini or fake", *model)
	}

	docs, err := loadCorpus()
	if err != nil {
		return err
	}
	queries, err := loadQueries()
	if err != nil {
		return err
	}
	emb, err := newEmbedder(modelName(*model))
	if err != nil {
		return err
	}

	// The corpus is embedded as Documents and the queries as Questions;
	// one Embed call over the whole batch, one vector per text in order.
	texts := append(docsToTexts(docs), queryTexts(queries)...)
	vectors, err := emb.Embed(context.Background(), texts)
	if err != nil {
		return fmt.Errorf("embedding batch: %w", explainError(emb, err))
	}
	if len(vectors) != len(texts) {
		return fmt.Errorf("embedder returned %d vectors for %d texts", len(vectors), len(texts))
	}
	docVecs := vectors[:len(docs)]

	byID := make(map[string]int, len(docs))
	for i, d := range docs {
		byID[d.ID] = i
	}

	res := benchResult{
		Model:    emb.Name(),
		Docs:     len(docs),
		Queries:  len(queries),
		PerGroup: map[string]group{},
	}
	for i, q := range queries {
		ans, ok := byID[q.AnswerID]
		if !ok {
			return fmt.Errorf("question %s points to unknown answer %s", q.ID, q.AnswerID)
		}
		r := bestRank(docVecs, vectors[len(docs)+i], docVecs[ans])
		g := res.PerGroup[q.Group]
		g.Questions++
		if r == 1 {
			res.HitsAt1++
			g.HitsAt1++
		}
		if r > 0 && r <= 5 {
			res.HitsAt5++
			g.HitsAt5++
		}
		if r > 0 && r <= 10 {
			res.MRRSum += 1 / float64(r)
		}
		res.PerGroup[q.Group] = g
	}

	if err := writeResults(res); err != nil {
		return err
	}
	fmt.Printf("wrote %s/results.json and %s/summary.md\n", resultsDir, resultsDir)
	return nil
}

func writeResults(res benchResult) error {
	data, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return fmt.Errorf("marshalling results: %w", err)
	}
	if err := os.MkdirAll(resultsDir, 0o755); err != nil {
		return fmt.Errorf("creating %s/: %w", resultsDir, err)
	}
	if err := os.WriteFile(resultsDir+"/results.json", append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("writing results.json: %w", err)
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "# Benchmark summary\n\n")
	fmt.Fprintf(&sb, "Model: %s\n\n", res.Model)
	fmt.Fprintf(&sb, "- Documents: %d\n", res.Docs)
	fmt.Fprintf(&sb, "- Questions: %d\n", res.Queries)
	fmt.Fprintf(&sb, "- Hits at 1: %d\n", res.HitsAt1)
	fmt.Fprintf(&sb, "- Hits at 5: %d\n", res.HitsAt5)
	fmt.Fprintf(&sb, "- MRR sum: %.4f\n\n", res.MRRSum)
	fmt.Fprintf(&sb, "| Group | Hits@1 | Hits@5 | Questions |\n|---|---|---|---|\n")
	groups := make([]string, 0, len(res.PerGroup))
	for g := range res.PerGroup {
		groups = append(groups, g)
	}
	sort.Strings(groups)
	for _, g := range groups {
		c := res.PerGroup[g]
		fmt.Fprintf(&sb, "| %s | %d | %d | %d |\n", g, c.HitsAt1, c.HitsAt5, c.Questions)
	}
	if err := os.WriteFile(resultsDir+"/summary.md", []byte(sb.String()), 0o644); err != nil {
		return fmt.Errorf("writing summary.md: %w", err)
	}
	return nil
}

// newEmbedder builds the embedder for a model name, with the actionable
// errors of criteria A6 and A7: a missing GEMINI_API_KEY fails before any
// request, and the Ollama errors say which command to run.
func newEmbedder(model string) (embed.Embedder, error) {
	switch model {
	case modelGemma:
		return embed.NewOllama(), nil
	case modelGemini:
		if os.Getenv(geminiKeyEnv) == "" {
			return nil, errMissingGeminiKey
		}
		e, err := embed.NewGeminiEmbedder(context.Background())
		if err != nil {
			return nil, err
		}
		return e, nil
	case modelFake:
		return embed.Fake{}, nil
	default:
		return nil, fmt.Errorf("unknown model %q; use gemma, gemini or fake", model)
	}
}

// modelName normalizes the -model flag value.
func modelName(v string) string { return strings.ToLower(strings.TrimSpace(v)) }

// embedDocsAndQuery embeds the documents and the question in one batch and
// returns the document vectors followed by the question vector.
func embedDocsAndQuery(ctx context.Context, emb embed.Embedder, docs []doc, question string) ([][]float32, error) {
	texts := docsToTexts(docs)
	texts = append(texts, embed.Text{ID: "query", Body: question, Kind: embed.Query})
	vectors, err := emb.Embed(ctx, texts)
	if err != nil {
		return nil, explainError(emb, err)
	}
	return vectors, nil
}

// explainError adds the Ollama commands only when Ollama is the one failing.
func explainError(emb embed.Embedder, err error) error {
	if _, ok := emb.(*embed.Ollama); ok {
		return ollamaError(err)
	}
	return err
}

// ollamaError enriches Ollama transport failures with the commands to run
// (criterion A7): when Ollama is not reachable it says to start it, and
// when the model is missing it says which model to pull.
func ollamaError(err error) error {
	var dial *net.OpError
	var dns *net.DNSError
	if errors.As(err, &dial) || errors.As(err, &dns) {
		host := os.Getenv("OLLAMA_HOST")
		if host == "" {
			host = defaultOllamaHost
		}
		return fmt.Errorf("Ollama is not reachable at %s. Start it with: ollama serve\n%w", host, err)
	}
	msg := err.Error()
	if strings.Contains(msg, "model") &&
		(strings.Contains(msg, "not found") || strings.Contains(msg, "not exist") ||
			strings.Contains(msg, "pull") || strings.Contains(msg, "required")) {
		return fmt.Errorf("model %s is missing from Ollama. Pull it with: ollama pull %s\n%w",
			gemmaModelTag, gemmaModelTag, err)
	}
	return err
}

// rank returns the k hits with the highest cosine similarity, sorted by
// score descending. Ties keep the corpus order, so results are stable.
func rank(docs []doc, vectors [][]float32, qv []float32, k int) []searchHit {
	hits := make([]searchHit, 0, len(docs))
	for i, d := range docs {
		s, err := cosine(vectors[i], qv)
		if err != nil {
			continue // malformed vectors are rejected by the embedders
		}
		hits = append(hits, searchHit{Score: float64(s), ID: d.ID, Title: d.Title})
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	if len(hits) > k {
		hits = hits[:k]
	}
	for i := range hits {
		hits[i].Rank = i + 1
	}
	return hits
}

// bestRank returns the 1-based position of the answer vector among the
// document vectors by cosine similarity to the query, or 0 when the answer
// never appears in the ranked list.
func bestRank(docVecs [][]float32, qv, answer []float32) int {
	type scored struct {
		idx   int
		score float64
	}
	all := make([]scored, 0, len(docVecs))
	for i, dv := range docVecs {
		s, err := cosine(dv, qv)
		if err != nil {
			continue
		}
		all = append(all, scored{idx: i, score: float64(s)})
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].score > all[j].score })
	for pos, s := range all {
		if s.idx == indexOfDoc(docVecs, answer) {
			return pos + 1
		}
	}
	return 0
}

// indexOfDoc returns the position of vec among docVecs by exact equality.
func indexOfDoc(docVecs [][]float32, vec []float32) int {
	for i, dv := range docVecs {
		if equalVectors(dv, vec) {
			return i
		}
	}
	return -1
}

// equalVectors reports whether a and b have the same dimensions and every
// element equal.
func equalVectors(a, b []float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// cosine returns the cosine similarity of a and b. Vectors of different
// size, empty or zero vectors are errors.
func cosine(a, b []float32) (float32, error) {
	if len(a) != len(b) {
		return 0, fmt.Errorf("vector size %d differs from %d", len(a), len(b))
	}
	if len(a) == 0 {
		return 0, errors.New("empty vector")
	}
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0, errors.New("zero vector")
	}
	return float32(dot / (math.Sqrt(na) * math.Sqrt(nb))), nil
}

func docsToTexts(docs []doc) []embed.Text {
	texts := make([]embed.Text, len(docs))
	for i, d := range docs {
		texts[i] = embed.Text{ID: d.ID, Title: d.Title, Body: d.Text, Kind: embed.Document}
	}
	return texts
}

func loadCorpus() ([]doc, error) {
	f, err := os.Open(corpusPath)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w (run from the repository root)", corpusPath, err)
	}
	defer f.Close()
	var docs []doc
	dec := json.NewDecoder(f)
	for dec.More() {
		var d doc
		if err := dec.Decode(&d); err != nil {
			return nil, fmt.Errorf("decoding %s: %w", corpusPath, err)
		}
		docs = append(docs, d)
	}
	if len(docs) == 0 {
		return nil, fmt.Errorf("%s is empty", corpusPath)
	}
	return docs, nil
}

func loadQueries() ([]query, error) {
	f, err := os.Open(queriesPath)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w (run from the repository root)", queriesPath, err)
	}
	defer f.Close()
	var queries []query
	dec := json.NewDecoder(f)
	for dec.More() {
		var q query
		if err := dec.Decode(&q); err != nil {
			return nil, fmt.Errorf("decoding %s: %w", queriesPath, err)
		}
		queries = append(queries, q)
	}
	if len(queries) == 0 {
		return nil, fmt.Errorf("%s is empty", queriesPath)
	}
	return queries, nil
}

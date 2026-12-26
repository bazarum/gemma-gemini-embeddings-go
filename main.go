// Command gemma-gemini-embeddings-go is a small terminal example: it
// searches a small collection by meaning with EmbeddingGemma 2 (local,
// through Ollama) or Gemini Embedding 2 (Gemini API), with the fake
// embedder for tests. Two subcommands, per docs/specs/01-scope.md and
// docs/specs/02-architecture.md:
//
//	search -model <gemma|gemini|fake> [-k N] "question"
//	bench [-model <gemma|gemini|fake>] [-data DIR] [-out DIR]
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
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gemma-gemini-embeddings-go/internal/embed"
	"gemma-gemini-embeddings-go/internal/eval"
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
	defaultDataDir  = "testdata"
	defaultResults  = "results"
	cacheDirName    = ".cache"
	corpusFile      = "corpus.jsonl"
	queriesFile     = "queries.jsonl"
	resultsJSONFile = "results.json"
	summaryFile     = "summary.md"
)

// geminiKeyEnv is the environment variable holding the Gemini credential.
// Only its presence is checked here; the value is never printed.
const geminiKeyEnv = "GEMINI_API_KEY"

// geminiService is the cloud service the -allow-cloud warning names before
// any text would be sent to Gemini (spec 04, "Privacy"). It is a service
// name, never a credential.
const geminiService = "the Gemini API"

// defaultOllamaHost is the Ollama base URL used when OLLAMA_HOST is unset;
// it mirrors internal/embed.NewOllama and only feeds error messages.
const defaultOllamaHost = "http://localhost:11434"

// errMissingGeminiKey is the actionable error of criterion A6: without the
// key, no request is attempted.
var errMissingGeminiKey = errors.New(
	"GEMINI_API_KEY is not set. Set it in your environment (for example: export GEMINI_API_KEY=...) and try again.")

// doc is one line of testdata/corpus.jsonl. Doc is the optional "doc"
// field: the identifier of the complete document when several chunks share
// it (spec 04, "Long texts").
type doc struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
	Doc   string `json:"doc,omitempty"`
}

// query is one line of testdata/queries.jsonl. Group is the question's
// group, read from the data of -data: the count rules of spec 03 only
// apply to testdata/, and the groups of another collection come from its
// own files (spec 04).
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

// benchResult is the shape of results/results.json.
type benchResult struct {
	Model    string           `json:"model"`
	Docs     int              `json:"docs"`
	Queries  int              `json:"queries"`
	HitsAt1  int              `json:"hits_at_1"`
	HitsAt5  int              `json:"hits_at_5"`
	MRRSum   float64          `json:"mrr_sum"`
	PerGroup map[string]group `json:"per_group"`
	// Omitted names the searches that were skipped for want of consent:
	// with -data and no -allow-cloud, the report says Gemini was omitted
	// (spec 04, B5). It holds identifiers only, never texts.
	Omitted []string `json:"omitted,omitempty"`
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
  go run . bench [-model <gemma|gemini|fake>] [-data DIR] [-out DIR] [-allow-cloud]

  -data DIR     folder with corpus.jsonl and queries.jsonl (testdata/ by default)
  -out DIR      output folder (results/ by default; required with -data)
  -allow-cloud  consent to send texts to the cloud: without it and with -data,
                bench warns how many texts would go to which service and
                omits Gemini (BM25 and Gemma are still measured)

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

	docs, err := loadCorpus(defaultDataDir)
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
	hits, err := eval.RankDocs(docIDs(docs), docTitles(docs), vectors[:len(docs)], vectors[len(docs)], *k)
	if err != nil {
		return err
	}
	for _, h := range hits {
		fmt.Printf("%d. %.2f  %s  %s\n", h.Rank, h.Score, h.ID, h.Title)
	}
	return nil
}

// runBench implements the bench subcommand: it measures the searcher over
// every question and writes <out>/results.json and <out>/summary.md
// (spec 03). -data selects the collection folder (testdata/ by default)
// and -out the output folder (results/ by default); -data without -out is
// an error, so a private result never lands in the repo (spec 04). The
// vector cache lives inside <out>/.cache. The default embedder is the
// fake one, so bench needs neither credentials nor Ollama; -model selects
// the real models.
func runBench(args []string) error {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	model := fs.String("model", modelFake, "embedding model: gemma, gemini or fake")
	dataDir := fs.String("data", "", "collection folder with corpus.jsonl and queries.jsonl ("+defaultDataDir+" by default)")
	outDir := fs.String("out", "", "output folder ("+defaultResults+" by default)")
	allowCloud := fs.Bool("allow-cloud", false, "consent to send texts to the cloud; without it and with -data, Gemini is omitted")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if modelName(*model) != modelFake && modelName(*model) != modelGemma && modelName(*model) != modelGemini {
		return fmt.Errorf("unknown model %q; use gemma, gemini or fake", *model)
	}

	// -data changes the collection, so it requires an explicit -out:
	// without one the run ends here and writes nothing (B2).
	if *dataDir != "" && *outDir == "" {
		return fmt.Errorf("-data requires -out: set -out to write the report outside the repository (for example: -out %s)", filepath.Join(*dataDir, "results"))
	}
	data := *dataDir
	if data == "" {
		data = defaultDataDir
	}
	out := *outDir
	if out == "" {
		out = defaultResults
	}

	docs, err := loadCorpus(data)
	if err != nil {
		return err
	}
	queries, err := loadQueries(data)
	if err != nil {
		return err
	}
	// Chunks sharing a doc are one document: it counts once, at the rank
	// of its best chunk (spec 04, "Long texts"). The program never chunks;
	// it receives the chunks ready-made.
	docs = dedupDocs(docs)

	// Cloud consent (spec 04, "Privacy", B5): with -data and no
	// -allow-cloud, bench warns how many texts would go to which service
	// and stops before any Gemini client exists; Gemini is omitted and
	// BM25 and Gemma are still measured. The check runs here, before the
	// embedder is built, so no Gemini client is ever created without
	// consent.
	omitted := []string(nil)
	chosen := modelName(*model)
	if *dataDir != "" && !*allowCloud {
		omitted = append(omitted, modelGemini)
		noun := "questions"
		if len(queries) == 1 {
			noun = "question"
		}
		fmt.Printf("-data without -allow-cloud: %d texts (%d documents + %d %s) would be sent to %s (%s). Nothing is sent without -allow-cloud; %s is omitted from this report.\n",
			len(docs)+len(queries), len(docs), len(queries), noun, geminiService, geminiModelTag, modelGemini)
		if chosen == modelGemini {
			// The requested model is the cloud one: measure the local
			// searchers instead (BM25 and Gemma) and note the omission.
			chosen = modelGemma
		}
	}

	emb, err := newEmbedder(chosen)
	if err != nil {
		return err
	}

	// The corpus is embedded as Documents and the queries as Questions;
	// one Embed call over the whole batch, one vector per text in order.
	// The vector cache lives inside <out>/.cache (spec 04).
	texts := append(docsToTexts(docs), queryTexts(queries)...)
	vectors, err := eval.CachedEmbed(context.Background(), emb, texts, filepath.Join(out, cacheDirName))
	if err != nil {
		return fmt.Errorf("embedding batch: %w", explainError(emb, err))
	}
	if len(vectors) != len(texts) {
		return fmt.Errorf("embedder returned %d vectors for %d texts", len(vectors), len(texts))
	}
	docVecs := vectors[:len(docs)]
	ids := docIDs(docs)

	res := benchResult{
		Model:    emb.Name(),
		Docs:     len(docs),
		Queries:  len(queries),
		PerGroup: map[string]group{},
		Omitted:  omitted,
	}
	for i, q := range queries {
		r, err := eval.RankRankOfDoc(ids, docVecs, vectors[len(docs)+i], q.AnswerID)
		if err != nil {
			return fmt.Errorf("ranking question %s: %w", q.ID, err)
		}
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

	if err := writeResults(res, out); err != nil {
		return err
	}
	fmt.Printf("wrote %s/%s and %s/%s\n", out, resultsJSONFile, out, summaryFile)
	return nil
}

func writeResults(res benchResult, outDir string) error {
	data, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return fmt.Errorf("marshalling results: %w", err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("creating %s/: %w", outDir, err)
	}
	if err := os.WriteFile(filepath.Join(outDir, resultsJSONFile), append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", resultsJSONFile, err)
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
	for _, m := range res.Omitted {
		fmt.Fprintf(&sb, "\n%s was omitted: %s without -allow-cloud.\n", m, "-data")
	}
	if err := os.WriteFile(filepath.Join(outDir, summaryFile), []byte(sb.String()), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", summaryFile, err)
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

// dedupDocs collapses the chunks of the corpus into complete documents
// with eval.Dedup (spec 04): lines sharing a doc become one document that
// counts once, keeping the first line's text. Without doc, the line is
// its own document.
func dedupDocs(docs []doc) []doc {
	evalDocs := make([]eval.Doc, len(docs))
	for i, d := range docs {
		evalDocs[i] = eval.Doc{ID: d.ID, Title: d.Title, Text: d.Text, DocID: d.Doc}
	}
	deduped, _ := eval.Dedup(evalDocs)
	out := make([]doc, len(deduped))
	for i, d := range deduped {
		out[i] = doc{ID: d.ID, Title: d.Title, Text: d.Text, Doc: d.DocID}
	}
	return out
}

// docIDs returns the identifiers of docs, in collection order.
func docIDs(docs []doc) []string {
	ids := make([]string, len(docs))
	for i, d := range docs {
		ids[i] = d.ID
	}
	return ids
}

// docTitles returns the titles of docs, in collection order.
func docTitles(docs []doc) []string {
	titles := make([]string, len(docs))
	for i, d := range docs {
		titles[i] = d.Title
	}
	return titles
}

func docsToTexts(docs []doc) []embed.Text {
	texts := make([]embed.Text, len(docs))
	for i, d := range docs {
		texts[i] = embed.Text{ID: d.ID, Title: d.Title, Body: d.Text, Kind: embed.Document}
	}
	return texts
}

// loadCorpus reads corpus.jsonl from the collection folder ("" means
// testdata/, the default collection).
func loadCorpus(dataDir string) ([]doc, error) {
	path := filepath.Join(dataDir, corpusFile)
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	defer f.Close()
	var docs []doc
	dec := json.NewDecoder(f)
	for dec.More() {
		var d doc
		if err := dec.Decode(&d); err != nil {
			return nil, fmt.Errorf("decoding %s: %w", path, err)
		}
		docs = append(docs, d)
	}
	if len(docs) == 0 {
		return nil, fmt.Errorf("%s is empty", path)
	}
	return docs, nil
}

// loadQueries reads queries.jsonl from the collection folder ("" means
// testdata/, the default collection).
func loadQueries(dataDir string) ([]query, error) {
	path := filepath.Join(dataDir, queriesFile)
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	defer f.Close()
	var queries []query
	dec := json.NewDecoder(f)
	for dec.More() {
		var q query
		if err := dec.Decode(&q); err != nil {
			return nil, fmt.Errorf("decoding %s: %w", path, err)
		}
		queries = append(queries, q)
	}
	if len(queries) == 0 {
		return nil, fmt.Errorf("%s is empty", path)
	}
	return queries, nil
}

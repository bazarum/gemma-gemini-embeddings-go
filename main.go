// Command gemma-gemini-embeddings-go is a small terminal example: it
// searches a small collection by meaning with EmbeddingGemma 2 (local,
// through Ollama) or Gemini Embedding 2 (Gemini API), with the fake
// embedder for tests. Two subcommands, per docs/specs/01-scope.md and
// docs/specs/02-architecture.md:
//
//	search -model <gemma|gemini|fake> [-k N] "question"
//	bench [-models <list>] [-latency] [-out <dir>] [-data <dir>] [-allow-cloud]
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
	"sort"
	"strings"

	"gemma-gemini-embeddings-go/internal/embed"
	"gemma-gemini-embeddings-go/internal/eval"
)

// Model identifiers accepted by the -model and -models flags.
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
	defaultDataDir = "testdata"
	defaultOutDir  = "results"
)

// geminiKeyEnv is the environment variable holding the Gemini credential.
// Only its presence is checked here; the value is never printed.
const geminiKeyEnv = "GEMINI_API_KEY"

// defaultOllamaHost is the Ollama base URL used when OLLAMA_HOST is unset;
// it mirrors internal/embed.NewOllama and only feeds error messages.
const defaultOllamaHost = "http://localhost:11434"

// The phrases the bench output and report carry (spec 04, spec 05).
const (
	fakeBanner = "Fake model: these figures measure nothing"
	// skippedGeminiNote says Gemini was skipped; it goes to the output and
	// into the report when gemini was in -models but -allow-cloud was not.
	skippedGeminiNote = "Gemini was skipped: run with -allow-cloud to send texts to the Gemini API."
	// latencyNotMeasured is said when -latency was not passed.
	latencyNotMeasured = "Latency was not measured: run with -latency to measure it."
)

// errMissingGeminiKey is the actionable error of criterion A6: without the
// key, no request is attempted.
var errMissingGeminiKey = errors.New(
	"GEMINI_API_KEY is not set. Set it in your environment (for example: export GEMINI_API_KEY=...) and try again.")

// doc is one line of a corpus.jsonl: "doc" holds the identifier of the
// complete document when a line is one chunk of a longer one (spec 04).
type doc struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
	Doc   string `json:"doc"`
}

// query is one line of a queries.jsonl.
type query struct {
	ID       string `json:"id"`
	Question string `json:"question"`
	AnswerID string `json:"answer_id"`
	Group    string `json:"group"`
	Kind     string `json:"kind"`
	Style    string `json:"style"`
}

// embedKind returns the prefix kind of the question: questions about code
// have their own.
func (q query) embedKind() embed.Kind {
	if q.Kind == "code_query" {
		return embed.CodeQuery
	}
	return embed.Query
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

// modelSearcher pairs one bench searcher with an embedder, so a failure can
// carry the commands of the model that failed (criterion A7). Crossovers
// join two candidates: the ask side first, then the index side.
type modelSearcher struct {
	searcher eval.Searcher
	emb      embed.Embedder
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
  go run . bench [-models gemma,gemini] [-latency] [-out DIR] [-data DIR] [-allow-cloud]

models:
  gemma   EmbeddingGemma 2 through a local Ollama server
  gemini  Gemini Embedding 2 through the Gemini API (needs GEMINI_API_KEY)
  fake    deterministic fake embedder, for tests and demos

bench options:
  -models       comma-separated list of models; "gemma,gemini" by default.
                "fake" cannot be combined with other models and needs -out.
  -data         folder with corpus.jsonl and queries.jsonl; "testdata" by
                default. Changing it requires -out, so a private result does
                not end up in the repo.
  -out          output folder for the report; "results" by default. The
                vector cache goes inside it.
  -latency      also measures latency (median and p95, milliseconds).
  -allow-cloud  allows sending texts to the Gemini API. Without it, bench
                warns before any Gemini request and only continues with it.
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

// runBench implements the bench subcommand (specs 04 and 05): it checks
// every option, data, key and output folder before calling any model, then
// ranks every question and writes the report at the end. The vector cache
// goes inside -out.
func runBench(args []string) error {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	models := fs.String("models", modelGemma+","+modelGemini, "comma-separated models: gemma,gemini,fake")
	latency := fs.Bool("latency", false, "also measure latency (median and p95 in milliseconds)")
	out := fs.String("out", "", "output folder for the report")
	data := fs.String("data", "", "folder with corpus.jsonl and queries.jsonl (testdata by default)")
	allowCloud := fs.Bool("allow-cloud", false, "allow sending texts to the Gemini API")
	if err := fs.Parse(args); err != nil {
		return err
	}

	// Everything that can fail without calling a model is checked first.
	list, err := parseModels(*models)
	if err != nil {
		return err
	}
	dataDir, outDir, err := resolveBenchDirs(*data, *out)
	if err != nil {
		return err
	}
	if err := checkBenchKeys(list, *allowCloud); err != nil {
		return err
	}
	docs, err := loadCorpus(dataDir)
	if err != nil {
		return err
	}
	queries, err := loadQueries(dataDir)
	if err != nil {
		return err
	}

	// The privacy warning (spec 04) goes before anything is sent to Gemini:
	// how many texts and to which service. Without -allow-cloud, Gemini is
	// never contacted and the run says it was skipped.
	willUseGemini := contains(list, modelGemini)
	if willUseGemini && !*allowCloud {
		fmt.Fprintf(os.Stderr, "Gemini Embedding 2 (Gemini API): bench would send %d texts (%d documents + %d questions) to that service.\n",
			len(docs)+len(queries), len(docs), len(queries))
		fmt.Fprintln(os.Stderr, skippedGeminiNote)
		willUseGemini = false
	}
	for _, name := range list {
		if name == modelFake {
			fmt.Println(fakeBanner)
			break
		}
	}

	// One full-size searcher per model; crossovers join only when both real
	// models run.
	searchers := []modelSearcher{{eval.NewBM25(), nil}}
	var gemmaEmb, geminiEmb embed.Embedder
	for _, name := range list {
		if name == modelFake {
			continue
		}
		emb, err := newEmbedder(name)
		if err != nil {
			return err
		}
		dim := eval.FullSizes[emb.Name()][0]
		s, err := eval.NewEmbedding(emb, dim)
		if err != nil {
			return err
		}
		s.SetCacheDir(outDir) // the vector cache goes inside -out
		searchers = append(searchers, modelSearcher{s, emb})
		if name == modelGemma {
			gemmaEmb = emb
		} else {
			geminiEmb = emb
		}
	}
	if gemmaEmb != nil && geminiEmb != nil {
		for _, cross := range [2][2]embed.Embedder{{gemmaEmb, geminiEmb}, {geminiEmb, gemmaEmb}} {
			s := eval.NewCrossover(cross[0], cross[1])
			if s == nil {
				continue
			}
			s.SetCacheDir(outDir)
			// The ask side (cross[1]) goes first so its failure explains
			// the error first; the index side is the fallback candidate.
			searchers = append(searchers, modelSearcher{s, cross[1]}, modelSearcher{s, cross[0]})
		}
	}

	evDocs, err := evalDocs(docs)
	if err != nil {
		return err
	}
	evQueries := evalQueries(queries)

	// The report carries no text, title, file name or question: only
	// identifiers and figures.
	note := strings.Builder{}
	if willUseGemini {
		fmt.Fprintf(&note, "Models: %s\n", strings.Join(list, ", "))
	} else {
		fmt.Fprintf(&note, "Models: %s. %s\n", strings.Join(list, ", "), skippedGeminiNote)
	}
	if !*latency {
		fmt.Fprintf(&note, "%s\n", latencyNotMeasured)
	}

	var results []eval.SearchResults
	for _, s := range searchers {
		res, err := eval.RunSearcher(context.Background(), s.searcher, evDocs, evQueries)
		if err != nil {
			return fmt.Errorf("%s: %w", s.searcher.Name(), explainError(s.emb, err))
		}
		results = append(results, res)
		for _, line := range strings.Split(strings.TrimRight(res.Report(), "\n"), "\n") {
			fmt.Println(line)
		}
	}

	// Both files are written at the end, and only if everything went well.
	if err := writeBenchReport(outDir, note.String(), results); err != nil {
		return err
	}
	fmt.Printf("wrote %s/results.json and %s/summary.md\n", outDir, outDir)
	return nil
}

// parseModels parses and validates the -models list.
func parseModels(v string) ([]string, error) {
	var list []string
	for _, part := range strings.Split(v, ",") {
		name := modelName(part)
		if name == "" {
			return nil, errors.New("-models has an empty model name; use gemma, gemini or fake")
		}
		switch name {
		case modelGemma, modelGemini, modelFake:
		default:
			return nil, fmt.Errorf("unknown model %q; use gemma, gemini or fake", name)
		}
		if !contains(list, name) {
			list = append(list, name)
		}
	}
	if len(list) == 0 {
		return nil, errors.New("-models is empty; use gemma, gemini or fake")
	}
	if contains(list, modelFake) && len(list) > 1 {
		return nil, errors.New("fake cannot be combined with other models")
	}
	return list, nil
}

// resolveBenchDirs returns the data and output folders of bench. -data
// defaults to testdata and -out to results; changing -data without -out is
// an error (criterion B2), so a private result does not end up in the repo.
func resolveBenchDirs(data, out string) (string, string, error) {
	if data == "" {
		data = defaultDataDir
	}
	if out == "" {
		if data != defaultDataDir {
			return "", "", fmt.Errorf("-data %s without -out is an error: use -out <dir> so a private result does not end up in the repo", data)
		}
		out = defaultOutDir
	}
	return data, out, nil
}

// checkBenchKeys checks the credentials before any model is called: gemini
// needs GEMINI_API_KEY (criterion A6). Without -allow-cloud, gemini is
// skipped instead, so no key is needed for it.
func checkBenchKeys(list []string, allowCloud bool) error {
	if contains(list, modelGemini) && allowCloud && os.Getenv(geminiKeyEnv) == "" {
		return errMissingGeminiKey
	}
	return nil
}

// evalDocs maps the collection to eval.Doc, grouping the chunks of a
// document under its "doc" identifier (spec 04): the document takes the
// rank of its best chunk and counts only once. The chunks of one document
// are joined, so the document appears once with all of its text.
func evalDocs(docs []doc) ([]eval.Doc, error) {
	order := make([]string, 0, len(docs))
	byID := map[string]*eval.Doc{}
	for _, d := range docs {
		id := d.ID
		if d.Doc != "" {
			id = d.Doc
		}
		cur, ok := byID[id]
		if !ok {
			byID[id] = &eval.Doc{ID: id, Title: d.Title, Text: d.Text}
			order = append(order, id)
			continue
		}
		cur.Text += "\n\n" + d.Text
	}
	out := make([]eval.Doc, 0, len(order))
	for _, id := range order {
		out = append(out, *byID[id])
	}
	return out, nil
}

// evalQueries maps the frozen questions to eval.Question.
func evalQueries(queries []query) []eval.Question {
	out := make([]eval.Question, len(queries))
	for i, q := range queries {
		out[i] = eval.Question{
			ID:       q.ID,
			Text:     q.Question,
			Kind:     q.embedKind(),
			AnswerID: q.AnswerID,
			Group:    q.Group,
			Style:    q.Style,
		}
	}
	return out
}

// writeBenchReport writes the bench report: results.json with the notes and
// the results of every searcher, and summary.md saying the same in tables.
// It is called at the end, and only after every searcher finished.
func writeBenchReport(dir, notes string, results []eval.SearchResults) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating %s/: %w", dir, err)
	}
	jsonOut := struct {
		Notes     string               `json:"notes"`
		Results   []eval.SearchResults `json:"results"`
		WrittenAt string               `json:"written_at"`
	}{}
	jsonOut.Results = results
	data, err := json.MarshalIndent(jsonOut, "", "  ")
	if err != nil {
		return fmt.Errorf("marshalling results.json: %w", err)
	}
	if err := os.WriteFile(dir+"/results.json", append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("writing results.json: %w", err)
	}
	var sb strings.Builder
	if strings.TrimSpace(notes) != "" {
		sb.WriteString(strings.TrimSpace(notes) + "\n\n")
	}
	sb.WriteString("# Benchmark summary\n\n")
	sb.WriteString("## Results\n\n")
	sb.WriteString("| Search | Hits@1 | Hits@5 | MRR@10 | Questions |\n|---|---|---|---|---|\n")
	for _, r := range results {
		fmt.Fprintf(&sb, "| %s | %d/%d | %d/%d | %.4f | %d |\n",
			r.Name, r.Hits1, r.Total.Total, r.Hits5, r.Total.Total, r.MeanMRR, r.Total.Total)
	}
	for _, r := range results {
		if len(r.ByGroup) == 0 && len(r.ByStyle) == 0 {
			continue
		}
		sb.WriteString("\n## " + r.Name + "\n\n")
		writeSegments(&sb, "By group", r.ByGroup)
		writeSegments(&sb, "By style", r.ByStyle)
	}
	if err := os.WriteFile(dir+"/summary.md", []byte(sb.String()), 0o644); err != nil {
		return fmt.Errorf("writing summary.md: %w", err)
	}
	return nil
}

// writeSegments writes one by-group or by-style table with hit counts,
// always as n/total (spec 03).
func writeSegments(sb *strings.Builder, title string, seg map[string]eval.SummaryRow) {
	if len(seg) == 0 {
		return
	}
	fmt.Fprintf(sb, "### %s\n\n", title)
	fmt.Fprintf(sb, "| Segment | Hits@1 | Hits@5 | MRR@10 | Questions |\n|---|---|---|---|---|\n")
	keys := make([]string, 0, len(seg))
	for k := range seg {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		row := seg[k]
		fmt.Fprintf(sb, "| %s | %d/%d | %d/%d | %.4f | %d |\n",
			k, row.Hits1, row.Total, row.Hits5, row.Total, row.MRRSum, row.Total)
	}
	sb.WriteString("\n")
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

// modelName normalizes a model flag value.
func modelName(v string) string { return strings.ToLower(strings.TrimSpace(v)) }

// contains reports whether list holds s.
func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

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
	if emb != nil {
		if _, ok := emb.(*embed.Ollama); ok {
			return ollamaError(err)
		}
		return err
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

// loadCorpus reads corpus.jsonl from dir.
func loadCorpus(dir string) ([]doc, error) {
	path := dir + "/corpus.jsonl"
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

// loadQueries reads queries.jsonl from dir.
func loadQueries(dir string) ([]query, error) {
	path := dir + "/queries.jsonl"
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

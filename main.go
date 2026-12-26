// Command gemma-gemini-embeddings-go is a small terminal example: it
// searches a small collection by meaning with EmbeddingGemma 2 (local,
// through Ollama) or Gemini Embedding 2 (Gemini API), with the fake
// embedder for tests. Two subcommands, per docs/specs/01-scope.md and
// docs/specs/02-architecture.md:
//
//	search -model <gemma|gemini|fake> [-k N] "question"
//	bench [-models gemma,gemini] [-latency] [-gemini-price 0.20]
//	      [-data testdata] [-out results] [-allow-cloud]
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
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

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

// benchDefaults are the default -data and -out of bench (specs 04 and 05).
const (
	defaultDataDir     = "testdata"
	defaultOutDir      = "results"
	defaultGeminiPrice = 0.20
)

// fakeReportLead is the line every fake report starts with (spec 05): the
// fake embedder measures noise, so its report says so first.
const fakeReportLead = "Fake model: these figures measure nothing"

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

// evalDoc is the document as the searches of internal/eval receive it.
func (d doc) evalDoc() eval.Doc {
	return eval.Doc{ID: d.ID, Title: d.Title, Text: d.Text, DocID: d.Doc}
}

// evalQuestion is the question as the searches of internal/eval receive it.
func (q query) evalQuestion() eval.Question {
	return eval.Question{
		ID:       q.ID,
		Text:     q.Question,
		Kind:     q.embedKind(),
		AnswerID: q.AnswerID,
		Group:    q.Group,
		Style:    q.Style,
	}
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

// benchOptions holds everything bench can fail on before calling a model:
// the options are validated first (spec 05, "Options").
type benchOptions struct {
	models     []string
	latency    bool
	price      float64
	dataDir    string
	outDir     string
	allowCloud bool
}

// parseBenchOptions parses the flags of bench and validates everything that
// can fail without calling a model: the options, the data, the key and the
// output folder (spec 05).
func parseBenchOptions(args []string) (benchOptions, error) {
	var o benchOptions
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	models := fs.String("models", modelGemma+","+modelGemini, "comma-separated list: gemma, gemini or fake")
	fs.BoolVar(&o.latency, "latency", false, "also measure latency: one warm-up question, then every question one at a time, without cache")
	fs.Float64Var(&o.price, "gemini-price", defaultGeminiPrice, "Gemini input price in dollars per million tokens")
	fs.StringVar(&o.dataDir, "data", defaultDataDir, "folder with corpus.jsonl and queries.jsonl")
	out := fs.String("out", "", "output folder for results.json and summary.md")
	fs.BoolVar(&o.allowCloud, "allow-cloud", false, "allow sending texts to the Gemini API")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	o.outDir = *out
	o.models = parseModelList(*models)
	return o, nil
}

// parseModelList splits a -models value into its trimmed, lowercased model
// names, dropping empty entries; a malformed entry survives and is
// rejected by the validation.
func parseModelList(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = modelName(p)
		if p == "" {
			continue
		}
		out = append(out, p)
	}
	return out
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
  go run . bench [-models gemma,gemini] [-latency] [-gemini-price P] [-data DIR] [-out DIR] [-allow-cloud]

  -data DIR     folder with corpus.jsonl and queries.jsonl (testdata/ by default)
  -out DIR      output folder (results/ by default; required with -data)
  -allow-cloud  consent to send texts to the cloud: without it and with -data,
                bench warns how many texts would go to which service and
                omits Gemini (BM25 and Gemma are still measured)

models:
  gemma   EmbeddingGemma 2 through a local Ollama server
  gemini  Gemini Embedding 2 through the Gemini API (needs GEMINI_API_KEY)
  fake    deterministic fake embedder, for tests and demos; only alone, needs -out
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

// runBench implements the bench subcommand of spec 05: BM25 always runs,
// every model of -models runs at its measured sizes, the crossovers run only
// with both real models, and the report is written at the end, and only if
// everything went well. -data selects the collection folder (testdata/ by
// default) and -out the output folder (results/ by default); -data without
// -out is an error, so a private result never lands in the repo (spec 04).
func runBench(args []string) error {
	o, err := parseBenchOptions(args)
	if err != nil {
		return err
	}
	ctx := context.Background()

	// Everything that can fail without calling a model is checked first
	// (spec 05, "Options"): the options, the data, the key and the output
	// folder.
	customData := o.dataDir != defaultDataDir
	if o.price < 0 {
		return errors.New("-gemini-price must not be negative")
	}
	if len(o.models) == 0 {
		return errors.New("-models is empty: use gemma, gemini or fake")
	}
	hasFake := false
	var gemma, gemini embed.Embedder
	for _, m := range o.models {
		switch m {
		case modelFake:
			if len(o.models) > 1 {
				return errors.New("fake cannot be combined with other models: use -models fake alone, with -out")
			}
			hasFake = true
		case modelGemma:
			if gemma == nil {
				gemma, err = newEmbedder(modelGemma)
				if err != nil {
					return err
				}
			}
		case modelGemini:
			if gemini == nil {
				if os.Getenv(geminiKeyEnv) == "" {
					return errMissingGeminiKey
				}
				gemini, err = newEmbedder(modelGemini)
				if err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("unknown model %q; use gemma, gemini or fake", m)
		}
	}
	if hasFake && o.outDir == "" {
		return errors.New("-models fake needs -out: results/ only holds real measurements")
	}
	if customData && o.outDir == "" {
		return errors.New("-data without -out is an error: a private result must not end up in the repo")
	}
	if o.outDir == "" {
		o.outDir = defaultOutDir
	}

	corpusPath := filepath.Join(o.dataDir, "corpus.jsonl")
	queriesPath := filepath.Join(o.dataDir, "queries.jsonl")
	docs, err := loadCorpus(o.dataDir)
	if err != nil {
		return err
	}
	queries, err := loadQueries(o.dataDir)
	if err != nil {
		return err
	}
	// Chunks sharing a doc are one document: it counts once, at the rank
	// of its best chunk (spec 04, "Long texts"). The program never chunks;
	// it receives the chunks ready-made.
	docs = dedupDocs(docs)

	// Cloud consent (spec 04, "Privacy", B5): with -data and no
	// -allow-cloud, bench warns how many texts would go to which service
	// and omits Gemini; BM25 and Gemma are still measured. The check runs
	// here, before any search, so no text goes to Gemini without consent.
	if customData && gemini != nil && !o.allowCloud {
		noun := "questions"
		if len(queries) == 1 {
			noun = "question"
		}
		fmt.Printf("-data without -allow-cloud: %d texts (%d documents + %d %s) would be sent to %s (%s). Nothing is sent without -allow-cloud; %s is omitted from this report.\n",
			len(docs)+len(queries), len(docs), len(queries), noun, geminiService, geminiModelTag, modelGemini)
		gemini = nil
	}

	// The searches run in the order of spec 05, over a cache inside the
	// output folder for another collection, and ".cache/" for testdata/.
	cacheDir := ".cache"
	if customData {
		cacheDir = filepath.Join(o.outDir, ".cache")
	}
	searchers := eval.AllSearches(gemma, gemini)
	if hasFake {
		// The fake embedder has no measured sizes: the report is BM25 plus
		// the fake searcher itself, and it starts with the warning that
		// its figures measure nothing.
		searchers = []eval.Searcher{eval.NewBM25(), fakeSearcher{}}
	} else if gemini != nil {
		// Wrap the embedding searchers with the Gemini embedder behind
		// them, so the cost can read the tokens it reported. BM25 and the
		// crossovers stay as they are.
		wrapped := make([]eval.Searcher, len(searchers))
		for i, s := range searchers {
			if strings.HasPrefix(s.Name(), geminiModelTag+"-") {
				wrapped[i] = embeddingSearcher{Searcher: s, emb: gemini}
				continue
			}
			wrapped[i] = s
		}
		searchers = wrapped
	}

	var (
		summaries []eval.Summary
		results   = make(map[string]eval.SearchResults)
		cost      eval.Summary
		latency   *eval.LatencyInfo
		report    = &eval.ReportDoc{}
	)
	// embBySearch maps each searcher to the embedder behind it, so an
	// Ollama failure gets the A7 commands. Only the real models have an
	// embedder here.
	embBySearch := make(map[string]embed.Embedder)
	for _, s := range searchers {
		n := s.Name()
		switch {
		case n == gemmaModelTag || strings.HasPrefix(n, gemmaModelTag+"-"):
			embBySearch[n] = gemma
		case strings.HasPrefix(n, geminiModelTag+"-"):
			embBySearch[n] = gemini
		}
	}
	for _, s := range searchers {
		s.SetCacheDir(cacheDir)
		res, err := eval.RunSearcher(ctx, s, evalDocs(docs), evalQuestions(queries))
		if err != nil {
			return fmt.Errorf("running %s: %w", s.Name(), explainError(embBySearch[s.Name()], err))
		}
		summaries = append(summaries, summaryOf(res, s, res.QuestionRanks))
		report.Searches = summaries
		results[s.Name()] = res
		// The cost comes from the tokens the Gemini responses reported;
		// the price is the one passed with -gemini-price. Never an estimate.
		if es, ok := s.(embeddingSearcher); ok {
			if ge, ok := es.Embedder().(*embed.GeminiEmbedder); ok {
				cost = eval.Summary{InputTokens: ge.InputTokens(), InputUSDPerMillion: o.price}
			}
		}
	}
	// The fake searcher's summary carries the report's opening warning:
	// its figures measure nothing (spec 05, "Options").
	if hasFake && len(summaries) > 0 {
		summaries[len(summaries)-1].Searcher = fakeReportLead
	}
	// The latency pass, when asked: for each model at full size, one
	// warm-up question that never counts, then every question one at a
	// time, without cache (spec 05, "Latency").
	if o.latency && (gemma != nil || gemini != nil) {
		for _, e := range []embed.Embedder{gemma, gemini} {
			if e == nil {
				continue
			}
			samples, err := latencyPass(ctx, e, queries)
			if err != nil {
				return fmt.Errorf("latency of %s: %w", e.Name(), err)
			}
			median, p95 := eval.LatencyStats(samples)
			if latency == nil {
				latency = &eval.LatencyInfo{Measured: true}
			}
			latency.MedianMs, latency.P95Ms = median, p95
			latency.Samples = len(samples)
			for i := range summaries {
				if strings.HasPrefix(summaries[i].Searcher, e.Name()+"-") {
					summaries[i].Median, summaries[i].P95 = median, p95
				}
			}
		}
	}

	// The comparisons of spec 05 ("Metrics and report"): each full-size
	// model against BM25, gemma-768 against gemini-3072 and gemma-768
	// against gemini-768. The verdicts come from Compare, which invokes
	// CompareSearchers' rule.
	var comparisons []eval.Comparison
	comparePair := func(first, second string) {
		a, okA := results[first]
		b, okB := results[second]
		if okA && okB {
			comparisons = append(comparisons, eval.Compare(a, b))
		}
	}
	if _, ok := results["bm25"]; ok {
		for name := range results {
			if strings.HasPrefix(name, gemmaModelTag+"-768") {
				comparePair(name, "bm25")
			}
		}
	}
	comparePair(gemmaModelTag+"-768", geminiModelTag+"-3072")
	comparePair(gemmaModelTag+"-768", geminiModelTag+"-768")

	// The crossover verdict: each cross against the worse of the two
	// models run alone at 768, with the rule of 3 (spec 03).
	var crossover eval.CrossoverResult
	g768, hasG := results[gemmaModelTag+"-768"]
	gm3072, hasM := results[geminiModelTag+"-3072"]
	if hasG && hasM {
		worse := g768
		if gm3072.Hits5 < worse.Hits5 {
			worse = gm3072
		}
		var cross eval.SearchResults
		for name, r := range results {
			if strings.HasPrefix(name, "index-") {
				cross = r
				break
			}
		}
		if cross.Name != "" {
			crossover = eval.CompareCrossover(cross.Name, cross, worse)
		}
	}

	// The run metadata: date, commit, Go version, operating system,
	// processor, Ollama version and model digest (only when a local model
	// is measured), Gemini model and the SHA-256 of the data.
	corpusData, err := os.ReadFile(corpusPath)
	if err != nil {
		return err
	}
	queriesData, err := os.ReadFile(queriesPath)
	if err != nil {
		return err
	}
	run := eval.DefaultRunInfo(gitCommit(), corpusData, queriesData, "")
	if gemini != nil {
		run.GeminiModel = geminiModelTag
	}
	if gemma != nil {
		if v, digest, err := ollamaVersionAndDigest(); err == nil {
			run.OllamaVersion, run.ModelDigest = v, digest
		}
	}

	report.Comparisons = comparisons
	report.Crossover = crossover

	eval.SetRun(&run, report, latency, cost)
	defer eval.SetRun(nil, nil, nil, eval.Summary{})

	// The report is written at the end, and only if everything went well
	// (spec 05): a failed run never reaches here, so earlier results stay
	// as they were. WriteReport writes results.json and summary.md through
	// temporary files and renames, atomically.
	_, err = writeBenchReport(o.outDir, summaries, report)
	if err != nil {
		return err
	}
	fmt.Printf("wrote %s/results.json and %s/summary.md\n", o.outDir, o.outDir)
	return nil
}

// latencyPass measures one model at full size: one warm-up question that is
// never counted, then every question one at a time, straight to the
// embedder and without cache (spec 05, "Latency", criterion C12). It
// returns one duration in milliseconds per question.
func latencyPass(ctx context.Context, e embed.Embedder, queries []query) ([]float64, error) {
	if len(queries) == 0 {
		return nil, errors.New("no questions to measure")
	}
	warm := queries[0]
	warmText := embed.Text{ID: warm.ID, Body: warm.Question, Kind: warm.embedKind()}
	if _, err := e.Embed(ctx, []embed.Text{warmText}); err != nil {
		return nil, err // the warm-up is not part of the sample
	}
	samples := make([]float64, len(queries))
	for i, q := range queries {
		text := embed.Text{ID: q.ID, Body: q.Question, Kind: q.embedKind()}
		start := time.Now()
		if _, err := e.Embed(ctx, []embed.Text{text}); err != nil {
			return nil, err
		}
		samples[i] = float64(time.Since(start).Microseconds()) / 1000
	}
	return samples, nil
}

// summaryOf turns the results of one searcher into the report's summary of
// it: hits always as counts, MRR@10 as the mean over the questions and one
// identifier-plus-rank entry per question, never the question's text.
func summaryOf(res eval.SearchResults, s eval.Searcher, questions []eval.QuestionRank) eval.Summary {
	return eval.Summary{
		Searcher:  s.Name(),
		Total:     res.Total,
		ByGroup:   res.ByGroup,
		ByStyle:   res.ByStyle,
		Dim:       fullDimOfSearcher(s),
		Questions: questions,
	}
}

// fullDimOfSearcher returns the vector dimension of a searcher, from its
// reported size in bytes in float32; BM25 has no vectors and reports 0.
func fullDimOfSearcher(s eval.Searcher) int {
	return s.SizeBytes() / 4
}

// writeBenchReport writes results.json and summary.md under outDir. The
// searcher that leads the report is the first search of the document
// (BM25), or the fake searcher in a fake-only run, so its report starts
// with the warning that its figures measure nothing.
func writeBenchReport(outDir string, summaries []eval.Summary, report *eval.ReportDoc) (string, error) {
	if len(summaries) == 0 {
		return "", errors.New("bench produced no summary")
	}
	lead := summaries[0]
	for _, s := range summaries {
		if s.Searcher == fakeReportLead {
			lead = s
			break
		}
	}
	return eval.WriteReport(outDir, lead)
}

// fakeSearcher is the fake embedder as a searcher of the benchmark: its
// vectors have no measured sizes, so it only ever appears in a fake-only
// run, whose report says it measures nothing (spec 05, "Options").
type fakeSearcher struct{ embed.Fake }

func (fakeSearcher) Name() string { return modelFake }

func (fakeSearcher) SizeBytes() int { return eval.SizeBytes(32) }

func (fakeSearcher) SetCacheDir(string) {}

func (fakeSearcher) Ranks(ctx context.Context, docs []eval.Doc, questions []eval.Question) ([]eval.RankRow, error) {
	docTexts := make([]embed.Text, len(docs))
	for i, d := range docs {
		docTexts[i] = embed.Text{ID: d.ID, Title: d.Title, Body: d.Text, Kind: embed.Document}
	}
	docVecs, err := embed.Fake{}.Embed(ctx, docTexts)
	if err != nil {
		return nil, err
	}
	qTexts := make([]embed.Text, len(questions))
	for i, q := range questions {
		qTexts[i] = embed.Text{ID: q.ID, Body: q.Text, Kind: q.Kind}
	}
	qVecs, err := embed.Fake{}.Embed(ctx, qTexts)
	if err != nil {
		return nil, err
	}
	ids := docIDsOfEval(docs)
	rows := make([]eval.RankRow, len(questions))
	for i, q := range questions {
		r, err := eval.RankRankOfDoc(ids, docVecs, qVecs[i], q.AnswerID)
		if err != nil {
			return nil, fmt.Errorf("ranking question %s: %w", q.ID, err)
		}
		rows[i] = eval.RankRow{Group: q.Group, Style: q.Style, Rank: r}
	}
	return rows, nil
}

// embeddingSearcher wraps an eval embedding searcher with the embedder
// behind it, so the run can read the tokens the Gemini responses reported
// for the cost (spec 05, "Metrics and report").
type embeddingSearcher struct {
	eval.Searcher
	emb embed.Embedder
}

// Embedder returns the embedder this searcher measures.
func (s embeddingSearcher) Embedder() embed.Embedder { return s.emb }

// evalDocs and evalQuestions convert the loaded data for the searches.
func evalDocs(docs []doc) []eval.Doc {
	out := make([]eval.Doc, len(docs))
	for i, d := range docs {
		out[i] = d.evalDoc()
	}
	return out
}

func evalQuestions(queries []query) []eval.Question {
	out := make([]eval.Question, len(queries))
	for i, q := range queries {
		out[i] = q.evalQuestion()
	}
	return out
}

// docIDsOfEval returns the identifiers of eval docs, in order.
func docIDsOfEval(docs []eval.Doc) []string {
	ids := make([]string, len(docs))
	for i, d := range docs {
		ids[i] = d.ID
	}
	return ids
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
		evalDocs[i] = d.evalDoc()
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

// loadCorpus reads corpus.jsonl under dataDir.
func loadCorpus(dataDir string) ([]doc, error) {
	p := filepath.Join(dataDir, "corpus.jsonl")
	f, err := os.Open(p)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w (run from the repository root, or give -data)", p, err)
	}
	defer f.Close()
	var docs []doc
	dec := json.NewDecoder(f)
	for dec.More() {
		var d doc
		if err := dec.Decode(&d); err != nil {
			return nil, fmt.Errorf("decoding %s: %w", p, err)
		}
		docs = append(docs, d)
	}
	if len(docs) == 0 {
		return nil, fmt.Errorf("%s is empty", p)
	}
	return docs, nil
}

// loadQueries reads queries.jsonl under dataDir.
func loadQueries(dataDir string) ([]query, error) {
	p := filepath.Join(dataDir, "queries.jsonl")
	f, err := os.Open(p)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w (run from the repository root, or give -data)", p, err)
	}
	defer f.Close()
	var queries []query
	dec := json.NewDecoder(f)
	for dec.More() {
		var q query
		if err := dec.Decode(&q); err != nil {
			return nil, fmt.Errorf("decoding %s: %w", p, err)
		}
		queries = append(queries, q)
	}
	if len(queries) == 0 {
		return nil, fmt.Errorf("%s is empty", p)
	}
	return queries, nil
}

// gitCommit returns the current commit hash, or "unknown" when the command
// is not available.
func gitCommit() string {
	out, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

// ollamaVersionAndDigest asks the local Ollama server for its version and
// the model's digest, only when a local model is measured. An unreachable
// server is not an error: the report then simply omits both fields.
func ollamaVersionAndDigest() (version, digest string, err error) {
	host := os.Getenv("OLLAMA_HOST")
	if host == "" {
		host = defaultOllamaHost
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(host + "/api/version")
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	var v struct{ Version string }
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		return "", "", err
	}
	resp2, err := client.Post(host+"/api/show", "application/json", strings.NewReader(`{"model":"`+gemmaModelTag+`"}`))
	if err != nil {
		return v.Version, "", nil
	}
	defer resp2.Body.Close()
	var s struct{ Descriptor string }
	json.NewDecoder(resp2.Body).Decode(&s)
	return v.Version, s.Descriptor, nil
}

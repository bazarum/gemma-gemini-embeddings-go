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
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

// Searcher names of spec 05, as eval reports them.
const (
	bm25Searcher           = "bm25"
	gemmaFullSearcher      = gemmaModelTag + "-768"
	geminiFullSearcher     = geminiModelTag + "-3072"
	gemini768Searcher      = geminiModelTag + "-768"
	gemmaAskGeminiSearcher = "index-" + gemmaModelTag + "-ask-" + geminiModelTag
	geminiAskGemmaSearcher = "index-" + geminiModelTag + "-ask-" + gemmaModelTag
)

// benchDefaults are the default -data and -out of bench (specs 04 and 05).
const (
	defaultDataDir     = "testdata"
	defaultOutDir      = "results"
	defaultGeminiPrice = 0.20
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
	geminiSkipped := false
	willUseGemini := contains(list, modelGemini)
	if willUseGemini && !*allowCloud {
		fmt.Fprintf(os.Stderr, "Gemini Embedding 2 (Gemini API): bench would send %d texts (%d documents + %d questions) to that service.\n",
			len(docs)+len(queries), len(docs), len(queries))
		fmt.Fprintln(os.Stderr, skippedGeminiNote)
		willUseGemini = false
		geminiSkipped = true
	}
	for _, name := range list {
		if name == modelFake {
			fmt.Println(fakeBanner)
			break
		}
	}
	// Without -allow-cloud the embedders are never built: the privacy
	// warning already said Gemini was skipped (criterion B5), so no
	// client, credential or request happens for it either.
	if geminiSkipped {
		list = removeModel(list, modelGemini)
	}

	// The vector cache goes inside -out for a collection that is not
	// testdata (spec 04); testdata keeps the default ".cache/" (spec 05).
	cacheDir := ""
	if dataDir != defaultDataDir {
		cacheDir = outDir
	}

	// One full-size searcher per model; crossovers join only when both real
	// models run.
	searchers := []modelSearcher{{eval.NewBM25(), nil, ""}}
	var gemmaEmb, geminiEmb embed.Embedder
	for _, name := range list {
		emb, err := newEmbedder(name)
		if err != nil {
			return err
		}
		dim := eval.FullSizes[emb.Name()][0]
		s, err := eval.NewEmbedding(emb, dim)
		if err != nil {
			return err
		}
		s.SetCacheDir(cacheDir) // the vector cache goes inside -out for a non-testdata collection
		searchers = append(searchers, modelSearcher{s, emb, ""})
		if name == modelGemma {
			gemmaEmb = emb
		} else {
			geminiEmb = emb
		}
	}
	// The report counts only the tokens the responses reported in
	// usageMetadata; Ollama reports none, and its cost stays out (never
	// estimated, C11).
	if gemmaEmb != nil && geminiEmb != nil {
		for _, cross := range [2][2]embed.Embedder{{gemmaEmb, geminiEmb}, {geminiEmb, gemmaEmb}} {
			s := eval.NewCrossover(cross[0], cross[1])
			if s == nil {
				continue
			}
			s.SetCacheDir(cacheDir) // inside -out only for a non-testdata collection
			// The ask side (cross[1]) goes first so its failure explains
			// the error first; the index side is the fallback candidate.
			searchers = append(searchers,
				modelSearcher{s, cross[1], gemmaModelTag}, modelSearcher{s, cross[0], geminiModelTag})
		}
	}

	evDocs, err := evalDocs(docs)
	if err != nil {
		return err
	}
	evQueries := evalQueries(queries)

	// The report carries no text, title, file name or question: only
	// identifiers and figures.
	notes := []string{fmt.Sprintf("Models: %s", strings.Join(list, ", "))}
	if contains(list, modelFake) {
		// The fake embedder measures noise: the report says so first
		// (spec 05).
		notes = append(notes, fakeBanner)
	}
	if geminiSkipped {
		notes = append(notes, skippedGeminiNote)
	}
	if !*latency {
		notes = append(notes, latencyNotMeasured)
	}

	var inputs []eval.SearchInput
	byName := map[string]eval.SearchResults{}
	for _, s := range searchers {
		res, err := eval.RunSearcher(context.Background(), s.searcher, evDocs, evQueries)
		if err != nil {
			return fmt.Errorf("%s: %w", s.searcher.Name(), explainError(s.emb, err))
		}
		byName[s.searcher.Name()] = res
		inputs = append(inputs, eval.SearchInput{
			Name:          s.searcher.Name(),
			Results:       res,
			SizeByte:      s.searcher.SizeBytes(),
			QuestionRanks: res.QuestionRanks,
		})
	}

	// Latency: with -latency, one warm-up question and every question one
	// at a time, without cache, for each model at full size (spec 05).
	if *latency {
		for _, s := range searchers {
			ls, ok := s.searcher.(eval.LatencySearcher)
			if !ok {
				continue
			}
			samples, err := ls.MeasureLatency(context.Background(), evDocs, evQueries)
			if err != nil {
				return fmt.Errorf("%s: %w", s.searcher.Name(), explainError(s.emb, err))
			}
			median, p95 := eval.LatencyStats(samples)
			for i := range inputs {
				if inputs[i].Name == s.searcher.Name() {
					inputs[i].MedianMs = median
					inputs[i].P95Ms = p95
					inputs[i].Latency = true
				}
			}
		}
	}

	// The spec 05 comparisons, only when both searches ran: each full-size
	// model against BM25, gemma-768 against gemini-3072 and gemma-768
	// against gemini-768. The verdict comes from eval.Compare.
	pairs := [][2]string{{"bm25", gemmaFullSearcher}, {"bm25", geminiFullSearcher}, {gemmaFullSearcher, geminiFullSearcher}, {gemmaFullSearcher, gemini768Searcher}}
	comparisons := []eval.Comparison{}
	for _, p := range pairs {
		a, ok1 := byName[p[0]]
		b, ok2 := byName[p[1]]
		if ok1 && ok2 {
			comparisons = append(comparisons, eval.Compare(a, b))
		}
	}

	// The crossover verdicts, each cross against the worse of the two
	// models run alone at 768 (spec 03).
	crosses := []eval.CrossoverResult{}
	if g768, ok1 := byName[gemmaFullSearcher]; ok1 {
		if g3072, ok2 := byName[geminiFullSearcher]; ok2 {
			crosses = append(crosses, eval.CompareCrossover(gemmaAskGeminiSearcher, g3072, g768))
		}
	}
	if g3072, ok1 := byName[geminiFullSearcher]; ok1 {
		if g768, ok2 := byName[gemmaFullSearcher]; ok2 {
			crosses = append(crosses, eval.CompareCrossover(geminiAskGemmaSearcher, g768, g3072))
		}
	}

	// Per question, its identifier and its rank in each search (spec 05):
	// identifiers only, never the question text (B4).
	ranks := make([]eval.QuestionRank, 0, len(evQueries))
	for _, q := range evQueries {
		qr := eval.QuestionRank{ID: q.ID, Ranks: map[string]int{}}
		for _, s := range searchers {
			if res, ok := byName[s.searcher.Name()]; ok {
				qr.Ranks[s.searcher.Name()] = res.RankOfID[q.ID]
			}
		}
		ranks = append(ranks, qr)
	}

	// Token counts: the measured input tokens from usageMetadata for
	// Gemini; Ollama reports none and the report says "tokens not
	// reported". A count is never estimated (spec 05, C11).
	tokens := map[string]int64{}
	if g, ok := geminiEmb.(*embed.GeminiEmbedder); ok {
		if n := g.InputTokens(); n > 0 {
			for name := range byName {
				if strings.HasPrefix(name, geminiModelTag+"-") || strings.Contains(name, "ask-"+geminiModelTag) {
					tokens[name] = n
				}
			}
		}
	}
	for i := range inputs {
		inputs[i].InputTokens = tokens[inputs[i].Name]
	}

	run, err := buildRunInfo(dataDir, list, willUseGemini)
	if err != nil {
		return err
	}

	// Both files are written at the end, and only if everything went well.
	if err := eval.WriteBenchReport(outDir, eval.ReportOptions{
		Models:        list,
		Notes:         notes,
		Docs:          len(evDocs),
		Queries:       len(evQueries),
		GeminiSkipped: geminiSkipped,
		Run:           run,
		Searches:      inputs,
		Comparisons:   comparisons,
		Crossovers:    crosses,
		Latency:       *latency,
		Questions:     ranks,
	}); err != nil {
		return err
	}
	fmt.Printf("wrote %s/results.json and %s/summary.md\n", outDir, outDir)
	return nil
}

// modelSearcher pairs one bench searcher with the embedder behind it, so a
// failure can carry the commands of the model that failed (criterion A7).
// askTag names the ask side of a crossover, so a cross failure is explained
// by the model that answers; it is empty for every other searcher.
type modelSearcher struct {
	searcher eval.Searcher
	emb      embed.Embedder
	askTag   string
}

// removeModel returns list without the given model name.
func removeModel(list []string, name string) []string {
	out := make([]string, 0, len(list))
	for _, v := range list {
		if v != name {
			out = append(out, v)
		}
	}
	return out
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

// docIDsOfEval returns the identifiers of eval docs, in order.
func docIDsOfEval(docs []eval.Doc) []string {
	ids := make([]string, len(docs))
	for i, d := range docs {
		ids[i] = d.ID
	}
	return ids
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

// buildRunInfo fills the "run" section of the report (spec 05): date, commit,
// Go version, operating system, processor, the Ollama version and model
// digest, the Gemini model and the SHA-256 of corpus.jsonl and queries.jsonl.
// It reads the environment only to describe it; no credential is read or
// reported.
func buildRunInfo(dataDir string, list []string, willUseGemini bool) (eval.RunInfo, error) {
	run := eval.RunInfo{
		Date:        time.Now().UTC().Format(time.RFC3339),
		GoVersion:   runtime.Version(),
		OS:          runtime.GOOS,
		Processor:   runtime.GOARCH,
		GeminiModel: geminiModelTag,
	}
	var err error
	if run.Commit, err = gitCommit(); err != nil {
		return run, err
	}
	if run.CorpusSHA256, err = fileSHA256(filepath.Join(dataDir, "corpus.jsonl")); err != nil {
		return run, err
	}
	if run.QueriesSHA256, err = fileSHA256(filepath.Join(dataDir, "queries.jsonl")); err != nil {
		return run, err
	}
	if contains(list, modelGemma) {
		v, digest, derr := ollamaVersionDigest()
		if derr != nil {
			// The run still measures; the report says what is unknown.
			v, digest = "unavailable", "unavailable"
		}
		run.OllamaVersion = v
		run.ModelDigest = digest
	}
	if !willUseGemini {
		// Gemini was not measured; the report must not imply it was.
		run.GeminiModel = "not measured (" + geminiModelTag + ")"
	}
	return run, nil
}

// gitCommit returns the short hash of HEAD, or "unknown" outside a checkout.
func gitCommit() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return "unknown", nil
	}
	return strings.TrimSpace(string(out)), nil
}

// fileSHA256 returns the hex SHA-256 digest of one file's contents.
func fileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", path, err)
	}
	sum := sha256.Sum256(data)
	return fmt.Sprintf("%x", sum), nil
}

// ollamaVersionDigest asks the local Ollama server for its version and for
// the digest of the measured model, through /api/version and /api/tags. It
// never reads or reports credentials.
func ollamaVersionDigest() (version, digest string, err error) {
	host := os.Getenv("OLLAMA_HOST")
	if host == "" {
		host = defaultOllamaHost
	}
	vresp, err := httpGetJSON(host + "/api/version")
	if err != nil {
		return "", "", err
	}
	version, _ = vresp["version"].(string)
	tresp, err := httpGetJSON(host + "/api/tags")
	if err != nil {
		return "", "", err
	}
	models, _ := tresp["models"].([]any)
	for _, m := range models {
		row, _ := m.(map[string]any)
		if name, _ := row["name"].(string); name == gemmaModelTag {
			if d, _ := row["digest"].(string); d != "" {
				digest = d
			}
		}
	}
	if version == "" {
		version = "unknown"
	}
	if digest == "" {
		digest = "unknown"
	}
	return version, digest, nil
}

// httpGetJSON GETs one URL and decodes its JSON object. It is used only for
// the local Ollama endpoints that describe the server, never for embeddings.
func httpGetJSON(url string) (map[string]any, error) {
	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

// newEmbedder is the embedder factory used by the subcommands. It is a
// variable so a test can swap it and inject a test Gemini client (criterion
// B5); production only ever assigns the buildEmbedder function below.
var newEmbedder = buildEmbedder

// buildEmbedder builds the embedder for a model name, with the actionable
// errors of criteria A6 and A7: a missing GEMINI_API_KEY fails before any
// request, and the Ollama errors say which command to run.
func buildEmbedder(model string) (embed.Embedder, error) {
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

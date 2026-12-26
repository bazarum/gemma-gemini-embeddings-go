// Command gemma-gemini-embeddings-go searches a small collection by meaning
// with EmbeddingGemma 2 (local, through Ollama) or Gemini Embedding 2 (Gemini
// API), and measures both with the same questions.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"

	"gemma-gemini-embeddings-go/internal/embed"
	"gemma-gemini-embeddings-go/internal/eval"
)

// Values of -model and -models.
const (
	modelGemma  = "gemma"
	modelGemini = "gemini"
	modelFake   = "fake"
)

const (
	gemmaModelTag     = "embeddinggemma-2:270m-q8_0-text"
	geminiKeyEnv      = "GEMINI_API_KEY"
	defaultOllamaHost = "http://localhost:11434"
	defaultDataDir    = "testdata"
)

var errMissingGeminiKey = errors.New(
	"GEMINI_API_KEY is not set. Set it in your environment (for example: export GEMINI_API_KEY=...) and try again.")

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
	case "-h", "-help", "--help", "help":
		usage(os.Stdout)
		return
	default:
		err = fmt.Errorf("unknown subcommand %q; use \"search\" or \"bench\"", os.Args[1])
	}
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func usage(w io.Writer) {
	fmt.Fprint(w, `usage:
  go run . search -model <gemma|gemini|fake> [-k N] "question"
  go run . bench [-models gemma,gemini] [-latency] [-gemini-price 0.20]
                 [-data DIR -out DIR] [-allow-cloud]

models:
  gemma   EmbeddingGemma 2 through a local Ollama server
  gemini  Gemini Embedding 2 through the Gemini API (needs GEMINI_API_KEY)
  fake    checks the program without any model; measures nothing

Run "go run . bench -h" for its options.
`)
}

// runSearch prints the documents closest to one question.
func runSearch(args []string) error {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	name := fs.String("model", modelGemma, "gemma, gemini or fake")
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
	question := eval.Question{ID: "question", Text: strings.Join(fs.Args(), " ")}

	docs, err := loadCorpus(defaultDataDir)
	if err != nil {
		return err
	}
	model, err := newModel(*name)
	if err != nil {
		return err
	}
	texts := make([]embed.Text, 0, len(docs)+1)
	for _, d := range docs {
		texts = append(texts, d.Embed())
	}
	texts = append(texts, question.Embed())
	vectors, err := model.Embedder.Embed(context.Background(), texts)
	if err != nil {
		return explainError(model.Name, err)
	}
	ranked, err := eval.Rank(vectors[:len(docs)], vectors[len(docs)])
	if err != nil {
		return err
	}
	for i, s := range ranked[:min(*k, len(ranked))] {
		fmt.Printf("%d. %.2f  %s  %s\n", i+1, s.Score, docs[s.Index].ID, docs[s.Index].Title)
	}
	return nil
}

// newModel builds a model by its name. Tests replace it to use fake servers.
var newModel = func(name string) (eval.Model, error) {
	switch name {
	case modelGemma:
		return eval.Model{Name: name, Embedder: embed.NewOllama(), Sizes: []int{768, 512, 256, 128}}, nil
	case modelGemini:
		if os.Getenv(geminiKeyEnv) == "" {
			return eval.Model{}, errMissingGeminiKey
		}
		e, err := embed.NewGeminiEmbedder(context.Background())
		if err != nil {
			return eval.Model{}, err
		}
		return eval.Model{Name: name, Embedder: e, Sizes: []int{3072, 1536, 768, 256, 128}}, nil
	case modelFake:
		return eval.Model{Name: name, Embedder: embed.Fake{}, Sizes: []int{32}}, nil
	default:
		return eval.Model{}, fmt.Errorf("unknown model %q; use gemma, gemini or fake", name)
	}
}

// explainError adds what to run when Ollama is the one failing.
func explainError(model string, err error) error {
	if model == modelGemma {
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

// loadCorpus reads corpus.jsonl. A line can have doc, the identifier of the
// complete document it is a chunk of.
func loadCorpus(dir string) ([]eval.Doc, error) {
	type row struct{ ID, Doc, Title, Text string }
	rows, err := readJSONL[row](filepath.Join(dir, "corpus.jsonl"))
	if err != nil {
		return nil, err
	}
	docs := make([]eval.Doc, len(rows))
	for i, r := range rows {
		docs[i] = eval.Doc{ID: r.ID, DocID: r.Doc, Title: r.Title, Text: r.Text}
	}
	return docs, nil
}

// loadQueries reads queries.jsonl. The English translation of a question is
// for readers: it is not loaded, so no model can receive it.
func loadQueries(dir string) ([]eval.Question, error) {
	type row struct {
		ID, Question, Group, Kind, Style string
		AnswerID                         string `json:"answer_id"`
	}
	rows, err := readJSONL[row](filepath.Join(dir, "queries.jsonl"))
	if err != nil {
		return nil, err
	}
	questions := make([]eval.Question, len(rows))
	for i, r := range rows {
		questions[i] = eval.Question{ID: r.ID, Text: r.Question, AnswerID: r.AnswerID, Group: r.Group, Style: r.Style, Code: r.Kind == "code_query"}
	}
	return questions, nil
}

func readJSONL[T any](path string) ([]T, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("%w (run from the root of the repo)", err)
	}
	defer f.Close()
	var rows []T
	for dec := json.NewDecoder(f); dec.More(); {
		var r T
		if err := dec.Decode(&r); err != nil {
			return nil, fmt.Errorf("%s, line %d: %w", path, len(rows)+1, err)
		}
		rows = append(rows, r)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%s is empty", path)
	}
	return rows, nil
}

package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"gemma-gemini-embeddings-go/internal/embed"
	"gemma-gemini-embeddings-go/internal/eval"
	"gemma-gemini-embeddings-go/internal/vector"
)

type benchOptions struct {
	models     []string
	dataDir    string
	outDir     string
	cacheDir   string
	price      float64
	latency    bool
	allowCloud bool
}

// parseBench checks everything that can fail without reading any file.
func parseBench(args []string) (benchOptions, error) {
	var o benchOptions
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	models := fs.String("models", "gemma,gemini", "models to measure, separated by commas; fake goes alone and needs -out")
	fs.StringVar(&o.dataDir, "data", defaultDataDir, "folder with corpus.jsonl and queries.jsonl; another one needs -out")
	fs.StringVar(&o.outDir, "out", "", "folder for the report (default \"results\")")
	fs.Float64Var(&o.price, "gemini-price", 0.20, "dollars per million input tokens")
	fs.BoolVar(&o.latency, "latency", false, "also measure latency")
	fs.BoolVar(&o.allowCloud, "allow-cloud", false, "with -data, allow sending your texts to the Gemini API")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	for _, m := range strings.Split(*models, ",") {
		m = strings.TrimSpace(m)
		if m != modelGemma && m != modelGemini && m != modelFake {
			return o, fmt.Errorf("unknown model %q; use gemma, gemini or fake", m)
		}
		if !slices.Contains(o.models, m) {
			o.models = append(o.models, m)
		}
	}
	slices.Sort(o.models) // gemini, gemma: reversed below so Gemma goes first
	slices.Reverse(o.models)

	own := filepath.Clean(o.dataDir) != defaultDataDir
	fake := slices.Contains(o.models, modelFake)
	switch {
	case fake && len(o.models) > 1:
		return o, errors.New("fake cannot be combined with other models")
	case fake && o.outDir == "":
		return o, errors.New("fake needs -out: results/ only holds real measurements")
	case own && o.outDir == "":
		return o, errors.New("-data needs -out, so a private result does not end up in the repo")
	case o.price < 0:
		return o, errors.New("-gemini-price cannot be negative")
	}
	if o.outDir == "" {
		o.outDir = "results"
	}
	o.cacheDir = ".cache"
	if own {
		o.cacheDir = filepath.Join(o.outDir, ".cache")
	} else {
		o.allowCloud = true // the texts in testdata/ are already public
	}
	return o, nil
}

// runBench measures the models and writes the report at the end.
func runBench(args []string) error {
	o, err := parseBench(args)
	if err != nil {
		return err
	}
	docs, err := loadCorpus(o.dataDir)
	if err != nil {
		return err
	}
	questions, err := loadQueries(o.dataDir)
	if err != nil {
		return err
	}
	if err := checkData(docs, questions); err != nil {
		return err
	}

	report := &eval.Report{}
	if o.models[0] == modelFake {
		report.Notes = append(report.Notes, eval.FakeWarning)
	}
	if filepath.Clean(o.dataDir) != defaultDataDir && slices.Contains(o.models, modelGemini) {
		fmt.Printf("Gemini: %d texts (%d documents and %d questions) go to the Gemini API.\n", len(docs)+len(questions), len(docs), len(questions))
		if !o.allowCloud {
			const skipped = "Gemini was skipped: it needs -allow-cloud."
			fmt.Println(skipped)
			report.Notes = append(report.Notes, skipped)
			o.models = slices.DeleteFunc(o.models, func(m string) bool { return m == modelGemini })
		}
	}
	models := make([]eval.Model, 0, len(o.models))
	for _, name := range o.models {
		m, err := newModel(name)
		if err != nil {
			return err
		}
		models = append(models, m)
	}
	if err := os.MkdirAll(o.outDir, 0o755); err != nil {
		return err
	}
	if report.Run, err = runInfo(o, len(docs)); err != nil {
		return err
	}

	ctx := context.Background()
	results, err := eval.Run(ctx, models, docs, questions, o.cacheDir)
	if err != nil {
		return explainModelError(err)
	}
	report.SetResults(results, questions)
	report.CostNote = "Gemini was not measured: there is no cost per call."

	// Tokens are read now: latency and the control request are not part of
	// the cost of indexing and asking.
	for _, m := range models {
		fmt.Printf("%s: %d vectors requested, %d from the cache\n", m.Name, results.Asked[m.Name], len(docs)+len(questions)-results.Asked[m.Name])
		g, ok := m.Embedder.(*embed.GeminiEmbedder)
		if !ok {
			continue
		}
		report.Cost = eval.NewCost(g.InputTokens(), o.price)
		report.CostNote = "Tokens not reported."
		if results.Asked[m.Name] == 0 {
			report.CostNote = "Every vector came from the cache: this run used no tokens."
		}
		if report.DimensionCheck, err = checkDimensions(ctx, g, docs[0], results.Docs[m.Name][0]); err != nil {
			return err
		}
	}
	if o.latency {
		for _, m := range models {
			l, err := eval.MeasureLatency(ctx, m, questions)
			if err != nil {
				return explainModelError(err)
			}
			report.Latency = append(report.Latency, l)
		}
	}
	if err := report.Write(o.outDir); err != nil {
		return err
	}
	fmt.Printf("wrote results.json and summary.md in %s\n", o.outDir)
	return nil
}

func explainModelError(err error) error {
	var m *eval.ModelError
	if errors.As(err, &m) {
		return explainError(m.Model, err)
	}
	return err
}

// checkData looks for repeated identifiers and answers that do not exist.
func checkData(docs []eval.Doc, questions []eval.Question) error {
	lines, answers := map[string]bool{}, map[string]bool{}
	for _, d := range docs {
		if d.ID == "" || lines[d.ID] {
			return fmt.Errorf("corpus.jsonl: missing or repeated id %q", d.ID)
		}
		lines[d.ID] = true
		if d.DocID != "" {
			answers[d.DocID] = true
		} else {
			answers[d.ID] = true
		}
	}
	seen := map[string]bool{}
	for _, q := range questions {
		if q.ID == "" || seen[q.ID] {
			return fmt.Errorf("queries.jsonl: missing or repeated id %q", q.ID)
		}
		seen[q.ID] = true
		if !answers[q.AnswerID] {
			return fmt.Errorf("queries.jsonl: the answer of %s, %q, is not in corpus.jsonl", q.ID, q.AnswerID)
		}
	}
	return nil
}

// checkDimensions asks for one document at 768 and compares it with the same
// vector cut here.
func checkDimensions(ctx context.Context, g *embed.GeminiEmbedder, d eval.Doc, full []float32) (*eval.DimensionCheck, error) {
	const dims = 768
	short, err := g.EmbedAt(ctx, d.Embed(), dims)
	if err != nil {
		return nil, err
	}
	cosine, err := vector.Cosine(vector.Truncate(full, dims), short)
	if err != nil {
		return nil, err
	}
	return eval.NewDimensionCheck(dims, cosine), nil
}

func runInfo(o benchOptions, docs int) (eval.RunInfo, error) {
	info := eval.RunInfo{
		Date:      time.Now().UTC().Format(time.RFC3339),
		Commit:    output("git", "rev-parse", "--short", "HEAD"),
		Go:        runtime.Version(),
		OS:        runtime.GOOS + "/" + runtime.GOARCH,
		Processor: runtime.GOARCH,
		Documents: docs,
	}
	if runtime.GOOS == "darwin" {
		info.Processor = output("sysctl", "-n", "machdep.cpu.brand_string")
	}
	for _, m := range o.models {
		switch m {
		case modelGemma:
			info.OllamaVersion, info.GemmaDigest = ollamaInfo()
		case modelGemini:
			info.GeminiModel = "gemini-embedding-2"
		}
	}
	var err error
	if info.CorpusSHA256, err = fileSHA256(filepath.Join(o.dataDir, "corpus.jsonl")); err != nil {
		return info, err
	}
	info.QueriesSHA256, err = fileSHA256(filepath.Join(o.dataDir, "queries.jsonl"))
	return info, err
}

// output runs a command and returns what it prints, or "unknown".
func output(name string, args ...string) string {
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

func fileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

// ollamaInfo returns the version of the server and the digest of the model.
// If the server is down, the measurement itself says so right after.
func ollamaInfo() (version, digest string) {
	host := os.Getenv("OLLAMA_HOST")
	if host == "" {
		host = defaultOllamaHost
	}
	var v struct{ Version string }
	getJSON(host+"/api/version", &v)
	var tags struct {
		Models []struct{ Name, Digest string }
	}
	getJSON(host+"/api/tags", &tags)
	version, digest = "unknown", "unknown"
	if v.Version != "" {
		version = v.Version
	}
	for _, m := range tags.Models {
		if m.Name == gemmaModelTag {
			digest = m.Digest
		}
	}
	return version, digest
}

func getJSON(url string, into any) {
	client := http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	json.NewDecoder(resp.Body).Decode(into)
}

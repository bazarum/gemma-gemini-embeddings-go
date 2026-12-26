package eval

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"runtime"
	"time"
)

// This file holds the pieces of the full benchmark report of spec 05
// ("Metrics and report"): the run metadata, the latency record and the
// document WriteReport serializes when a whole benchmark run is reported.
// The single-searcher tests keep using WriteReport(dir, summary) with no
// run and no report: then results.json holds the metrics document alone.

// RunInfo is the "run" section of results.json (spec 05): when and where
// the measurement ran and the fingerprints of the data. Every field is a
// machine-readable identifier or figure; no question or document text
// appears here.
type RunInfo struct {
	Date          string `json:"date"`
	Commit        string `json:"commit"`
	GoVersion     string `json:"go_version"`
	OS            string `json:"os"`
	Arch          string `json:"arch"`
	Processor     string `json:"processor,omitempty"`
	OllamaVersion string `json:"ollama_version,omitempty"`
	ModelDigest   string `json:"model_digest,omitempty"`
	GeminiModel   string `json:"gemini_model,omitempty"`
	CorpusSHA256  string `json:"corpus_sha256"`
	QueriesSHA256 string `json:"queries_sha256"`
}

// LatencyInfo is the "latency" section of results.json. Measured is false
// when -latency was not given: the report then says latency was not
// measured, and never shows an estimate.
//
// MarshalJSON always emits the object: a nil *LatencyInfo marshals to
// {"measured": false}, so results.json carries the latency section even
// when latency was not measured (spec 05, "Metrics and report").
type LatencyInfo struct {
	Measured bool    `json:"measured"`
	MedianMs float64 `json:"median_ms"`
	P95Ms    float64 `json:"p95_ms"`
	Samples  int     `json:"samples"`
}

// MarshalJSON implements json.Marshaler over the nil receiver.
func (l *LatencyInfo) MarshalJSON() ([]byte, error) {
	type latencyInfo LatencyInfo
	if l == nil {
		return json.Marshal(latencyInfo{})
	}
	return json.Marshal(latencyInfo(*l))
}

// ReportDoc is the report document of a whole benchmark run: the searches
// in order, their comparisons, the crossover verdict and the per question
// ranks. The run metadata travels with it through current.
type ReportDoc struct {
	Searches    []Summary
	Comparisons []Comparison
	Crossover   CrossoverResult
	Questions   []QuestionRank
}

// current holds the run context for the report WriteReport serializes. It
// starts empty, so the single-searcher tests keep the plain metrics shape;
// nothing here reads it concurrently.
var current struct {
	Run         RunInfo
	Report      *ReportDoc
	HasRun      bool
	Cost        Summary
	Comparisons []Comparison
	Crossover   CrossoverResult
	Latency     *LatencyInfo
}

// SetRun records the metadata of a benchmark run for the next WriteReport
// call, together with the report document and the latency and cost records.
// Pass nil run to clear them. The main package is the only caller, once,
// before writing the report at the end of a run.
func SetRun(run *RunInfo, report *ReportDoc, latency *LatencyInfo, cost Summary) {
	current.Run = RunInfo{}
	current.HasRun = false
	current.Report = nil
	current.Cost = Summary{}
	current.Comparisons = nil
	current.Crossover = CrossoverResult{}
	if latency == nil {
		current.Latency = &LatencyInfo{}
	} else {
		current.Latency = latency
	}
	if run == nil {
		return
	}
	current.Run = *run
	current.HasRun = true
	current.Cost = cost
	if report != nil {
		current.Report = report
		current.Comparisons = report.Comparisons
		current.Crossover = report.Crossover
	}
}

// DefaultRunInfo returns the run metadata the program reports: the current
// date, the commit, the Go version, the operating system and the processor,
// plus the SHA-256 hex of the given corpus and queries data. Ollama's own
// version and the model digest stay empty: only a run that measures a
// local model fills them. geminiModel is the Gemini model tag when the run
// measures Gemini, and empty otherwise. No question or document text
// appears in any field.
func DefaultRunInfo(commit string, corpusData, queriesData []byte, geminiModel string) RunInfo {
	corpusSum := sha256.Sum256(corpusData)
	queriesSum := sha256.Sum256(queriesData)
	return RunInfo{
		Date:          time.Now().UTC().Format(time.RFC3339),
		Commit:        commit,
		GoVersion:     runtime.Version(),
		OS:            runtime.GOOS,
		Arch:          runtime.GOARCH,
		GeminiModel:   geminiModel,
		CorpusSHA256:  fmt.Sprintf("%x", corpusSum),
		QueriesSHA256: fmt.Sprintf("%x", queriesSum),
	}
}

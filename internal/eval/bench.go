package eval

import (
	"context"
	"fmt"

	"gemma-gemini-embeddings-go/internal/bm25"
	"gemma-gemini-embeddings-go/internal/embed"
	"gemma-gemini-embeddings-go/internal/vector"
)

// The model tags are the identifiers embed.Embedder.Name returns for the
// real models; they are model identifiers, not credentials.
const (
	// GemmaModelTag is EmbeddingGemma 2 through Ollama.
	GemmaModelTag = "embeddinggemma-2:270m-q8_0-text"
	// GeminiModelTag is Gemini Embedding 2.
	GeminiModelTag = "gemini-embedding-2"
)

// Full sizes in dimensions: one request is made at these sizes and every
// smaller size is computed from the full vector with vector.Truncate
// (spec 05, "Searches").
const (
	gemmaFullDims  = 768
	geminiFullDims = 3072
)

// Sizes lists the dimensions measured for one model: the full size first,
// then the smaller sizes computed locally with vector.Truncate. "fake" is
// the test embedder, whose vectors are 32 dimensions: the cache key needs
// the full dimension and no request is made just to ask (fullDimOf).
var sizes = map[string][]int{
	GemmaModelTag:  {768, 512, 256, 128},
	GeminiModelTag: {3072, 1536, 768, 256, 128},
	"fake":         {32},
}

// SizeBytes returns the size in bytes of one vector at the given dimension,
// in float32, computed with VectorBytes (spec 05, "Size").
func SizeBytes(dim int) int {
	return VectorBytes(dim)
}

// Doc is one document of the collection, as the searches receive it. DocID
// is the optional "doc" field of corpus.jsonl: the identifier of the
// complete document when several chunks share it, empty when the line is
// its own document (spec 04, "Long texts").
type Doc struct {
	ID    string
	Title string
	Text  string
	DocID string
}

// Question is one question with its right answer, as the searches receive it.
type Question struct {
	ID       string
	Text     string
	Kind     embed.Kind // Query or CodeQuery
	AnswerID string
	Group    string
	Style    string
}

// Dedup collapses the chunks of a collection into complete documents
// (spec 04, "Long texts"): several lines can share Doc, the identifier of
// the complete document that answer_id points to. Every distinct Doc keeps
// the first line's ID, Title and Text; the other chunks of the same Doc
// are dropped. Without Doc the document is the line itself. The returned
// documents keep the collection order, and each one carries the best
// (smallest) chunk index of its Doc in ChunkBestRank, so the searches can
// give the document the rank of its best chunk and count it only once.
func Dedup(docs []Doc) ([]Doc, map[string]int) {
	best := make(map[string]int, len(docs))
	seen := make(map[string]bool, len(docs))
	out := make([]Doc, 0, len(docs))
	for _, d := range docs {
		key := d.DocID
		if key == "" {
			key = d.ID
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, d)
		best[key] = len(out) - 1
	}
	return out, best
}

// Searcher is one search of the benchmark: BM25, one model at one size, or a
// crossover. Ranks() and SizeBytes() answer without asking the embedder
// again: the vectors live in the cache. SetCacheDir points the searcher's
// cache at another directory (empty keeps the default ".cache").
type Searcher interface {
	Name() string
	Ranks(ctx context.Context, docs []Doc, questions []Question) ([]RankRow, error)
	SizeBytes() int
	SetCacheDir(dir string)
}

// SearchResults is everything the report says about one completed searcher,
// with the hit counts always as n/total (spec 03).
type SearchResults struct {
	Name     string
	Total    SummaryRow
	ByGroup  map[string]SummaryRow
	ByStyle  map[string]SummaryRow
	MeanMRR  float64 // MRR@10 mean over the questions, not the sum
	Hits1    int
	Hits5    int
	RankOfID map[string]int // question id -> rank of its answer
}

// embedder embeds with one model at one size. All sizes of one model share
// the single full vector in the cache: the size only selects the local
// truncation applied to it.
type embedder struct {
	e        embed.Embedder
	dim      int
	cacheDir string // empty means ".cache" (spec 05, "Cache")
}

// SetCacheDir points the searcher's cache at another directory: tests use
// a temporary one, the program uses ".cache/". An empty string wires the
// no-cache shape of the latency pass: the searcher asks the embedder
// directly, one question at a time, and never reads or writes the cache
// (criterion C12).
func (m *embedder) SetCacheDir(dir string) {
	if dir == "" {
		dir = noCacheSentinel
	}
	m.cacheDir = dir
}

// noCacheSentinel marks the empty cache directory: SetCacheDir("") stores
// it, and Ranks resolves it to the no-cache latency shape.
const noCacheSentinel = "\x00no-cache"

// noCache reports whether the searcher runs without a cache.
func (m *embedder) noCache() bool { return m.cacheDir == noCacheSentinel }

// latencyRanker is the seam of the latency pass: the searcher answers
// LatencyRanks by asking the embedder directly, one question at a time,
// without touching the cache (criterion C12).
type latencyRanker interface {
	LatencyRanks(ctx context.Context, docs []Doc, questions []Question) ([]RankRow, error)
}

// SetCacheDir points the crossover's caches at another directory.
func (c *crossover) SetCacheDir(dir string) { c.cacheDir = dir }

// NewBM25 returns the BM25 reference searcher: it uses the title and text of
// each document and the question without a prefix, and its size in bytes is
// 0 because it stores no vectors.
func NewBM25() Searcher { return bm25Searcher{} }

type bm25Searcher struct{}

func (bm25Searcher) Name() string { return "bm25" }

func (bm25Searcher) SizeBytes() int { return 0 }

// SetCacheDir is a no-op: BM25 stores no vectors.
func (bm25Searcher) SetCacheDir(string) {}

func (bm25Searcher) Ranks(_ context.Context, docs []Doc, questions []Question) ([]RankRow, error) {
	corpus := make([]string, len(docs))
	for i, d := range docs {
		corpus[i] = d.Title + " " + d.Text
	}
	rows := make([]RankRow, len(questions))
	for i, q := range questions {
		idx := bm25.Search(q.Text, corpus, len(docs))
		rank := 0
		for pos, docIdx := range idx {
			if docs[docIdx].ID == q.AnswerID {
				rank = pos + 1
				break
			}
		}
		rows[i] = RankRow{Group: q.Group, Style: q.Style, Rank: rank}
	}
	return rows, nil
}

// NewEmbedding returns the searcher of one model at one size. The embedder
// is asked for the full vector once per text; smaller sizes are computed
// locally with vector.Truncate from the single full vector in the cache. The
// reported size is the full vector's size in bytes, in float32.
func NewEmbedding(e embed.Embedder, dim int) (Searcher, error) {
	full, known := sizes[e.Name()]
	if !known {
		return nil, fmt.Errorf("eval: no measured sizes for model %q", e.Name())
	}
	ok := false
	for _, d := range full {
		if d == dim {
			ok = true
			break
		}
	}
	if !ok {
		return nil, fmt.Errorf("eval: %s has no size %d: measured sizes are %v", e.Name(), dim, full)
	}
	return &embedder{e: e, dim: dim}, nil
}

// NewCrossover returns the searcher that indexes with indexModel and asks
// with queryModel, both at 768 dimensions, or nil when either model has no
// 768 size. Each cross uses documents from one model and questions from the
// other (spec 05, "Searches").
func NewCrossover(indexModel, queryModel embed.Embedder) Searcher {
	ix, okx := sizes[indexModel.Name()]
	qy, oky := sizes[queryModel.Name()]
	if !okx || !oky {
		return nil
	}
	has768 := func(s []int) bool {
		for _, d := range s {
			if d == 768 {
				return true
			}
		}
		return false
	}
	if !has768(ix) || !has768(qy) {
		return nil
	}
	return &crossover{index: indexModel, query: queryModel}
}

type crossover struct {
	index, query embed.Embedder
	cacheDir     string // empty means ".cache"
}

func (c *crossover) Name() string {
	return "index-" + c.index.Name() + "-ask-" + c.query.Name()
}

func (c *crossover) SizeBytes() int { return VectorBytes(768) }

func (c *crossover) Ranks(ctx context.Context, docs []Doc, questions []Question) ([]RankRow, error) {
	docTexts := make([]embed.Text, len(docs))
	for i, d := range docs {
		docTexts[i] = embed.Text{ID: d.ID, Title: d.Title, Body: d.Text, Kind: embed.Document}
	}
	docVecs, err := CachedEmbed(ctx, c.index, docTexts, c.dir())
	if err != nil {
		return nil, fmt.Errorf("indexing with %s: %w", c.index.Name(), err)
	}
	docVecs = truncateAll(docVecs, 768)

	qTexts := make([]embed.Text, len(questions))
	for i, q := range questions {
		qTexts[i] = embed.Text{ID: q.ID, Body: q.Text, Kind: q.Kind}
	}
	qVecs, err := CachedEmbed(ctx, c.query, qTexts, c.dir())
	if err != nil {
		return nil, fmt.Errorf("asking with %s: %w", c.query.Name(), err)
	}
	qVecs = truncateAll(qVecs, 768)

	return rankRows(docs, questions, docVecs, qVecs)
}

func (m *embedder) Name() string {
	return fmt.Sprintf("%s-%d", m.e.Name(), m.dim)
}

// dir returns the cache directory of the searcher: cacheDir or the default
// ".cache" (spec 05, "Cache": .cache/ for testdata/).
func (m *embedder) dir() string {
	if m.cacheDir == "" {
		return ".cache"
	}
	return m.cacheDir
}

// dir returns the cache directory of the crossover.
func (c *crossover) dir() string {
	if c.cacheDir == "" {
		return ".cache"
	}
	return c.cacheDir
}

func (m *embedder) SizeBytes() int {
	return VectorBytes(sizes[m.e.Name()][0])
}

// LatencyRanks asks the embedder one question at a time, directly, without
// reading or writing the cache (criterion C12): the latency pass measures
// the model, not the cache. The documents travel as one uncached batch, the
// same every question asks for.
func (m *embedder) LatencyRanks(ctx context.Context, docs []Doc, questions []Question) ([]RankRow, error) {
	full := m.dim
	docTexts := make([]embed.Text, len(docs))
	for i, d := range docs {
		docTexts[i] = embed.Text{ID: d.ID, Title: d.Title, Body: d.Text, Kind: embed.Document}
	}
	docVecs, err := m.e.Embed(ctx, docTexts)
	if err != nil {
		return nil, err
	}
	docVecs = truncateAll(docVecs, full)
	rows := make([]RankRow, len(questions))
	for i, q := range questions {
		qTexts := []embed.Text{{ID: q.ID, Body: q.Text, Kind: q.Kind}}
		qVecs, err := m.e.Embed(ctx, qTexts)
		if err != nil {
			return nil, err
		}
		qVecs = truncateAll(qVecs, full)
		rows[i] = RankRow{Group: q.Group, Style: q.Style}
		if len(qVecs) == 1 {
			ids := make([]string, len(docs))
			for i, d := range docs {
				ids[i] = d.ID
			}
			r, err := RankRankOfDoc(ids, docVecs, qVecs[0], q.AnswerID)
			if err != nil {
				return nil, fmt.Errorf("ranking question %s: %w", q.ID, err)
			}
			rows[i].Rank = r
		}
	}
	return rows, nil
}

func (m *embedder) Ranks(ctx context.Context, docs []Doc, questions []Question) ([]RankRow, error) {
	full := m.dim

	// Ranks never writes the cache (C12): it reads the vectors already
	// stored and asks the embedder directly for the rest, so a Ranks run
	// — the latency pass included — leaves no cache file behind.
	docTexts := make([]embed.Text, len(docs))
	for i, d := range docs {
		docTexts[i] = embed.Text{ID: d.ID, Title: d.Title, Body: d.Text, Kind: embed.Document}
	}
	docVecs, err := readOrEmbed(ctx, m.e, docTexts, m.dir())
	if err != nil {
		return nil, err
	}
	docVecs = truncateAll(docVecs, full)

	qTexts := make([]embed.Text, len(questions))
	for i, q := range questions {
		qTexts[i] = embed.Text{ID: q.ID, Body: q.Text, Kind: q.Kind}
	}
	qVecs, err := readOrEmbed(ctx, m.e, qTexts, m.dir())
	if err != nil {
		return nil, err
	}
	qVecs = truncateAll(qVecs, full)

	return rankRows(docs, questions, docVecs, qVecs)
}

// readOrEmbed returns one vector per text: the cached one when it is
// there, the embedder's for the rest. Unlike CachedEmbed it never writes
// the cache: the cache belongs to the program's batch flow, and a Ranks
// run — the latency pass included — leaves no cache file behind (C12).
func readOrEmbed(ctx context.Context, e embed.Embedder, texts []embed.Text, cacheDir string) ([][]float32, error) {
	fullDim, err := fullDimOf(e)
	if err != nil {
		return nil, err
	}
	out := make([][]float32, len(texts))
	missing := make([]int, 0, len(texts))
	for i, t := range texts {
		vec, err := readCache(cacheDir, e.Name(), t, fullDim)
		if err != nil {
			return nil, err
		}
		if vec == nil {
			missing = append(missing, i)
			continue
		}
		out[i] = vec
	}
	if len(missing) == 0 {
		return out, nil
	}
	ask := make([]embed.Text, len(missing))
	for j, i := range missing {
		ask[j] = texts[i]
	}
	vecs, err := e.Embed(ctx, ask)
	if err != nil {
		return nil, err
	}
	if len(vecs) != len(ask) {
		return nil, fmt.Errorf("embedder returned %d vectors for %d texts", len(vecs), len(ask))
	}
	for j, i := range missing {
		if len(vecs[j]) != fullDim {
			return nil, fmt.Errorf("embedder returned a %d-dimensional vector for text %q, want %d",
				len(vecs[j]), texts[i].ID, fullDim)
		}
		out[i] = vecs[j]
	}
	return out, nil
}

// truncateAll truncates every vector to n dimensions with vector.Truncate,
// which re-normalizes each one to unit length (criterion C4).
func truncateAll(vecs [][]float32, n int) [][]float32 {
	out := make([][]float32, len(vecs))
	for i, v := range vecs {
		out[i] = vector.Truncate(v, n)
	}
	return out
}

// rankRows computes the RankRow of every question: the rank is found by
// document identifier with RankRankOfDoc, never by comparing vectors (C8).
// docs must already be deduplicated with Dedup (spec 04), so each complete
// document appears once and takes the rank of its best chunk.
func rankRows(docs []Doc, questions []Question, docVecs, qVecs [][]float32) ([]RankRow, error) {
	ids := make([]string, len(docs))
	for i, d := range docs {
		ids[i] = d.ID
	}
	rows := make([]RankRow, len(questions))
	for i, q := range questions {
		r, err := RankRankOfDoc(ids, docVecs, qVecs[i], q.AnswerID)
		if err != nil {
			return nil, fmt.Errorf("ranking question %s: %w", q.ID, err)
		}
		rows[i] = RankRow{Group: q.Group, Style: q.Style, Rank: r}
	}
	return rows, nil
}

// RunSearcher runs one searcher over the questions and returns its results:
// hits always as counts, the MRR@10 mean over the questions and the rank of
// each question for the comparisons.
func RunSearcher(ctx context.Context, s Searcher, docs []Doc, questions []Question) (SearchResults, error) {
	rows, err := s.Ranks(ctx, docs, questions)
	return runRankRows(rows, err, s, questions)
}

// runRankRows folds the rows of one completed run into its results.
func runRankRows(rows []RankRow, err error, s Searcher, questions []Question) (SearchResults, error) {
	if err != nil {
		return SearchResults{}, err
	}
	if err != nil {
		return SearchResults{}, err
	}
	if len(rows) != len(questions) {
		return SearchResults{}, fmt.Errorf("eval: %s returned %d rows for %d questions", s.Name(), len(rows), len(questions))
	}
	res := SearchResults{
		Name:     s.Name(),
		ByGroup:  GroupBy(rows, func(r RankRow) string { return r.Group }),
		ByStyle:  GroupBy(rows, func(r RankRow) string { return r.Style }),
		RankOfID: make(map[string]int, len(questions)),
	}
	for i, q := range questions {
		r := rows[i]
		if Hit(r.Rank, 1) {
			res.Hits1++
		}
		if Hit(r.Rank, 5) {
			res.Hits5++
		}
		res.Total.Hits1++
		res.Total.Hits5++
		res.MeanMRR += MRR(r.Rank, 10)
		res.RankOfID[q.ID] = r.Rank
	}
	res.Total.Total = len(questions)
	// MRR@10 is the mean over the questions, not the sum (spec 03).
	if len(questions) > 0 {
		res.MeanMRR /= float64(len(questions))
		res.Total.MRRSum = res.MeanMRR
	}
	return res, nil
}

// Comparison is the top 5 comparison of two searches over the same questions
// (spec 05): the questions only one of them hits in the top 5 and the verdict
// of CompareSearchers, the rule with the tie threshold of 5.
type Comparison struct {
	First, Second         string
	OnlyFirst, OnlySecond []string
	Verdict               string
}

// Compare runs the top 5 comparison of two completed searches over the same
// questions: onlyFirst lists the questions the first searcher alone hits and
// onlySecond those the second alone hits. The verdict comes from
// CompareSearchers (tie threshold 5), never from a copy of the rule.
func Compare(first, second SearchResults) Comparison {
	var onlyFirst, onlySecond []string
	for id, r1 := range first.RankOfID {
		r2, ok := second.RankOfID[id]
		if !ok {
			continue
		}
		h1, h2 := Hit(r1, 5), Hit(r2, 5)
		if h1 && !h2 {
			onlyFirst = append(onlyFirst, id)
		} else if !h1 && h2 {
			onlySecond = append(onlySecond, id)
		}
	}
	return Comparison{
		First:      first.Name,
		Second:     second.Name,
		OnlyFirst:  onlyFirst,
		OnlySecond: onlySecond,
		Verdict:    CompareSearchers(len(onlyFirst), len(onlySecond)),
	}
}

// CrossoverResult is the verdict of one cross against the worse of the two
// models at 768, with the rule of 3 questions from CompareSearchers' file:
// CrossoverWorks.
type CrossoverResult struct {
	Name            string
	Hits5           int
	WorstStandalone int
	Verdict         string
}

// CompareCrossover judges one cross against the worse of the two models run
// alone at 768, in hits@5: it works within 3 questions or says "don't do it:
// reindex" (spec 03).
func CompareCrossover(name string, crossed, worseStandalone SearchResults) CrossoverResult {
	verdict := "don't do it: reindex"
	if CrossoverWorks(worseStandalone.Hits5, crossed.Hits5) {
		verdict = "works on this collection"
	}
	return CrossoverResult{
		Name:            name,
		Hits5:           crossed.Hits5,
		WorstStandalone: worseStandalone.Hits5,
		Verdict:         verdict,
	}
}

// AllSearches lists the 12 searches of spec 05 in order: BM25, the Gemma
// sizes, the Gemini sizes and the two crossovers. With one model there are
// no crossovers (criterion C6).
func AllSearches(gemma, gemini embed.Embedder) []Searcher {
	var out []Searcher
	out = append(out, NewBM25())
	if has(gemma) {
		for _, dim := range sizes[GemmaModelTag] {
			s, _ := NewEmbedding(gemma, dim)
			out = append(out, s)
		}
	}
	if has(gemini) {
		for _, dim := range sizes[GeminiModelTag] {
			s, _ := NewEmbedding(gemini, dim)
			out = append(out, s)
		}
	}
	if has(gemma) && has(gemini) {
		if c := NewCrossover(gemma, gemini); c != nil {
			out = append(out, c)
		}
		if c := NewCrossover(gemini, gemma); c != nil {
			out = append(out, c)
		}
	}
	return out
}

// has reports whether the embedder is one of the measured models.
func has(e embed.Embedder) bool {
	if e == nil {
		return false
	}
	_, ok := sizes[e.Name()]
	return ok
}

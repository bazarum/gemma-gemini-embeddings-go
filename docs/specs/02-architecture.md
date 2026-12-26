---
type: spec
title: Architecture of the example repo
description: Packages, contracts, model calls and dependencies.
status: draft
---

# 02. Architecture

```text
main.go              search and bench
internal/vector      Normalize, Truncate, Cosine, TopK (pure functions)
internal/bm25        keyword search, no dependencies
internal/embed       contract, prefixes, Ollama, Gemini and fake
internal/eval        metrics, cache and report
testdata/            corpus.jsonl and queries.jsonl
results/             output of bench, versioned
```

## Contract

```go
type Kind int // Query, CodeQuery, Document

type Text struct {
	ID, Title, Body string
	Kind            Kind
}

type Embedder interface {
	Name() string
	Embed(ctx context.Context, texts []Text) ([][]float32, error)
}
```

It returns one vector per text, in the same order and not truncated. If the number of vectors does not match the number of texts, it is an error.

## Prefixes

Both models recommend the same format, so there is a single function:

| Kind | Text sent |
|---|---|
| Question | `task: search result \| query: {content}` |
| Question about code | `task: code retrieval \| query: {content}` |
| Document | `title: {title} \| text: {content}`, with `none` if there is no title |

Sources: [EmbeddingGemma 2 model card](https://ai.google.dev/gemma/docs/embeddinggemma/model_card_2) and [Gemini embeddings guide](https://ai.google.dev/gemini-api/docs/embeddings).

## EmbeddingGemma 2 with Ollama

- `POST /api/embed` with `net/http`; `http://localhost:11434` by default and `OLLAMA_HOST` to change it.
- Model: `embeddinggemma-2:270m-q8_0-text`, 304 MB. The full tag, so the result can be repeated.
- `truncate: false`: a text that is too long must be an error, not silently cut.
- Native output of 768 dimensions.
- **Precision:** the model card warns that in float16 the model gives NaN or degraded vectors without an error. That is why every vector is checked and fp16 variants are not used.
- The Ollama version and the model identifier are saved with the results.

## Gemini Embedding 2

- `google.golang.org/genai`, model `gemini-embedding-2`, with `GEMINI_API_KEY`.
- **Pitfall:** several parts in one content give a single aggregated vector. Each text goes in its own `Content`. A test with a fake server checks that N texts give N vectors.
- `task_type` does not work with this model: the task goes in the prefix.
- 3,072 dimensions are requested once and truncated locally. In the real measurement, one control request at 768 checks that it matches the local truncation.
- One retry, after a wait, if the API answers 429 or 5xx. After that, an error.

## Dependencies

Standard Go and `google.golang.org/genai`. No other direct dependency.

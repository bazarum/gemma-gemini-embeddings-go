---
type: spec
title: Scope of the example repo
description: What the repo does, scope, tasks and acceptance criteria.
status: draft
---

# 01. Search by meaning with two models

A terminal program in Go that searches a small collection with EmbeddingGemma 2 (local, through Ollama) or Gemini Embedding 2 (Gemini API), and measures both with the same questions.

```text
$ go run . search -model gemma "how do I stop an agent from merging on its own?"
1. 0.71  en-014  A gate between the agent and main
2. 0.58  go-007  func Evaluate(...)
3. 0.49  en-003  Three outcomes, not two

$ go run . bench
wrote results/results.json and results/summary.md
```

The numbers and titles are illustrative.

## Scope

In: two models, exact search by cosine similarity, a keyword search (BM25) as the baseline, collection and questions in `testdata/`, measurement, tests without network and a README.

Out: server or API, vector database, approximate index, automatic document chunking, RAG or answer generation, images, audio, video, fine-tuning, deployment, web interface and configuration files.

The documentation site is not a web interface: the README, `_config.yml` and `docs/pages/` are published with GitHub Pages.

When in doubt, choose the shortest option that meets the acceptance criteria.

## Working rules

- Everything in the repo is in English: code, comments, errors, docs and commits. The only exceptions are the Spanish texts and questions in `testdata/`, because searching in Spanish is part of what is measured.
- `go test ./...` uses no network, no Ollama and no credentials.
- No build task calls the real models or downloads weights: the author authorizes the measurement at the end.
- `GEMINI_API_KEY` does not appear in the repo, the output or the errors.
- If an API does not behave as the spec says, stop and report it.

## Tasks

Each one ends with `go build ./...`, `go vet ./...` and `go test ./...` passing, and one commit.

1. **Vectors and search.** Module, `internal/vector` (normalize, truncate, cosine, top k) and `internal/bm25`.
2. **Models.** `internal/embed`: contract, prefixes, Ollama client, Gemini client and fake model.
3. **Data.** `testdata/corpus.jsonl` and `testdata/queries.jsonl`, with a test that checks the rules in [03](03-measurement.md).
4. **Measurement.** `internal/eval` with the metrics, the vector cache and the report.
5. **Terminal and README.** `search` and `bench` in `main.go`, and how to run it from scratch.

Tasks 2 and 3 depend on 1; task 4 on 2 and 3; task 5 on 4.

## Acceptance criteria

- [ ] A1. With the fake model, `search` returns the results in order and with their identifiers.
- [ ] A2. A truncated vector is normalized again; a test fails if that step is removed.
- [ ] A3. Comparing vectors of different sizes is an error, never a result.
- [ ] A4. A vector that is empty, all zeros or contains NaN is an error that includes the identifier of the text.
- [ ] A5. The tests check the exact text each model receives, prefix included.
- [ ] A6. Without `GEMINI_API_KEY`, `-model gemini` ends with a clear message and a non-zero exit code. `-model gemma` works without a key.
- [ ] A7. If Ollama does not respond or the model is missing, the error says which command to run.
- [ ] A8. Running `bench` again with a full cache requests no vectors to compute hits.
- [ ] A9. The metrics match an example worked out by hand in the tests.
- [ ] A10. The README takes someone who does not know the repo to a first result with Gemma.
- [ ] A11. The author runs `bench` with the real models and saves `results/`. This does not block the build.

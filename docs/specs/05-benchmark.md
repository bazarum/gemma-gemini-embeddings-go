---
type: spec
title: Finishing the benchmark
description: What bench still lacks, how each piece behaves and how it is checked.
status: draft
---

# 05. Finishing the benchmark

`search` works. `bench` measures one model at one size, and the pieces in `internal/eval` and `internal/bm25` are not connected to it. This spec connects them. What is measured and how to read it is in [03](03-measurement.md); measuring with another collection is in [04](04-local-collection.md).

```text
go run . bench                                        # BM25, both models and the crossover
go run . bench -models gemma                          # BM25 and Gemma, without a key
go run . bench -latency                               # also measures latency
go run . bench -models fake -out /tmp/fake-results    # checks the program, measures nothing
```

## Options

- `-models`: list separated by commas, `gemma,gemini` by default. It replaces `-model` in `bench`; `search` keeps `-model`.
- `fake` cannot be combined with other models and needs `-out`. Its report starts with "Fake model: these figures measure nothing". `results/` only holds real measurements.
- BM25 always runs. The crossover runs only with both real models.
- `-data`, `-out` and `-allow-cloud`: see [04](04-local-collection.md).
- Everything that can fail without calling a model is checked first: options, data, key and output folder.

## Searches

| Search | Vectors |
|---|---|
| `bm25` | none: title and text of each document, and the question without a prefix |
| `gemma-768`, `-512`, `-256`, `-128` | one request at 768, truncated locally |
| `gemini-3072`, `-1536`, `-768`, `-256`, `-128` | one request at 3,072, truncated locally |
| `index-gemma-ask-gemini` | crossover at 768 |
| `index-gemini-ask-gemma` | crossover at 768 |

- `GeminiEmbedder` returns the 3,072 dimensions. Today it cuts them to 768, which goes against the contract in [02](02-architecture.md). Code that needs fewer calls `vector.Truncate`.
- Ranking always uses `vector.Cosine`. The copies of cosine and ranking in `main.go` are removed, and `search` uses the same code as `bench`. The rank is found by document identifier, never by comparing vectors.
- Ties keep the order of the collection.

## Requests

- **Gemini:** at most 100 texts per request. The API rejects more, and the collection and the questions together are 132.
- **Ollama:** at most 32 texts per request, with `options.num_ctx` at 8192 and `truncate: false`.
- An error says which batch failed and keeps the identifiers of its texts. It never includes their content.
- Batches already received stay in the cache, so running again continues from there.

## Cache

- In `.cache/` for `testdata/`, and in `<out>/.cache/` for another collection.
- The key is a SHA-256 of the model, the number of dimensions requested and the exact text sent, prefix included. Today it only uses the identifier, so changing a text would return the old vector.
- A corrupt file, or one with the wrong size, counts as missing.
- Only the full vector is stored. Smaller sizes are computed from it.

## Metrics and report

- MRR@10 is the **mean** over the questions, not the sum. Hits are always shown as `n/total`.
- For each search: total, per group and per `style`.
- Comparisons, using the rule in 03, over hits in the top 5: each full-size model against BM25, `gemma-768` against `gemini-3072`, and `gemma-768` against `gemini-768`. Each one shows the questions only one gets right, the ones only the other gets right, and either "tie on this sample" or the name of the one ahead.
- Crossover: each cross against the worse model at 768, with "works on this collection" or "don't do it: reindex".
- Cost: input tokens times the price passed with `-gemini-price` (dollars per million, 0.20 by default). The tokens come from `usageMetadata`. If the response does not include them, the report says "tokens not reported" and shows no cost. Never estimate them.
- Size: bytes per vector in float32.

`results.json` has `run` (date, commit, Go version, operating system, processor, Ollama version and model digest, Gemini model, SHA-256 of `corpus.jsonl` and `queries.jsonl`), `searches`, `comparisons`, `crossover`, `latency` and, per question, its identifier and its rank in each search. `summary.md` says the same in tables. Neither has the text of any question or document.

Both files are written at the end, and only if everything went well. A failed run does not change earlier results.

## Latency

With `-latency`, for each model at full size: one warm-up question, then every question one at a time, without cache. Median and p95 in milliseconds. It measures the whole call, so for Gemini it includes the network. Without the option, the report says it was not measured.

## Dimensions check

When Gemini is measured, one control request asks for the first document at 768. If the cosine with the local truncation is under 0.999, the report shows a warning with the value.

## Tasks

Each one ends with `go build ./...`, `go vet ./...` and `go test ./...` passing, and one commit.

1. **Vectors.** Gemini at 3,072, batches in both clients, tokens and the new cache key.
2. **Evaluation.** One ranking for `search` and `bench`, BM25, sizes, crossover and comparisons, as functions that receive the models.
3. **Report and options.** `results.json`, `summary.md`, latency, `run` and the options of `bench`.
4. **Your own collection.** Everything in [04](04-local-collection.md).
5. **README.** What `bench` does, how to run it, and how to repeat the measurement in [06](06-real-measurement.md).

Each task depends on the previous one.

## Acceptance criteria

- [ ] C1. A fake Gemini server that rejects more than 100 texts receives 132 in two requests, and the vectors keep the order of the texts.
- [ ] C2. If the second batch fails, running again asks only for the texts that were missing.
- [ ] C3. Changing one character of a text, its title or its prefix asks for its vector again. Changing nothing asks for none.
- [ ] C4. `GeminiEmbedder` returns 3,072 dimensions, and a truncated vector has norm 1.
- [ ] C5. With two fake models of 768 and 3,072 dimensions, the report has the 12 searches in the table, and each crossover uses documents from one and questions from the other.
- [ ] C6. With one model there is no crossover. `-models gemma` works without `GEMINI_API_KEY`.
- [ ] C7. In an example worked out by hand with 4 documents and 3 questions, hits, mean MRR, groups, ties and the crossover verdict match.
- [ ] C8. Two documents with identical vectors do not share a rank.
- [ ] C9. `-models fake` without `-out` is an error and writes nothing.
- [ ] C10. If a model fails halfway, earlier results stay as they were.
- [ ] C11. Without tokens in the response, there is no cost in the report.
- [ ] C12. The latency pass does not read or write the cache, and the warm-up question does not count.
- [ ] C13. Nothing in `internal/` is left unused by the program.

The criteria B1 to B5 in 04 are also part of this phase.

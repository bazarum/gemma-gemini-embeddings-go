# gemma-gemini-embeddings-go

Search by meaning in Go with two embedding models: EmbeddingGemma 2 on your laptop, or Gemini Embedding 2 in the cloud.

> **Status: measured.** `search` and `bench` work with both models. The results are [below](#the-figures).

## Try it

You need Go. The fake model needs nothing else: it checks that the program runs, but its results mean nothing.

```bash
go run . search -model fake "how do I stop an agent from merging on its own?"
go test ./...
```

To search with EmbeddingGemma 2, install a version of Ollama that supports it and pull the model (304 MB):

```bash
ollama pull embeddinggemma-2:270m-q8_0-text
go run . search -model gemma "how do I stop an agent from merging on its own?"
```

For Gemini Embedding 2, set `GEMINI_API_KEY` and use `-model gemini`. The texts of the collection are sent to the Gemini API.

## The idea

Both models turn text into vectors, so you can find a text by what it means and not only by the words it uses. One runs locally through [Ollama](https://ollama.com/library/embeddinggemma-2). The other is a managed service, the [Gemini API](https://ai.google.dev/gemini-api/docs/embeddings).

This small terminal example will search one collection with either model, and measure both with the same questions:

- searching in Spanish and in English;
- asking in Spanish for a text written in English;
- finding a Go function from a description of what it does.

A plain keyword search (BM25) is the baseline. A last experiment checks whether you can index with one model and search with the other.

## The benchmark

`bench` measures the collection with the same questions:

```bash
go run . bench                                        # BM25, both models and the crossover
go run . bench -models gemma                          # BM25 and Gemma, without a key
go run . bench -latency                               # also measures latency
go run . bench -models fake -out /tmp/fake-results    # checks the program, measures nothing
```

What it runs, per [spec 05](docs/specs/05-benchmark.md):

- `bm25`, the keyword baseline, always.
- `gemma-768`, `-512`, `-256`, `-128`: one request at 768 dimensions, truncated locally.
- `gemini-3072`, `-1536`, `-768`, `-256`, `-128`: one request at 3,072 dimensions, truncated locally.
- `index-gemma-ask-gemini` and `index-gemini-ask-gemma`: the crossover, only with both real models.

Options:

- `-models`: comma-separated list, `gemma,gemini` by default. `search` keeps `-model`. `fake` cannot be combined with other models and needs `-out`; the fake model measures nothing, only that the program runs, and its report says so. `results/` only holds real measurements.
- `-data`: folder with `corpus.jsonl` and `queries.jsonl`, `testdata` by default. Another folder needs `-out`, or `bench` ends with an error.
- `-out`: output folder, `results` by default. The vector cache is in `.cache/`, or inside `-out` for another collection, so a second run reuses the vectors and asks for none.
- `-allow-cloud`: required to send the texts of another folder to the Gemini API. Without it, `bench` measures BM25 and Gemma and says Gemini was skipped.
- `-latency`: measures the time of each question, one at a time, without cache. Median and p95 in milliseconds.
- `-gemini-price`: dollars per million input tokens for the cost estimate, 0.20 by default.

The report is `results.json` and `summary.md`: hits in the top 5, mean MRR@10, comparisons against BM25 and between the models, the crossover verdict and the cost. Neither contains the text of any question or document.

## Repeating the measurement

The real measurement is done by the author, following [spec 06](docs/specs/06-real-measurement.md), never by a build agent:

1. Check the models. `ollama --version` is 0.40.4 or later, `ollama show embeddinggemma-2:270m-q8_0-text` says `Q8_0`. Gemini needs `GEMINI_API_KEY` in the environment.
2. `git status` is clean, `go test ./...` passes, and a `search` with each model returns sensible results. No other heavy program is running.
3. Measure: `go run . bench -latency`.
4. Repeat: `go run . bench -out /tmp/bench-again`. The second run uses the same cache, asks for no vectors and gives the same hits. One control request to Gemini, which checks the local truncation, always runs.
5. Commit `results/` without editing it.

With a private collection: `go run . bench -data ~/my-collection -out ~/my-collection/results -allow-cloud`, after checking the texts contain no passwords, keys or tokens.

## The figures

Measured on 26 December 2026 with an Apple M1, 72 documents and 60 questions. Everything is in [`results/`](results/): [`summary.md`](results/summary.md) has the tables, and `results.json` also has the versions and the model digest.

| Search | Hits in the top 5 | First result | Bytes per vector |
|---|---|---|---|
| Keywords (BM25) | 37/60 | 30/60 | none |
| EmbeddingGemma 2, 768 | 54/60 | 43/60 | 3,072 |
| Gemini Embedding 2, 3,072 | 58/60 | 52/60 | 12,288 |
| Gemini Embedding 2, 768 | 58/60 | 50/60 | 3,072 |
| Index with Gemma, ask with Gemini | 55/60 | 46/60 | 3,072 |
| Index with Gemini, ask with Gemma | 51/60 | 43/60 | 3,072 |

- In the top 5, the two models tie on this sample: 4 questions of difference, and up to 5 counts as a tie. Both are ahead of BM25.
- By the rule fixed before measuring, the crossover works on this collection in both directions.
- One question takes 27 ms with Gemma on the laptop and 328 ms with Gemini, network included (medians).
- Embedding the 132 texts with Gemini used 29,122 tokens: $0.0058 at $0.20 per million.

## What it is not

Example code to learn from, not a library or a benchmark. It has no server, vector database or RAG. The collection is small, so results will be a hint about these texts and not a ranking of the models.

## Specs

The design is in [`docs/specs/`](docs/specs/README.md): scope, architecture and how the measurement works. The questions will be frozen in a commit before any model runs.

## License

[Apache 2.0](LICENSE). This is a personal project.

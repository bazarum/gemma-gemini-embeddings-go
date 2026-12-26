---
type: spec
title: Running the real measurement
description: Steps to install the models, measure and save the results. Done by the author, not by build agents.
status: draft
---

# 06. Running the real measurement

The author runs this once the criteria in [05](05-benchmark.md) are met. Build agents never do.

## 1. Models

EmbeddingGemma 2 needs Ollama 0.40.4 or later.

```bash
ollama --version
ollama pull embeddinggemma-2:270m-q8_0-text
ollama show embeddinggemma-2:270m-q8_0-text
```

The download is 304 MB. Check that `show` says `Q8_0`. Its "embedding length" is 512, an internal size: the vectors that `/api/embed` returns have 768 dimensions.

Gemini Embedding 2 has nothing to download. It needs `GEMINI_API_KEY`, from a project with billing when the texts are private: Google may use free-tier data to improve its products.

## 2. Before measuring

- `git status` is clean and the commit is pushed. The questions are frozen from here on.
- `go test ./...` passes.
- `go run . search -model gemma "how do I stop an agent from merging on its own?"` returns three results that make sense. The same with `-model gemini`.
- No other heavy program is running, because it would change the latency.

## 3. Measure

```bash
go run . bench -latency
go run . bench -out /tmp/bench-again
```

The second run uses the same cache and leaves the first results alone. It ask for no vectors and give the same hits. The control request in 05 does not count. Then commit `results/` without editing it.

## 4. If something goes wrong

- A failure in the program is fixed, with a test, and the measurement is repeated.
- A bad result is not a failure. No question, text, threshold or prefix changes after seeing the figures.
- If a question turns out to have two right answers, it stays, and the summary of the article says so.
- Every complete run that is discarded is mentioned, with the reason.

## 5. Private collection

With a folder outside the repo and the options in [04](04-local-collection.md):

```bash
go run . bench -data ~/my-collection -out ~/my-collection/results -allow-cloud
```

- First, search the texts for passwords, keys and tokens. If there is any, stop.
- Texts of more than 6,000 characters are split beforehand at headings or paragraphs, with the same `doc`. The split is decided before measuring.
- Only total figures are published, never identifiers, texts, titles or questions.

## Done when

- [ ] D1. `results/results.json` and `results/summary.md` are in the repo, with the versions and the model digest.
- [ ] D2. The second run asked for no vectors and gave the same hits.
- [ ] D3. The README shows the figures with the size of the sample and links to `results/`.
- [ ] D4. Nothing from the private collection is in the repo or its history.

---
type: spec
title: Data and measurement
description: Collection, questions, metrics, crossover experiment and how to read the results.
status: draft
---

# 03. Data and measurement

## Collection

72 texts of 80 to 400 words, or one complete function for code:

| Group | Texts | Origin |
|---|---|---|
| `es` | 24 | Excerpts in Spanish from articles the author has already published |
| `en` | 24 | Excerpts in English from other articles the author has already published |
| `go` | 24 | Functions from the author's public repos |

- The originals are in `testdata/sources/`. Each text is copied word for word from one of them: consecutive paragraphs, not edited, or a complete function with its comment. A test checks that it appears as is in its file.
- Nothing else is downloaded and no new text is written for the collection.
- An excerpt in English cannot be the translation of one in Spanish: there would be two right answers.
- No private vaults, client prompts or unpublished code.
- Each line: `id`, `group`, `title`, `text`, `file` (path inside `testdata/sources/`) and `source` (the URL in that file). The title is the section heading or the function name.

## Questions

60, with exactly one right answer each:

| Group | Questions | What it measures |
|---|---|---|
| `es-es` | 15 | Searching in Spanish |
| `en-en` | 15 | Searching in English |
| `es-en` | 15 | Asking in Spanish for a text in English |
| `code` | 15 | Finding a function from what it does (8 in Spanish and 7 in English) |

- In each group, 7 use words from the text and the others say it differently. The `style` field says which: `literal` or `paraphrase`.
- Every question in Spanish has a `translation` field with its English version. It is there for readers: no search ever uses it, and a test checks that no model receives it.
- They are written and frozen in a commit **before** any model runs. The author checks that each one has a single answer.

## What is compared

| Search | Dimensions |
|---|---|
| BM25 | not applicable |
| EmbeddingGemma 2 | 768, 512, 256, 128 |
| Gemini Embedding 2 | 3,072, 1,536, 768, 256, 128 |

**Metrics:** hit in the first result, hit in the top 5 and MRR@10, in total, per group and per `style`. Always with the number of hits, not only the percentage.

**Latency:** 60 questions one at a time, after one warm-up question and without cache. Median and p95, with the machine, the network and the Ollama version. For Gemini it includes the network trip: that is what the user notices, not the speed of the model.

**Cost:** computed from the measured tokens and the official price that day. On 2026-12-26 text costs $0.20 per million input tokens. Locally there is no cost per call, but there is hardware and maintenance.

**Size:** bytes per vector in float32, computed.

## Crossover experiment

The technical report explains that EmbeddingGemma 2 was trained so that its space is aligned with a truncated Gemini Embedding 2. If the alignment holds, you could index with one and ask with the other.

| | Question with Gemma | Question with Gemini |
|---|---|---|
| **Index with Gemma** | normal | crossed |
| **Index with Gemini** | crossed | normal |

All at 768 dimensions. Google neither documents nor guarantees this use: it is a question, not a recommendation.

Rule set before measuring: we will say it "works on this collection" if the top 5 hits of each cross are within 3 questions of the worse of the two models on its own. In any other case, "don't do it: reindex".

## How to read the results

- With 60 questions, each one is worth 1.7 points. Per group, 6.7. They are a hint, not a benchmark.
- To compare two searches, count the questions that only one gets right and those that only the other gets right. If the difference is 5 or less, write "tie on this sample".
- The texts are the author's; an AI proposes the questions and the author reviews them. The article says so.
- The q8 version of EmbeddingGemma 2 is compared, not the full-precision one.
- The figures from Google's benchmarks are not mixed with these. The MTEB tables in each model card are not compared with each other either, unless they are from the same version and task.

# Which model should you use to search by meaning? {#results}

On this collection, **the local model is enough**: it ties with the cloud model in the top 5, and both beat a keyword search.

- Gemma finds 54 of 60 answers and Gemini 58. Up to 5 questions of difference counts as a tie.[](source:tie)
- Keywords find 37. They only fall behind when the question and the text are in different languages.
- Gemini puts the right answer first more often: 52 times against 43.

@answer scope="72 texts · 60 questions · Apple M1 · measured on 26 December 2026"
@meta locale=en
@source table title="Results: all the searches" path=results/summary.md lines=5:18
@source groups title="Results: by group" path=results/summary.md lines=20:37
@source compare title="Results: comparisons" path=results/summary.md lines=58:67
@source cross title="Results: crossover" path=results/summary.md lines=69:76
@source time title="Results: time and cost" path=results/summary.md lines=78:89
@source tie title="Spec 03: how to read the results" path=docs/specs/03-measurement.md lines=70:76
@source rule title="Spec 03: rule for mixing models" path=docs/specs/03-measurement.md lines=57:68

## Where do the models win? {#groups}

```mermaid title="Right answers in the top 5, out of 15 per group (measured)"
xychart-beta
  x-axis ["Spanish to Spanish", "English to English", "Spanish to English", "Code"]
  y-axis "questions" 0 --> 15
  bar "Keywords" [14, 15, 0, 8]
  bar "Gemma 768" [14, 14, 11, 15]
  bar "Gemini 3072" [15, 15, 13, 15]
```

Keywords match the models when question and text share a language. They find [none of the 15](source:groups) English texts asked for in Spanish. In the code group, 8 of the 15 questions are in Spanish.

## How much do you lose with shorter vectors? {#sizes}

A shorter vector takes less space and is faster to compare. These are the [right answers out of 60](source:table).

| Vector size | Gemma, top 5 | Gemma, first | Gemini, top 5 | Gemini, first |
| --- | --- | --- | --- | --- |
| 3,072 | not available | not available | 58 | 52 |
| 1,536 | not available | not available | 58 | 51 |
| 768 | 54 | 43 | 58 {good:Same top 5} | 50 |
| 512 | 53 | 41 | not measured | not measured |
| 256 | 52 | 44 | 56 | 48 |
| 128 | 49 | 34 {caution:9 fewer} | 55 | 42 {caution:10 fewer} |

## Can you index with one model and ask with the other? {#mix}

Yes on this collection, by [the rule fixed before measuring](source:rule): at most 3 fewer than the weaker model alone. That model is Gemma, with 54, so [the limit is 51](source:cross).

| Index with | Ask with | Top 5 | Verdict |
| --- | --- | --- | --- |
| Gemma | Gemini | 55 of 60 | Works {good:1 more} |
| Gemini | Gemma | 51 of 60 | Works {caution:No margin} |

@callout level=warning title="Test it with your own texts first"
| Google does not document or guarantee this use. One question less, and the second mix would have failed. |

## What does each question cost? {#cost}

| | Gemma | Gemini |
| --- | --- | --- |
| Median time | 27 ms | 318 ms, network included |
| Slowest 5% | over 28 ms | over 360 ms |
| Cost per call | None | $0.20 per million tokens |
| Your texts | Stay on your computer | Are sent to Google |

Embedding the whole collection and its questions with Gemini used [29,122 tokens: $0.0058](source:time).

## Which one fits your case? {#choose}

This is a reading of the figures above, not another measurement.

| Your case | Start with |
| --- | --- |
| Questions and texts in the same language | Keywords |
| Several languages, or private texts | Gemma |
| The first result must be right | Gemini |
| Little storage | Gemini at 768, or Gemma at 256 |

## How far can you trust this? {#limits}

- 60 questions are a hint about these texts, not a ranking of the models.
- Each group has 15, so one question moves a group by 6.7 points.
- Gemma ran in its compressed version (q8).
- The texts are the author's. An AI proposed the questions and the author reviewed them, before any model ran.

[Complete guide](https://bazarum.github.io/gemma-gemini-embeddings-go/) · [Code on GitHub](https://github.com/bazarum/gemma-gemini-embeddings-go)

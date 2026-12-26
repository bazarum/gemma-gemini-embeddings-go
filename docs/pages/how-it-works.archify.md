# How does a program find a text by its meaning? {#how-it-works}

It turns the question and every text into **vectors**, and shows the texts whose vectors point in the closest direction.

- The same steps work with a model on your computer or one in the cloud.
- A bad vector stops the program: it never becomes a wrong result.
- With 72 texts, comparing all of them is enough. No vector database is needed.

@answer scope="Terminal example in Go · 72 texts · two models"
@meta locale=en
@source prefix title="Spec 02: prefixes" path=docs/specs/02-architecture.md lines=38:48
@source models title="Spec 02: both models" path=docs/specs/02-architecture.md lines=50:65
@source cross title="Spec 03: crossed experiment" path=docs/specs/03-measurement.md lines=57:68

## What happens when you search? {#flow}

@workflow id=search-flow title="From a question to a list of texts"
| ask | Question or text | external |
| label | Add the prefix | backend |
| embed | Model makes a vector | cloud |
| check | Valid vector? | security |
| compare | Compare with every text | backend |
| show | Closest texts | frontend |
| stop | Clear error | database |
| ask > label | |
| label > embed | |
| embed > check | |
| check > compare | yes |
| check > stop | no |
| compare > show | | emphasis |

## What does the model really receive? {#prefix}

Both models recommend [the same format](source:prefix), so one function writes it.

| Kind | Text sent to the model |
| --- | --- |
| Question | `task: search result \| query: ...` |
| Question about code | `task: code retrieval \| query: ...` |
| Document | `title: ... \| text: ...` |

## What changes between the two models? {#models}

| | EmbeddingGemma 2 | Gemini Embedding 2 |
| --- | --- | --- |
| Runs on | Your computer, with Ollama | Google's servers |
| Your texts | Stay on your computer | Are sent to Google |
| Vector size | 768 numbers | 3,072 numbers |
| Needs | A 304 MB download | An API key |

## What is easy to get wrong? {#traps}

[The spec](source:models) covers these four traps.

| Trap | What the example does |
| --- | --- |
| Gemini joins several parts of one content into a single vector | Sends each text as its own content |
| A long text can be cut without warning | Tells Ollama to fail instead |
| Half precision (fp16) can give invalid numbers without an error | Uses the q8 version of EmbeddingGemma 2 and checks every vector |
| A shortened vector no longer has length 1 | Normalizes it again |

## Can you index with one model and search with the other? {#cross}

Nobody guarantees it. EmbeddingGemma 2 was trained to line up with Gemini Embedding 2, so [the example tests it](source:cross). On this collection both mixes pass, the second with no margin.

@callout level=note title="The rule is fixed before measuring"
| Each mix must find the right text in the first five for almost as many questions as the weaker model alone: at most 3 fewer. |
| A mix that misses that mark is not worth it: index again with the model you search with. |

## Where can you read more? {#more}

- [Results explained](https://bazarum.github.io/gemma-gemini-embeddings-go/docs/pages/results.html): what each model finds, its time and its cost.
- [Complete guide](https://bazarum.github.io/gemma-gemini-embeddings-go/): how to run it, what it measures and its limits.
- [Code on GitHub](https://github.com/bazarum/gemma-gemini-embeddings-go)

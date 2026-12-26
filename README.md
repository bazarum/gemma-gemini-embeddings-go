# gemma-gemini-embeddings-go

Search by meaning in Go with two embedding models: EmbeddingGemma 2 on your laptop, or Gemini Embedding 2 in the cloud.

> **In short:** with 60 questions about 72 texts, the local model puts the right answer in the top 5 for 54, and the cloud model for 58. By the rule fixed before measuring, that is a tie. A keyword search gets 37.

**Contents:** [The idea](#the-idea) · [Get your first result](#get-your-first-result) · [How it works](#how-it-works) · [Results](#results) · [What we measure](#what-we-measure) · [Limits](#limits) · [Run the benchmark](#run-the-benchmark) · [How it was built](#how-it-was-built)

## The idea

A keyword search finds texts that share words with your question. An embedding model turns each text into a list of numbers, a vector, so that texts with a similar meaning end up close together. You can then find a text even when it uses other words, or another language.

This small terminal example searches one collection with either model, and measures both with the same questions.

| | EmbeddingGemma 2 | Gemini Embedding 2 |
|---|---|---|
| Runs on | Your computer, with [Ollama](https://ollama.com/library/embeddinggemma-2) | Google's servers, with the [Gemini API](https://ai.google.dev/gemini-api/docs/embeddings) |
| Your texts | Stay on your computer | Are sent to Google |
| You need | A 304 MB download | An API key |
| Cost | No cost per call | $0.20 per million input tokens (2026-12-26) |
| Vector size | 768 numbers | 3,072 numbers |

## Get your first result

You need [Go](https://go.dev/dl/) 1.26.5 or later and [Ollama](https://ollama.com/download) 0.40.4 or later, running. Download the code and the model once, and search:

```bash
git clone https://github.com/bazarum/gemma-gemini-embeddings-go
cd gemma-gemini-embeddings-go
ollama pull embeddinggemma-2:270m-q8_0-text
go run . search -model gemma "how do I stop an agent from merging on its own?"
```

It shows the three closest texts, with their similarity to the question. Use `-k 5` to see five.

To use Gemini, set the key without leaving it in a file or in the shell history. Your question and the collection are sent to Google.

```bash
read -rs GEMINI_API_KEY && export GEMINI_API_KEY
go run . search -model gemini "how do I stop an agent from merging on its own?"
```

Without any model, `-model fake` checks that the program runs. Its results mean nothing.

## How it works

1. **Label.** Each text gets a short prefix that says if it is a question, a question about code, or a document.
2. **Embed.** The model turns it into a vector.
3. **Check.** An empty vector, or one with only zeros or invalid numbers, is an error and never a result.
4. **Compare.** The program compares the question with every text and shows the closest ones.

It compares every text, one by one. With 72 texts there is no need for a vector database.

**[See it step by step](https://bazarum.github.io/gemma-gemini-embeddings-go/docs/pages/how-it-works.html)**, with the details that are easy to get wrong.

## Results

Measured on 26 December 2026 on an Apple M1, with 72 texts and 60 questions.

| Search | Right answer in the top 5 | Right answer first | Bytes per vector |
|---|---|---|---|
| Keywords (BM25) | 37/60 | 30/60 | none |
| EmbeddingGemma 2, 768 | 54/60 | 43/60 | 3,072 |
| Gemini Embedding 2, 3,072 | 58/60 | 52/60 | 12,288 |
| Gemini Embedding 2, 768 | 58/60 | 50/60 | 3,072 |
| Index with Gemma, ask with Gemini | 55/60 | 46/60 | 3,072 |
| Index with Gemini, ask with Gemma | 51/60 | 43/60 | 3,072 |

- **The two models tie in the top 5.** Gemini gets 4 more questions, and up to 5 counts as a tie. Both are ahead of keywords.
- **Keywords are enough in one language.** They get 29 of the 30 questions asked in the language of the text, and Gemma 28. The models win when the question is in Spanish and the text or the code is in English.
- **Shorter Gemini vectors cost little.** Going from 3,072 numbers to 768 loses no question in the top 5, and takes a quarter of the space.
- **Mixing the models works on this collection**, in both directions. Indexing with Gemini and asking with Gemma passes with no margin: 3 fewer than Gemma alone, and 3 is the limit.
- **Time per question:** 27 ms with Gemma on the laptop and 318 ms with Gemini, network included (medians).
- **Cost:** the 132 texts and questions used 29,122 Gemini tokens, $0.0058.

**[See the results explained](https://bazarum.github.io/gemma-gemini-embeddings-go/docs/pages/results.html)**, or [every figure in tables](results/summary.md). The versions and the rank of each question are in [`results.json`](results/results.json).

These are the figures of the second complete run. The first was replaced because the program then changed how it sends long texts to Ollama. Every rank was the same in both.

## What we measure

The collection has 72 texts: 24 in Spanish, 24 in English and 24 Go functions. They are copied word for word from [articles and code that the author had already published](https://github.com/bazarum/gemma-gemini-embeddings-go/tree/main/testdata/sources).

| Questions | Number | What they test |
|---|---|---|
| Spanish to Spanish | 15 | Searching in Spanish |
| English to English | 15 | Searching in English |
| Spanish to English | 15 | Asking in Spanish for a text written in English |
| Code | 15 | Finding a Go function from what it does |

- **Baseline:** a plain keyword search (BM25). If a model does not beat it, you do not need the model.
- **Shorter vectors:** the same questions with smaller vectors, to see how much quality they lose.
- **Mixing models:** can you index with one model and search with the other? Google does not document or guarantee it.

The questions were frozen in a commit before any model ran.

## Limits

- The collection is small. Each question is worth 1.7 points, so the results are a hint about these texts and not a ranking of the models.
- The texts are the author's. An AI proposed the questions, and the author reviewed them.
- It measures the compressed version (q8) of EmbeddingGemma 2, not the full one.
- The time for Gemini includes the network. It is what a user notices, not the speed of the model.
- It is an example to learn from, not a library. It has no server, vector database or RAG.

## Run the benchmark

```bash
go run . bench                                        # keywords, both models and the mixes
go run . bench -models gemma                          # keywords and Gemma, without a key
go run . bench -latency                               # also measures the time per question
go run . bench -models fake -out /tmp/fake-results    # checks the program, measures nothing
```

It writes `results.json` and `summary.md` in `results/`, replacing the published figures. Use `-out` to write to another folder. Neither file has the text of any question or document.

| Option | What it does |
|---|---|
| `-models` | Models to measure, separated by commas: `gemma,gemini` by default. `fake` goes alone and needs `-out` |
| `-out` | Folder for the report: `results` by default |
| `-latency` | Also asks every question one at a time, without cache |
| `-gemini-price` | Dollars per million input tokens: 0.20 by default |
| `-data` | Folder with your own `corpus.jsonl` and `queries.jsonl`. It needs `-out` |
| `-allow-cloud` | Allows sending your own collection to Gemini |

The vectors are saved in `.cache/`, so a second run asks for none. It only makes one small control request to Gemini.

**With your own collection**, nothing goes to Gemini unless you add `-allow-cloud`. First check that the texts have no passwords, keys or tokens. The [format is in spec 04](docs/specs/04-local-collection.md).

```bash
go run . bench -data ~/my-collection -out ~/my-collection/results
```

The steps of the published measurement are in [spec 06](docs/specs/06-real-measurement.md).

## Run the tests

```bash
go test ./...
```

The tests need no network, no Ollama and no credentials.

## How it was built

Coding agents wrote most of this example, directed by [MOTAAL](https://gitlab.com/gallego.cesar/ralph/-/tree/feat/motal), which plans the work and integrates it, and by the Go version of Ralph in [the same repository](https://gitlab.com/gallego.cesar/ralph), which runs each agent in a loop. Santander AI Lab publishes [an open source Ralph](https://github.com/SantanderAI/ralph) in Bash and PowerShell.

A previous example, [adk-go-decision-gate](https://bazarum.github.io/adk-go-decision-gate/), asks when an agent like these should stop and ask a person.

## Specs

The design is in [`docs/specs/`](docs/specs/README.md): scope, architecture and how the measurement works.

## License

[Apache 2.0](https://github.com/bazarum/gemma-gemini-embeddings-go/blob/main/LICENSE). This is a personal project and is not an official Google product.

# gemma-gemini-embeddings-go

Search by meaning in Go with two embedding models: EmbeddingGemma 2 on your laptop, or Gemini Embedding 2 in the cloud.

> **Status: work in progress.** `search` works with the fake model, and the clients for both real models are tested against fake servers only. No real model has been measured yet, so there are no results. `bench` still lacks the BM25 baseline, the vector cache, the smaller dimensions and the crossover experiment.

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

## What it is not

Example code to learn from, not a library or a benchmark. It has no server, vector database or RAG. The collection is small, so results will be a hint about these texts and not a ranking of the models.

## Specs

The design is in [`docs/specs/`](docs/specs/README.md): scope, architecture and how the measurement works. The questions will be frozen in a commit before any model runs.

## License

[Apache 2.0](LICENSE). This is a personal project.

# gemma-gemini-embeddings-go

Search by meaning in Go with two embedding models: EmbeddingGemma 2 on your laptop, or Gemini Embedding 2 in the cloud.

> **Status: specs only.** There is no code to run and there are no results yet.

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

The design is in [`docs/specs/`](docs/specs/README.md), in Spanish: scope, architecture and how the measurement works. The questions will be frozen in a commit before any model runs.

## License

[Apache 2.0](LICENSE). This is a personal project.

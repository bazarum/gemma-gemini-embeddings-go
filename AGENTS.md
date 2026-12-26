# gemma-gemini-embeddings-go: agent instructions

## What this is

A small terminal example in Go. It searches a collection by meaning with EmbeddingGemma 2 (local, through Ollama) or Gemini Embedding 2 (Gemini API), and measures both with the same questions.

**Keep it small.** When in doubt, choose the shortest option that meets the acceptance criteria.

## Source of truth

The specs in `docs/specs/` (in Spanish) define the behavior. Do not edit them.

| Area | Spec |
|---|---|
| Scope, tasks, acceptance criteria | [01](docs/specs/01-objetivo.md) |
| Packages, contracts, model calls, dependencies | [02](docs/specs/02-arquitectura.md) |
| Data, metrics, how to read the results | [03](docs/specs/03-medicion.md) |

If two specs disagree, the higher number wins, except for scope, where 01 wins. If an API does not behave as a spec says, stop and report it.

## Working rules

- Everything in the repo is in English, including commits. Exceptions: `docs/specs/` and the Spanish texts in `testdata/`.
- Direct dependencies: the standard library and `google.golang.org/genai`. Nothing else.
- Do not add anything that 01 lists as out of scope.
- `testdata/` only uses the author's published articles and public repositories, each with its source URL. If a source is missing, stop and ask.
- Commit `testdata/` before any measurement exists. Never invent results: `results/` stays empty until the author runs the benchmark.
- Every task ends with one commit. Never push.

## Models and credentials

- `go test ./...` uses a fake embedder or `httptest`: no network, no Ollama and no credentials.
- Do not call the real models or download weights unless the author asks.
- `GEMINI_API_KEY` never appears in the repo, output or errors. Do not read or print credentials found in the environment.

## Commands

All three must pass before a task is closed:

```bash
go build ./...
go vet ./...
go test ./...
```

# gemma-gemini-embeddings-go: agent instructions

## What this is

A small terminal example in Go. It searches a collection by meaning with EmbeddingGemma 2 (local, through Ollama) or Gemini Embedding 2 (Gemini API), and measures both with the same questions.

**Keep it small.** When in doubt, choose the shortest option that meets the acceptance criteria.

## Source of truth

The specs in `docs/specs/` define the behavior. Do not edit them.

| Area | Spec |
|---|---|
| Scope, tasks, acceptance criteria | [01](docs/specs/01-scope.md) |
| Packages, contracts, model calls, dependencies | [02](docs/specs/02-architecture.md) |
| Data, metrics, how to read the results | [03](docs/specs/03-measurement.md) |
| Second phase: your own collection | [04](docs/specs/04-local-collection.md) |
| Second phase: finishing `bench` | [05](docs/specs/05-benchmark.md) |
| Real measurement, only for the author | [06](docs/specs/06-real-measurement.md) |

If two specs disagree, the higher number wins, except for scope, where 01 wins. If an API does not behave as a spec says, stop and report it.

## Working rules

- Everything in the repo is in English, including commits. The only exceptions are the Spanish texts and questions in `testdata/`: searching in Spanish is part of what is measured.
- Direct dependencies: the standard library and `google.golang.org/genai`. Nothing else.
- Do not add anything that 01 lists as out of scope.
- `testdata/corpus.jsonl` only contains text copied word for word from `testdata/sources/`. Never write, translate, correct or download text for it, and do not edit the sources.
- Do not change `testdata/`: the author has reviewed and frozen the questions. Never invent results: `results/` stays empty until the author runs the benchmark.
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

## Vault

`vault/` indexes link to `docs/specs/` and never copy it. Start at [the vault index](vault/index.md). `concilio` creates one sage per top-level folder, except `conocimiento/`: do not add or rename those folders. Never commit `plan/` or `.ralph/`.

If a note only exists on another branch, do not copy or recover it: it arrives when the branches merge. Never queue a task titled "Recuperar nota de Maestro". Do not write notes about how the loop, the vault or MOTAAL work: only about this program.

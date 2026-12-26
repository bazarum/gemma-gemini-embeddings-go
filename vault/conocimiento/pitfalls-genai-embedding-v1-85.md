---
name: pitfalls-genai-embedding-v1-85
description: "Read before writing or debugging tests for the Gemini client with google.golang.org/genai v1.85.0: retries, batch path, NaN and credentials."
metadata:
  tipo: pitfall
  marcas:
    - {id: 0d656d69e2de, tipo: mencion, loop: 0, fecha: 2026-12-26T13:03:08.049713Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: stream-1/05}
    - {id: 19cf9d6cfdb9, tipo: mencion, loop: 0, fecha: 2026-12-26T13:14:14.190288Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: stream-1/08}
    - {id: 4f2b1ff88b6b, tipo: mencion, loop: 0, fecha: 2026-12-26T13:03:12.638051Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: stream-1/07}
    - {id: 806c227f154b, tipo: mencion, loop: 0, fecha: 2026-12-26T12:56:33.526492Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: stream-1/03}
    - {id: e3299b94b1fa, tipo: mencion, loop: 0, fecha: 2026-12-26T10:34:56.819078Z, objetivo: build-the-embeddings-search-example-buil, tarea: stream-1/05}
  ultima_marca: 2026-12-26T13:14:14.190288Z
  ultimo_uso_loop: 0
---

# google.golang.org/genai v1.85.0: embeddings

- **A 5xx without a JSON body gives `APIError{Code: 0}`**, which is not retried. The fake server must answer `{"error":{"code":500,"message":"...","status":"INTERNAL"}}`.
- **The library retries on its own.** With `HTTPRetryOptions{Attempts: 1}` only our client retries: once, on 429 or 5xx.
- **`Models.EmbedContent` uses the batch path**, `models/<model>:batchEmbedContents`, even for one text. `outputDimensionality` goes inside each entry of `requests[]`.
- **NaN cannot travel in JSON.** The library rejects it while decoding, before our own validation.
- **`Embed` returns the full 3,072 dimensions**, never a local cut to 768 (`geminiRequestedDims = 3072`, `internal/embed/gemini.go:26`; the old `geminiOutDims`/`truncateLocal` were removed in `abca8ba`). Truncation happens only at the caller, through `vector.Truncate` (`internal/vector/vector.go:37`), which takes the first n dimensions and re-normalizes to unit length.
- **The cache key is a SHA-256 over the model and the exact prefixed text** (`textKey`: `modelName + "\x00" + embed.TextString(t)`, `internal/eval/cache.go:68`); the text `ID` no longer takes part in the hash, so changing one character of a text is a cache miss (criterion C3, `TestCacheKeyCoversFullText`). The requested dimension is not in the hash: it is always the full output of the embedder and travels in the file name (`<dim>-<keyhash>.vec`, name kept; `cachePath` now takes `dim` in its signature, `internal/eval/cache.go:83`), following the spec 05 rule "Only the full vector is stored. Smaller sizes are computed from it."
- **A corrupt or wrong-size cache file counts as missing.** `entryValid` requires `len(data) == dim*4` bytes (the multiple-of-4 check inside `decodeVec` alone is not enough) and runs next to the hit decision in `readCacheEntry` (`internal/eval/cache.go:141` and `:192`): a wrong-size or undecodable file is never an error to the caller, the text is asked again on the next run. Each vector is written as it is received (`writeCache` inside the batch loop of `cachedEmbed`), so a failed run keeps the batches already received on disk (spec 05 rule "Batches already received stay in the cache"). Evidence: commit `541e6a3`; criteria C2/C3 of `docs/specs/01-scope.md`.
- **Credentials.** `GEMINI_API_KEY` is read from the environment only. `sanitizeGeminiErr` keeps the status and the code, never the message in the body.

## Tests without a network

`WithGeminiBaseURL(srv.URL)` and `WithGeminiCredential("fake")` point the client at an `httptest` server that counts requests.

## Request batching (answered)

The API rejects more than 100 texts per request (spec 05, "Gemini Embedding 2"), so the old question "does it accept all 132 texts of `bench` in one request?" is answered: no. `GeminiEmbedder` sends 132 texts as 100+32 in two requests (`geminiBatchLimit = 100`, `internal/embed/gemini.go:32`; batches built in `Embed` at `internal/embed/gemini.go:130`), and a failed batch raises an error naming the batch and the IDs of its texts, never their content.

Input tokens come only from `usageMetadata.promptTokenCount`, accumulated across batches into `InputTokens()`; when a response lacks the metadata nothing is estimated and the count stays 0, so the report says "tokens not reported" (criterion C11, `internal/embed/gemini.go:155-156`).

## Returned dimension: the full 3,072 (answered)

The client asks `geminiRequestedDims = 3072` (`internal/embed/gemini.go:26`), set as `OutputDimensionality` on every request entry (`internal/embed/gemini.go:188-189`), and `Embed` returns that full 3,072-dimension vector per text, unchanged: there is no local cut to 768. The old `geminiOutDims`/`truncateLocal` are gone; callers that need fewer dimensions truncate with `vector.Truncate`, and the truncated vector has norm 1 within 1e-6 (criterion C4). Covered without a network by `TestEmbedReturnsFull3072Vectors` (`internal/embed/gemini_test.go:136`, the full vector comes back unchanged) and `TestEmbedTruncatedVariantIsUnitLength` (`internal/embed/gemini_test.go:162`, the `vector.Truncate` result has norm 1); commit `19cf860`.

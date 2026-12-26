---
name: pitfalls-genai-embedding-v1-85
description: "Read before writing or debugging tests for the Gemini client with google.golang.org/genai v1.85.0: retries, batch path, NaN and credentials."
metadata:
  tipo: pitfall
  marcas:
    - {id: 0d656d69e2de, tipo: mencion, loop: 0, fecha: 2026-12-26T13:03:08.049713Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: stream-1/05}
    - {id: 806c227f154b, tipo: mencion, loop: 0, fecha: 2026-12-26T12:56:33.526492Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: stream-1/03}
    - {id: e3299b94b1fa, tipo: mencion, loop: 0, fecha: 2026-12-26T10:34:56.819078Z, objetivo: build-the-embeddings-search-example-buil, tarea: stream-1/05}
  ultima_marca: 2026-12-26T13:03:08.049713Z
  ultimo_uso_loop: 0
---

# google.golang.org/genai v1.85.0: embeddings

- **A 5xx without a JSON body gives `APIError{Code: 0}`**, which is not retried. The fake server must answer `{"error":{"code":500,"message":"...","status":"INTERNAL"}}`.
- **The library retries on its own.** With `HTTPRetryOptions{Attempts: 1}` only our client retries: once, on 429 or 5xx.
- **`Models.EmbedContent` uses the batch path**, `models/<model>:batchEmbedContents`, even for one text. `outputDimensionality` goes inside each entry of `requests[]`.
- **NaN cannot travel in JSON.** The library rejects it while decoding, before our own validation.
- **Credentials.** `GEMINI_API_KEY` is read from the environment only. `sanitizeGeminiErr` keeps the status and the code, never the message in the body.

## Tests without a network

`WithGeminiBaseURL(srv.URL)` and `WithGeminiCredential("fake")` point the client at an `httptest` server that counts requests.

## Request batching (answered)

The API rejects more than 100 texts per request (spec 05, "Gemini Embedding 2"), so the old question "does it accept all 132 texts of `bench` in one request?" is answered: no. `GeminiEmbedder` sends 132 texts as 100+32 in two requests (`geminiBatchLimit = 100`, `internal/embed/gemini.go:32`; batches built in `Embed` at `internal/embed/gemini.go:130`), and a failed batch raises an error naming the batch and the IDs of its texts, never their content.

Input tokens come only from `usageMetadata.promptTokenCount`, accumulated across batches into `InputTokens()`; when a response lacks the metadata nothing is estimated and the count stays 0, so the report says "tokens not reported" (criterion C11, `internal/embed/gemini.go:155-156`).

## Returned dimension: the full 3,072 (answered)

The client asks `geminiRequestedDims = 3072` (`internal/embed/gemini.go:26`), set as `OutputDimensionality` on every request entry (`internal/embed/gemini.go:188-189`), and `Embed` returns that full 3,072-dimension vector per text, unchanged: there is no local cut to 768. The old `geminiOutDims`/`truncateLocal` are gone; callers that need fewer dimensions truncate with `vector.Truncate`, and the truncated vector has norm 1 within 1e-6 (criterion C4). Covered without a network by `TestEmbedReturnsFull3072Vectors` (`internal/embed/gemini_test.go:136`, the full vector comes back unchanged) and `TestEmbedTruncatedVariantIsUnitLength` (`internal/embed/gemini_test.go:162`, the `vector.Truncate` result has norm 1); commit `19cf860`.

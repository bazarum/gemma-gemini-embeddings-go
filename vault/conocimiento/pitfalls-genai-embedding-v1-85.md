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
- **`Embed` returns the full 3,072 dimensions**, without a local cut. Shorter vectors are cut by the caller: see [one full vector per text](un-vector-completo-tamanos-derivados.md).
- **Credentials.** `GEMINI_API_KEY` is read from the environment only. `sanitizeGeminiErr` keeps the status and the code, never the message in the body.

## Tests without a network

`WithGeminiBaseURL(srv.URL)` and `WithGeminiCredential("fake")` point the client at an `httptest` server that counts requests.

## Request batching (answered)

The API rejects more than 100 texts per request, so the 132 of `bench` travel in two requests of 100 and 32. Confirmed against the real API on 26 December 2026.

Input tokens come only from `usageMetadata.promptTokenCount`, added up across batches in `InputTokens()`. The real API reports them: 29,122 for the 132 texts. Without them the report says "Tokens not reported." and shows no cost (C11).

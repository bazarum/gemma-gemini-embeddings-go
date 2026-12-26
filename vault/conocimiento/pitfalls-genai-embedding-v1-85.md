---
name: pitfalls-genai-embedding-v1-85
description: "Read before writing or debugging tests for the Gemini client with google.golang.org/genai v1.85.0: retries, batch path, NaN and credentials."
metadata:
  tipo: pitfall
  marcas:
    - {id: e3299b94b1fa, tipo: mencion, loop: 0, fecha: 2026-12-26T10:34:56.819078Z, objetivo: build-the-embeddings-search-example-buil, tarea: stream-1/05}
  ultima_marca: 2026-12-26T10:34:56.819078Z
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

## Not checked yet

Whether the API accepts all 132 texts of `bench` in one request. The tests only use a fake server.

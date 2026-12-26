---
name: pitfalls-genai-embedding-v1-85
description: "Consultar antes de escribir o depurar pruebas del cliente de embeddings de `google.golang.org/genai` v1.85.0 (servidor falso, conteo de peticiones, reintentos, NaN, credenciales): los gotchas que costaron intentos en la subtarea 4 de stream-1/05 y el patrón de seam inyectable reutilizable."
metadata:
  # tipo permitido: spec|decision|metodologia|pitfall|referencia|workflow|interfaz|pantalla|evidencia|historia
  tipo: pitfall
  marcas:
    - {id: e3299b94b1fa, tipo: mencion, loop: 0, fecha: 2026-12-26T10:34:56.819078Z, objetivo: build-the-embeddings-search-example-buil, tarea: stream-1/05}
  ultima_marca: 2026-12-26T10:34:56.819078Z
  ultimo_uso_loop: 0
---

# Gotchas de `google.golang.org/genai` v1.85.0 (embeddings)

Destilado de la subtarea 4 de `stream-1/05` (cliente Gemini Embedding 2,
commits 27eda86 y dc99fd0): los puntos que costaron intentos al escribir el
cliente `internal/embed/gemini.go` y sus pruebas con servidor falso
(`internal/embed/gemini_test.go`, 9 tests `httptest`, sin red).

## Gotchas

### (a) Un 5xx sin cuerpo JSON produce `APIError{Code: 0}`

Con cuerpo vacío o no JSON, la librería devuelve un `genai.APIError` con
`Code: 0`, que `isRetryableGeminiErr` no trata como retryable: el reintento
propio del cliente nunca dispara. El servidor falso debe responder con un
cuerpo con forma `{"error":{"code":500,"message":"...","status":"INTERNAL"}}`
para que el código llegue al cliente. Evidencia: `TestEmbedPersistent500Fails`
(5xx sostenido termina en error con exactamente 2 peticiones).

### (b) Sin `RetryOptions{Attempts: 1}` la librería reintenta por su cuenta

La librería tiene reintentos internos propios; si no se fijan en 1, rompen el
conteo de peticiones del servidor falso (más de 2 peticiones por texto). El
cliente construye el `genai.Client` con
`HTTPRetryOptions{Attempts: ptr(int32(1))}` y hace él único el reintento con
espera (250 ms) ante 429 o 5xx. Evidencia: `internal/embed/gemini.go`,
`RetryOptions: &genai.HTTPRetryOptions{Attempts: ptr(int32(1))}` (línea 83).

### (c) `Models.EmbedContent` mapea a la ruta batch

Con el backend de GeminiAPI, `Models.EmbedContent` (aunque envíe un único
contenido) usa la ruta batch `/v1/models/<model>:batchEmbedContents` (sin
`/publishers/google`), y `outputDimensionality` va dentro de cada entrada de
`requests[]`. Evidencia: `TestEmbedRequestBody` comprueba el sufijo de ruta
`/models/gemini-embedding-2:batchEmbedContents`.

### (d) NaN no puede viajar en JSON

JSON no admite el literal `NaN`: un servidor falso que quiera devolver un
vector con NaN debe inyectarlo como token crudo (`[0.5,1.5,NaN,3.5]`). La
librería lo rechaza al decodificar, así que el error llega antes de la
validación propia (`validEmbedding`); también es un error para el contrato.
Evidencia: `TestEmbedRejectsBadVectors` (casos vector vacío, de ceros y con
NaN).

### (e) Credenciales: solo del entorno y errores sanitizados

`GEMINI_API_KEY` se lee solo del entorno (`os.Getenv`, ningún literal de
clave). Los errores de API se formatean con `sanitizeGeminiErr`, que conserva
solo status y code de `genai.APIError` y nunca el mensaje del cuerpo: un
cuerpo de error hostil no puede arrastrar el valor de la clave a la salida.
Evidencia: `sanitizeGeminiErr` en `internal/embed/gemini.go` y las aserciones
`err.Error()` sin el valor de clave en `TestEmbedPersistent500Fails` y
`TestEmbed400NotRetried`.

## Patrón de pruebas sin red (reutilizable)

Seam inyectable del cliente: `WithGeminiBaseURL(srv.URL)` +
`WithGeminiCredential(<clave falsa>)` en `NewGeminiEmbedder`, o
`NewGeminiEmbedderFromClient(client)` con un cliente ya construido. Las
pruebas nunca tocan el entorno ni la red; el patrón es reutilizable por el
cliente Ollama de `stream-1/04` (mismo paquete `internal/embed`, misma
estructura de servidor falso que cuenta peticiones).

## Evidencia

- `internal/embed/gemini.go` (commit 27eda86): `RetryOptions` línea 83;
  `sanitizeGeminiErr` líneas 228-236; seams `WithGeminiBaseURL`/
  `WithGeminiCredential`/`NewGeminiEmbedderFromClient`.
- `internal/embed/gemini_test.go` (commit dc99fd0): `TestEmbedPersistent500Fails`
  (línea 288), `TestEmbed400NotRetried` (línea 312), `TestEmbedRequestBody`
  (línea 338, ruta batch), `TestEmbedRejectsBadVectors` (línea 167, NaN crudo).
- Evidencia reproducible: `ralph-loop prevalidar-test --package ./internal/embed
  --test TestEmbedPersistent500Fails` → PASS (exit 0); `--test
  TestEmbed400NotRetried` → PASS (exit 0).

## Referencias

- Contratos de embedding y prefijos: [embed-contrato-y-prefijos.md](embed-contrato-y-prefijos.md).
- Spec de referencia: `docs/specs/02-arquitectura.md` (fuente de verdad; el vault no la copia).
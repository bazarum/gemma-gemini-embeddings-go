---
name: omitir-gemini-sin-allow-cloud
description: Read before touching how bench decides whether to call Gemini — without -allow-cloud (or with -data and no -out) bench warns on stderr before sending any text and skips Gemini (measuring BM25 and Gemma), so the Gemini client receives zero calls (B5); GEMINI_API_KEY is read only with os.Getenv and never appears in errors or outputs (passed to genai.Config.APIKey without logging).
metadata:
  tipo: decision
  marcas:
    - {id: 36d0971cf837, tipo: mencion, loop: 0, fecha: 2026-12-26T14:02:09.972461Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "09"}
  ultima_marca: 2026-12-26T14:02:09.972461Z
  ultimo_uso_loop: 0
---

# Omisión de Gemini sin `-allow-cloud` (B5) y uso seguro de `GEMINI_API_KEY`

Decisión de la tarea 09 del objetivo `write-the-bench-code-finish-bench-as-des`: cómo el bench evita enviar textos a la API de Gemini cuando el autor no lo autoriza, y cómo trata la credencial.

## La regla

- **Sin `-allow-cloud`, Gemini no recibe ninguna llamada (B5)**: con `-data` (colección propia), `bench` avisa a stderr antes de enviar cualquier texto — cuántos textos y a qué servicio— y solo continúa si hay `-allow-cloud`. Sin esa opción, mide BM25 y Gemma y dice que Gemini fue omitido. Spec 04: «Without that option it measures BM25 and Gemma, and says that Gemini was skipped.»
- **El aviso precede a cualquier búsqueda y al embedder se le pone a nil antes de construir los searchers**: en `runBench` (`main.go`) el bloque de omisión deja `gemini = nil` antes de `eval.AllSearches`, de modo que ninguna ruta de búsqueda puede llegar al cliente Gemini — no basta con ignorar sus resultados; el cliente ni se construye para buscar.
- **`-data` sin `-out` es error y no escribe nada (B2)**: un resultado privado no acaba en el repo; la validación de opciones ocurre antes de llamar a ningún modelo (spec 05: «Everything that can fail without calling a model is checked first: options, data, key and output folder»).
- **`GEMINI_API_KEY` solo se lee con `os.Getenv` y su valor nunca aparece en errores ni salidas**: `main.go` comprueba que la variable existe (si falta, el error A6 solo dice que falta la variable, nunca su contenido) y `internal/embed/gemini.go` pasa el valor directamente a `genai.Config.APIKey` sin loggearlo. El grep de `GEMINI_API_KEY` en el repo muestra solo esas lecturas seguras y la documentación del flag.
- **Consecuencia práctica (C6)**: `-models gemma` funciona sin `GEMINI_API_KEY` y sin cruce — con un solo modelo el reporte no tiene crossover. Pins: `TestBenchGemmaNoKeyC6` y `TestBenchGemmaReportNoCrossover` en `main_test.go`.

## Evidencia

- Spec 04 (`docs/specs/04-local-collection.md`): línea 30 —«With `-data`, `bench` warns before sending anything to Gemini: how many texts and to which service. It only continues with `-allow-cloud`. Without that option it measures BM25 and Gemma, and says that Gemini was skipped.»— y línea 38, criterio B5, «Without `-allow-cloud`, the Gemini client receives no calls.»
- Spec 05 (`docs/specs/05-benchmark.md`): línea 24, `-data`, `-out` y `-allow-cloud` remiten a la spec 04; criterio C6 (línea 95), «With one model there is no crossover. `-models gemma` works without `GEMINI_API_KEY`.»
- Producto commiteado (commit fc86093): `main.go` — aviso a stderr y `gemini = nil` antes de cualquier búsqueda (`customData && gemini != nil && !o.allowCloud`); `internal/embed/gemini.go` — `os.Getenv(geminiEnvKey)` y paso a `genai.Config.APIKey` sin log.
- Pins: `TestBenchGemmaNoKeyC6` y `TestBenchGemmaReportNoCrossover` en `main_test.go`.

## Alta (hoja de construcción, tarea 09)

Nota creada en esta iteración de Ralph. Reparto consultado igual que en las hojas hermanas (`report-atomico-final-c10`, tarea 09; `un-vector-completo-tamanos-derivados`, tarea 04): los runbooks y specs citados (`runbooks/partir-notas-grandes.md`, `spec/vault/convencion-tipo-de-documento.md`) no existen en este repositorio, así que no hubo reparto que aplicar. El frontmatter sigue la convención de las notas existentes de `vault/conocimiento/` (tipo `decision` en `metadata.tipo`, `name` en kebab-case, `description` de una línea que dice cuándo consultar la nota). La primera marca de Ralph la escribe el loop al cerrar la hoja con `concilio vault marcar`.
---
name: allow-cloud-consentimiento-previo
description: Read before touching the bench cloud consent path (main.go, -allow-cloud, the pre-embedder consent check, the Gemini omission note): without -allow-cloud and with -data, bench warns how many texts would go to which service, creates no Gemini client, measures BM25 and Gemma, and notes the omission (B5, spec 04).
metadata:
  # tipo permitido: spec|decision|metodologia|pitfall|referencia|workflow|interfaz|pantalla|evidencia|historia
  tipo: decision
---

# Sin `-allow-cloud` no hay cliente Gemini: aviso y omisión antes de medir

Decisión de la tarea 10 del objetivo `write-the-bench-code-finish-bench-as-des` (spec 04, `docs/specs/04-local-collection.md`, "Privacy", criterio B5): con `-data` y sin `-allow-cloud`, `bench` avisa cuántos textos irían a qué servicio, no crea ningún cliente Gemini, mide BM25 y Gemma, y anota que Gemini fue omitido en el informe.

## La regla

- El consentimiento se comprueba en `runBench` (`main.go`) **antes** de construir cualquier embedder: el bloque de aviso y omisión precede a la llamada a `newEmbedder`, que es el único lugar del programa que crea un cliente Gemini. Sin consentimiento, ningún cliente Gemini existe, aunque el usuario pase `-model gemini` o haya una clave en el entorno.
- El aviso dice los conteos y el servicio: "-data without -allow-cloud: N texts (D documents + Q questions) would be sent to the Gemini API (gemini-embedding-2)". Los conteos van sobre los documentos ya deduplicados por `doc` más las preguntas de `-data`.
- Si el modelo elegido era `gemini`, `chosen` cae a `modelGemma`: BM25 y el modelo local se miden igual, y `gemini` se añade a la lista `omitted`.
- La omisión queda escrita en el informe: `"omitted": ["gemini"]` en `results.json` y la línea "gemini was omitted: -data without -allow-cloud." al pie de `summary.md`.
- Con `-allow-cloud` la comprobación no dispara: el run continúa con el modelo pedido y sin aviso.
- El valor de `GEMINI_API_KEY` no se lee ni se imprime nunca: esa regla ya la fija `AGENTS.md` ("`GEMINI_API_KEY` never appears in the repo, output or errors"); esta nota la cita, no la duplica. El diseño del check la refuerza: sin consentimiento ni se pregunta la clave, porque el cliente no llega a crearse.

## Evidencia

- Spec 04, criterio B5: sin consentimiento explícito, nada sale a la nube y el informe lo dice.
- `main.go` (commit 1ccaab4): la bandera `-allow-cloud` (registro en `benchUsage`/flag set), el aviso con conteos y el ajuste de `chosen` están en el bloque de consentimiento, y `newEmbedder` se invoca justo después: la comprobación precede a la construcción del cliente Gemini.
- `TestBenchNoAllowCloudOmitsGeminiB5` en `main_test.go`: levanta un servidor `httptest` como stand-in de la nube que cuenta cada llamada; con `-data` y sin el flag, el stand-in recibe 0 llamadas, el aviso contiene "3 texts" (2 documentos deduplicados + 1 pregunta), "Gemini API" y "gemini-embedding-2", y `results.json`/`summary.md` anotan la omisión mientras el modelo local sí se midió.

## Alta (hoja de construcción, tarea 10)

Nota creada en esta iteración de Ralph, mediante el alta de Ralph para el par `write-the-bench-code-finish-bench-as-des` / tarea 10 (stream-1/10.md). El reparto se aplicó "si hace falta": la nota cabe en una página, sin secciones que extrañar, así que no requirió reparto. El frontmatter sigue la convención de las notas vigentes de `vault/conocimiento/` (tipo en `metadata.tipo`, `name` en kebab-case, `description` de una línea que dice cuándo consultar la nota), igual que `informe-solo-identificadores-y-cifras.md` y `dedup-doc-unico-mejor-rank.md`, creadas con el mismo criterio en hojas anteriores de esta tarea. La primera marca de Ralph queda escrita por el loop al cerrar esta hoja.
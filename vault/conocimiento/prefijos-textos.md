---
name: prefijos-textos
description: Consultar al construir o testear los prefijos de texto que reciben los embedders (Query, CodeQuery, Document) antes de tocar literales de formato.
metadata:
  # tipo permitido: spec|decision|metodologia|pitfall|referencia|workflow|interfaz|pantalla|evidencia|historia
  tipo: decision
  marcas:
    - {id: d89b32443828, tipo: mencion, loop: 0, fecha: 2026-12-26T10:11:27.858847Z, objetivo: build-the-embeddings-search-example-buil, tarea: "01"}
  ultima_marca: 2026-12-26T10:11:27.858847Z
  ultimo_uso_loop: 0
---

## Pregunta investigada

¿Cuál es el formato exacto de los prefijos que se envían a cada tipo de texto (pregunta, pregunta sobre código y documento) a EmbeddingGemma 2 y Gemini Embedding 2, y dónde debe vivir esa definición para que los dos modelos reciban el mismo texto sin divergencia?

## Conclusión

La sección ## Prefijos de `docs/specs/02-arquitectura.md` ya registra el hallazgo: «Los dos modelos recomiendan el mismo formato, así que hay una sola función». Cada prefijo de su tabla contrasta con ese hallazgo —ambos modelos lo recomiendan indistintamente, no hace falta un formato por modelo— y sus dos fuentes son las registradas en la línea «Fuentes:» de esa misma sección: la ficha de EmbeddingGemma 2 (https://ai.google.dev/gemma/docs/embeddinggemma/model_card_2) y la guía de embeddings de Gemini (https://ai.google.dev/gemini-api/docs/embeddings). No se leyeron las URLs ni se llamó a ningún modelo: el contraste sale de la spec.

Los literales exactos, copiados tal cual de la tabla, son:

| Tipo | Texto que se envía |
|---|---|
| Pregunta | `task: search result | query: {content}` |
| Pregunta sobre código | `task: code retrieval | query: {content}` |
| Documento | `title: {title} | text: {content}`, con `none` si no hay título |

El literal del documento sin título usa exactamente `none` como valor de `{title}`.

**Fuente única:** el código de `internal/embed` es la única fuente de estos literales de prefijo. Ningún otro sitio los copia —incluida la cartera de modelos, cuya construcción reutiliza esas funciones—, para evitar divergencia entre documentos y entre los dos modelos.

## Tareas que la consumen

- La construcción de los prefijos en `internal/embed` (la única función que arma el texto que se envía, con los tres literales de arriba) la reutiliza la tarea de modelos que construye los clientes de los dos modelos.
- El test del criterio A5 de `docs/specs/01-objetivo.md` («Los tests comprueban el texto exacto que recibe cada modelo, prefijo incluido») verifica contra estos literales que cada modelo recibe el texto exacto, sin divergencia entre documentos.
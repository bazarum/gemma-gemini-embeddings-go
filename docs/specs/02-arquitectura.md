---
type: spec
title: Arquitectura del repo de ejemplo
description: Paquetes, contratos, llamadas a los modelos y dependencias.
status: draft
---

# 02. Arquitectura

```text
main.go              search y bench
internal/vector      Normalize, Truncate, Cosine, TopK (funciones puras)
internal/bm25        búsqueda por palabras, sin dependencias
internal/embed       contrato, prefijos, Ollama, Gemini y falso
internal/eval        métricas, caché e informe
testdata/            corpus.jsonl y queries.jsonl
results/             salida de bench, versionada
```

## Contrato

```go
type Kind int // Query, CodeQuery, Document

type Text struct {
	ID, Title, Body string
	Kind            Kind
}

type Embedder interface {
	Name() string
	Embed(ctx context.Context, texts []Text) ([][]float32, error)
}
```

Devuelve un vector por texto, en el mismo orden y sin recortar. Si el número de vectores no coincide con el de textos, es un error.

## Prefijos

Los dos modelos recomiendan el mismo formato, así que hay una sola función:

| Tipo | Texto que se envía |
|---|---|
| Pregunta | `task: search result \| query: {content}` |
| Pregunta sobre código | `task: code retrieval \| query: {content}` |
| Documento | `title: {title} \| text: {content}`, con `none` si no hay título |

Fuentes: [ficha de EmbeddingGemma 2](https://ai.google.dev/gemma/docs/embeddinggemma/model_card_2) y [guía de embeddings de Gemini](https://ai.google.dev/gemini-api/docs/embeddings).

## EmbeddingGemma 2 con Ollama

- `POST /api/embed` con `net/http`; `http://localhost:11434` por defecto y `OLLAMA_HOST` para cambiarlo.
- Modelo: `embeddinggemma-2:270m-q8_0-text`, 304 MB. Etiqueta completa, para que el resultado se pueda repetir.
- `truncate: false`: un texto demasiado largo tiene que dar error, no recortarse en silencio.
- Salida nativa de 768 dimensiones.
- **Precisión:** la ficha avisa de que en float16 el modelo da NaN o vectores degradados sin error. Por eso se comprueba cada vector y no se usan variantes fp16.
- La versión de Ollama y el identificador del modelo se guardan en los resultados.

## Gemini Embedding 2

- `google.golang.org/genai`, modelo `gemini-embedding-2`, con `GEMINI_API_KEY`.
- **Trampa:** varias partes en un mismo contenido dan un solo vector agregado. Cada texto va en su propio `Content`. Un test con servidor falso comprueba que N textos dan N vectores.
- `task_type` no funciona con este modelo: la tarea va en el prefijo.
- Se piden 3.072 dimensiones una sola vez y se recortan en local. En la medición real, una petición de control a 768 comprueba que coincide con el recorte local.
- Un reintento con espera si la API responde 429 o 5xx. Después, error.

## Dependencias

Go estándar y `google.golang.org/genai`. Ninguna más directa.

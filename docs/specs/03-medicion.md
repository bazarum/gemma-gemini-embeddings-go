---
type: spec
title: Datos y medición
description: Colección, preguntas, métricas, experimento cruzado y cómo leer los resultados.
status: draft
---

# 03. Datos y medición

## Colección

72 textos de entre 80 y 400 palabras, o una función completa si es código:

| Grupo | Textos | Origen |
|---|---|---|
| `es` | 24 | Fragmentos en español de artículos ya publicados por el autor |
| `en` | 24 | Fragmentos en inglés de otros artículos suyos ya publicados |
| `go` | 24 | Funciones de repos públicos del autor |

- Los originales están en `testdata/sources/`. Cada texto se copia literal de uno de ellos: párrafos seguidos, sin retocar, o una función completa con su comentario. Un test comprueba que aparece tal cual en su fichero.
- No se descarga nada más ni se escribe ningún texto nuevo para la colección.
- Un fragmento en inglés no puede ser la traducción de uno en español: habría dos respuestas correctas.
- Nada de vaults privados, prompts de clientes ni código sin publicar.
- Cada línea: `id`, `group`, `title`, `text`, `file` (ruta dentro de `testdata/sources/`) y `source` (la URL que figura en ese fichero). El título es el del apartado o el nombre de la función.

## Preguntas

60, con una sola respuesta correcta cada una:

| Grupo | Preguntas | Qué mide |
|---|---|---|
| `es-es` | 15 | Buscar en español |
| `en-en` | 15 | Buscar en inglés |
| `es-en` | 15 | Preguntar en español por un texto en inglés |
| `code` | 15 | Encontrar una función a partir de lo que hace (8 en español y 7 en inglés) |

- En cada grupo, 7 usan palabras del texto y las demás lo dicen de otra forma. El campo `style` lo indica: `literal` o `paraphrase`.
- Se escriben y se congelan en un commit **antes** de ejecutar ningún modelo. El autor revisa que cada una tenga una sola respuesta.

## Qué se compara

| Buscador | Dimensiones |
|---|---|
| BM25 | no aplica |
| EmbeddingGemma 2 | 768, 512, 256, 128 |
| Gemini Embedding 2 | 3.072, 1.536, 768, 256, 128 |

**Métricas:** acierto en el primer resultado, acierto entre los 5 primeros y MRR@10, en total, por grupo y por `style`. Siempre con el número de aciertos, no solo el porcentaje.

**Latencia:** 60 preguntas de una en una, tras una de calentamiento y sin caché. Mediana y p95, con el equipo, la red y la versión de Ollama. En Gemini incluye el viaje por la red: es lo que nota el usuario, no la velocidad del modelo.

**Coste:** se calcula con los tokens medidos y el precio oficial de ese día. El 26-12-2026 el texto cuesta 0,20 $ por millón de tokens de entrada. En local no hay coste por llamada, pero sí equipo y mantenimiento.

**Tamaño:** bytes por vector en float32, calculados.

## Experimento cruzado

El informe técnico explica que EmbeddingGemma 2 se entrenó para que su espacio quedara alineado con el de Gemini Embedding 2, recortado. Si la alineación aguanta, se podría indexar con uno y preguntar con el otro.

| | Pregunta con Gemma | Pregunta con Gemini |
|---|---|---|
| **Índice con Gemma** | normal | cruzado |
| **Índice con Gemini** | cruzado | normal |

Todo a 768 dimensiones. Google no documenta este uso ni lo garantiza: es una pregunta, no una recomendación.

Regla fijada antes de medir: se dirá que «funciona en esta colección» si el acierto entre los 5 primeros en cada cruce queda a 3 preguntas o menos del peor de los dos modelos por separado. En cualquier otro caso, «no lo hagas: reindexa».

## Cómo leer los resultados

- Con 60 preguntas, cada una vale 1,7 puntos. Por grupo, 6,7. Son una orientación, no un benchmark.
- Para comparar dos buscadores se cuentan las preguntas que solo acierta uno y las que solo acierta el otro. Si la diferencia es de 5 o menos, se escribe «empate en esta muestra».
- Los textos son del autor y las preguntas las propone una IA y las revisa él. Se dice en el artículo.
- Se compara la versión q8 de EmbeddingGemma 2, no la de precisión completa.
- Las cifras de los benchmarks de Google no se mezclan con estas. Las tablas MTEB de cada ficha tampoco se comparan entre sí si no son de la misma versión y tarea.

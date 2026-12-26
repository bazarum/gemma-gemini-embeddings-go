---
name: embed-contrato-y-prefijos
description: "Consultar antes de construir internal/embed o sus pruebas: contrato fijo (Kind, Text, Embedder) y tabla única de prefijos con los literales exactos de docs/specs/02-arquitectura.md."
metadata:
  tipo: interfaz
  marcas:
    - {id: 5a5115934f6f, tipo: mencion, loop: 0, fecha: 2026-12-26T10:46:36.17981Z, objetivo: build-the-embeddings-search-example-buil, tarea: stream-1/10}
  ultima_marca: 2026-12-26T10:46:36.17981Z
  ultimo_uso_loop: 0
---

# internal/embed: contrato y prefijos

Primera implementación del contrato `Embedder` de esta nota: el embedder falso
determinista `Fake`, en
[embed-falso-determinista.md](embed-falso-determinista.md).

Investigación registrada según la tarea «Prefijos literalmente según spec 02».
Fuente de verdad: [02-arquitectura.md](../../docs/specs/02-arquitectura.md), secciones «Contrato» y «Prefijos».

## Pregunta investigada

¿Cómo debe llamarse y firmar el contrato de `internal/embed`, y qué formato de prefijo usa cada `Kind`, según `docs/specs/02-arquitectura.md`?

Ambigüedad detectada, declarada como pregunta citando la spec 02:

- La tabla de «Prefijos» de `docs/specs/02-arquitectura.md` escribe el campo entre llaves en inglés: `task: search result | query: {content}`, `task: code retrieval | query: {content}` y `title: {title} | text: {content}`. ¿Debe escribirse el literal `{content}` o su equivalente en español `{contenido}`, dado que el resto de la spec y del corpus son en español? La spec no fija `{contenido}` en ningún punto.
- ¿Qué literal exacto se envía cuando un documento no tiene título? La spec 02 dice en «Prefijos»: «con `none` si no hay título», pero no escribe el prefijo completo resuelto.

## Conclusión

Resolución leyendo la spec 02 al pie de la letra: el literal es `{content}` tal como lo escribe la tabla de «Prefijos»; no se sustituye por `{contenido}`, porque la spec no lo contiene. El prefijo sin título se resuelve sustituyendo `{title}` por `none`, tal como fija la nota «con `none` si no hay título».

### Firmas del contrato (fijadas por la spec 02, sección «Contrato»)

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

- `Kind` tiene exactamente tres constantes: `Query`, `CodeQuery`, `Document`.
- `Text` tiene los campos `ID`, `Title`, `Body` y `Kind`.
- `Embedder` es la interfaz con `Name() string` y `Embed(ctx context.Context, texts []Text) ([][]float32, error)`.
- La spec 02 fija además: «Devuelve un vector por texto, en el mismo orden y sin recortar. Si el número de vectores no coincide con el de textos, es un error.»

### Tabla única de prefijos (literales exactos de la spec 02, sección «Prefijos»)

Los dos modelos recomiendan el mismo formato, así que hay una sola función que construye los prefijos.

| Tipo (`Kind`) | Texto que se envía (literal exacto) |
|---|---|
| Pregunta (`Query`) | `task: search result | query: {content}` |
| Pregunta sobre código (`CodeQuery`) | `task: code retrieval | query: {content}` |
| Documento (`Document`) | `title: {title} | text: {content}`, con `none` si no hay título |

Cuando un `Document` no tiene título, el literal enviado es `title: none | text: {content}`. No se inventa ningún prefijo distinto (jamás un suelto `text: {content}` ni ninguna variante).

Ejemplos resueltos solo con los literales de la spec 02:

- Para un `Query` con contenido «¿cómo se instala Go?» el texto enviado es `task: search result | query: ¿cómo se instala Go?`.
- Para un `CodeQuery` con contenido «cómo leer un fichero en Go» el texto enviado es `task: code retrieval | query: cómo leer un fichero en Go`.
- Para un `Document` con título «Guía de Go» el texto enviado es `title: Guía de Go | text: {content}`.
- Para un `Document` sin título el texto enviado es `title: none | text: {content}`.

Sin dependencias directas nuevas: solo el estándar y `google.golang.org/genai`, como fija la spec 02.

## Tareas que la consumen

- Construcción del esqueleto compilable de `internal/embed` (contrato `Kind`, `Text`, `Embedder` y la función única de prefijos con los literales de esta entrada).
- Unit test de la tabla de prefijos, que comprueba cada `Kind` contra los literales de esta entrada.

Ambas tareas comprobarán con `grep -n` las tres secciones fijas de este documento por su nombre exacto: `## Pregunta investigada`, `## Conclusión` y `## Tareas que la consumen`.
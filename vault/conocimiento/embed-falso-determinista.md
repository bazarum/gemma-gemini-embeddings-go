---
name: embed-falso-determinista
description: "Consultar antes de construir o probar internal/eval con el embedder falso, o de necesitar un embedder determinista sin red: Fake en internal/embed/fake.go (SHA-256 sobre el cuerpo, fakeDim = 32, norma 1) y sus invariantes de test."
metadata:
  # tipo permitido: spec|decision|metodologia|pitfall|referencia|workflow|interfaz|pantalla|evidencia|historia
  tipo: interfaz
  marcas:
    - {id: 709a981c9162, tipo: mencion, loop: 0, fecha: 2026-12-26T10:47:07.79958Z, objetivo: build-the-embeddings-search-example-buil, tarea: stream-1/10}
    - {id: b3888c20d010, tipo: mencion, loop: 0, fecha: 2026-12-26T10:47:18.285826Z, objetivo: build-the-embeddings-search-example-buil, tarea: "10"}
  ultima_marca: 2026-12-26T10:47:18.285826Z
  ultimo_uso_loop: 0
---

# Embedder falso determinista: Fake

Primera implementación del contrato `Embedder` fijado en
[embed-contrato-y-prefijos.md](embed-contrato-y-prefijos.md), construida por la
tarea «10. Falso embedder para medición y pruebas» (`stream-1/10`). Sirve a
`internal/eval` y al resto de la suite como embedder de prueba: sin azar, sin
red, sin Ollama y sin credenciales, cumpliendo la regla de `docs/specs/01-objetivo.md`
de que `go test ./...` no usa la red ni credenciales.

## Qué es

`Fake` en `internal/embed/fake.go` (commit eb8e44c):

- Estructura vacía con comprobación en tiempo de compilación del contrato:
  `var _ Embedder = Fake{}` contra las firmas de `internal/embed/embedder.go`.
- `Name()` devuelve la constante `"fake"` (`fakeName`).
- `Embed` produce un vector por texto a partir de un SHA-256 (`crypto/sha256`)
  sobre el cuerpo (`Body`) del texto: cada componente mapea dos bytes del hash
  a un float en `[0.5, 1.5)`, siempre positivo, nunca cero.
- Dimensión fija y pequeña en una constante del fichero: `fakeDim = 32`.
- El vector se normaliza a norma 1 (sin ceros ni NaN) al final de su
  construcción.
- Si el número de vectores no coincide con el de textos, `Embed` devuelve error
  (`errFakeCountMismatch`), según la invariante de la spec 02 que fija
  [embed-contrato-y-prefijos.md](embed-contrato-y-prefijos.md).
- Imports solo de la biblioteca estándar (`context`, `crypto/sha256`, `math`):
  no importa `net/http` ni `google.golang.org/genai`, y no usa `math/rand` ni
  semilla aleatoria; el mismo texto devuelve siempre el mismo vector.

## Invariantes de test

`internal/embed/fake_test.go` (commit 6243ae1) fija los invariantes que
cualquier embedder falso de este repo debe mantener:

- N textos dan N vectores en el mismo orden: cada vector coincide con el que
  produce el embedder al procesar su texto aislado
  (`TestFakeEmbedOneVectorPerTextInOrder`).
- Determinismo bit a bit: dos llamadas con la misma entrada dan vectores
  idénticos (`TestFakeEmbedDeterministic`).
- Cero textos dan cero vectores sin error, tanto `nil` como slice vacío
  (`TestFakeEmbedNoTextsNoVectors`).
- Dimensión constante `fakeDim`, vectores normalizados a norma 1 (tolerancia
  1e-6) sin ceros ni NaN (`TestFakeEmbedConstantDimension`,
  `TestFakeEmbedNormalizedWithoutZerosOrNaN`), y `Name()` devuelve la cadena
  constante (`TestFakeName`).

## Consultar cuando

- Se construya `internal/eval` o cualquier consumidor que necesite un embedder
  sin modelos reales.
- Se añada un nuevo embedder falso o se cambie `Fake`: los invariantes de
  `fake_test.go` son el contrato de prueba.
- Se necesite reproducir mediciones sin azar ni red.
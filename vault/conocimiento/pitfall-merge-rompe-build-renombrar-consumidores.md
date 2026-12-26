---
name: pitfall-merge-rompe-build-renombrar-consumidores
description: "Consultar tras fusionar ramas (merge automático) o antes de dar por buena una fusión sin verificar: un merge puede dejar el árbol sin compilar cuando una rama renombra un símbolo y la otra conserva los consumidores; incluye la regla de verificación y el ejemplo real con el rename prefix → TextString."
metadata:
  # tipo permitido: spec|decision|metodologia|pitfall|referencia|workflow|interfaz|pantalla|evidencia|historia
  tipo: pitfall
  marcas:
    - {id: e2e8114cdebe, tipo: mencion, loop: 0, fecha: 2026-12-26T10:58:54.446066Z, objetivo: build-the-embeddings-search-example-buil, tarea: "11"}
  ultima_marca: 2026-12-26T10:58:54.446066Z
  ultimo_uso_loop: 0
---

# Un merge automático puede romper el build por rename de símbolos

Registrado por la tarea `11` del objetivo `build-the-embeddings-search-example-buil` (alta de Ralph a partir de la review de la tarea).

## El hallazgo

Un merge automático de ramas puede dejar el árbol del repositorio sin compilar
cuando una rama **renombra un símbolo** y la otra rama **conserva los
consumidores** del nombre viejo. Git fusiona el texto sin problemas (no hay
conflicto: los dos lados tocaron ficheros distintos), pero el resultado
semántico ya no existe: los consumidores rotos no solo son código, también
**comentarios** que referencian el nombre viejo y **tests rancios** que aún
prueban el comportamiento anterior.

## Evidencia real (no circular)

En el objetivo `build-the-embeddings-search-example-buil`, el merge `3907508`
dejó el árbol sin compilar:

- `git show 3907508:internal/embed/gemini.go` — la línea 198 (`textWithPrefix`)
  todavía llamaba `return prefix(t) + t.Body`.
- `git show 3907508:internal/embed/prefix.go` — pero el rename ya estaba:
  `func TextString(t Text) string`.

Resultado: `go build ./...`, `go vet ./...` y `go test ./...` fallaban, y el
rojo era preexistente a la subtarea de implementación (el bloqueador lo
detectó la subtarea de validación contra el estado actual del repo, antes de
escribir código nuevo). Los comentarios rancios de `gemini_test.go` que aún
referenciaban `prefix` acompañaban al código roto.

Arreglo aplicado en la subtarea de implementación de la tarea `11`:

- `git show 6585b68:internal/embed/gemini.go` — `return TextString(t)`, con
  los comentarios y tests actualizados al nombre nuevo.

## La regla

Tras cada fusión, ejecutar las tres verificaciones del repo y tratar el rojo
preexistente como **primer bloqueador**, a arreglar antes de cualquier
subtarea de implementación:

```bash
go build ./...
go vet ./...
go test ./...
```

Si el árbol ya está rojo al entrar a una subtarea, no construir encima:
arreglar primero el rename roto (código, comentarios y tests), confirmar las
tres verificaciones en verde, y después continuar.

## Límite de alcance

Este pitfall se registra a partir de **un solo evento observable** en los logs
de este plan (iteraciones 1–2 de `.ralph/logs/plan-stream-1/`). No se afirma
que sea un patrón recurrente; si se observa una segunda ocurrencia, ampliar
esta nota entonces con esa evidencia.

## Referencias

- Par objetivo/tarea real: objetivo `build-the-embeddings-search-example-buil`,
  tarea `11`.
- Commits citados: `3907508` (merge que rompió el árbol), `6585b68` (arreglo).
- Verificación completa del repo: `AGENTS.md`, sección «Commands».
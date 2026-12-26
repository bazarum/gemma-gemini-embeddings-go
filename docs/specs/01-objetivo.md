---
type: spec
title: Objetivo del repo de ejemplo
description: Qué hace el repo, alcance, tareas y criterios de aceptación.
status: draft
---

# 01. Un buscador por significado con dos modelos

Un programa de terminal en Go que busca en una colección pequeña con EmbeddingGemma 2 (local, con Ollama) o con Gemini Embedding 2 (API de Gemini), y que mide los dos con las mismas preguntas.

```text
$ go run . search -model gemma "how do I stop an agent from merging on its own?"
1. 0.71  en-014  A gate between the agent and main
2. 0.58  go-007  func Evaluate(...)
3. 0.49  en-003  Three outcomes, not two

$ go run . bench
wrote results/results.json and results/summary.md
```

Los números y los títulos son ilustrativos.

## Alcance

Dentro: dos modelos, búsqueda exacta por similitud del coseno, una búsqueda por palabras (BM25) como referencia, colección y preguntas en `testdata/`, medición, tests sin red y README.

Fuera: servidor o API, base de datos vectorial, índice aproximado, troceado automático de documentos, RAG o generación de respuestas, imágenes, audio, vídeo, ajuste fino, despliegue, interfaz web y ficheros de configuración.

Ante la duda, la opción más corta que cumpla los criterios de aceptación.

## Reglas de trabajo

- Código, comentarios, errores, README y commits en inglés.
- `go test ./...` no usa la red, ni Ollama, ni credenciales.
- Ninguna tarea de construcción llama a los modelos reales ni descarga pesos: la medición la autoriza el autor al final.
- `GEMINI_API_KEY` no aparece en el repo, en la salida ni en los errores.
- Si una API no se comporta como dice la spec, se para y se informa.

## Tareas

Cada una termina con `go build ./...`, `go vet ./...` y `go test ./...` en verde y un commit.

1. **Vectores y búsqueda.** Módulo, `internal/vector` (normalizar, recortar, coseno, los k mejores) e `internal/bm25`.
2. **Modelos.** `internal/embed`: contrato, prefijos, cliente de Ollama, cliente de Gemini y modelo falso.
3. **Datos.** `testdata/corpus.jsonl` y `testdata/queries.jsonl`, con un test que comprueba las reglas de [03](03-medicion.md).
4. **Medición.** `internal/eval` con las métricas, la caché de vectores y el informe.
5. **Terminal y README.** `search` y `bench` en `main.go`, y cómo ejecutarlo desde cero.

La 2 y la 3 dependen de la 1; la 4, de la 2 y la 3; la 5, de la 4.

## Criterios de aceptación

- [ ] A1. Con el modelo falso, `search` devuelve los resultados ordenados y con su identificador.
- [ ] A2. Un vector recortado se vuelve a normalizar; un test falla si se quita ese paso.
- [ ] A3. Comparar vectores de distinto tamaño da error, nunca un resultado.
- [ ] A4. Un vector vacío, con ceros o con NaN da error con el identificador del texto.
- [ ] A5. Los tests comprueban el texto exacto que recibe cada modelo, prefijo incluido.
- [ ] A6. Sin `GEMINI_API_KEY`, `-model gemini` termina con un mensaje claro y código distinto de 0. `-model gemma` funciona sin clave.
- [ ] A7. Si Ollama no responde o falta el modelo, el error dice qué orden ejecutar.
- [ ] A8. Repetir `bench` con la caché completa no vuelve a pedir ningún vector para calcular aciertos.
- [ ] A9. Las métricas coinciden con un ejemplo calculado a mano en los tests.
- [ ] A10. El README permite llegar al primer resultado con Gemma a alguien que no conoce el repo.
- [ ] A11. El autor ejecuta `bench` con los modelos reales y guarda `results/`. No bloquea la construcción.

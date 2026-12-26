---
name: contar-numeros-b1-b5
description: "Read before fixing any number in criteria B1-B5: real counts of testdata/ (corpus, queries, styles, answer_ids, sources), worked out with observable commands on the frozen files."
metadata:
  tipo: evidencia
  marcas:
    - {id: e7b9da814c14, tipo: mencion, loop: 0, fecha: 2026-12-26T12:42:27.759047Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "01"}
  ultima_marca: 2026-12-26T12:42:27.759047Z
  ultimo_uso_loop: 0
---

# Números de B1 y B5 contados sobre el material real

## Pregunta investigada

¿Qué contiene realmente `testdata/` en la rama —tamaño del corpus, grupos y estilos de las preguntas, respuestas únicas y fuentes— para poder fijar números concretos en los criterios B1-B5 de [04-local-collection.md](../../docs/specs/04-local-collection.md) sin heredar cifras de otro sitio?

Método: [method-count-material-first.md](method-count-material-first.md) — contar el material antes de fijar cantidades. Decisión: [decision-recheck-numbers-before-fixing.md](decision-recheck-numbers-before-fixing.md).

## Conclusión

Conteos directos sobre los ficheros reales en la rama (commit base `f13badc`), todos reproducibles con los comandos de abajo:

### Corpus (`testdata/corpus.jsonl`)

- **72 textos** en total: `wc -l testdata/corpus.jsonl` → 72.
- Por grupo: **es: 24, en: 24, go: 24**.
- 19 fuentes distintas (`source`): 4 substack/es, 4 substack/en, 11 GitHub (6 de `adk-go-decision-gate`, 5 de `gemini-decision2-goland-evaluator`).

### Preguntas (`testdata/queries.jsonl`)

- **60 preguntas** en total: `wc -l testdata/queries.jsonl` → 60.
- Por grupo: **es-es: 15, en-en: 15, es-en: 15, code: 15** (15 por grupo, 4 grupos).
- Por estilo: **literal: 28, paraphrase: 32**.
- Por kind: `query: 45, code_query: 15`.
- **46 answer_ids distintos en 60 preguntas** (varias preguntas comparten respuesta); todos los `answer_id` existen como `id` en el corpus.

### Fuentes (`testdata/sources/`)

- `es/`: **4** ficheros `.md` + `README.md` en la raíz de `sources/`.
- `en/`: **4** ficheros `.md`.
- `go/`: **14** ficheros `.txt` (6 en `adk-go-decision-gate`, 8 en `gemini-decision2-goland-evaluator`), en 2 repositorios.
- Total: 22 ficheros de fuente + 1 README.

### Versiones del entorno detectadas en la rama

- Go: **go1.26.5 darwin/arm64** (`go version`).
- Dependencia directa: **google.golang.org/genai v1.85.0** (`go.mod:19`).

### Comandos observables

```bash
wc -l testdata/corpus.jsonl testdata/queries.jsonl   # 72, 60
python3 - <<'EOF'
import json, collections
c=[json.loads(l) for l in open('testdata/corpus.jsonl')]
q=[json.loads(l) for l in open('testdata/queries.jsonl')]
print(len(c), collections.Counter(x['group'] for x in c))          # 72 {es:24,en:24,go:24}
print(len(q), collections.Counter(x['group'] for x in q))          # 60 {es-es:15,en-en:15,es-en:15,code:15}
print(collections.Counter(x['style'] for x in q))                  # {literal:28, paraphrase:32}
print(len({x['answer_id'] for x in q}))                            # 46
print(len({x['source'] for x in c}))                               # 19
EOF
for d in testdata/sources/*/; do echo "$d: $(find $d -type f | wc -l)"; done  # es:4 en:4 go:14
go version                                                          # go1.26.5 darwin/arm64
```

Con estos números, los criterios B1-B5 pueden fijar cantidades concretas (72 textos, 60 preguntas, 15 por grupo, 28 literal + 32 paraphrase, 46 respuestas únicas, 19 fuentes).

## Tareas que la consumen

- Criterios B1-B5 de `docs/specs/04-local-collection.md` y su implementación de `bench` (fase 2): todo número que se fije ahí debe salir de este conteo, no de cifras heredadas.
- [eval-metrics-and-thresholds.md](eval-metrics-and-thresholds.md) — umbrales que se revisan contra estas cantidades.
- Índice del área: [medicion/index.md](../medicion/index.md).
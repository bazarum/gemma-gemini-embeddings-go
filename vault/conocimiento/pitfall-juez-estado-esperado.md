---
name: pitfall-juez-estado-esperado
description: "Read when writing or reviewing a [juez] checkpoint command: the command must model the state the task expects (red with selectors in test tasks, full green in implementation)."
metadata:
  tipo: pitfall
  marcas:
    - {id: 3f5dcc627749, tipo: mencion, loop: 0, fecha: 2026-12-26T12:57:43.590703Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "03"}
  ultima_marca: 2026-12-26T12:57:43.590703Z
  ultimo_uso_loop: 0
---

# The juez checkpoint command must model the expected state of the task

The `[juez]` verification command assumes a state; write it so it models the
state the task leaves on purpose, not an "always green" assumption.

## What happened

While planning the test task `stream-1/02` (`plan/write-the-bench-code-finish-bench-as-des/stream-1/02.md:59`,
enmienda 87-u), the validator rejected two versions of the same recurring
pattern:

1. A `[juez]` with `go test ./...` without `-run` in a task of type test whose
   expected outcome is red.
2. A `[juez regresión]` that demanded the full suite green even though the
   tests are born red in that task.

## The rule

- **Test tasks (red expected)**: the `[juez]` verifies the red with selectors,
  for example `go test ./internal/embed/ -run TestBatching -count=1`, which
  must exit non-zero because of the not-yet-implemented behavior. The
  regression checkpoint excludes the package that hosts the red tests (in 02,
  `./internal/eval`) and verifies the rest in green.
- **Implementation tasks**: the full suite green is the correct expectation,
  and `go build ./...`, `go vet ./...` and `go test ./...` all green is the
  checkpoint. This is how task 03 was verified, and it was right.

When the task type says the suite should be red, any checkpoint that demands
green there is false verification and gets rejected.

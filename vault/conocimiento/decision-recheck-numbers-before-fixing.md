---
name: decision-recheck-numbers-before-fixing
description: "Read before writing a number, a count or an equality into an acceptance criterion: work it out again from the spec and check that all the conditions can hold at once."
metadata:
  lecturas: 1
  ultima_lectura: 2026-12-26T12:39:54.383881Z
  tipo: decision
  marcas:
    - {id: 1fb563aa3712, tipo: mencion, loop: 0, fecha: 2026-12-26T10:51:14.553209Z, objetivo: build-the-embeddings-search-example-buil, tarea: "07"}
    - {id: f69aec95f088, tipo: mencion, loop: 0, fecha: 2026-12-26T10:58:16.333546Z, objetivo: build-the-embeddings-search-example-buil, tarea: "09"}
  ultima_marca: 2026-12-26T10:58:16.333546Z
  ultimo_uso_loop: 0
---

# Work numbers out again before fixing them in a criterion

1. **Against the spec.** "7 per group use words from the text", with 4 groups, is 28 in total.
2. **Against the criterion itself.** "7 `literal` per group" and "42 in total" cannot both be true.
3. **All conditions together.** If they cannot hold at once, no result can pass its own review.

## What happened here

- One criterion asked for unique question ids and also for `id == answer_id == group_id`, while several questions could share an answer. Both cannot hold. `answer_id` and `group_id` are now pointers to a text in `testdata/corpus.jsonl` and may repeat.
- One criterion said "7 per group (42 in total)". The data has 28, which is what spec 03 asks for.
- Two tasks declared the same files as their own output, and an implementation task depended on tests from a later phase. A file has one owner, and a task never depends on a later one.

Related: [method-data-rules-as-tests.md](method-data-rules-as-tests.md) and [method-count-material-first.md](method-count-material-first.md).

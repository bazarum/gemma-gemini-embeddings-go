---
type: spec
title: Measuring with your own collection
description: Option to run the measurement with a local folder that is not in the repo.
status: draft
---

# 04. Measuring with your own collection

Second phase, together with [05](05-benchmark.md).

```text
go run . bench -data ~/my-collection -out ~/my-collection/results
```

- `-data`: folder with `corpus.jsonl` and `queries.jsonl`. `testdata` by default.
- `-out`: output folder. `results` by default. If `-data` is changed and `-out` is missing, it ends with an error, so a private result does not end up in the repo.
- The vector cache goes inside `-out`.
- Groups are read from the data. The count rules in [03](03-measurement.md) only apply to `testdata/`.

## Long texts

- A line in `corpus.jsonl` can have `doc`, the identifier of the complete document. Several chunks share a `doc`, and `answer_id` points to it. Without `doc`, the document is the line itself.
- A document takes the rank of its best chunk and counts only once. This applies to BM25 and to both models.
- The program does not chunk: it receives the chunks ready-made.

## Privacy

- The report has question identifiers and figures. Never texts, titles, file names or questions.
- With `-data`, `bench` warns before sending anything to Gemini: how many texts and to which service. It only continues with `-allow-cloud`. Without that option it measures BM25 and Gemma, and says that Gemini was skipped.

## Acceptance criteria

- [ ] B1. With a temporary folder and the fake model, `bench -data -out` writes the report outside the repo.
- [ ] B2. `-data` without `-out` is an error and writes nothing.
- [ ] B3. A document with three chunks appears only once, at the rank of the best one.
- [ ] B4. A test looks for a sample text, title and question in the output and does not find them.
- [ ] B5. Without `-allow-cloud`, the Gemini client receives no calls.

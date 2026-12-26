---
name: allow-cloud-consentimiento-previo
description: "Read before touching -allow-cloud or the warning in bench.go: with the texts of another folder, no Gemini client exists without that option (B5, spec 04)."
metadata:
  tipo: decision
---

# No Gemini client without `-allow-cloud`

- It only applies to `-data` with a folder other than `testdata/`. The texts in `testdata/` are public, so the default run measures both models.
- `runBench` prints how many texts would go to the Gemini API and, without the option, removes `gemini` from the list **before** building any model. The key is not even checked.
- BM25 and Gemma are still measured, and the report opens with a note saying that Gemini was skipped.

Test: `TestBenchOwnCollection` counts the texts a fake Gemini server receives. Rule: [spec 04](../../docs/specs/04-local-collection.md), "Privacy".

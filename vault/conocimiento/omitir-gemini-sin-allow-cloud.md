---
name: omitir-gemini-sin-allow-cloud
description: "Read before changing how bench reads GEMINI_API_KEY or skips Gemini: the key never appears in output or errors, and a missing key fails before any request."
metadata:
  tipo: decision
  marcas:
    - {id: 36d0971cf837, tipo: mencion, loop: 0, fecha: 2026-12-26T14:02:09.972461Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "09"}
  ultima_marca: 2026-12-26T14:02:09.972461Z
  ultimo_uso_loop: 0
---

# Skipping Gemini and handling its key

- When Gemini is skipped, see [the consent rule](allow-cloud-consentimiento-previo.md).
- When it is needed and `GEMINI_API_KEY` is missing, `newModel` returns an error before any request, and nothing is written.
- Errors of the library go through `sanitizeGeminiErr`: only the status and the code are kept, never the key.

Tests: `TestBenchMissingKey` and `TestEmbedEnvKeyNotInErrors`.

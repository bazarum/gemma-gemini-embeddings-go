---
name: bench-readme-repetir-medicion
description: "Read before repeating the real measurement or editing the bench sections of the README: the steps, and what the second run must give."
metadata:
  tipo: workflow
---

# Repeating the measurement

The steps are in [spec 06](../../docs/specs/06-real-measurement.md) and in the README, "Repeating the measurement". Only the author runs them.

- The second run asks for no vectors and gives the same ranks. The control request to Gemini always runs and does not count.
- With every vector in the cache, the report shows no cost: this run used no tokens. The cost of the first run is the real one.
- Tests that run `bench` move to a temporary folder first. In the root of the repo they would find the real `.cache/` and never reach the fake server.

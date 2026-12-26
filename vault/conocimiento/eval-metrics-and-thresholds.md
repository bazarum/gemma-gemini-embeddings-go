---
name: eval-metrics-and-thresholds
description: "Read when checking the metrics, the comparison between searches or the crossover rule: expected values and exact thresholds from spec 03."
metadata:
  tipo: metodologia
  marcas:
    - {id: 4b2b3c413688, tipo: mencion, loop: 0, fecha: 2026-12-26T13:31:35.765004Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "11"}
    - {id: f251fd82c618, tipo: mencion, loop: 0, fecha: 2026-12-26T13:26:27.087129Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "04"}
  ultima_marca: 2026-12-26T13:31:35.765004Z
  ultimo_uso_loop: 0
---

# Metrics, ties and the crossover rule

Source of truth: [spec 03](../../docs/specs/03-measurement.md).

## Example worked out by hand (A9)

If the right answer is in position 2: hit in the first result = 0, hit in the top 5 = 1, MRR@10 = 1/2. The hand calculation rules, and the code has to match it. Always report the number of hits, in total, per group and per `style`.

## Thresholds

| Check | Threshold |
|---|---|
| Tie between two searches | the questions only one gets right differ by 5 or less: "tie on this sample" |
| A cross works on this collection | its top 5 hits are within 3 questions of the **worse** model on its own |

Both limits are included, and both were set before measuring. In code they are `compare` and `judgeCross`, and the tests must call those functions rather than a copy of the rule. A cross is judged with the hits of the crossed search. Passing the hits of the two models on their own compiles and always gives a good verdict.

## Reporting rule (task 04)

The MRR@10 reported by a search is the **mean** over the questions, not the sum, and hits are always shown as `n/total`.

Test: `TestHandExample`. Rule: [spec 05](../../docs/specs/05-benchmark.md), "Metrics and report".

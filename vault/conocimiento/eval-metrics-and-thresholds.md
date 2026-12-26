---
name: eval-metrics-and-thresholds
description: "Read when checking the metrics, the comparison between searches or the crossover rule: expected values and exact thresholds from spec 03."
metadata:
  tipo: metodologia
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

Both limits are included, and both were set before measuring. In code they are `CompareSearchers` and `CrossoverWorks`, and the tests must call those functions rather than a copy of the rule.

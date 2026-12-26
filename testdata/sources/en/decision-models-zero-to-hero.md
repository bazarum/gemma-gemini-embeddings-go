---
title: "From Zero to Hero in AI Decision Models: Stop Using LLMs to Decide the Obvious"
url: https://juantomasgarcia.substack.com/p/decision-models-zero-to-hero
published: 2026-12-19
---

💡 In 30 seconds: A Decision Model does not generate text token by token. It takes a context and a closed set of typed questions (Choice, Score, Noul), runs a single forward pass, and returns structured answers with calibrated probabilities. Zero output tokens, tens of milliseconds, and clean escalation to LLMs when the model is unsure.

## 1. The Problem: Classification Wearing a Chat Costume

Look at the AI traffic of almost any production app and a pattern jumps out: most LLM calls are not writing essays, refactoring complex modules, or synthesizing research. They are closed-ended judgments:

Which team should handle this support ticket?

Is this prompt trying to bypass a safety rule?

How urgent is this issue on a scale from 1 to 5?

Using a generative model for this is classification wearing a chat costume. It forces the model to project over its entire vocabulary at every step, generate text sequentially (even in JSON mode), and hand your code a string that still has to be parsed.

The real mindset shift is moving from “Which LLM should I use?” to “What kind of intelligence does this decision point actually need?”

## 2. Origin Story: From DMN Tables to the Jevons Paradox

Isolating decisions from process logic is not a new idea. In process engineering, standards like DMN (Decision Model and Notation)—with version 1.6 formally adopted by the Object Management Group in September 2026—separate execution flows (BPMN) from business rules expressed as tables readable by both business and engineering teams.

DMN remains essential when inputs are structured and regulations demand rule-by-rule justification. But when the input is free text, a code diff, or an agent’s intermediate state, hand-written rules turn brittle.

In September 2026, TypeSafe AI popularized the neural counterpart with Jev, calling the category System One models after Daniel Kahneman’s Thinking, Fast and Slow:

System 1: fast, automatic, intuitive. Evaluates bounded options at a glance.

System 2: slow, deliberate, sequential. Reasons step by step and writes prose.

The name Jev honors William Stanley Jevons and the Jevons Paradox: making a resource dramatically cheaper increases total usage because it unlocks applications that were previously uneconomical. Within a few months of Jev’s launch, the space exploded with Google’s Gemini Decisions API (gemini-decision-1 and gemini-decision-2), OpenAI’s Decisions API, and open-weight models like Laya (421M, ModernBERT), AWS Strands Decider 2B, Kev-4B, Mammoth-1 (Base Labs), and Karpo-Decision-31B (built on Gemma 4 31B).

## 3. How They Work Under the Hood (Without Heavy Math)

A standard LLM ends with a vocabulary head: at each token, it scores tens of thousands of possible words and samples sequentially.

A Decision Model strips out the vocabulary head and replaces it with a decision or pointer head. It reads the context (state) and declared options in one forward pass, returning floating-point scores and calibrated probabilities directly.

## The Three Typed Primitives

Choice: One option from a closed list (up to 255 in Jev/Gemini) + probability per option. Practical Example: Route a ticket: billing / technical / shipping / other

Score: Expected value on an ordered scale + probability distribution per level. Practical Example: Regression risk: low / medium / high

Noul: Continuous probability between 0 and 1 for a yes/no proposition. Practical Example: “Does this change require splitting the task into smaller leaves?”

📌 One-pass batching advantage: APIs like Google Gemini Decisions let you ask up to 1,000 independent questions about the same input in a single call. The shared context is processed and billed only once.

## 4. DM vs. SLM vs. LLM: Real Differences and Hard Limits

Output Space

Decision Model (System 1): Closed and declared upfront

SLM (1B–15B): Entire vocabulary

LLM (Frontier / 100B+): Entire vocabulary

Execution Pattern

Decision Model (System 1): Single forward pass (output_tokens = 0)

SLM (1B–15B): Sequential token-by-token

LLM (Frontier / 100B+): Sequential + thinking

Typical Latency

Decision Model (System 1): Tens to ~250 ms

SLM (1B–15B): 20 to 250 ms (hardware-dependent)

LLM (Frontier / 100B+): 500 ms to several seconds

Cloud Billing

Decision Model (System 1): Input only (output is free)

SLM (1B–15B): Input + output (or local GPU cost)

LLM (Frontier / 100B+): Input + output + thinking tokens

Native Calibration

Decision Model (System 1): Probabilities built for thresholding

SLM (1B–15B): Requires extraction / logprobs

LLM (Frontier / 100B+): Uncalibrated in free text

Explainability

Decision Model (System 1): None (no prose, no rule citations)

SLM (1B–15B): Generates explanatory text

LLM (Frontier / 100B+): Generates prose + reasoning trace

## When NOT to Use a Decision Model

When you need writing, planning, or explanations: they emit no text and no reasoning trace.

When you need rule-by-rule auditability: in credit, insurance, or legal eligibility where every outcome must cite a specific policy rule, use DMN tables.

Arithmetic, counting, and multi-step math: in Li et al.’s 13-benchmark evaluation, Jev matched or beat frontier LLMs on knowledge benchmarks (MMLU-Redux, ARC-Challenge) but fell 17.7 points below the frontier median on MathQA. Keep math in deterministic code.

Fuzzy human-behavior prediction: in tests across 800 real scenarios, a decision model hit near-100% on support routing and 99.7% on prompt-injection detection, yet scored 46% predicting user pushback—worse than a coin flip.

## 5. Cost & Speed: Gemini Decision 2 vs. Gemini 4 vs. Gemma 4

Three distinct philosophies coexist in Google’s 2026 lineup. Looking only at sticker prices per million tokens can mislead if you ignore output tokens and mandatory reasoning.

Category

Gemini Decision 2: Cloud Decision Model (System 1)

Gemini 4: Frontier LLM with mandatory thinking

Gemma 4: Open-weight SLM / Mid (local or API)

Max Context

Gemini Decision 2: 262,144 tokens

Gemini 4: 1,000,000 tokens

Gemma 4: 128K (E2B/E4B) – 256K (12B/26B/31B)

Input / Output Price

Gemini Decision 2: $0.10/M input, output free (same price as v1)

Gemini 4: Hydrogen: $1.50 / $7.50; Carbon / Argon: $4.00 / $20.00 (from Dec 2026)

Gemma 4: Free on API free tier or self-hosted GPU (~$0.09 / $0.34 via external hosting for 31B)

Measured Latency

Gemini Decision 2: 120–170 ms (v1: 150–250 ms)

Gemini 4: Hydrogen: 2.84 s (GSM8K); Carbon: 7.34 s · Argon: 7.63 s

Gemma 4: 40–250 ms (E4B/26B-A4B) · 150–500 ms (31B p50); 95 ms on Karpo-Decision-31B

Watch Out For

Gemini Decision 2: Confidence calibration shifts between v1 and v2; recalibrate thresholds

Gemini 4: Thinking cannot be fully turned off: on Hydrogen it was 55% of the GSM8K bill

Gemma 4: Smaller context ceiling and no built-in Search grounding on API

⚠️ Key economic lesson: In an independent run of 1,319 GSM8K problems, Gemini 4 Hydrogen had the lowest per-token rate in the Gemini 4 lineup, yet cost the most per run ($5.02 vs. $3.46 for Argon) because it thought on every single problem and thinking tokens are billed as output.

## 6. Hybrid Architecture & Practical Lessons (MOTAAL / ralph / concilio)

The production-grade pattern is confidence-gated escalation (System 1 + System 2): let the decision model handle clear cases in milliseconds and escalate ambiguous ones to an LLM, a deterministic heuristic, or a human.

From real-world designs and experiments on the MOTAAL, ralph, and concilio agent architecture, three practical recommendations stand out:

## 1. Use Confidence Bands and Deterministic Fallbacks (ralph)

When deciding whether a plan leaf should be split (Noul) or sizing its effort (Choice), never rely on a razor-thin 0.5 cutoff. Add a confidence band (e.g., ±0.10 around the threshold):

Above the band → act on the model’s decision.

Inside the band or on any timeout/error → fall back cleanly to your local Go heuristic.

Isolation rule: keep the decision call in the host orchestrator, never inside the network-isolated task sandbox.

## 2. Separate “Judging” from “Generating” in Multi-Agent Councils (concilio)

When 12 specialist agents propose tasks in parallel, an LLM moderator can end up receiving ~230 KB prompts (up to 435 KB) just to spot and merge duplicates.

Don’t try to generate portfolios with a Decision Model—generation stays System 2.

Do use a Decision Model (Noul) to judge duplication after lexical blocking (avoiding O(n²) pairs). In replay tests, evaluating 69 pairs in parallel took ~1.7 s instead of 221 KB moderator prompts.

Respect cost asymmetry: merging two distinct tasks silently drops work (catastrophic), while missing one duplicate only costs an extra debate round. Tune for high precision (≥ 0.85) and keep the output advisory.

## 3. Compile Offline with DSPy SideQuestions, Enforce Immutable Contracts in Code

If a single direct question misorders edge cases, DSPy SideQuestions discovers a short list of auxiliary yes/no questions and a weighted linear combiner offline:

At runtime, the context is sent once with all questions (11 questions cost ~2× a single one and add ~7% latency).

Always benchmark against ReAnchor: if the model already ranks cases well and only needs cutoff calibration, ReAnchor is enough.

Strict contract governance: pin exact model names (never moving aliases like latest), bump contract_version on any wording change, embed the JSON contract in your binary (go:embed), and require G1–G4 rollout gates (plan-grouped splits, offline bootstrap gains, shadow mode with p95 < 300 ms, and production A/B checks) before enabling.

## 7. References

Sun, S. (2026). Deciding Without Generating: A Survey of Typed Decision Models, from Jev to Open Decision LLMs. Nanyang Technological University / Preprints.org.

Li, X. et al. (2026). Specialized Decision Models vs. General-Purpose LLMs: Benchmarking Jev Across Knowledge, Reasoning, and Multilingual Tasks. arXiv:2610.11978 [cs.CL].

Gemma Team, Google (2026). Gemma 4 Technical Report. arXiv.

Remy (2026). AI Decision Models vs. LLMs: When Each One Fits Your Software.

DeepInfra (2026). Decision Models: The Fast Layer for AI Agents.

Laya Studio (2026). System 1 vs System 2 AI: Fast Decisions vs Reasoning.

daily.dev (2026). Decision models: Gemini’s new API and an open-weights challenger.

aivancity (2026). Evaluating 1,000 options in a single query: What the Gemini Decisions API Actually Enables You to Automate.

Aplyca (2026). Modelos de decisión de IA: qué son y cómo usarlos.

Paradigma Digital (2026). Jev y los System One Models: ¿necesitamos un LLM para tomar cada decisión?

DEV Community (2026). Gemini 4 or Gemma 4? It Depends.

21datas (2026). Gemini 4 Carbon technical review: benchmarks, architecture and comparison with equivalent models.

Respan (2026). Gemma vs Gemini in 2026: Which Google Model to Build On.

Future AGI (2026). SLM vs LLM Differences With Real Examples, Cost, and Latency.

InsiderLLM & Binary Verse AI (2026). Gemma Models Guide / Gemma 4 Review 2026: E4B, 26B, 31B & Benchmarks.

Object Management Group / MHCONSULTANCY / Aletyx (2026). DMN 1.6 (Decision Model and Notation) & Eight Practices for Good DMN Decision Models.

Taylor, J. Decision Management Systems: A Practical Guide to Using Business Rules and Predictive Analytics (and Blue Polaris: Operationalizing AI Beyond AI Pilots with Digital Decisioning).

Breunig, D. / Cmpnd (2026). Optimizing Decision Models by Asking Side Questions (dspy-side-questions) and internal architecture notes (MOTAAL / ralph / concilio).

## Related posts and videos

Leer este artículo en español (Spanish version)

Read it on Medium

Gemini Decision 2: Early Access First Look, Technical Deep Dive, and How It Stacks Up

From Vibe Coding to Harness Engineering (Google I/O Berlin 2026)

From Gemini CLI to agy (Antigravity CLI): Anatomy of a Migration in a Ralph Loop

How to Install Gemma 4 on an HP ZGX Nano (NVIDIA DGX Spark) and Accelerate Local Agents with vLLM

Training a LoRA for Gemma 4 From Zero to Hero on Google Colab (Part 1)

LinkedIn: my Gemini Decision 2 Early Access post

Video: Google I/O Berlin 2026 – Harness Engineering Everywhere

Video: Agentic AbadIA Day 7 – Google’s Gemini and Gemma models explained

Video: Agentic AbadIA Day 2 – Models, LLMs and agents explained

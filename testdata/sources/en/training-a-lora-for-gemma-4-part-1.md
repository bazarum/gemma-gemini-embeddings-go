---
title: "Training a LoRA for Gemma 4 From Zero to Hero on Google Colab (Part 1)"
url: https://juantomasgarcia.substack.com/p/training-a-lora-for-gemma-4-part-1
published: 2026-12-14
---

Companion notebooks: everything in this series runs end to end in a ready-made Colab notebook (free T4 GPU). English version: gist · open in Colab. Spanish version: gist · open in Colab.

## 1. Why Gemma 4 Changes the Game — And Which Variant Fits Free Google Colab

Training a custom language model used to require multi-GPU clusters and steep cloud bills. With Google DeepMind’s Gemma 4 family released under the Apache 2.0 license, independent developers and product teams can now run real fine-tuning workflows on consumer hardware — including a free Google Colab session with an NVIDIA T4 (16 GB VRAM).

Before writing a single line of code, it helps to understand how the Gemma 4 lineup is structured. Gemma 4 spans both dense architectures and a Mixture-of-Experts (MoE) variant, all with native multimodal support and 128K to 256K token context windows. The smaller edge models (E2B and E4B) introduce Per-Layer Embeddings (PLE) — where “E” stands for effective parameters versus total parameters including per-layer embedding tables — alongside a Shared KV Cache mechanism where the final layers (num_kv_shared_layers = 20 on E2B and 18 on E4B) reuse key-value states from earlier layers to slash memory overhead.

The table below summarizes all five official Gemma 4 sizes and their practical fit on free Google Colab based on figures from Google and Unsloth:

Gemma 4 E2B — Effective / Total Parameters: 2.3B effective / 5.1B with embeddings — Context Window: 128K tokens — Estimated Training Memory: ~8 GB (QLoRA) · 8–10 GB (LoRA) — Free Colab Fit (T4 16 GB): Best starting point: comfortable headroom

Gemma 4 E4B — Effective / Total Parameters: 4.5B effective / 8B with embeddings — Context Window: 128K tokens — Estimated Training Memory: ~10 GB (QLoRA) · 17 GB (LoRA) — Free Colab Fit (T4 16 GB): QLoRA only: tight memory margin

Gemma 4 12B Unified — Effective / Total Parameters: 11.95B dense (encoder-free) — Context Window: 256K tokens — Estimated Training Memory: Requires higher-VRAM GPU — Free Colab Fit (T4 16 GB): Not suited for free T4

Gemma 4 26B A4B (MoE) — Effective / Total Parameters: 3.8B active / 25.2B total — Context Window: 256K tokens — Estimated Training Memory: >40 GB (LoRA) · ~21 GB (QLoRA) — Free Colab Fit (T4 16 GB): Requires L4/A100

Gemma 4 31B — Effective / Total Parameters: 30.7B dense — Context Window: 256K tokens — Estimated Training Memory: ~22 GB (QLoRA) — Free Colab Fit (T4 16 GB): Requires A100

For a first hands-on project on free Google Colab, Gemma 4 E2B (google/gemma-4-E2B-it) is the most reliable default, while Gemma 4 E4B with 4-bit QLoRA is the logical step up when you need extra reasoning capacity. Notably, Unsloth recommends E4B QLoRA over E2B 16-bit LoRA, as the quantization accuracy loss is minuscule compared to the jump in base model capability.

## 2. How LoRA & QLoRA Work Under the Hood (and Gemma 4’s 7 Projections)

Full fine-tuning updates every weight in a neural network, requiring gradients and optimizer states for billions of parameters. LoRA (Low-Rank Adaptation) avoids this bottleneck by freezing the original weight matrix W and attaching two small trainable matrices, A and B, alongside it. Matrix A compresses the input down to a small rank r, and matrix B projects it back up to the output dimension, adding the scaled adjustment α / r to the frozen layer:

h = W·x + (α / r) · B · A · x

Even with LoRA, standard 16-bit (bfloat16 or float16) frozen weights still consume 2 bytes per parameter. QLoRA pushes memory efficiency further by storing the frozen base weights in 4-bit NormalFloat (NF4) precision. NF4 divides weights into blocks of 64 values, assigns each block its own scale, and applies double quantization to compress those scales as well. During each forward and backward pass, QLoRA temporarily dequantizes one layer at a time into 16-bit precision, computes the matrix multiplication, updates only the trainable LoRA matrices A and B, and immediately frees the temporary 16-bit weights.

Choosing the rank r and scaling factor α depends on the complexity of your target task, as outlined in Google’s official Gemma 4 documentation:

Formatting, tone, classification, JSON, or SQL — Rank (r): 16 — lora_alpha: 16 or 32 — When to Use: Fast, low VRAM, low risk of overfitting

Domain knowledge, multi-step reasoning, tool use — Rank (r): 32 — lora_alpha: 32 or 64 — When to Use: Balanced default across all Gemma 4 models

Large domain shift or continued pre-training — Rank (r): 64 to 128 — lora_alpha: 64 to 128 — When to Use: Extra adapter capacity for new domains or languages

Inside every Gemma 4 decoder layer, there are exactly seven linear projections: four in the attention block (q_proj, k_proj, v_proj, o_proj) and three in the feed-forward MLP block (gate_proj, up_proj, down_proj). While early LoRA recipes only adapted q_proj and v_proj, the QLoRA paper established that adapting all seven linear projections is necessary to match full 16-bit fine-tuning. Furthermore, because Gemma 4 is natively multimodal and wraps its vision and audio encoders in vision_tower and audio_tower, text-only or code-only fine-tuning runs should explicitly exclude those towers so you do not waste memory or perturb unused encoders.

## 3. Setting Up Google Colab & Preparing a Text-to-SQL Code Dataset

To put these concepts into practice on a real coding task, we will fine-tune Gemma 4 to translate natural-language questions into valid SQL queries (Text-to-SQL). SQL generation requires strict syntax adherence and schema reasoning, making it an ideal benchmark to measure the concrete lift of a LoRA adapter.

Before running cells in Google Colab, keep the official free-tier constraints in mind: free runtimes have a 12-hour maximum lifetime, idle sessions time out sooner, and assigned GPU types fluctuate based on availability. Always back up checkpoints and adapters to persistent storage (such as Google Drive or the Hugging Face Hub) rather than waiting until the end of a long run.

## 3.1. Installing Dependencies and Authenticating Safely

In your first Colab cell, install the Hugging Face post-training stack (transformers, peft, trl, bitsandbytes, accelerate, datasets) and inspect the assigned GPU:

To download Gemma 4 weights and optionally push your adapter, store your Hugging Face access token in Colab Secrets under HF_TOKEN instead of hardcoding credentials in notebook cells:

## 3.2. Loading and Formatting gretel-synthetic-text-to-sql

We will use the public philschmid/gretel-synthetic-text-to-sql dataset, which contains over 100,000 schema-grounded Text-to-SQL examples. To fit comfortably within a free Colab session, we will sample 12,500 rows and create an 80/20 train-test split (10,000 training examples and 2,500 held-out test examples).

A key update in Gemma 4 is its adoption of standard chat roles (system, user, and assistant). Gemma 4 also supports an explicit reasoning mode via enable_thinking=True in apply_chat_template (inserting <|think|> and <|channel>thought ... <channel|>). For direct SQL generation where low latency and clean structured output matter most, training directly on the final SQL response without intermediate thought blocks is the cleanest default:

Set max_length close to your actual example length. Token counts on the Gemma 4 E2B tokenizer show that chat-template overhead is only 11 tokens with thinking disabled (18 tokens with enable_thinking=True), so setting max_length=512 or 1024 for SQL tasks prevents wasting over 90% of each sequence on padding.

In Part 2, we launch training with both Hugging Face and Unsloth, handle T4-specific edge cases, evaluate the fine-tuned adapter against the base model, and merge/export to 16-bit and GGUF.

## Other parts and language versions

Part 2 (English): Training a LoRA for Gemma 4 From Zero to Hero on Google Colab (Part 2)

Part 1 (Spanish): Entrenar un LoRA para Gemma 4 desde cero hasta producción en Google Colab (Parte 1)

Part 2 (Spanish): Entrenar un LoRA para Gemma 4 desde cero hasta producción en Google Colab (Parte 2)

Originally published on Medium: Training a LoRA for Gemma 4 From Zero to Hero on Google Colab (Part 1)

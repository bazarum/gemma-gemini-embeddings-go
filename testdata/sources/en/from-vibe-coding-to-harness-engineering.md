---
title: "From Vibe Coding to Harness Engineering (Google I/O Berlin 2026)"
url: https://juantomasgarcia.substack.com/p/from-vibe-coding-to-harness-engineering
published: 2026-12-14
---

Hi there!

This week I was recording at the studio Google provides for GDEs during Google I/O Berlin 2026, and I wanted to share the third chapter of a story we have been telling for three years now about how AI is reshaping software engineering.

📺 If you’d rather watch the talk (straight to the point), here is the full video on YouTube:

## From 3 Million Unreviewed Lines to “Ephemeral Software”

Three years ago, we saw the earliest glimpses of what became Vibe Coding. A year ago, it had already expanded into Vibe Everything. But the real tipping point arrived in late November and early December 2025 with the Gemini and Antigravity models.

Speed and quality leaped so far forward that I stopped reviewing code altogether. I estimate I have generated 2.5 to 3 million lines of code without reading them. When something broke, it was cheaper to regenerate than to debug. That unlocked ephemeral software: apps you build in a day, use for two weeks, and discard.

The catch? That speed creates a real endorphin addiction (I joke about starting Vibe Coding Anonymous). And sooner or later, you hit reality:

The 85% / 15% Wall: You get 85% of a project in minutes, then burn mountains of tokens and time trying to finish the last 15%.

Greenfield vs. Brownfield: Viral demos work because they have zero dependencies. Real companies have legacy code, internal APIs, security rules, banking regulators, and GDPR compliance.

## The Fix: Putting a Harness on the Runaway Horse

Over the past two months, Karpathy, Anthropic, the Google Chrome team, and especially Addy Osmani started talking about Harness Engineering.

If Vibe Coding is a runaway horse and you shout “build me a TikTok” expecting telepathy, Harness Engineering is the harness that steers that power where you actually want to go.

Here are the 4 building blocks that change the game:

Specifications (Specs): Clearly defining web vs. mobile, backend architecture, and user flows before writing code.

The Vault: The knowledge box containing the environment, tools, and system constraints.

Evidence & a Judge (The “Beyoncé Rule”): If you want a feature, put verifiable evidence on it before code is generated. A judge checks whether criteria pass; if not, the loop repeats.

The Ratchet: Checking design patterns, compilation, tests, and linters so the system learns from errors and improves the plan on the next iteration.

## Beyond Code

The mindset shift is simple: stop flipping a coin hoping the model gets it right, and start engineering systems where output quality matches the clarity of your specifications. Even better, this applies equally to documents, books, and content creation. We have moved from Vibe Coding Everywhere to Harness Engineering Everywhere.

## 🔗 Resources to Explore This Week

Open-Source Repo: practical Harness Engineering examples are available in the open, including a boosted Ralph loop and a skill to generate a vault.

Up Next: I’m building CLI-level harness engines with Antigravity—more on that in a future issue.

Have you hit the 85% wall with Vibe Coding yet, or are you still in the honeymoon phase? Hit reply or drop a comment—I’d love to hear your take.

See you in the next one!

🌐 Language / Idioma: English | Leer esta edición en español

📝 Also on Medium: Read on Medium (English) | Leer en Medium (Español)

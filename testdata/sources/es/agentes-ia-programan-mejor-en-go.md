---
title: "Por qué los agentes de IA programan mejor en Go que en Python"
url: https://juantomasgarcia.substack.com/p/agentes-ia-programan-mejor-en-go
published: 2026-12-23
---

Edición Newsletter — Lectura de 6 minutos

¡Hola a todos!

Durante años, la respuesta automática al empezar cualquier proyecto vinculado a la inteligencia artificial ha sido Python. Si vas a entrenar modelos o trabajar en ciencia de datos con PyTorch, TensorFlow o NumPy, sigue siendo insustituible.

Pero cuando pasamos de entrenar modelos a construir aplicaciones y productos reales alrededor de ellos —y más aún cuando delegamos buena parte del código en agentes de IA—, las prioridades cambian de arriba abajo.

TL;DR: Cuando un agente de IA escribe el código, la expresividad de Python juega en contra (los LLMs han aprendido sobre millones de líneas de Python mediocre). Go, con sus 25 palabras clave, tipado estático, compilador ultrarrápido y despliegue en binario único (como en motaal), produce código generado por agentes mucho más limpio, rápido y de mayor calidad.

## 1. Un poco de contexto: qué es Go y de dónde viene

En 2007, tres ingenieros de Google —Robert Griesemer, Rob Pike y Ken Thompson (cocreador de Unix)— diseñaron un lenguaje pensado para resolver el caos del software a gran escala: querían seguridad, compilación rápida y simplicidad.

Presentaron el primer diseño a finales de 2007, lo publicaron como código abierto en noviembre de 2009 y en marzo de 2012 lanzaron Go 1 con una promesa clave de compatibilidad: el código escrito bajo Go 1 seguiría compilando sin rupturas año tras año.

Dato curioso: Su nombre oficial es Go. «Golang» viene del dominio golang.org y se popularizó porque buscar «go» en internet es casi imposible.

Go ocupa un espacio único: es compilado y de tipado estático, pero se siente tan ágil como un lenguaje dinámico. No exige gestionar memoria a mano como C++, pero tampoco deja errores de tipo latentes hasta que estallan en producción como ocurre en Python.

## 2. Por qué los agentes generan mejor código en Go que en Python

Aquí está el punto central que muchos debates pasan por alto:

El peso del entrenamiento en Python: Los LLMs de programación han absorbido millones de líneas de Python mediocre de repositorios y scripts rápidos. Esa expresividad que a un humano le parece cómoda hace que la IA genere código más inconsistente y propenso a errores sutiles.

Go es sintético y sin ambigüedades: Solo tiene 25 palabras clave, un formateador único obligatorio (gofmt) y una cultura de “una única forma obvia” de resolver cada problema. Gracias a la estabilidad desde Go 1, los modelos rara vez inventan APIs obsoletas.

## 3. El compilador como red de seguridad (y el giro con if err != nil)

Cuando programa un agente, lo caro no es teclear: es el ciclo de validación.

En Python, muchos fallos esperan al runtime. En Go, el ciclo genera → compila → lee el error → corrige dura segundos. El compilador ni siquiera deja pasar una variable o un import sin usar, y linters como errcheck avisan de los errores sin comprobar.

Y sobre el famoso if err != nil: antes era molesto escribirlo a mano; hoy lo escribe el agente. Para ti, que tienes que revisar y auditar código que no has escrito, ver cada camino de error de forma explícita en el flujo del código es infinitamente más claro que perseguir excepciones ocultas en un try/except.

## 4. Binario único en producción: el caso motaal y VMs de 25 MB

Desplegar Python en producción suele significar pelear con entornos virtuales, versiones del intérprete y dependencias nativas. En Go compilas y obtienes un único binario estático.

Un caso real es el módulo ralph (escrito en Go para ejecutar agentes de programación en bucle), que instala tres binarios: ralph-loop, concilio y motaal. Lo más llamativo es que motaal —escrito 100 % en Go— sirve desde ese mismo binario el CLI, el motor y la interfaz web/UI sin ningún problema.

En otro proyecto distinto en Go (que prefiero no nombrar), hemos llegado a desplegar máquinas virtuales con imágenes de aplicaciones monolíticas que ocupan unos 25 MB y arrancan en segundos. Y en APIs de agentes en producción, un servidor HTTP en Go ronda los 10–20 MB de RAM en reposo con cold starts de milisegundos, frente a los 80–150 MB y varios segundos de arranque en Python/FastAPI.

## 5. Concurrencia nativa: esperar a los LLMs sin bloquear el sistema

Los agentes pasan la vida esperando respuestas de modelos y herramientas. Go resuelve esto de serie con goroutines (2 KB de pila inicial), channels y context.Context para cancelar tareas lentas de forma centralizada, sin el GIL de Python ni la propagación viral de async/await.

Por eso Docker, Kubernetes y Ollama están escritos en Go, e incluso TypeScript 7.0 (julio de 2026) reescribió su compilador nativo en Go logrando compilaciones de 8x a 12x más rápidas.

## En resumen

Python sigue siendo el estándar para entrenar modelos y hacer ciencia de datos. Pero si estás construyendo aplicaciones con agentes de IA, Go gana en lo que de verdad importa: el código generado por agentes en Go es mucho más limpio, más rápido y de mayor calidad que el de Python.

## ¿Qué opinas tú?

Si ya estás usando agentes para programar, ¿en qué lenguaje te están dando mejores resultados? Te leo en los comentarios de esta edición.

## Referencias

Blog de Arsys — ¿Por qué optar por el lenguaje de programación Golang?

Luis Alejandro — Go (Golang): Qué es el lenguaje de programación y por qué usarlo en backend y agentes de IA

Fazt.dev — Por qué uso Go para el backend en la era de los agentes de IA

LevelUpGo — Go vs Python in 2026: Speed, Jobs and Which to Learn

Hatchet.run — Why Go is a good fit for agents

DEV Community — #1 - I Built a Production-Ready AI Agent API in Go

César Gallego (GitLab) — ralph (ralph-loop, concilio, motaal)

CloudWeGo (GitHub) — Eino: The ultimate LLM/AI application development framework in Go

Simone Vellei — How to build an AI agent from scratch in Go

European Journal of Computer Science and Information Technology (EJCSIT) — Leveraging AI in Golang: Building Intelligent Applications with Go (2025)

Deska — AI Agents for Go Services

## Este artículo en otros sitios

Read this article in English (versión en inglés)

Leerlo en Medium

## Artículos relacionados

Tu propio evaluador de Decision Models en Go, construido con MOTAAL

Del Vibe Coding al Harness Engineering

De Gemini CLI a agy (Antigravity CLI): anatomía de una migración en un bucle Ralph

Código: el evaluador en Go, en GitHub

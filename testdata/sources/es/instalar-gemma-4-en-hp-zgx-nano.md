---
title: "Cómo instalar Gemma 4 en una HP ZGX Nano (NVIDIA DGX Spark) y acelerar tus agentes locales con vLLM y MTP"
url: https://juantomasgarcia.substack.com/p/instalar-gemma-4-en-hp-zgx-nano
published: 2026-12-14
---

TL;DR: En este tutorial montamos Gemma 4 26B-A4B (NVFP4) sobre una HP ZGX Nano G1n AI Station (basada en la plataforma NVIDIA DGX Spark / GB10) usando vLLM v0.31.0 en Docker. Además, configuramos una prueba A/B controlada (con ventana de 262.144 tokens) para medir si MTP (Multi-Token Prediction) acelera tus bucles agénticos locales (como Ralph loop) sin penalizar el tiempo al primer token ni las llamadas a herramientas.

## 1. El hardware: qué es la HP ZGX Nano y su origen en NVIDIA DGX Spark

Si ves una HP ZGX Nano G1n AI Station sobre un escritorio, parece un mini PC elegante de apenas 15 × 15 × 5,45 cm y 1,25 kg. Pero por dentro es, literalmente, un supercomputador personal de IA.

Su historia empieza en el CES 2025, cuando NVIDIA presentó Project DIGITS con un objetivo ambicioso declarado por Jensen Huang: «poner un supercomputador de IA en el escritorio de cada científico de datos, investigador y estudiante». En el GTC 2025 (marzo de 2025), NVIDIA bautizó oficialmente la plataforma comercial como NVIDIA DGX Spark —cuyas primeras unidades comenzaron a enviarse en octubre de 2025— y abrió el diseño de referencia a fabricantes OEM como HP, Dell, ASUS, Acer, Gigabyte y MSI.

Sobre esa base nace la HP ZGX Nano G1n AI Station, que combina el silicio y la pila NVIDIA DGX OS con el ZGX Toolkit, chasis de aluminio y acero reciclado, acústica silenciosa (22 a 27,6 dBA) y seguridad empresarial (TPM 2.0 FIPS 140-2, Common Criteria EAL4+ y SSD OPAL autocifrado).

## Especificaciones clave de la HP ZGX Nano G1n (GB10)

Procesador: Superchip NVIDIA GB10 Grace Blackwell (codiseñado con MediaTek), que integra una CPU Arm de 20 núcleos (aarch64) y una GPU Blackwell con Tensor Cores de 5.ª generación y soporte nativo FP4, alcanzando hasta 1.000 TOPS (1 PFLOP) de cómputo de IA en FP4.

Memoria: 128 GB de memoria unificada LPDDR5X (a 8533 MT/s) compartida entre CPU y GPU. Esto elimina el cuello de botella clásico de copiar pesos por PCIe y permite cargar modelos de hasta ~200B parámetros en una sola unidad.

Almacenamiento y red: SSD NVMe M.2 (habitualmente de 2 TB o 4 TB) y red de alta velocidad NVIDIA ConnectX-7 (doble puerto 200GbE) para interconectar varios equipos en clúster.

## 2. Qué es Gemma 4 y por qué es tan importante que Google lance modelos open weights

En abril de 2026, Google DeepMind presentó Gemma 4, su familia de modelos open weights de nueva generación (ampliada en junio de 2026 con la variante 12B Unified). La familia abarca desde tamaños diminutos para móvil e IoT (E2B y E4B) hasta modelos de escritorio y servidor (12B Unified, 26B-A4B MoE y 31B Dense).

## El modelo protagonista: Gemma 4 26B-A4B

El modelo que vamos a desplegar es Gemma 4 26B-A4B, una arquitectura Mixture-of-Experts (MoE) dispersa con cifras muy particulares:

25,2B parámetros totales (~26B), pero solo 3,8B parámetros activos (~4B) por cada token generado (8 expertos activos de un total de 128, más 1 experto compartido).

La ventaja práctica: necesitas memoria para alojar los 26B parámetros, pero computas casi a la velocidad de un modelo de 4B, conservando alrededor del 97 % de la calidad del modelo denso de 31B.

Multimodalidad y contexto largo: soporta entrada de texto, imágenes y vídeo con una ventana de contexto nativa de 256K (262.144 tokens), modo de razonamiento explícito (thinking) y llamadas a herramientas (function calling) nativas.

## ¿Por qué es tan importante que Google tenga modelos open weights bajo Apache 2.0?

Licencia Apache 2.0 real: A diferencia de generaciones anteriores con términos propios (Gemma Terms of Use), Gemma 4 se publica bajo Apache 2.0. Esto permite uso comercial, modificación, fine-tuning y redistribución sin restricciones ni regalías.

Soberanía de datos y cumplimiento: Al correr 100 % en local, ningún prompt, repositorio de código o documento confidencial sale de tu máquina (ideal para entornos regulados y RGPD).

Economía predecible en flujos agénticos: Los bucles autónomos de programación —como el popular Ralph loop, donde un agente itera sobre un repositorio ejecutando pruebas y corrigiendo errores con contexto limpio en cada pasada— pueden quemar fácilmente 50 USD o más al día en APIs en la nube. Con modelos locales de alta calidad en una GB10, el coste marginal por token es cero.

Efecto ecosistema (Gemmaverse): La apertura de pesos por parte de un laboratorio de frontera como Google DeepMind acelera la cuantización comunitaria, los adaptadores y las herramientas de evaluación (el ecosistema Gemma supera ya los 400 millones de descargas y 100.000 variantes).

## 3. El motor de inferencia: por qué es decisivo y se adapta tan rápido

Tener los pesos de un modelo en Hugging Face es solo la mitad de la historia. Entre los archivos .safetensors y una respuesta fluida a 50+ tokens/s hay una pieza crítica: el motor de inferencia, y en este tutorial usamos vLLM (vllm/vllm-openai:v0.31.0-aarch64).

## ¿Por qué es decisivo el motor de inferencia?

Un modelo moderno como Gemma 4 26B-A4B combina enrutamiento MoE disperso, atención híbrida local/global, cuantización NVFP4 (específica para Tensor Cores Blackwell) y decodificación especulativa. Si el motor no tiene kernels compilados para tu arquitectura (ARM64 + GPU Blackwell sm_121a) ni parsers nativos para el formato de razonamiento y tool calling del modelo, el hardware queda infrautilizado o el modelo ni siquiera arranca.

## ¿Por qué vLLM se adapta tan rápido?

La velocidad de adaptación de vLLM nace de su modelo de desarrollo abierto y colaborativo:

Soporte de día cero / semana uno: En cuanto Google o NVIDIA publican un nuevo checkpoint o formato (como gemma4_assistant para MTP o los pesos NVFP4 calibrados con nvidia-modelopt), la comunidad, ingenieros de NVIDIA, Google y mantenedores de vLLM abren PRs que aterrizan en cuestión de días en imágenes Docker oficiales para aarch64.

Optimización de memoria y caché: Flags como --kv-cache-dtype fp8 reducen a la mitad la memoria consumida por la caché KV (haciendo viables ventanas de 131K–262K tokens en 128 GB unificados), y --enable-prefix-caching reutiliza el prefijo del prompt entre turnos consecutivos de un agente.

Backends especializados: Permite combinar --moe-backend marlin para los pesos NVFP4 del modelo principal y triton para el drafter MTP, exprimiendo el ancho de banda de memoria de la GB10.

## El truco estrella: MTP (Multi-Token Prediction)

La generación autorregresiva tradicional produce un token cada vez. MTP acopla un modelo asistente diminuto (google/gemma-4-26B-A4B-it-assistant, de apenas ~78M–156M parámetros) dentro del mismo proceso y espacio de memoria que el modelo objetivo:

Comparte la caché KV (cero VRAM duplicada para el contexto).

Propone 3 tokens candidatos por paso (num_speculative_tokens: 3), y el modelo principal NVFP4 los verifica en una sola pasada en paralelo.

Impacto medido en DGX Spark / GB10: Según las mediciones publicadas por Cristian Tala (128K de contexto × 4 usuarios en vLLM 0.31.0), activar MTP dispara el rendimiento de Gemma 4 26B-A4B NVFP4 de 30,8 tok/s a 56,5 tok/s para 1 usuario (+83 %) y de 114,0 tok/s a 186,6 tok/s agregados para 4 usuarios, con un consumo total de ~45,1 GB de memoria unificada.

## 4. Cómo encajan todas las piezas y qué vamos a hacer

Antes de copiar comandos, visualicemos la pila completa de abajo arriba:

Capa 1 — Hardware: HP ZGX Nano G1n con Superchip NVIDIA GB10 (CPU Arm 20 núcleos + GPU Blackwell + 128 GB LPDDR5X unificados).

Capa 2 — Sistema y Contenedores: NVIDIA DGX OS (Linux aarch64) + Docker con acceso GPU (--gpus all --ipc=host).

Capa 3 — Motor de Inferencia: vllm/vllm-openai:v0.31.0-aarch64 con caché KV en fp8, prefix caching, backend MoE marlin y parsers nativos gemma4.

Capa 4 — Pesos del Modelo: nvidia/Gemma-4-26B-A4B-NVFP4 (modelo principal cuantizado a 4 bits por NVIDIA) + google/gemma-4-26B-A4B-it-assistant (drafter MTP oficial de Google).

Capa 5 — Interfaz y Agentes: API local compatible con OpenAI escuchando únicamente en 127.0.0.1:8001 para alimentar tus flujos agénticos (como Ralph loop).

## Nuestro objetivo: una prueba A/B limpia

Vamos a desplegar dos configuraciones idénticas —mismo modelo NVFP4, misma ventana de 262.144 tokens, mismos parsers de herramientas y razonamiento— cambiando únicamente MTP:

Escenario A (gemma4-ab-base): Sin MTP (línea base).

Escenario B (gemma4-ab-mtp): Con MTP (num_speculative_tokens: 3, moe_backend: triton).

## 5. Tutorial paso a paso: instalación y prueba A/B de Gemma 4

Requisitos previos: Haz esta prueba en una GB10 libre. Si ya estás sirviendo otro modelo, espera a que termine su trabajo y detén temporalmente ese contenedor antes del paso 3. No ejecutes dos motores a la vez con esa reserva del 80 % de memoria. El puerto de prueba solo escuchará en local (127.0.0.1:8001).

## Paso 1: Descarga los pesos y la imagen de vLLM

Si ya tienes los pesos NVFP4 en /opt/hf-models, puedes omitir el primer comando. Ten en cuenta que escribir en /opt/hf-models requiere permisos (sudo o propiedad del directorio).

## Paso 2: Define la función auxiliar gemma_ab en Bash

Pega esta función en tu terminal Bash (usa la misma sesión de terminal para los dos arranques). Monta los pesos en modo solo lectura (readonly), fuerza el modo offline de Hugging Face (HF_HUB_OFFLINE=1) y configura la ventana completa de 262.144 tokens con caché KV en FP8.

## Paso 3: Escenario A — Arranque sin MTP (línea base)

Lanza el contenedor base y observa los logs hasta que el servidor esté listo. Pulsa Ctrl+C para salir de los logs sin detener el contenedor.

Verifica que la API responde correctamente:

Realiza aquí tus pruebas de referencia (prompts largos y llamadas a herramientas) antes de pasar al escenario B.

## Paso 4: Escenario B — Arranque con MTP

Cuando terminen las peticiones de A, detén el contenedor base y arranca B activando --speculative-config con el drafter local:

Repite exactamente el mismo curl de comprobación y las mismas peticiones de prueba:

Al terminar, detén el contenedor de prueba (docker stop gemma4-ab-mtp). Si habías detenido un servidor previo, vuelve a arrancarlo por su nombre. Ambos contenedores (gemma4-ab-base y gemma4-ab-mtp) quedarán guardados con sus logs para inspección.

## Paso 5: Qué medir y comparar en tu prueba A/B

Para tomar una decisión basada en datos reales de tu flujo de trabajo:

Contexto real (≥ 132K) — Qué comprobar: Revisa usage.prompt_tokens en un prompt real de al menos 132K tokens — Por qué importa: Valida que tu caso de uso largo cabe sin errores de memoria

Tool calling — Qué comprobar: Usa exactamente el mismo JSON, temperatura y max_tokens; verifica tool_calls con argumentos válidos — Por qué importa: En agentes como Ralph, un fallo de parseo rompe el bucle

TTFT y tok/s — Qué comprobar: Mide tiempo al primer token (TTFT) y velocidad de generación (tok/s) — Por qué importa: Comprueba si MTP acelera el decode sin penalizar el arranque

Efecto caché — Qué comprobar: Compara primeras pasadas (frío) entre sí y repeticiones (caliente) entre sí — Por qué importa: Separa la ganancia real de MTP del efecto de --enable-prefix-caching

Nota técnica importante: Las mediciones publicadas en DGX Spark usaron una ventana de 131072 tokens y max-num-seqs 4. Si el escenario B no arranca a 262144 con 6 secuencias por límite de memoria, guarda el log de error; bajar ambos escenarios a 131072 y 4 sirve para comparar en las condiciones de referencia, aunque no validará tus 132K+. Quédate con MTP solo si gana en tus turnos reales sin empeorar el TTFT ni la fiabilidad de las herramientas.

## 6. Fuentes, referencias y agradecimientos

Este tutorial no habría sido posible sin el trabajo abierto de investigadores, ingenieros y mantenedores que publican recetas reproducibles y mediciones reales en hardware nuevo.

## Agradecimientos especiales

Cristian Tala (ctala) — Por sus exhaustivas mediciones, comparativas y recetas reproducibles para ejecutar LLMs locales y flujos agénticos en NVIDIA DGX Spark / GB10 en Local LLM Agentic Workflows y su repositorio github.com/ctala/local-llm-agentic-workflows.

Contribuidores de vLLM (vllm-project/recipes) — Por mantener la Receta oficial de Gemma 4 26B-A4B en vLLM y por la rápida integración de los parsers de Gemma 4 y el soporte de MTP en aarch64.

Equipos de Google DeepMind, NVIDIA y HP — Por liberar Gemma 4 bajo licencia Apache 2.0, publicar la cuantización NVFP4 y acercar la arquitectura Grace Blackwell al escritorio.

## Listado de webs y documentación consultada

Mediciones y recetas en GB10 / DGX Spark (Cristian Tala): https://ctala.github.io/local-llm-agentic-workflows/recipes/

Receta oficial de vLLM para Gemma 4 26B-A4B: https://raw.githubusercontent.com/vllm-project/recipes/main/models/Google/gemma-4-26B-A4B-it.yaml

Documentación de MTP (Multi-Token Prediction) en vLLM: https://docs.vllm.ai/en/stable/features/speculative_decoding/mtp/

Guía oficial de Gemma 4 en Google Blog: https://blog.google/innovation-and-ai/technology/developers-tools/gemma-4/

Google Open Source Blog — Gemma 4 y Apache 2.0: https://opensource.googleblog.com/2026/03/gemma-4-expanding-the-gemmaverse-with-apache-20.html

Gemma 4 MTP (Speed-up Gemma 4 with Multi-Token Prediction): https://gemma.ai/get-started/capabilities/mtp/

NVIDIA DGX Spark — Producto oficial: https://www.nvidia.com/en-us/products/workstations/dgx-spark/

HP Tech Takes — Meet the HP ZGX Nano AI Station: https://www.hp.com/us-en/tech-takes/workstations/review/hp-zgx-nano-ai-station-edge-ai-review.html

StorageReview — HP ZGX Nano G1n AI Station Review: https://www.storagereview.com/review/hp-zgx-nano-g1n-ai-station-review-a-secure-sustainable-desk-side-ai-node

The New Stack — NVIDIA DGX Spark Developer’s Guide: https://thenewstack.io/nvidia-dgx-spark-the-new-stack-developers-guide/

¿Has probado ya Gemma 4 con o sin MTP en tu GB10 o DGX Spark? Deja tus mediciones de TTFT y tokens/s en los comentarios para seguir ampliando las referencias de la comunidad.

Léelo en inglés: How to Install Gemma 4 on an HP ZGX Nano (NVIDIA DGX Spark) and Accelerate Local Agents with vLLM & MTP

Publicado originalmente en Medium: Cómo instalar Gemma 4 en una HP ZGX Nano (NVIDIA DGX Spark) y acelerar tus agentes locales con vLLM y MTP

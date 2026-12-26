---
title: "Tu propio evaluador de Decision Models en Go: Gemini Decision 2, Jev y Nimble con fallback, paso a paso"
url: https://juantomasgarcia.substack.com/p/evaluador-decision-models-en-go
published: 2026-12-21
---

Un CLI, tres modelos de decisión, dos ficheros TOML y un JSONL. Y una pregunta: ¿quién acierta?

¡Hola, loopers! Tercera entrega de la serie sobre Decision Models. Hoy toca mancharse las manos: código, configuración, un dataset con trampas y resultados reales.

En los dos artículos anteriores de esta serie conté qué son los Decision Models y cuándo merece la pena usarlos en producción. Al terminar el segundo me quedé con dos preguntas que no me dejaban dormir:

¿Cuál de todos uso? Gemini Decision 2, Jev, un modelo local con Ollama…

¿Cómo cambio de proveedor mañana sin reescribir media aplicación?

La respuesta corta es: no lo sabes hasta que lo mides con tus propios casos. La larga es este artículo. Os cuento, paso a paso, cómo monté en Go un evaluador que habla con varios modelos de decisión (locales y remotos), que tiene listas de fallback por si un proveedor se cae, y que ejecuta y analiza un dataset JSONL muy sencillo: contexto, pregunta y respuesta correcta.

Y como me gusta comer de lo que cocino, no lo escribí a mano: lo construyó MOTAAL, mi harness de agentes, a partir de un objetivo y una propuesta. El código está en abierto:

👉 github.com/bazarum/gemini-decision2-goland-evaluator

Vamos al lío.

## Paso 0. Cómo se construyó: de una propuesta a 78 commits con MOTAAL

Antes del código, el método. Porque lo interesante aquí no es solo qué hace la app, sino cómo llegó a existir sin que yo escribiera una línea de Go.

De la propuesta al binario: objetivo → concilio → plan → bucle ralph → vault.

El recorrido fue este:

La propuesta. Partí de una propuesta previa para integrar modelos de decisión en MOTAAL: configuración en TOML y un código base en Go con el contrato normalizado, la confianza común y el fallback. Me quedé solo con eso (configuración y base de código) y lo convertí en la spec del proyecto.

El objetivo. Un documento con la evidencia de lo que ya existía, lo que había que conseguir en ocho bloques (dos adaptadores, fábrica, runner, informe, check, dataset y documentación), cómo se prueba y qué queda fuera de alcance. Esa última sección es la que más tiempo ahorra.

El concilio. Varios agentes con papeles distintos (interfaces, spec, planes, meta y un guardián del método) discuten el objetivo y votan el plan. En este caso hicieron falta 20 rondas hasta el consenso.

El plan. 21 tareas atómicas, cada una con contexto enlazado, restricciones verificables, un happy path de ejemplo y dependencias. Primero investigación y contratos, luego tests y al final la implementación.

El bucle ralph. Un agente ejecuta tarea a tarea y no puede cerrar ninguna sin pasar los gates: go build, go vet, go test y unos verificadores propios (dataset, métricas, áreas del vault, regresión completa).

El vault. Todo lo que se aprende queda escrito: spec/ (lo que manda), interfaces/ (el contrato público del binario) y conocimiento/ (APIs, respuestas publicadas, decisiones).

El resultado: unas 17 horas de reloj, 78 commits y ~5.400 líneas de Go, de las que ~2.300 son tests. Y lo mejor: cuando algo no cuadraba, el bucle lo dejaba documentado en el vault en vez de inventárselo.

Escribir la spec antes que el código no es burocracia: es lo que permite que un agente trabaje 17 horas seguidas sin que tengas que vigilarle.

## Paso 1. Los tres modelos y las dos APIs

Elegí tres modelos que cubren los tres escenarios que me interesan:

Gemini Decision 2 (gemini-decision-2), de Google, en la nube. API google-decisions: POST /decisions con la cabecera x-goog-api-key.

Jev (jev-1.14.0), de TypeSafe, en la nube. API System One: POST /systemone con Authorization: Bearer.

Nimble (nimble:9b-q4_K_M), local, servido con Ollama ≥ 0.35, que expone la misma API System One en localhost:11434/v1. Sin clave y sin salir de tu máquina.

Fijaos en el detalle: tres modelos, pero solo dos APIs. Jev y Nimble hablan el mismo idioma; solo cambian la base_url y la clave. Eso significa dos adaptadores, no tres. Y cualquier modelo nuevo que hable una de esas dos APIs entra en el catálogo sin tocar código: basta con una entrada en el TOML.

Las diferencias entre las dos APIs son pequeñas pero muerden:

El contexto se llama state en System One (texto, objeto o array) e input en Google (texto; un objeto se serializa a JSON).

Los criterios de un sí/no se llaman true/false en System One y true_description/false_description en Google.

System One devuelve la versión exacta que respondió en model; Google no la devuelve.

El uso de tokens viene con nombres distintos (input_tokens frente a total_input_tokens).

Los errores también: System One usa estados HTTP (429, 529 con retry-after…) y Google mete un error.code en el cuerpo, incluido el bloqueo de seguridad.

Todo eso queda encerrado en los adaptadores. El resto de la app no sabe quién está detrás.

## Paso 2. Tres tipos de pregunta y una confianza común

Un modelo de decisión no genera texto: devuelve respuestas tipadas con probabilidades. Los tres proveedores soportan tres tipos de pregunta:

noul (¿se cumple?): devuelve P(sí), de 0 a 1.

choice (¿cuál de estas opciones?): devuelve la opción ganadora y la probabilidad de cada una.

score (¿dónde cae en esta escala ordenada?): devuelve un valor fraccionario y la probabilidad de cada nivel (de 2 a 10 niveles).

Y aquí tomé una decisión importante: la confianza se recalcula siempre aquí, igual para todos los proveedores. La que devuelve cada proveedor se guarda aparte, como dato, pero no se usa para decidir:

noul → max(p, 1 − p)

choice → la probabilidad de la opción ganadora (p_max)

score → 1 − MAD / MAD_uniforme: cuánto más concentrada está la distribución que una uniforme

Sin una confianza común, comparar umbrales entre modelos es comparar peras con manzanas.

## Paso 3. Dos ficheros TOML: el catálogo y la evaluación

La configuración se separa en dos ficheros con responsabilidades muy distintas.

decisions.toml dice qué modelos existen y cómo se habla con ellos; evaluation.toml dice qué se mide hoy.

## configs/decisions.toml: proveedores, modelos y fallback

Tres ideas que merece la pena copiar:

Proveedor ≠ modelo. El proveedor dice cómo se habla (API, URL, clave, timeout, reintentos); el modelo dice qué se usa (versión, precio, ventana). Dos modelos pueden compartir proveedor.

Las claves nunca van en el fichero. api_key_env guarda el nombre de la variable. La clave se lee al llamar y no aparece jamás en logs, errores, trazas ni informes (hay un test que lo comprueba).

La privacidad es configuración, no buena voluntad. Una lista local_only nunca llama a la nube, y una lista que mezcla local y nube es inválida si no declaras allow_cloud = true. Se valida antes de hacer ninguna llamada.

## configs/evaluation.toml: qué se mide hoy

Los modelos sueltos sirven para comparar; las listas, para medir el fallback. Por eso en la misma ejecución pongo los tres modelos y local-first.

## Paso 4. El contrato en Go: una interfaz, dos adaptadores y una fábrica

El corazón de la app es un contrato normalizado en internal/decision. Todo lo demás habla con esto:

El resto de la app no sabe qué proveedor hay detrás: solo ve Request, Response y una clase de error.

Las piezas:

Dos adaptadores: typesafe-systemone (Jev y Nimble) y google-decisions (Gemini). Traducen la petición al JSON de cada API, normalizan la respuesta (distribución completa, valor y confianza recalculada) y clasifican los errores.

Validación antes de llamar: número de opciones, niveles de 2 a 10, número de preguntas y tokens estimados frente a la ventana del modelo. Si no cabe, error context… y la cadena prueba el siguiente modelo, que quizá tenga una ventana mayor.

Una fábrica que, a partir del TOML resuelto, elige el adaptador según el campo api, monta la URL, aplica las cabeceras y lee la clave de su variable.

Determinismo: la misma petición produce el mismo JSON byte a byte. Parece un detalle; es lo que hace que los fixtures de los tests sean estables.

## Paso 5. El fallback: cuándo reintentar, cuándo saltar y cuándo parar

Esta es la parte que más me costó pensar y la que más os recomiendo copiar.

No todos los errores son iguales: unos se arreglan esperando, otros cambiando de modelo y otros no se arreglan.

El fallback funciona por llamada completa: todas las preguntas de un ítem las responde el mismo modelo. Cada error se clasifica en una clase, y la clase decide:

rate_limit, overloaded, network → reintento en el mismo modelo con backoff (respetando retry-after) y, si se agotan los reintentos, siguiente modelo.

context, model_missing → siguiente modelo sin reintentar: no cabe o no está descargado, esperar no lo arregla.

invalid, auth, safety → parar. Otro modelo no lo va a arreglar: la pregunta está mal, la clave no vale o el contenido está bloqueado.

Y una regla que parece contraintuitiva: una respuesta con baja confianza no activa el fallback. Es un dato para el informe, no un fallo. Si mezclas «no sé» con «no puedo», luego no hay forma de medir ninguna de las dos cosas.

Cada intento queda registrado en una traza (modelo, intento, clase, latencia), así que el informe sabe exactamente quién respondió cada ítem y cuántas veces hubo que saltar.

## Paso 6. La app: cuatro órdenes y unos exit codes que se pueden automatizar

Lo que hace cada una:

config: valida el catálogo y la evaluación y enseña cómo queda cada target. Sin llamadas.

dataset: valida el JSONL (ids únicos, tipos, opciones, niveles, expected coherente).

check [target]: una pregunta noul trivial a cada modelo, con su latencia, la versión que respondió y los tokens. Es lo primero que lanzo antes de gastar un céntimo:

run: ejecuta el dataset contra cada target, con concurrency ítems en paralelo y timeout por ítem, y deja tres ficheros en results/<nombre>/<fecha>/:

answers.jsonl: una fila por ítem y target con la respuesta normalizada, si acertó o la clase de error, y la traza de intentos.

summary.json: las métricas por target y por tag.

report.md: tablas comparativas listas para pegar en cualquier sitio.

Los exit codes están pensados para un pipeline: 0 todo respondido, 1 algún ítem sin respuesta, 2 uso incorrecto, 4 configuración o dataset inválidos, 5 entorno incompleto (por ejemplo, falta una variable de clave).

Y un detalle de privacidad: los artefactos no guardan el contexto enviado, ni las instrucciones, ni las notas, ni las claves. Puedes compartir un informe sin filtrar los datos con los que lo has medido.

Las métricas del informe:

Acierto, y acierto y cobertura por umbral de confianza (0,5 a 0,9).

Brier para noul y choice (¿la confianza está bien calibrada?) y error medio en score.

Latencia p50 y p95, tokens y coste en euros.

Tasa de fallback y qué modelo respondió.

Errores por clase, desglose por tag y detección de casos sospechosos (ahora vuelvo a esto).

## Paso 7. El dataset: doce casos, cuatro trampas

El formato no puede ser más sencillo: un objeto JSON por línea con context, question, expected, tags y una note que justifica la respuesta.

Un buen dataset no solo mide si el modelo acierta: también comprueba si tu dataset está bien.

Doce casos con los tres tipos de pregunta, repartidos en cuatro tipos de caso:

Fácil (easy): la respuesta está explícita en el contexto.

Difícil (hard): exige inferencia, solapes de horario, restas o información que despista.

Premisa falsa (false_premise): la pregunta presupone algo que el contexto contradice. La respuesta correcta es la que rechaza la premisa.

Respuesta esperada errónea (wrong_expected): el expected está mal a propósito. Un buen modelo debería «fallar» aquí.

Algunos ejemplos:

El dataset está en inglés porque todo el repositorio lo está (código, datasets, vault y commits): es una regla del proyecto para que los agentes no mezclen idiomas.

¿Por qué meter respuestas falsas a propósito? Porque en producción tu dataset lo etiquetan personas, y las personas se equivocan. Si dos modelos independientes contradicen tu etiqueta con confianza alta y además coinciden entre sí, lo más probable es que el que se haya equivocado seas tú. Ese es el detector de casos sospechosos.

## Paso 8. Las pruebas: ninguna llamada real en go test

Que la app funcione con claves reales es la prueba manual. Lo que la sostiene es esto:

Tests de contrato por adaptador con httptest y fixtures grabados en internal/decision/testdata/: el JSON enviado (cabeceras de auth incluidas), la normalización de la respuesta y cada clase de error, incluidos el 404 de Ollama cuando el modelo no está descargado y el bloqueo de seguridad de Google.

Determinismo: la misma petición produce el mismo JSON byte a byte.

Política local: una lista local_only cuyo modelo no responde falla sin tocar la nube.

Fallback extremo a extremo: el primer servidor devuelve 529, el segundo responde, y el informe cuenta ese ítem como fallback.

Runner e informe con un proveedor falso en memoria: aciertos, curva por umbral, Brier y detección de casos sospechosos con valores conocidos.

Secretos: ni answers.jsonl ni los mensajes de error contienen el valor de una clave de prueba.

Cierre: go build ./..., go vet ./... y go test ./... en verde, más los verificadores propios del bucle.

La regla de oro: go test nunca llama a un modelo real. Es rápido, gratis y reproducible.

## Paso 9. Los resultados

Lancé evaluator check y evaluator run con las claves reales… y con Ollama apagado. No fue a propósito, pero vino de perlas para ver el fallback en acción ;-)

Doce casos, dos de ellos con la respuesta esperada mal a propósito.

Los números:

Gemini Decision 2: 10/12 (83 %); 10/10 sin contar los dos casos con respuesta esperada errónea. Latencia p50 de 164 ms. Coste de la ejecución: 0,00015 €.

Jev: 9/12 (75 %); 9/10 sin los dos casos trampa. Latencia p50 de 148 ms. Coste: 0,00017 €.

Nimble: 0/12. Error network: Ollama estaba apagado.

local-first: 10/12 (83 %), latencia p50 de 643 ms. En los 12 casos falló Nimble y respondió Jev.

## Lectura por tipo de caso

Respuesta esperada errónea (invoice-paid, shipment-delay): los dos modelos «fallan», que es exactamente lo correcto. Contradicen la etiqueta mal puesta con confianza ≥ 0,98 y además coinciden entre sí.

Premisa falsa (workshop-cancellation, museum-relocation): los dos aciertan el 100 %. No se dejan engañar por una pregunta tramposa, cosa que a más de un LLM generativo todavía le cuesta.

Difíciles: Gemini acierta los cinco. Jev falla water-tank-level (un score cuyo nivel correcto es normal: 40 + 35 − 15 = 60 litros) con una confianza de 0,48. Con un umbral de 0,7 lo habría descartado, y su precisión en los casos que sí responde habría sido del 100 %.

Calibración: Jev da confianzas más graduadas (0,67, 0,48…). Gemini contesta casi siempre con 0,99–1,0. Con doce casos no puedo decir cuál calibra mejor, pero sí que con Jev los umbrales sirven para algo y con Gemini, por ahora, no discriminan.

## Lo que me dicen los números (y lo que no)

La latencia es comparable: ~150 ms frente a ~165 ms. Para decisiones en línea, cualquiera de los dos vale.

El coste es ridículo en ambos: ~0,000013 € por caso. Haciendo la cuenta gorda, unos 12–14 € por millón de decisiones. Ojo: Gemini tiene un precio por token más alto y aun así salió más barato, porque cada proveedor cuenta los tokens a su manera. Comparad coste por ítem, no precio por token.

Una respuesta con confianza 0,48 es una moneda al aire. De hecho, en la ejecución local-first, donde respondió Jev los 12 casos, salió 10/12 en vez de 9/12. Mi sospecha es que ese caso límite cayó del otro lado. Moraleja: lo que está por debajo del umbral no es «una respuesta peor», es ruido.

El fallback funciona, pero no es gratis: local-first con Ollama caído añade unos 500 ms por caso. Y tiene truco: ese medio segundo no es Ollama tardando en contestar (la conexión se rechaza al instante), es el backoff del reintento, porque network se clasifica como reintentable y el proveedor local tiene retries = 1. Un «conexión rechazada» en localhost no se arregla esperando.

## Un fallo en mi propio informe

El detector de casos sospechosos marcó 0 de 2, aunque Jev y Gemini coinciden con confianza alta en contra de la etiqueta en los dos casos. La regla de vault/spec/metrics.md exige que respondan todos los targets evaluados, y Nimble no respondió.

Con Ollama encendido debería detectar 2 de 2. Pero la regla es demasiado estricta, y además tiene otro problema: local-first respondió con Jev, así que no es un voto independiente. La regla que propongo:

Contar solo los targets que respondieron, con un mínimo de dos modelos distintos (deduplicando por el modelo que respondió de verdad).

Que todos fallen, que coincidan entre sí y que todos tengan confianza ≥ 0,8.

Es un cambio pequeño en la spec y en internal/report, y es exactamente el tipo de cosa que un objetivo de MOTAAL resuelve en una tarde.

## Cómo está organizado todo

La lógica es la de siempre: la configuración describe, el dataset mide, los tests protegen, los resultados se guardan fuera de git y el vault explica por qué todo es como es.

## Lo que haría a continuación

Mi lista, por orden de prioridad:

Arreglar la detección de sospechosos con la regla de arriba (solo modelos que respondieron, mínimo dos distintos, deduplicados).

No reintentar un «conexión rechazada» en local: clasificarlo como model_missing o añadir un health check previo con check para que una lista local-first no pague 500 ms por caso cuando Ollama está apagado. Un pequeño circuit breaker por proveedor también serviría.

Repetir con Nimble encendido para tener el tercer punto de comparación local.

Umbral por modelo, no global: 0,7 tiene sentido para Jev; para Gemini habrá que buscarlo con más datos.

Ejecutar cada dataset varias veces y medir la varianza: el caso de 0,48 demuestra que hay respuestas que cambian entre ejecuciones.

Crecer el dataset a 200 o más casos reales, sacados del modo sombra del artículo anterior y etiquetados con ayuda del propio detector de sospechosos.

Usar el consenso Jev + Gemini como juez barato para revisar etiquetas de un dataset antes de dárselo a una persona.

Y aquí me tiro un triple: en 2027 los modelos de decisión serán los gates baratos de los harness de agentes. Preguntas como «¿esta tarea cumple el criterio de aceptación?» o «¿este cambio toca un área prohibida?» se responderán en 150 ms y por una fracción de céntimo, y el LLM caro solo entrará cuando haga falta razonar. Este evaluador es el primer paso para meterlos en MOTAAL con datos y no con fe.

## Para terminar

Si os quedáis con una sola idea, que sea esta: antes de elegir un modelo de decisión, construye la forma de medirlo. Dos TOML, un JSONL con trampas y un informe que te diga no solo quién acierta, sino cuándo no fiarte de él.

El repositorio está en abierto. Clonadlo, cambiad el dataset por vuestros casos y contadme qué sale.

¿Qué os parece la idea de meter respuestas erróneas a propósito en el dataset? ¿Usaríais un umbral por modelo o uno global? ¿Y vosotros, qué modelo de decisión estáis probando?

## Referencias

Repositorio del evaluador: https://github.com/bazarum/gemini-decision2-goland-evaluator

Spec del catálogo, contrato y fallback: vault/spec/decision-models.md en el repositorio.

Spec de métricas y artefactos: vault/spec/metrics.md en el repositorio.

Contratos HTTP de las APIs: vault/conocimiento/decision-apis.md en el repositorio.

Google Gemini Decisions API: https://aistudio.google.com/docs/decisions-api

TypeSafe System One API (Jev): https://docs.typesafe.ai/api/system-one

Esquema OpenAPI de TypeSafe: https://api.typesafe.ai/openapi.json

Ollama, capacidad de decisión: https://docs.ollama.com/capabilities/decision

Ollama v0.35.0, compilador de peticiones System One: https://github.com/ollama/ollama/blob/v0.35.0/decision/systemone.go

Brier, G. W. (1950). Verification of forecasts expressed in terms of probability. Monthly Weather Review, 78(1).

## Más de esta serie

Read this article in English (versión en inglés)

Leerlo en Medium

Código: el evaluador en GitHub

Parte 2 — Decision Models en Producción: cómo decidir cuándo usarlos, hacer pruebas shadow y construir un buen dataset

Parte 1 — De cero a experto en Decision Models

Gemini Decision 2: primeras impresiones desde el Early Access

Del Vibe Coding al Harness Engineering

LinkedIn: mi post sobre Decision Models en Producción

Si te ha servido, reenvíalo a quien esté peleándose con modelos de decisión, y si aún no estás suscrito, este es buen momento.

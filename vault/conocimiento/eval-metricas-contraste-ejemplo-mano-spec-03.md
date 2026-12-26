---
name: eval-metricas-contraste-ejemplo-mano-spec-03
description: Consultar al verificar las métricas del eval (acierto@1, acierto@5, MRR@10), la comparación entre buscadores o la regla del cruce: cómo se comprueban contra el ejemplo resuelto a mano de la spec 03.
metadata:
  tipo: metodologia
---

# Eval: métricas, comparación entre buscadores y cruce contra la spec 03

Cómo se verifican las métricas del benchmark, la convención de comparación entre
buscadores y la regla del cruce. Fuente de verdad:
[03-medicion.md](../../docs/specs/03-medicion.md), secciones «Qué se compara
(Métricas)», «Experimento cruzado» y «Cómo leer los resultados». Los índices
`vault/medicion/index.md` solo enlazan la spec; nunca la copian. Esta entrada
no duplica la spec: fija el criterio de verificación y enlaza.

## Métricas: contraste contra el ejemplo resuelto a mano

Criterio de aceptación A9 (`docs/specs/01-objetivo.md`): «Las métricas coinciden
con un ejemplo calculado a mano en los tests». La spec 03 fija las tres métricas:

- **acierto@1** (acierto en el primer resultado),
- **acierto@5** (acierto entre los 5 primeros),
- **MRR@10**,

en total, por grupo y por `style`, **siempre con el número de aciertos, no solo
el porcentaje**. El número de aciertos es obligatorio en cada nivel.

Ejemplo resuelto a mano (el caso que usa la prueba propia del eval): cuando la
respuesta correcta cae en la posición 2, se calcula a mano que

- acierto@1 = 0 (no está en el primer resultado),
- acierto@5 = 1 (sí está entre los 5 primeros),
- MRR@10 = 1/2 = 0,5 (inverso de su rank).

La prueba del eval fija estos valores esperados dentro del propio test y los
compara con lo que devuelve `Hit`/`MRR`, sin pedir ningún modelo ni red. El
criterio de contraste es: el cálculo a mano manda, y la implementación debe
reproducirlo; si no coincide, falla A9.

Por grupo y por `style` la verificación es análoga: cada fila aporta su rank, y
los recuentos por grupo y por `style` se comprueban contra los esperados calculados
a mano (número de aciertos y suma MRR), nunca solo contra un porcentaje.

## Convención de comparación entre buscadores

Fuente: spec 03, «Cómo leer los resultados». Para comparar dos buscadores se
cuentan las preguntas que **solo acierta uno** y las que **solo acierta el otro**.
Si la diferencia entre esos dos recuentos es de **5 o menos**, se escribe
«empate en esta muestra»; si es mayor, no hay empate. Ojo: el umbral es «5 o
menos» (≤ 5), no «menos de 5». Con 60 preguntas, cada una vale 1,7 puntos
(por grupo, 6,7), y son una orientación, no un benchmark.

## Regla del cruce (acierto@5)

Fuente: spec 03, «Experimento cruzado». Regla **fijada antes de medir**: se dirá
que un cruce «funciona en esta colección» si el **acierto@5 de cada cruce queda a
3 preguntas o menos del peor de los dos modelos por separado**; en cualquier otro
caso, «no lo hagas: reindexa». El umbral es «3 preguntas o menos» (≤ 3) contra el
**peor** de los modelos aislados, no contra el mejor ni contra la media. Todo a 768
dimensiones. Google no documenta este uso ni lo garantiza: es una pregunta, no una
recomendación.

## Resumen de umbrales

| Comprobación | Métrica | Umbral de la spec 03 |
|---|---|---|
| Cruce funciona | acierto@5 | a 3 preguntas o menos del peor modelo por separado (≤ 3) |
| Empate entre buscadores | preguntas que solo acierta uno | diferencia de 5 o menos («empate en esta muestra») |
| Métricas correctas | acierto@1/@5, MRR@10 | coinciden con el ejemplo calculado a mano (A9) |

## Tareas que la consumen

- Verificación de `Hit`/`MRR` y de los recuentos por grupo/`style` contra el
  ejemplo resuelto a mano (A9), en la prueba propia del eval.
- `CrossoverWorks` (regla del cruce a 3 preguntas o menos del peor modelo).
- `CompareSearchers` (empate a diferencia de 5 o menos, «empate en esta muestra»).
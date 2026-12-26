---
name: marcas-uso-vault
description: "Consultar antes de commitear, revisar diffs o limpiar el working tree del vault, cuando aparezcan bloques marcas: en el frontmatter o vault/meta/procedencia-marcas.json como cambios sin commit."
metadata:
  # tipo permitido: spec|decision|metodologia|pitfall|referencia|workflow|interfaz|pantalla|evidencia|historia
  lecturas: 6
  ultima_lectura: 2026-12-26T10:42:36.563359Z
  ultimo_uso_loop: 0
  tipo: pitfall
---

## Pregunta investigada

¿Qué son los cambios sin commit que aparecen en las notas de `vault/conocimiento/` y en `vault/meta/procedencia-marcas.json` después de ejecutar consultas `concilio vault`, y qué pasa si se tocan o se borran a ciegas?

## Conclusión

Las consultas `concilio vault` (por ejemplo `parecidas`) escriben marcas de uso en el frontmatter de las notas consultadas y el registro de procedencia en `vault/meta/procedencia-marcas.json`. Ambos son cambios de runtime del working tree, no contenido editorial: aparecen como diffs o untracked justo después de usar la herramienta sobre notas ya commiteadas.

Evidencia observada en este repositorio:

- `git diff HEAD -- vault/conocimiento/prefijos-textos.md` añade solo el bloque `marcas:` (`{id: d89b32443828, tipo: mencion, loop: 0, ...}`, más `ultima_marca` y `ultimo_uso_loop`) al frontmatter de la nota commiteada en 0f9fabb. El cuerpo de la nota no cambia.
- `git status --porcelain` lista `vault/meta/procedencia-marcas.json` como untracked; su contenido mapea nota → `{id de marca: objetivo}`.

Riesgo: tocar o borrar ambos a ciegas duplica o pierde marcas. Revertir el diff del frontmatter descarta la marca de uso registrada; borrar `procedencia-marcas.json` pierde la procedencia de todas las marcas y deja el frontmatter inconsistente con el registro. Ninguno de los dos se debe tratar como basura de un commit: son artefactos del mecanismo de marcas de `concilio vault` y su gestión pertenece a esa herramienta.

## Tareas que la consumen

Ninguna tarea concreta de este repositorio: es un pitfall transversal. Consultar en cualquier iteración que encuentre estos artefactos en `git status`/`git diff` y vaya a commitear o limpiar el working tree, para no revertirlos ni borrarlos sin criterio.

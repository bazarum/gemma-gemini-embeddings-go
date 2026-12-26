---
name: vault-usage-marks
description: "Read before committing or cleaning the vault, when notes show changes under marcas: or vault/meta/procedencia-marcas.json has changed."
metadata:
  lecturas: 6
  ultima_lectura: 2026-12-26T10:42:36.563359Z
  ultimo_uso_loop: 0
  tipo: pitfall
---

# Usage marks in the vault

Reading notes with `concilio vault` writes usage marks: a `marcas:` block in the frontmatter of the note, and its origin in `vault/meta/procedencia-marcas.json`. The text of the note does not change.

They show up as uncommitted changes, but they are not rubbish. Reverting one and not the other loses marks or leaves both files out of step. If a note is renamed, rename its key in the JSON file too.

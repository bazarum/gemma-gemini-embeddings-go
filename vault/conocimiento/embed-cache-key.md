---
name: embed-cache-key
description: "Read before judging a change to the cache key: why the identifier of a text is not enough."
metadata:
  tipo: decision
---

# Why the key covers the text and not its identifier

With a key made of the identifier, changing a text, its title or its prefix would return the old vector, and the figures would be wrong without any error. The key covers everything the model receives: see [the key of the vector cache](cache-key-sha256.md).

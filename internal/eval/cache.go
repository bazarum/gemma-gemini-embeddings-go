package eval

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"gemma-gemini-embeddings-go/internal/embed"
)

// kindNames gives a stable, path-safe name to each embed.Kind.
var kindNames = map[embed.Kind]string{
	embed.Query:     "query",
	embed.CodeQuery: "codequery",
	embed.Document:  "document",
}

// kindName returns the file-safe name of a kind.
func kindName(k embed.Kind) string {
	if n, ok := kindNames[k]; ok {
		return n
	}
	return fmt.Sprintf("kind%d", int(k))
}

// cachePath is the file holding the vector of one text, under cacheDir (a
// ".cache" directory). The key is a SHA-256 of the model, the number of
// dimensions requested and the exact text sent, prefix included (spec 05,
// "Cache"): changing a character of a text, its title or its prefix misses,
// changing nothing hits. The file name is the hex key, so no identifier,
// title or text appears in the cache.
func cachePath(cacheDir string, modelName string, t embed.Text, dim int) string {
	return filepath.Join(cacheDir, modelName, kindName(t.Kind), cacheKey(modelName, t, dim)+".vec")
}

// cacheKey returns the SHA-256 hex key of one text: model, dimension
// requested and the exact prefixed text (prefix included).
func cacheKey(modelName string, t embed.Text, dim int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%s", modelName, dim, embed.TextString(t))))
	return fmt.Sprintf("%x", sum)
}

// encodeVec writes vectors in float32 little-endian, one value per 4 bytes.
func encodeVec(vecs [][]float32) ([]byte, error) {
	n := 0
	for _, v := range vecs {
		n += len(v)
	}
	buf := make([]byte, 0, n*4)
	tmp := make([]byte, 4)
	for _, v := range vecs {
		for _, f := range v {
			binary.LittleEndian.PutUint32(tmp, math.Float32bits(f))
			buf = append(buf, tmp...)
		}
	}
	return buf, nil
}

// decodeVec reads float32 little-endian values back into one vector.
func decodeVec(data []byte) []float32 {
	if len(data)%4 != 0 {
		return nil
	}
	out := make([]float32, len(data)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[i*4:]))
	}
	return out
}

// CachedEmbed returns one vector per text, asking the embedder only for the
// texts whose vector is not already in the cache. Vectors are stored as
// float32 files under cacheDir (a ".cache" directory), one file per text,
// keyed by a SHA-256 of the model, the dimension requested and the exact
// prefixed text. Only the full vector is stored: smaller sizes are computed
// from it (spec 05, "Cache"). A corrupt file, or one with the wrong size,
// counts as missing. When the cache is complete no vector is asked to the
// embedder again (acceptance criterion A8).
func CachedEmbed(ctx context.Context, e embed.Embedder, texts []embed.Text, cacheDir string) ([][]float32, error) {
	fullDim, err := fullDimOf(e)
	if err != nil {
		return nil, err
	}
	out := make([][]float32, len(texts))
	missing := make([]int, 0, len(texts))

	for i, t := range texts {
		vec, err := readCache(cacheDir, e.Name(), t, fullDim)
		if err != nil {
			return nil, err
		}
		if vec == nil {
			missing = append(missing, i)
			continue
		}
		out[i] = vec
	}

	if len(missing) > 0 {
		ask := make([]embed.Text, len(missing))
		for j, i := range missing {
			ask[j] = texts[i]
		}
		vecs, err := e.Embed(ctx, ask)
		if err != nil {
			return nil, err
		}
		if len(vecs) != len(ask) {
			return nil, fmt.Errorf("embedder returned %d vectors for %d texts", len(vecs), len(ask))
		}
		for j, i := range missing {
			vec := vecs[j]
			if len(vec) != fullDim {
				return nil, fmt.Errorf("embedder returned a %d-dimensional vector for text %q, want %d",
					len(vec), texts[i].ID, fullDim)
			}
			out[i] = vec
			if err := writeCache(cacheDir, e.Name(), texts[i], vec); err != nil {
				return nil, err
			}
		}
	}

	return out, nil
}

// fullDimOf returns the number of dimensions the embedder's vectors have,
// derived from the model name: the embedder contract does not expose it and
// the cache key needs it, so no request is made just to ask. The values are
// the models' own (spec 02): EmbeddingGemma 2 outputs 768 and Gemini
// Embedding 2 is requested at 3,072. A vector whose length differs from
// this fails loudly when it arrives.
func fullDimOf(e embed.Embedder) (int, error) {
	if d, ok := sizes[e.Name()]; ok {
		return d[0], nil
	}
	return 0, fmt.Errorf("eval: no full dimension known for model %q", e.Name())
}

// readCache returns the cached vector of t, or nil when there is no entry.
// A corrupt file, or one with the wrong size, counts as missing: the text
// is asked to the embedder again and the file is overwritten.
func readCache(cacheDir string, modelName string, t embed.Text, dim int) ([]float32, error) {
	data, err := os.ReadFile(cachePath(cacheDir, modelName, t, dim))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	vec := decodeVec(data)
	if len(vec) != dim {
		// Wrong size: corrupt, counts as missing.
		return nil, nil
	}
	return vec, nil
}

// writeCache stores one vector as float32 under cacheDir.
func writeCache(cacheDir string, modelName string, t embed.Text, vec []float32) error {
	data, err := encodeVec([][]float32{vec})
	if err != nil {
		return err
	}
	dir := filepath.Join(cacheDir, modelName, kindName(t.Kind))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := cachePath(cacheDir, modelName, t, len(vec))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

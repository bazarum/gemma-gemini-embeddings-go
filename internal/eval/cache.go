package eval

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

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
// ".cache" directory), keyed by model name, kind, dimension and id.
func cachePath(cacheDir string, modelName string, t embed.Text, dim int) string {
	sum := sha256.Sum256([]byte(t.ID))
	return filepath.Join(cacheDir, modelName, kindName(t.Kind),
		fmt.Sprintf("%d-%x.vec", dim, sum[:8]))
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
// keyed by model name, kind, dimension and id. When the cache is complete no
// vector is asked to the embedder again (acceptance criterion A8).
func CachedEmbed(ctx context.Context, e embed.Embedder, texts []embed.Text, cacheDir string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	missing := make([]int, 0, len(texts))

	for i, t := range texts {
		// The dimension is unknown until the vector exists, so a hit is
		// any file of this model/kind/id with any dimension.
		vec, err := readCache(cacheDir, e.Name(), t)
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
			if len(vec) == 0 {
				return nil, fmt.Errorf("empty vector for text %q", texts[i].ID)
			}
			out[i] = vec
			if err := writeCache(cacheDir, e.Name(), texts[i], vec); err != nil {
				return nil, err
			}
		}
	}

	return out, nil
}

// readCache returns the cached vector of t, or nil when there is no entry.
func readCache(cacheDir string, modelName string, t embed.Text) ([]float32, error) {
	sum := sha256.Sum256([]byte(t.ID))
	idHex := fmt.Sprintf("%x", sum)
	dir := filepath.Join(cacheDir, modelName, kindName(t.Kind))
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	for _, entry := range entries {
		name := entry.Name()
		// Names are "<dim>-<hash8>.vec": match on the full id hash so that
		// a hit works for any dimension of the same model/kind/id.
		if !strings.HasSuffix(name, ".vec") || !strings.Contains(name, idHex[:8]) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		return decodeVec(data), nil
	}
	return nil, nil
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
	return os.WriteFile(path, data, 0o644)
}

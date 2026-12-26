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

// cacheKey returns the SHA-256 of the cache key: the model and the exact
// prefixed text sent (spec 05, "Cache"). The kind and the dimension live
// in the file name, and the hash input keeps a separator so changing one
// part cannot collide with a change in another. The hash covers the full
// digest so a changed text never matches an old file.
func cacheKey(modelName string, t embed.Text) [sha256.Size]byte {
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s", modelName, embed.TextString(t))
	return sha256.Sum256(h.Sum(nil))
}

// cachePath is the file holding the vector of one text, under cacheDir (a
// ".cache" directory), under the model and kind directories, named by the
// dimension and the SHA-256 over model, dimensions and the exact prefixed
// text.
func cachePath(cacheDir string, modelName string, t embed.Text, dim int) string {
	sum := cacheKey(modelName, t)
	return filepath.Join(cacheDir, modelName, kindName(t.Kind),
		fmt.Sprintf("%d-%x.vec", dim, sum))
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
// keyed by model and exact prefixed text; the dimension asked goes in the
// file name through the SHA-256 key. When the cache is complete no vector is
// asked to the embedder again (acceptance criterion A8).
func CachedEmbed(ctx context.Context, e embed.Embedder, texts []embed.Text, cacheDir string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	missing := make([]int, 0, len(texts))

	// The dimension requested is unknown until the vector exists (it is
	// the embedder's full output), so a hit is any file of this model/kind
	// whose key hashes to the exact prefixed text.
	readBytes := map[[sha256.Size]byte][]byte{}
	for i, t := range texts {
		vec, err := readCacheForKey(cacheDir, e.Name(), t, &readBytes)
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

// readCacheForKey returns the cached vector of t, or nil when there is no
// entry whose file hash matches cacheKey. A corrupt file or one with the
// wrong size counts as missing (spec 05, "Cache"): its vector is not
// returned and it will be re-asked. Files are read at most once per text
// through the read-bytes cache.
func readCacheForKey(cacheDir string, modelName string, t embed.Text, readBytes *map[[sha256.Size]byte][]byte) ([]float32, error) {
	sum := cacheKey(modelName, t)
	if v, ok := (*readBytes)[sum]; ok {
		return decodeVec(v), nil
	}
	dir := filepath.Join(cacheDir, modelName, kindName(t.Kind))
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			(*readBytes)[sum] = nil
			return nil, nil
		}
		return nil, err
	}
	for _, entry := range entries {
		name := entry.Name()
		// Names are "<dim>-<keyhash>.vec": match on the key hash so that
		// a hit works for any dimension of the same model and exact text.
		if !strings.HasSuffix(name, ".vec") || !strings.Contains(name, fmt.Sprintf("%x", sum)) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		(*readBytes)[sum] = data
		vec := decodeVec(data)
		if len(vec) == 0 {
			return nil, nil
		}
		return vec, nil
	}
	(*readBytes)[sum] = nil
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

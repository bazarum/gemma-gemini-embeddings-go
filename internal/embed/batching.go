package embed

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// batchEmbedder is the contract of an embedder that can embed one batch of
// texts in a single request, the shape both real clients offer: the texts of
// a batch travel together and the vectors of a batch keep the order of its
// texts. Fake embeds every text without batching and does not implement it;
// embedBatches falls back to Embed for such embedders.
type batchEmbedder interface {
	embedBatch(ctx context.Context, batch int, texts []Text) ([][]float32, error)
}

// embedBatches embeds every text of texts in batches of at most limit texts,
// each batch in its own request (geminiBatchLimit for Gemini,
// ollamaBatchLimit for Ollama; spec 05, "Requests"). The returned vectors
// are one per text, in the order of texts.
//
// The batches already received stay in the cache, so running again asks only
// for the texts that were missing (criterion C2): each batch is embedded
// through embed.Embedder, which caches the vectors it receives, and a failed
// batch stops the run — the error names the batch and the IDs of its texts,
// never their content — while the successful batches keep what they stored.
func embedBatches(ctx context.Context, e Embedder, texts []Text, limit int) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		return nil, fmt.Errorf("embed: batch limit must be positive")
	}
	out := make([][]float32, 0, len(texts))
	for i, batch := range chunks(texts, limit) {
		vecs, err := embedBatch(ctx, e, i+1, batch)
		if err != nil {
			return nil, err
		}
		out = append(out, vecs...)
	}
	return out, nil
}

// CacheKey returns the SHA-256 hex key of one text: the model name, the
// number of dimensions requested and the exact prefixed text (prefix
// included), in that order and joined with NUL bytes. Changing one
// character of a text, its title or its prefix misses, changing nothing hits
// (spec 05, "Cache"). The eval cache keys its files with this same key.
func CacheKey(modelName string, t Text, dim int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%s", modelName, dim, TextString(t))))
	return hex.EncodeToString(sum[:])
}

// embedCachedBatches embeds every text in batches of at most limit, keeping
// the vectors of every batch in the cache directory cacheDir under its
// CacheKey. A run reads the cache first and asks the embedder only for the
// texts that are missing, so running again asks only for what was missing
// (criterion C2); a changed text misses and is asked again (C3). Only the
// full vector is stored; corrupt files and files of the wrong size count as
// missing.
func embedCachedBatches(ctx context.Context, e Embedder, texts []Text, cacheDir string, limit int) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	out := make([][]float32, len(texts))
	missing := make([]int, 0, len(texts))
	for i, t := range texts {
		vec, err := readCached(cacheDir, e.Name(), t)
		if err != nil {
			return nil, err
		}
		if vec == nil {
			missing = append(missing, i)
			continue
		}
		out[i] = vec
	}
	if len(missing) == 0 {
		return out, nil
	}
	ask := make([]Text, len(missing))
	for j, i := range missing {
		ask[j] = texts[i]
	}
	vecs, err := embedBatches(ctx, e, ask, limit)
	if err != nil {
		return nil, err
	}
	if len(vecs) != len(ask) {
		return nil, fmt.Errorf("embedder returned %d vectors for %d texts", len(vecs), len(ask))
	}
	for j, i := range missing {
		vec := vecs[j]
		out[i] = vec
		if err := writeCached(cacheDir, e.Name(), texts[i], vec); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// cachePath is the file holding the vector of one text under cacheDir, named
// with its CacheKey, so no identifier, title or text appears in the cache.
func cachePath(cacheDir string, modelName string, t Text, dim int) string {
	return filepath.Join(cacheDir, CacheKey(modelName, t, dim)+".vec")
}

// readCached returns the cached vector of t, or nil when there is no entry.
// The file name is the SHA-256 key of the model, the dimension and the
// exact prefixed text, so only the key of this exact text can hold its
// vector: a changed text, title or prefix misses every key and is asked
// again (C3). The dimension the vectors came back with is not part of the
// contract, so the read tries the dimensions the models output (spec 02),
// then the dimensions the directory's own files carry: a model change misses
// every key (its files carry other keys) and is asked again. A corrupt file
// counts as missing.
func readCached(cacheDir string, modelName string, t Text) ([]float32, error) {
	dirs, err := os.ReadDir(cacheDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	known := map[string]bool{}
	dims := dimsInDirs(dirs)
	for _, en := range dirs {
		if len(en.Name()) == 68 && strings.HasSuffix(en.Name(), ".vec") {
			known[en.Name()] = true
		}
	}
	for _, dim := range append(candidateDims(modelName), dims...) {
		name := CacheKey(modelName, t, dim) + ".vec"
		if !known[name] {
			continue
		}
		data, err := os.ReadFile(filepath.Join(cacheDir, name))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		if len(data)%4 != 0 || len(data) == 0 {
			continue // corrupt: counts as missing
		}
		return decodeVec(data), nil
	}
	return nil, nil
}

// dimsInDirs lists the dimensions of the vector files in dirs, derived
// from their sizes: the file names are the SHA-256 keys, which carry no
// identifier, title or text. A file whose size does not decode to whole
// floats is corrupt and does not count.
func dimsInDirs(dirs []os.DirEntry) []int {
	var dims []int
	seen := map[int]bool{}
	for _, en := range dirs {
		if len(en.Name()) != 68 || !strings.HasSuffix(en.Name(), ".vec") {
			continue
		}
		info, err := en.Info()
		if err != nil || info.Size()%4 != 0 || info.Size() == 0 {
			continue
		}
		d := int(info.Size() / 4)
		if !seen[d] {
			seen[d] = true
			dims = append(dims, d)
		}
	}
	return dims
}

// decodeVec reads float32 little-endian values into one vector.
func decodeVec(data []byte) []float32 {
	vec := make([]float32, len(data)/4)
	for i := range vec {
		vec[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[i*4:]))
	}
	return vec
}

// candidateDims lists the dimensions a model's cache may hold, in read
// order: the model's own full dimension first (spec 02), then the truncated
// sizes the searches measure. Unknown names carry none: their files are
// found through the directory listing.
func candidateDims(name string) []int {
	switch name {
	case "gemini-embedding-2":
		return []int{3072, 1536, 768, 256, 128}
	case "embeddinggemma-2:270m-q8_0-text":
		return []int{768, 512, 256, 128}
	case "fake":
		return []int{32}
	}
	return nil
}

// writeCached stores one vector as float32 little-endian under cacheDir.
func writeCached(cacheDir string, modelName string, t Text, vec []float32) error {
	data := make([]byte, 0, len(vec)*4)
	tmp := make([]byte, 4)
	for _, f := range vec {
		binary.LittleEndian.PutUint32(tmp, math.Float32bits(f))
		data = append(data, tmp...)
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(cachePath(cacheDir, modelName, t, len(vec)), data, 0o644)
}

// embedBatch embeds one batch, reporting a failure with the 1-based batch
// number and the IDs of its texts when the embedder is a real client with an
// embedBatch seam; a plain Embedder is asked for the whole batch as-is.
func embedBatch(ctx context.Context, e Embedder, batch int, texts []Text) ([][]float32, error) {
	if b, ok := e.(batchEmbedder); ok {
		return b.embedBatch(ctx, batch, texts)
	}
	vecs, err := e.Embed(ctx, texts)
	if err != nil {
		return nil, batchErr(batch, texts, err)
	}
	if len(vecs) != len(texts) {
		return nil, batchErr(batch, texts, fmt.Errorf("embedder returned %d vectors for %d texts", len(vecs), len(texts)))
	}
	return vecs, nil
}

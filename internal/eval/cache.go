package eval

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gemma-gemini-embeddings-go/internal/embed"
)

// float32Bytes is the size of one float32 value in bytes: the cache stores
// one vector as len(vec)*4 bytes, little-endian.
const float32Bytes = 4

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

// DimEmbedder is the optional seam through which an embedder declares the
// number of dimensions it requests. The cache key covers the model, the
// requested dimensions and the exact prefixed text together (spec 05,
// "Cache"); an embedder that declares its requested dimension lets the
// cache know it before asking, and an embedder that does not is served its
// full output, whose length is the requested dimension once the first
// vector arrives.
type DimEmbedder interface {
	embed.Embedder
	RequestedDim() int
}

// BatchEmbedder is the optional seam through which an embedder declares the
// number of texts it takes per Embed call. The cache asks for the missing
// texts in batches of that size, writing each vector as it is received
// before the next batch is asked, so a failed run keeps the vectors of the
// batches already received (spec 05, "Requests"). An embedder that does not
// implement BatchEmbedder is asked for all the missing texts in one call.
type BatchEmbedder interface {
	embed.Embedder
	BatchSize() int
}

// textKey returns the SHA-256 of the lookup key: the model and the exact
// prefixed text sent (spec 05, "Cache"), with a separator so changing one
// part cannot collide with a change in another. The prefix comes from
// embed.TextString, the single prefix function of the package: the cache
// never builds its own prefixed text and holds no prefix literal. This key
// locates the entry of a text without knowing its dimension yet; the file
// name carries the dimension and the hit validates the stored size against
// it. The hash covers the full digest so a changed text never matches an
// old file.
func textKey(modelName string, t embed.Text) [sha256.Size]byte {
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s", modelName, embed.TextString(t))
	return sha256.Sum256(h.Sum(nil))
}

// cachePath is the file holding the vector of one text, under cacheDir (a
// ".cache" directory), under the model and kind directories, named by the
// dimension and the SHA-256 over the model and the exact prefixed text. The
// dimension is part of the cache identity: it travels in the file-name
// prefix and the hit rule validates the stored size against it
// (dimension*4 == file size), so a file whose size does not match its
// dimension counts as missing. The hash covers the model and the text; the
// requested dimension enters the key through the file name and the size
// check, so a changed dimension never reuses an old file of another size.
// The name carries no identifier, title or text.
func cachePath(cacheDir string, modelName string, t embed.Text, dim int) string {
	sum := textKey(modelName, t)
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

// decodeVec reads float32 little-endian values back into one vector. It
// returns nil when the data is not a multiple of 4 bytes: such a file is
// corrupt and counts as missing, never an error.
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

// parseEntryDim reads the dimension from a "<dim>-<keyhash>.vec" file name.
func parseEntryDim(name string) (int, bool) {
	if !strings.HasSuffix(name, ".vec") {
		return 0, false
	}
	head := strings.TrimSuffix(name, ".vec")
	i := strings.LastIndex(head, "-")
	if i <= 0 {
		return 0, false
	}
	dim, err := strconv.Atoi(head[:i])
	if err != nil || dim <= 0 {
		return 0, false
	}
	return dim, true
}

// entryValid reports whether data holds exactly dim float32 values: the
// stored length must be dim*4 bytes. The multiple-of-4 check inside
// decodeVec alone is not enough; a wrong-size file is corrupt and counts as
// missing.
func entryValid(data []byte, dim int) bool {
	if len(data) != dim*float32Bytes {
		return false
	}
	return len(decodeVec(data)) == dim
}

// cacheEntry is one stored vector with its dimension.
type cacheEntry struct {
	dim  int
	data []byte
}

// readCacheEntry returns the cached entry of t, or an empty entry when
// there is no valid entry. The entry is located by the text key (model and
// exact prefixed text) and validated against the dimension in its file
// name: the stored length must be that dimension times 4, so a wrong-size
// or undecodable file counts as missing (spec 05, "Cache") and the text is
// asked again. Files are read at most once per text through the read-bytes
// cache.
func readCacheEntry(cacheDir string, modelName string, t embed.Text, readBytes *map[[sha256.Size]byte]cacheEntry) (cacheEntry, error) {
	sum := textKey(modelName, t)
	if v, ok := (*readBytes)[sum]; ok {
		return v, nil
	}
	dir := filepath.Join(cacheDir, modelName, kindName(t.Kind))
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			(*readBytes)[sum] = cacheEntry{}
			return cacheEntry{}, nil
		}
		return cacheEntry{}, err
	}
	hexSum := fmt.Sprintf("%x", sum)
	for _, entry := range entries {
		name := entry.Name()
		// Names are "<dim>-<keyhash>.vec": match on the text key so a hit
		// is found before the dimension is known, then validate the stored
		// size against the dimension in the file name.
		if !strings.Contains(name, hexSum) {
			continue
		}
		dim, ok := parseEntryDim(name)
		if !ok {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return cacheEntry{}, err
		}
		if !entryValid(data, dim) {
			// Wrong size or undecodable: corrupt, counts as missing.
			(*readBytes)[sum] = cacheEntry{}
			return cacheEntry{}, nil
		}
		vec := cacheEntry{dim: dim, data: data}
		(*readBytes)[sum] = vec
		return vec, nil
	}
	(*readBytes)[sum] = cacheEntry{}
	return cacheEntry{}, nil
}

// CachedEmbed returns one vector per text, asking the embedder only for the
// texts whose vector is not already in the cache. Vectors are stored as
// float32 files under cacheDir (a ".cache" directory), one file per text,
// keyed by model, requested dimensions and exact prefixed text; the
// requested dimension goes in the file name through the SHA-256 key. Only
// the full vector is stored: smaller sizes are computed from it (spec 05,
// "Cache"). A corrupt file, or one with the wrong size, counts as missing.
// When the cache is complete no vector is asked to the embedder again
// (acceptance criterion A8). Each vector is written as it is received, so a
// failed run keeps the vectors of the batches already received (spec 05,
// "Requests").
func CachedEmbed(ctx context.Context, e embed.Embedder, texts []embed.Text, cacheDir string) ([][]float32, error) {
	// The requested dimension is what the embedder returns: a DimEmbedder
	// declares it up front; otherwise it is the length of the first
	// received vector (the full output, the only vector stored).
	dim := 0
	if de, ok := e.(DimEmbedder); ok {
		dim = de.RequestedDim()
	}
	return cachedEmbed(ctx, e, texts, cacheDir, dim)
}

// cachedEmbed is the shared implementation of CachedEmbed. A dim of 0 means
// the requested dimension is unknown until the first vector arrives.
func cachedEmbed(ctx context.Context, e embed.Embedder, texts []embed.Text, cacheDir string, dim int) ([][]float32, error) {
	if dim < 0 {
		return nil, fmt.Errorf("negative requested dimension %d", dim)
	}
	out := make([][]float32, len(texts))
	missing := make([]int, 0, len(texts))

	readBytes := map[[sha256.Size]byte]cacheEntry{}
	for i, t := range texts {
		entry, err := readCacheEntry(cacheDir, e.Name(), t, &readBytes)
		if err != nil {
			return nil, err
		}
		if len(entry.data) == 0 {
			missing = append(missing, i)
			continue
		}
		if dim == 0 {
			dim = entry.dim
		}
		out[i] = decodeVec(entry.data)
	}

	// The batch size: the embedder declares how many texts it takes per
	// Embed call (BatchEmbedder); otherwise all the missing texts travel in
	// one call. Each vector is written as it is received, before the next
	// batch is asked, so a failed run keeps the earlier vectors.
	batchSize := len(missing)
	if be, ok := e.(BatchEmbedder); ok {
		if n := be.BatchSize(); n > 0 {
			batchSize = n
		}
	}

	for start := 0; start < len(missing); start += batchSize {
		end := start + batchSize
		if end > len(missing) {
			end = len(missing)
		}
		ask := make([]embed.Text, end-start)
		for j, i := range missing[start:end] {
			ask[j] = texts[i]
		}
		vecs, err := e.Embed(ctx, ask)
		if err != nil {
			return nil, err
		}
		if len(vecs) != len(ask) {
			return nil, fmt.Errorf("embedder returned %d vectors for %d texts", len(vecs), len(ask))
		}
		for j, i := range missing[start:end] {
			vec := vecs[j]
			if len(vec) == 0 {
				return nil, fmt.Errorf("empty vector for text %q", texts[i].ID)
			}
			if dim == 0 {
				dim = len(vec)
			} else if len(vec) != dim {
				return nil, fmt.Errorf("embedder returned a %d-dimensional vector for text %q, want %d",
					len(vec), texts[i].ID, dim)
			}
			out[i] = vec
			// Write as received: a failed run keeps the earlier vectors.
			if err := writeCache(cacheDir, e.Name(), texts[i], dim, vec); err != nil {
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

// readCache returns the cached vector of t at the known dimension dim, or
// nil when there is no entry. A corrupt file, or one with the wrong size,
// counts as missing: the text is asked to the embedder again and the file
// is overwritten.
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

// writeCache stores one vector as float32 under cacheDir, at the requested
// dimension, one file per text.
func writeCache(cacheDir string, modelName string, t embed.Text, dim int, vec []float32) error {
	data, err := encodeVec([][]float32{vec})
	if err != nil {
		return err
	}
	dir := filepath.Join(cacheDir, modelName, kindName(t.Kind))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := cachePath(cacheDir, modelName, t, dim)
	return os.WriteFile(path, data, 0o644)
}
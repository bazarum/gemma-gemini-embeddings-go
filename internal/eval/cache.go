package eval

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"

	"gemma-gemini-embeddings-go/internal/embed"
)

// cachePath names the file of one vector with the SHA-256 of the model, the
// dimensions requested and the exact text sent, prefix included. Changing any
// of them asks for the vector again.
func cachePath(dir, model string, dims int, t embed.Text) string {
	key := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%s", model, dims, embed.TextString(t))))
	return filepath.Join(dir, fmt.Sprintf("%x.vec", key))
}

// CachedEmbed returns one vector of dims dimensions per text, asking e only
// for those that are not in dir, and how many it asked for. Every batch is
// saved as it arrives, so running again after a failure continues from there.
func CachedEmbed(ctx context.Context, e embed.Embedder, dims int, texts []embed.Text, dir string) ([][]float32, int, error) {
	out := make([][]float32, len(texts))
	var missing []int
	var ask []embed.Text
	for i, t := range texts {
		v, err := readVector(cachePath(dir, e.Name(), dims, t), dims)
		if err != nil {
			return nil, 0, err
		}
		if v == nil {
			missing = append(missing, i)
			ask = append(ask, t)
			continue
		}
		out[i] = v
	}
	if len(ask) == 0 {
		return out, 0, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, 0, err
	}

	got := 0
	received := func(start int, vectors [][]float32) error {
		for j, v := range vectors {
			i := missing[start+j]
			if len(v) != dims {
				return fmt.Errorf("%s returned %d dimensions for %s, want %d", e.Name(), len(v), texts[i].ID, dims)
			}
			if err := writeVector(cachePath(dir, e.Name(), dims, texts[i]), v); err != nil {
				return err
			}
			out[i] = v
			got++
		}
		return nil
	}

	var err error
	if b, ok := e.(embed.BatchEmbedder); ok {
		err = b.EmbedBatches(ctx, ask, received)
	} else {
		var vectors [][]float32
		if vectors, err = e.Embed(ctx, ask); err == nil && len(vectors) == len(ask) {
			err = received(0, vectors)
		}
	}
	if err != nil {
		return nil, got, err
	}
	if got != len(ask) {
		return nil, got, fmt.Errorf("%s returned %d vectors for %d texts", e.Name(), got, len(ask))
	}
	return out, got, nil
}

// readVector returns nil when the file is missing or has the wrong size.
func readVector(path string, dims int) ([]float32, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(data) != VectorBytes(dims) {
		return nil, nil
	}
	v := make([]float32, dims)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[i*4:]))
	}
	return v, nil
}

func writeVector(path string, v []float32) error {
	data := make([]byte, 0, VectorBytes(len(v)))
	for _, x := range v {
		data = binary.LittleEndian.AppendUint32(data, math.Float32bits(x))
	}
	return writeFile(path, data)
}

// writeFile replaces path in one step, so a failure never leaves half a file.
func writeFile(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

package embed

import "context"

// Kind indicates the prefix format used for a text, per docs/specs/02-architecture.md.
type Kind int

// Kinds of text sent to the embedder; prefix literals live in prefix.go.
const (
	Query     Kind = iota // question: "task: search result | query: <content>"
	CodeQuery             // question about code: "task: code retrieval | query: <content>"
	Document              // document: "title: <title> | text: <content>", "none" if no title
)

// Text is one item to embed.
type Text struct {
	ID, Title, Body string
	Kind            Kind
}

// Embedder turns texts into vectors: one vector per text, in the same order
// and without truncation. A mismatch between vectors and texts is an error.
type Embedder interface {
	Name() string
	Embed(ctx context.Context, texts []Text) ([][]float32, error)
}

// BatchEmbedder is an Embedder that hands over each batch as soon as it
// arrives, so a run that fails later keeps what it already received. start is
// the position in texts of the first vector.
type BatchEmbedder interface {
	Embedder
	EmbedBatches(ctx context.Context, texts []Text, received func(start int, vectors [][]float32) error) error
}

package embed

import "context"

// Kind indicates the prefix format used for a text, per docs/specs/02-arquitectura.md.
type Kind int

// Kinds of text sent to the embedder.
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

// prefix builds the text sent to the model for t, using the literal formats
// fixed by docs/specs/02-arquitectura.md:
//
//	Query:     "task: search result | query: <content>"
//	CodeQuery: "task: code retrieval | query: <content>"
//	Document:  "title: <title> | text: <content>", with "none" when there is no title
func prefix(t Text) string {
	panic("no implementado")
}
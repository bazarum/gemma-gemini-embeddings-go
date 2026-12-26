package embed

import "testing"

// TestPrefixTable checks every Kind against the exact literals recorded in
// vault/conocimiento/embed-contrato-y-prefijos.md (from the «Prefijos» table
// of docs/specs/02-arquitectura.md).
func TestPrefixTable(t *testing.T) {
	tests := []struct {
		name string
		text Text
		want string
	}{
		{
			name: "query",
			text: Text{ID: "q1", Body: "¿cómo se instala Go?", Kind: Query},
			want: "task: search result | query: ¿cómo se instala Go?",
		},
		{
			name: "code query",
			text: Text{ID: "q2", Body: "cómo leer un fichero en Go", Kind: CodeQuery},
			want: "task: code retrieval | query: cómo leer un fichero en Go",
		},
		{
			name: "document with title",
			text: Text{ID: "d1", Title: "Guía de Go", Body: "contenido", Kind: Document},
			want: "title: Guía de Go | text: contenido",
		},
		{
			name: "document without title",
			text: Text{ID: "d2", Body: "contenido", Kind: Document},
			want: "title: none | text: contenido",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := TextString(tc.text); got != tc.want {
				t.Errorf("TextString() = %q, want %q", got, tc.want)
			}
		})
	}
}
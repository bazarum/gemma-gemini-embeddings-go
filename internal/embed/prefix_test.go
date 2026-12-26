package embed

import "testing"

// TestPrefixTable checks every Kind against the exact literals recorded in
// vault/conocimiento/embed-contract-and-prefixes.md (from the "Prefixes" table
// of docs/specs/02-architecture.md).
func TestPrefixTable(t *testing.T) {
	tests := []struct {
		name string
		text Text
		want string
	}{
		{
			name: "query",
			text: Text{ID: "q1", Body: "how do I install Go?", Kind: Query},
			want: "task: search result | query: how do I install Go?",
		},
		{
			name: "code query",
			text: Text{ID: "q2", Body: "how to read a file in Go", Kind: CodeQuery},
			want: "task: code retrieval | query: how to read a file in Go",
		},
		{
			name: "document with title",
			text: Text{ID: "d1", Title: "Go guide", Body: "content", Kind: Document},
			want: "title: Go guide | text: content",
		},
		{
			name: "document without title",
			text: Text{ID: "d2", Body: "content", Kind: Document},
			want: "title: none | text: content",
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

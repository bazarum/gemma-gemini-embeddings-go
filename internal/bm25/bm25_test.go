package bm25

import (
	"reflect"
	"testing"
)

func TestSearchRanksRelevantDocumentFirst(t *testing.T) {
	corpus := []string{
		"the cat sat on the mat",
		"the dog played in the park",
		"dogs and cats are common pets",
	}
	got := Search("cat", corpus, 3)
	if len(got) == 0 || got[0] != 0 {
		t.Fatalf("Search(\"cat\", corpus, 3) = %v, want index 0 first", got)
	}
}

func TestSearchExcludesNonMatchingDocuments(t *testing.T) {
	corpus := []string{
		"the cat sat on the mat",
		"the dog played in the park", // no query term
	}
	got := Search("cat", corpus, 5)
	want := []int{0}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Search returned %v, want %v (zero-score docs excluded)", got, want)
	}
}

func TestSearchRespectsK(t *testing.T) {
	corpus := []string{
		"alpha beta",
		"alpha gamma",
		"alpha delta",
	}
	got := Search("alpha", corpus, 2)
	if len(got) != 2 {
		t.Fatalf("Search k=2 returned %v, want 2 results", got)
	}
}

func TestSearchEdgeCases(t *testing.T) {
	if got := Search("anything", nil, 5); len(got) != 0 {
		t.Errorf("Search on nil corpus = %v, want empty", got)
	}
	if got := Search("", []string{"cat"}, 5); len(got) != 0 {
		t.Errorf("Search with empty query = %v, want empty", got)
	}
	if got := Search("cat", []string{"dog"}, 5); len(got) != 0 {
		t.Errorf("Search with no match = %v, want empty", got)
	}
	if got := Search("cat", []string{"cat"}, -1); len(got) != 0 {
		t.Errorf("Search k=-1 = %v, want empty", got)
	}
	if got := Search("cat", []string{"cat"}, 0); len(got) != 0 {
		t.Errorf("Search k=0 = %v, want empty", got)
	}
}

func TestSearchCaseInsensitive(t *testing.T) {
	corpus := []string{"Cat Sats", "dogs run"}
	got := Search("CAT", corpus, 5)
	want := []int{0}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Search(\"CAT\", corpus, 5) = %v, want %v", got, want)
	}
}

func TestSearchTieBrokenByLowerIndex(t *testing.T) {
	corpus := []string{"alpha", "alpha", "beta"}
	got := Search("alpha", corpus, 10)
	want := []int{0, 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Search tie = %v, want %v", got, want)
	}
}

func TestSearchRanksRareTermHigher(t *testing.T) {
	// "zebra" appears in only one document; BM25 must rank it first
	// over documents matching only the common term.
	corpus := []string{
		"the cat and the dog",
		"the cat chases the cat",
		"a zebra crossed the road",
	}
	got := Search("cat zebra", corpus, 3)
	if len(got) == 0 || got[0] != 2 {
		t.Fatalf("Search(\"cat zebra\", corpus, 3) = %v, want index 2 first", got)
	}
}

func TestTokenize(t *testing.T) {
	got := tokenize("Hello, World! go 1.26")
	want := []string{"hello", "world", "go", "1", "26"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tokenize = %v, want %v", got, want)
	}
	if got := tokenize("  "); len(got) != 0 {
		t.Fatalf("tokenize blanks = %v, want empty", got)
	}
}

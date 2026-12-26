// Package queries holds the tests that verify the rules of
// testdata/queries.jsonl defined in docs/specs/03-measurement.md: every line is a
// JSON object with exactly the required keys, ids are unique per
// question (no id == answer_id == group_id equality is required), the counts
// and styles per group are as frozen, and every answer_id/group_id points to
// an existing corpus text whose group matches the language and kind fixed by
// the query group label. No network, no credentials.
package queries

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

const (
	queriesPath = "../../testdata/queries.jsonl"
	corpusPath  = "../../testdata/corpus.jsonl"

	totalLines       = 60
	linesPerGroup    = 15
	literalPerGrp    = 7
	paraphrasePerGrp = 8
	codeQueryCount   = 15
)

// requiredFields are the exact keys every query line must carry.
var requiredFields = []string{"id", "group", "question", "answer_id", "group_id", "style", "kind"}

// queryGroups are the four frozen group labels of spec 03.
var queryGroups = []string{"es-es", "en-en", "es-en", "code"}

// expectedCorpusGroup maps each query group to the corpus group (language and
// kind) that its answer_id must point to: es-es asks in Spanish for a text in
// Spanish, en-en for a text in English, es-en asks in Spanish for a text in
// English, and code asks for a Go text.
var expectedCorpusGroup = map[string]string{
	"es-es": "es",
	"en-en": "en",
	"es-en": "en",
	"code":  "go",
}

type query struct {
	ID       string `json:"id"`
	Group    string `json:"group"`
	Question string `json:"question"`
	AnswerID string `json:"answer_id"`
	GroupID  string `json:"group_id"`
	Style    string `json:"style"`
	Kind     string `json:"kind"`

	// Translation is the English version of a Spanish question, for readers.
	Translation string `json:"translation"`
}

type corpusEntry struct {
	ID    string `json:"id"`
	Group string `json:"group"`
}

// loadQueries reads and decodes every line of testdata/queries.jsonl.
// It reports malformed or empty lines but does not stop, so tests can see all
// problems at once.
func loadQueries(t *testing.T) []query {
	t.Helper()
	var queries []query
	scanner := newScanner(t, queriesPath)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		raw := scanner.Bytes()
		if len(strings.TrimSpace(string(raw))) == 0 {
			t.Errorf("line %d: empty line, queries must have exactly %d JSON lines", lineNum, totalLines)
			continue
		}
		var q query
		if err := json.Unmarshal(raw, &q); err != nil {
			t.Errorf("line %d: invalid JSON: %v", lineNum, err)
			continue
		}
		queries = append(queries, q)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan queries: %v", err)
	}
	return queries
}

// newScanner opens a JSONL file and returns a scanner tolerant of long lines.
func newScanner(t *testing.T, path string) *bufio.Scanner {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	t.Cleanup(func() { f.Close() })
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	return scanner
}

// TestQueriesHaveRequiredFields checks that each line of
// testdata/queries.jsonl decodes and carries exactly the keys id, group,
// question, answer_id, group_id, style and kind, with a unique id per
// question. It deliberately does NOT require id == answer_id == group_id:
// answer_id and group_id are pointers to the corpus text that answers the
// question and may repeat across questions of the same group.
func TestQueriesHaveRequiredFields(t *testing.T) {
	f, err := os.Open(queriesPath)
	if err != nil {
		t.Fatalf("open queries: %v", err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	seen := map[string]bool{}
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		raw := scanner.Bytes()
		if len(strings.TrimSpace(string(raw))) == 0 {
			t.Errorf("line %d: empty line", lineNum)
			continue
		}
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(raw, &obj); err != nil {
			t.Errorf("line %d: invalid JSON: %v", lineNum, err)
			continue
		}
		for _, key := range requiredFields {
			if _, ok := obj[key]; !ok {
				t.Errorf("line %d: missing key %q", lineNum, key)
			}
		}
		for key := range obj {
			if key != "translation" && !contains(requiredFields, key) {
				t.Errorf("line %d: unexpected key %q", lineNum, key)
			}
		}

		// Decode again only to check id uniqueness.
		var q query
		if err := json.Unmarshal(raw, &q); err != nil {
			continue // already reported above
		}
		if q.ID == "" {
			t.Errorf("line %d: empty id", lineNum)
		}
		if seen[q.ID] {
			t.Errorf("line %d: duplicate id %q, ids must be unique per question", lineNum, q.ID)
		}
		seen[q.ID] = true
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan queries: %v", err)
	}
}

// TestQueriesCountsAndStyles checks the frozen counts of spec 03: 60 lines,
// 15 per group, 7 literal and 8 paraphrase per group, and kind code_query
// only in the code group.
func TestQueriesCountsAndStyles(t *testing.T) {
	queries := loadQueries(t)

	if len(queries) != totalLines {
		t.Errorf("got %d queries, want exactly %d", len(queries), totalLines)
	}

	perGroup := map[string]int{}
	literalPerGroup := map[string]int{}
	paraphrasePerGroup := map[string]int{}
	codeQueries := 0

	for i, q := range queries {
		if !contains(queryGroups, q.Group) {
			t.Errorf("query %d (%s): unknown group %q", i+1, q.ID, q.Group)
			continue
		}
		perGroup[q.Group]++

		switch q.Style {
		case "literal":
			literalPerGroup[q.Group]++
		case "paraphrase":
			paraphrasePerGroup[q.Group]++
		default:
			t.Errorf("query %d (%s): style %q, want literal or paraphrase", i+1, q.ID, q.Style)
		}

		switch q.Kind {
		case "query":
			if q.Group == "code" {
				t.Errorf("query %d (%s): group code must use kind code_query, got query", i+1, q.ID)
			}
		case "code_query":
			codeQueries++
			if q.Group != "code" {
				t.Errorf("query %d (%s): kind code_query only allowed in group code, got %q", i+1, q.ID, q.Group)
			}
		default:
			t.Errorf("query %d (%s): kind %q, want query or code_query", i+1, q.ID, q.Kind)
		}
	}

	for _, g := range queryGroups {
		if perGroup[g] != linesPerGroup {
			t.Errorf("group %q: got %d queries, want %d", g, perGroup[g], linesPerGroup)
		}
		if literalPerGroup[g] != literalPerGrp {
			t.Errorf("group %q: got %d literal queries, want %d", g, literalPerGroup[g], literalPerGrp)
		}
		if paraphrasePerGroup[g] != paraphrasePerGrp {
			t.Errorf("group %q: got %d paraphrase queries, want %d", g, paraphrasePerGroup[g], paraphrasePerGrp)
		}
	}
	if codeQueries != codeQueryCount {
		t.Errorf("got %d code_query queries, want %d (all in group code)", codeQueries, codeQueryCount)
	}
}

// TestQueriesAnswerIdsExist checks that the answer_id/group_id of every query
// points to an id that exists in testdata/corpus.jsonl and that the corpus
// text's group matches the language and kind fixed by the query group label
// (es-es -> es, en-en -> en, es-en -> en, code -> go).
func TestQueriesAnswerIdsExist(t *testing.T) {
	// Index the corpus by id.
	corpus := map[string]string{} // id -> group
	scanner := newScanner(t, corpusPath)
	for scanner.Scan() {
		raw := scanner.Bytes()
		if len(strings.TrimSpace(string(raw))) == 0 {
			continue
		}
		var c corpusEntry
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatalf("corpus: invalid JSON: %v", err)
		}
		if _, dup := corpus[c.ID]; dup {
			t.Fatalf("corpus: duplicate id %q", c.ID)
		}
		corpus[c.ID] = c.Group
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan corpus: %v", err)
	}

	queries := loadQueries(t)
	for i, q := range queries {
		// answer_id and group_id must carry the same pointer value.
		if q.AnswerID != q.GroupID {
			t.Errorf("query %d (%s): answer_id %q != group_id %q", i+1, q.ID, q.AnswerID, q.GroupID)
		}
		wantCorpusGroup, ok := expectedCorpusGroup[q.Group]
		if !ok {
			continue // unknown group already reported by TestQueriesCountsAndStyles
		}
		group, exists := corpus[q.AnswerID]
		if !exists {
			t.Errorf("query %d (%s): answer_id/group_id %q not found in corpus", i+1, q.ID, q.AnswerID)
			continue
		}
		if group != wantCorpusGroup {
			t.Errorf("query %d (%s): answer %q has corpus group %q, want %q (fixed by query group %q)",
				i+1, q.ID, q.AnswerID, group, wantCorpusGroup, q.Group)
		}
	}
}

// TestSpanishQueriesHaveTranslation checks that exactly the Spanish questions
// carry an English translation: es-es, es-en and the 8 Spanish code questions.
func TestSpanishQueriesHaveTranslation(t *testing.T) {
	translated := 0
	for _, q := range loadQueries(t) {
		if q.Translation != "" {
			translated++
		}
		spanish := strings.Contains(q.Question, "¿")
		if spanish != (q.Translation != "") {
			t.Errorf("%s: Spanish = %v but translation = %q", q.ID, spanish, q.Translation)
		}
	}
	if translated != 38 {
		t.Errorf("got %d translations, want 38", translated)
	}
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

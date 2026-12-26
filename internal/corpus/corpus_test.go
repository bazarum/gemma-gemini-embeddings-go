// Package corpus holds the tests that verify the rules of testdata/corpus.jsonl
// defined in docs/specs/03-measurement.md: every text is a literal substring of
// its source file, every line carries exactly the six required fields, and the
// corpus respects the group counts and word bounds. No network, no credentials.
package corpus

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	corpusPath    = "../../testdata/corpus.jsonl"
	testdataDir   = "../../testdata"
	sourcesPrefix = "sources/" // file values are paths inside testdata/sources/
	totalLines    = 72
	linesPerGroup = 24
	minWordCount  = 80
	maxWordCount  = 400
)

var requiredFields = []string{"id", "group", "title", "text", "file", "source"}

type corpusLine struct {
	ID    string `json:"id"`
	Group string `json:"group"`
	Title string `json:"title"`
	Text  string `json:"text"`
	File  string `json:"file"`
	// Source is required to be present but its value is not asserted here.
	Source string `json:"source"`
}

// loadCorpus reads and decodes testdata/corpus.jsonl. It fails the test on the
// first malformed line so that other tests can assume valid data.
func loadCorpus(t *testing.T) []corpusLine {
	t.Helper()
	f, err := os.Open(corpusPath)
	if err != nil {
		t.Fatalf("open corpus: %v", err)
	}
	defer f.Close()

	var lines []corpusLine
	scanner := bufio.NewScanner(f)
	// Corpus texts can be long; allow up to 1 MiB per line.
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		raw := scanner.Bytes()
		if len(strings.TrimSpace(string(raw))) == 0 {
			t.Errorf("line %d: empty line, corpus must have exactly %d JSON lines", lineNum, totalLines)
			continue
		}
		var line corpusLine
		if err := json.Unmarshal(raw, &line); err != nil {
			t.Errorf("line %d: invalid JSON: %v", lineNum, err)
			continue
		}
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan corpus: %v", err)
	}
	return lines
}

// resolveFile validates that a corpus file value points inside
// testdata/sources/ and returns its path relative to this test package.
// The corpus stores file values as paths inside testdata/sources/
// (e.g. "sources/es/articulo.md"), per docs/specs/03-measurement.md.
func resolveFile(t *testing.T, file string) string {
	t.Helper()
	rel := filepath.Clean(strings.TrimPrefix(filepath.Clean(file), "testdata/"))
	if !strings.HasPrefix(rel, sourcesPrefix) {
		t.Errorf("file %q is not a path under testdata/sources/", file)
		return ""
	}
	return filepath.Join(testdataDir, rel)
}

// readFile reads the file a corpus line refers to, resolved under
// testdata/sources/.
func readFile(t *testing.T, file string) []byte {
	t.Helper()
	data, err := os.ReadFile(resolveFile(t, file))
	if err != nil {
		t.Fatalf("read source file %s: %v", file, err)
	}
	return data
}

// TestCorpusLinesHaveRequiredFields checks that every line decodes to a JSON
// object with exactly the keys id, group, title, text, file and source, that
// ids are unique, and that file values point inside testdata/sources/.
func TestCorpusLinesHaveRequiredFields(t *testing.T) {
	f, err := os.Open(corpusPath)
	if err != nil {
		t.Fatalf("open corpus: %v", err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	seenIDs := make(map[string]int)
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
			t.Errorf("line %d: not a JSON object: %v", lineNum, err)
			continue
		}
		if len(obj) != len(requiredFields) {
			t.Errorf("line %d: got %d keys, want exactly %d (%s)", lineNum, len(obj), len(requiredFields), strings.Join(requiredFields, ", "))
		}
		for _, key := range requiredFields {
			if _, ok := obj[key]; !ok {
				t.Errorf("line %d: missing required key %q", lineNum, key)
			}
		}
		for key := range obj {
			known := false
			for _, req := range requiredFields {
				if key == req {
					known = true
					break
				}
			}
			if !known {
				t.Errorf("line %d: unexpected key %q", lineNum, key)
			}
		}

		var line corpusLine
		if err := json.Unmarshal(raw, &line); err != nil {
			t.Errorf("line %d: invalid JSON: %v", lineNum, err)
			continue
		}
		if prev, dup := seenIDs[line.ID]; dup {
			t.Errorf("line %d: duplicate id %q (first seen on line %d)", lineNum, line.ID, prev)
		} else {
			seenIDs[line.ID] = lineNum
		}
		resolveFile(t, line.File)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan corpus: %v", err)
	}
	if len(seenIDs) != totalLines {
		t.Errorf("got %d lines with unique ids, want %d", len(seenIDs), totalLines)
	}
}

// TestCorpusTextIsLiteralInSource checks that the text of each line appears as
// a literal substring of the file that line declares in file.
func TestCorpusTextIsLiteralInSource(t *testing.T) {
	lines := loadCorpus(t)
	cache := make(map[string][]byte)
	for i, line := range lines {
		if line.File == "" {
			t.Errorf("line %d (id %q): empty file", i+1, line.ID)
			continue
		}
		if resolveFile(t, line.File) == "" {
			continue
		}
		data, ok := cache[line.File]
		if !ok {
			data = readFile(t, line.File)
			cache[line.File] = data
		}
		if !strings.Contains(string(data), line.Text) {
			t.Errorf("line %d (id %q): text is not a literal substring of %s", i+1, line.ID, line.File)
		}
	}
}

// TestCorpusTextsHaveBounds checks the corpus shape: 72 lines, 24 per group,
// and 80-400 words per text for the es and en groups. For the go group, whose
// files end in .go.txt, it also asserts that the source file contains at least
// one line starting with "func ", counted with bufio.Scanner inside this test.
func TestCorpusTextsHaveBounds(t *testing.T) {
	lines := loadCorpus(t)
	if len(lines) != totalLines {
		t.Fatalf("got %d corpus lines, want %d", len(lines), totalLines)
	}

	groups := make(map[string]int)
	funcChecked := make(map[string]bool)
	for i, line := range lines {
		groups[line.Group]++
		switch line.Group {
		case "es", "en":
			words := len(strings.Fields(line.Text))
			if words < minWordCount || words > maxWordCount {
				t.Errorf("line %d (id %q, group %s): text has %d words, want between %d and %d",
					i+1, line.ID, line.Group, words, minWordCount, maxWordCount)
			}
		case "go":
			if !strings.HasSuffix(line.File, ".go.txt") {
				t.Errorf("line %d (id %q): go group file %q must end in .go.txt", i+1, line.ID, line.File)
			}
			if !funcChecked[line.File] {
				data := readFile(t, line.File)
				funcChecked[line.File] = hasFuncLine(data)
				if !funcChecked[line.File] {
					t.Errorf("line %d (id %q): source file %s has no line starting with %q",
						i+1, line.ID, line.File, "func ")
				}
			}
		default:
			t.Errorf("line %d (id %q): unknown group %q, want es, en or go", i+1, line.ID, line.Group)
		}
	}
	for _, group := range []string{"es", "en", "go"} {
		if groups[group] != linesPerGroup {
			t.Errorf("group %q: got %d lines, want %d", group, groups[group], linesPerGroup)
		}
	}
}

// hasFuncLine reports whether data contains at least one line whose first
// characters are "func ", using bufio.Scanner.
func hasFuncLine(data []byte) bool {
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		if strings.HasPrefix(scanner.Text(), "func ") {
			return true
		}
	}
	return false
}

// TestGoTitlesAreFunctionNames checks the title rule of spec 03 for code.
func TestGoTitlesAreFunctionNames(t *testing.T) {
	f, err := os.Open("../../testdata/corpus.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	for dec.More() {
		var e struct{ ID, Group, Title, Text string }
		if err := dec.Decode(&e); err != nil {
			t.Fatal(err)
		}
		if e.Group == "go" && !strings.Contains(e.Text, " "+e.Title+"(") {
			t.Errorf("%s: title %q is not the name of its function", e.ID, e.Title)
		}
	}
}

// TestCorpusTextsDoNotOverlap checks that no two texts share a piece of the
// same source file. If they did, a question could have two right answers.
func TestCorpusTextsDoNotOverlap(t *testing.T) {
	f, err := os.Open("../../testdata/corpus.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	type span struct {
		id         string
		start, end int
	}
	spans := map[string][]span{}
	dec := json.NewDecoder(f)
	for dec.More() {
		var e struct{ ID, Group, Text, File string }
		if err := dec.Decode(&e); err != nil {
			t.Fatal(err)
		}
		if e.Group == "go" && !strings.HasSuffix(e.Text, "\n}") {
			t.Errorf("%s: text goes on after the end of the function", e.ID)
		}
		src, err := os.ReadFile("../../testdata/" + e.File)
		if err != nil {
			t.Fatal(err)
		}
		start := strings.Index(string(src), e.Text)
		if start < 0 {
			t.Fatalf("%s: text not found in %s", e.ID, e.File)
		}
		now := span{e.ID, start, start + len(e.Text)}
		for _, other := range spans[e.File] {
			if now.start < other.end && other.start < now.end {
				t.Errorf("%s and %s overlap in %s", other.id, now.id, e.File)
			}
		}
		spans[e.File] = append(spans[e.File], now)
	}
}

package embed

import "fmt"

// TextString builds the exact text sent to the model for t, using the single
// prefix function of the package. Literals come from the "Prefixes" table of
// docs/specs/02-architecture.md, recorded in
// vault/conocimiento/embed-contract-and-prefixes.md:
//
//	Query:     "task: search result | query: <content>"
//	CodeQuery: "task: code retrieval | query: <content>"
//	Document:  "title: <title> | text: <content>", with "none" when there is no title
func TextString(t Text) string {
	switch t.Kind {
	case Query:
		return "task: search result | query: " + t.Body
	case CodeQuery:
		return "task: code retrieval | query: " + t.Body
	case Document:
		title := t.Title
		if title == "" {
			title = "none"
		}
		return fmt.Sprintf("title: %s | text: %s", title, t.Body)
	default:
		panic(fmt.Sprintf("embed: unknown Kind %d", t.Kind))
	}
}

package parse

import (
	"sort"
	"strings"

	"backend/internal/book"
)

// heading marks where a section starts: offset is a byte offset into
// linearBook.text.
type heading struct {
	title  string
	depth  int
	offset int
}

// linearBook is the format-independent shape every parser produces: the
// book's text in reading order and the headings that cut it into sections.
// pageStarts[i] is the offset where page i+1 starts; it is nil for EPUB.
type linearBook struct {
	text       string
	headings   []heading
	pageStarts []int
}

func partition(b linearBook) []book.Section {
	offsets := make([]int, len(b.headings))
	prev := 0
	for i, h := range b.headings {
		prev = min(max(h.offset, prev), len(b.text))
		offsets[i] = prev
	}

	sections := make([]book.Section, len(b.headings))
	depth := 0
	for i, h := range b.headings {
		start := offsets[i]
		end := len(b.text)
		if i+1 < len(offsets) {
			end = offsets[i+1]
		}
		if i > 0 {
			depth = min(max(h.depth-b.headings[0].depth, 0), depth+1)
		}
		title := strings.Join(strings.Fields(clean(h.title)), " ")
		if title == "" {
			title = "Untitled section"
		}
		sections[i] = book.Section{
			Position: i,
			Depth:    depth,
			Title:    title,
			Text:     strings.TrimSpace(clean(b.text[start:end])),
		}
		if b.pageStarts != nil {
			first := pageAt(b.pageStarts, start)
			sections[i].Pages = &book.PageRange{
				Start: first,
				End:   max(pageAt(b.pageStarts, end-1), first),
			}
		}
	}
	return sections
}

// clean drops what a PostgreSQL text column rejects: NUL bytes and invalid
// UTF-8, either of which a damaged PDF can produce.
func clean(s string) string {
	return strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "�")
}

// pageAt returns the 1-based page that contains offset.
func pageAt(pageStarts []int, offset int) int {
	return max(sort.Search(len(pageStarts), func(i int) bool { return pageStarts[i] > offset }), 1)
}

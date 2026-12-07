package parse

import (
	"context"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/responses"

	"backend/internal/book"
)

const fallbackPages = 10

func (p *Parser) parsePDF(ctx context.Context, data []byte) (book.Structure, linearBook, error) {
	inst, err := p.instance(ctx)
	if err != nil {
		return book.Structure{}, linearBook{}, err
	}
	defer func() { _ = inst.Close() }()

	doc, err := inst.OpenDocument(&requests.OpenDocument{File: &data})
	if err != nil {
		return book.Structure{}, linearBook{}, fmt.Errorf("open pdf: %w: %w", book.ErrUnreadable, err)
	}
	defer func() {
		_, _ = inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
	}()

	count, err := inst.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
	if err != nil {
		return book.Structure{}, linearBook{}, fmt.Errorf("count pdf pages: %w: %w", book.ErrUnreadable, err)
	}

	var text strings.Builder
	pageStarts := make([]int, count.PageCount)
	for i := range count.PageCount {
		if err := ctx.Err(); err != nil {
			return book.Structure{}, linearBook{}, err
		}
		page, err := inst.GetPageText(&requests.GetPageText{
			Page: requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: i}},
		})
		if err != nil {
			return book.Structure{}, linearBook{}, fmt.Errorf("read pdf page %d: %w: %w", i+1, book.ErrUnreadable, err)
		}
		if i > 0 {
			text.WriteString("\n\n")
		}
		pageStarts[i] = text.Len()
		text.WriteString(cleanPageText(page.Text))
	}
	lb := linearBook{text: text.String(), pageStarts: pageStarts}

	s := book.Structure{Format: book.FormatPDF, PageCount: count.PageCount, Source: book.SourceOutline}
	if meta, err := inst.FPDF_GetMetaText(&requests.FPDF_GetMetaText{Document: doc.Document, Tag: "Title"}); err == nil {
		s.Title = strings.TrimSpace(meta.Value)
	}

	if marks, err := inst.GetBookmarks(&requests.GetBookmarks{Document: doc.Document}); err == nil {
		lb.headings = outlineHeadings(lb, marks.Bookmarks)
	}
	if len(lb.headings) == 0 {
		s.Source = book.SourceFallback
		lb.headings = pageChunks(lb.pageStarts)
	}
	return s, lb, nil
}

func cleanPageText(s string) string {
	// PDFium replaces a hyphen it joined across a line break with U+0002.
	s = strings.ReplaceAll(s, "\x02", "-")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func outlineHeadings(lb linearBook, marks []responses.GetBookmarksBookmark) []heading {
	var headings []heading
	prev := 0
	var walk func(marks []responses.GetBookmarksBookmark, depth int)
	walk = func(marks []responses.GetBookmarksBookmark, depth int) {
		for _, m := range marks {
			if m.DestInfo != nil && m.DestInfo.PageIndex >= 0 && m.DestInfo.PageIndex < len(lb.pageStarts) {
				off := headingOffset(lb, m.DestInfo.PageIndex, prev, m.Title)
				headings = append(headings, heading{title: m.Title, depth: depth, offset: off})
				prev = max(prev, off)
			}
			walk(m.Children, depth+1)
		}
	}
	walk(marks, 0)
	return headings
}

// headingOffset places a bookmark at its title on the destination page, so a
// section that starts mid-page does not take the text above it. Running
// headers, figure labels and prose can repeat the title on the same page, so a
// numbered heading line beats a line holding only the title, which beats any
// other occurrence.
func headingOffset(lb linearBook, page, prev int, title string) int {
	start := lb.pageStarts[page]
	end := len(lb.text)
	if page+1 < len(lb.pageStarts) {
		end = lb.pageStarts[page+1]
	}
	from := max(start, prev)
	if from >= end {
		return start
	}
	seg := lb.text[from:end]
	best, bestRank := -1, 0
	for _, m := range findFolded(seg, title) {
		if at, rank := rankMatch(seg, m); rank > bestRank {
			best, bestRank = at, rank
		}
	}
	if best < 0 {
		return start
	}
	return from + best
}

// findFolded finds every occurrence of title in s ignoring case and
// differences in whitespace, and returns their [start, end) byte ranges in s.
func findFolded(s, title string) [][2]int {
	want := strings.ToLower(strings.Join(strings.Fields(title), " "))
	if want == "" {
		return nil
	}
	var folded strings.Builder
	var starts, ends []int
	space := false
	for i, r := range s {
		if unicode.IsSpace(r) {
			space = true
			continue
		}
		if space && folded.Len() > 0 {
			folded.WriteByte(' ')
			starts, ends = append(starts, i), append(ends, i)
		}
		space = false
		lower := unicode.ToLower(r)
		folded.WriteRune(lower)
		for range utf8.RuneLen(lower) {
			starts, ends = append(starts, i), append(ends, i+utf8.RuneLen(r))
		}
	}
	var matches [][2]int
	f := folded.String()
	for off := 0; ; {
		j := strings.Index(f[off:], want)
		if j < 0 {
			return matches
		}
		j += off
		matches = append(matches, [2]int{starts[j], ends[j+len(want)-1]})
		off = j + 1
	}
}

// rankMatch scores an occurrence of a title by how much it looks like a
// heading line, and returns where the heading starts: the line start when a
// section number such as "1.5" precedes the title.
func rankMatch(s string, m [2]int) (at, rank int) {
	lineStart := strings.LastIndexByte(s[:m[0]], '\n') + 1
	lineEnd := len(s)
	if i := strings.IndexByte(s[m[1]:], '\n'); i >= 0 {
		lineEnd = m[1] + i
	}
	if strings.TrimSpace(s[m[1]:lineEnd]) != "" {
		return m[0], 1
	}
	prefix := strings.TrimSpace(s[lineStart:m[0]])
	switch {
	case prefix == "":
		return m[0], 2
	case isSectionNumber(prefix):
		return lineStart, 3
	}
	return m[0], 1
}

func isSectionNumber(s string) bool {
	if len(s) > 12 {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) && r != '.' && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return true
}

func pageChunks(pageStarts []int) []heading {
	var headings []heading
	for first := 0; first < len(pageStarts); first += fallbackPages {
		last := min(first+fallbackPages, len(pageStarts))
		headings = append(headings, heading{
			title:  fmt.Sprintf("Pages %d–%d", first+1, last),
			offset: pageStarts[first],
		})
	}
	return headings
}

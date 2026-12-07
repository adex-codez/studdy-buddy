package parse

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"

	"backend/internal/book"
)

var shared struct {
	once   sync.Once
	parser *Parser
}

func pdfParser() *Parser {
	shared.once.Do(func() { shared.parser = New() })
	return shared.parser
}

func TestMain(m *testing.M) {
	code := m.Run()
	if shared.parser != nil {
		if err := shared.parser.Close(); err != nil {
			fmt.Fprintln(os.Stderr, "close parser:", err)
		}
	}
	os.Exit(code)
}

type outlineItem struct {
	title    string
	page     int // 0-based; -1 for no destination
	children []outlineItem
}

type pdfWriter struct {
	objects []string
}

func (w *pdfWriter) reserve() int {
	w.objects = append(w.objects, "")
	return len(w.objects)
}

func (w *pdfWriter) set(n int, body string) {
	w.objects[n-1] = body
}

func pdfString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, "(", `\(`, ")", `\)`)
	return "(" + r.Replace(s) + ")"
}

// buildPDF writes a minimal PDF with one Helvetica text line per entry of
// each page, and an outline when outline is non-empty.
func buildPDF(title string, pages [][]string, outline []outlineItem) []byte {
	w := &pdfWriter{}
	catalog, pagesObj, font, info := w.reserve(), w.reserve(), w.reserve(), w.reserve()
	w.set(font, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	w.set(info, "<< /Title "+pdfString(title)+" >>")

	pageObjs := make([]int, len(pages))
	kids := make([]string, len(pages))
	for i, lines := range pages {
		page, content := w.reserve(), w.reserve()
		pageObjs[i] = page
		kids[i] = fmt.Sprintf("%d 0 R", page)
		var stream strings.Builder
		stream.WriteString("BT /F1 12 Tf 16 TL 72 740 Td\n")
		for _, line := range lines {
			fmt.Fprintf(&stream, "%s Tj T*\n", pdfString(line))
		}
		stream.WriteString("ET")
		w.set(content, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", stream.Len(), stream.String()))
		w.set(page, fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>", pagesObj, font, content))
	}
	w.set(pagesObj, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pages)))

	catalogBody := fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R", pagesObj)
	if len(outline) > 0 {
		root := w.reserve()
		first, last, count := w.addOutline(outline, root, pageObjs)
		w.set(root, fmt.Sprintf("<< /Type /Outlines /First %d 0 R /Last %d 0 R /Count %d >>", first, last, count))
		catalogBody += fmt.Sprintf(" /Outlines %d 0 R /PageMode /UseOutlines", root)
	}
	w.set(catalog, catalogBody+" >>")

	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(w.objects))
	for i, body := range w.objects {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(w.objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root %d 0 R /Info %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(w.objects)+1, catalog, info, xref)
	return b.Bytes()
}

func (w *pdfWriter) addOutline(items []outlineItem, parent int, pageObjs []int) (first, last, count int) {
	nums := make([]int, len(items))
	for i := range items {
		nums[i] = w.reserve()
	}
	for i, item := range items {
		body := fmt.Sprintf("<< /Title %s /Parent %d 0 R", pdfString(item.title), parent)
		if i > 0 {
			body += fmt.Sprintf(" /Prev %d 0 R", nums[i-1])
		}
		if i+1 < len(items) {
			body += fmt.Sprintf(" /Next %d 0 R", nums[i+1])
		}
		if item.page >= 0 {
			body += fmt.Sprintf(" /Dest [%d 0 R /XYZ 0 792 0]", pageObjs[item.page])
		}
		count++
		if len(item.children) > 0 {
			f, l, c := w.addOutline(item.children, nums[i], pageObjs)
			body += fmt.Sprintf(" /First %d 0 R /Last %d 0 R /Count %d", f, l, c)
			count += c
		}
		w.set(nums[i], body+" >>")
	}
	return nums[0], nums[len(nums)-1], count
}

func TestParsePDFWithOutline(t *testing.T) {
	data := buildPDF("Test Book", [][]string{
		{"Front matter"},
		{"1 Chapter One", "Intro text alpha"},
		{"1.1. Section A 3", "more alpha", "1.1 Section A", "text of a"},
		{"as section b explains", "1.2 Section B", "text of b"},
		{"2 Chapter Two", "text of c"},
	}, []outlineItem{
		{title: "Chapter One", page: 1, children: []outlineItem{
			{title: "Section A", page: 2},
			{title: "Dangling", page: -1},
			{title: "Section B", page: 3},
		}},
		{title: "Chapter Two", page: 4},
	})

	got, err := pdfParser().Parse(context.Background(), data)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if got.Format != book.FormatPDF || got.Title != "Test Book" || got.PageCount != 5 || got.Source != book.SourceOutline {
		t.Errorf("Parse() = format %q title %q pages %d source %q", got.Format, got.Title, got.PageCount, got.Source)
	}
	want := []book.Section{
		{Position: 0, Depth: 0, Title: "Chapter One", Pages: &book.PageRange{Start: 2, End: 3}, Text: "1 Chapter One\nIntro text alpha\n\n1.1. Section A 3\nmore alpha"},
		{Position: 1, Depth: 1, Title: "Section A", Pages: &book.PageRange{Start: 3, End: 4}, Text: "1.1 Section A\ntext of a\n\nas section b explains"},
		{Position: 2, Depth: 1, Title: "Section B", Pages: &book.PageRange{Start: 4, End: 4}, Text: "1.2 Section B\ntext of b"},
		{Position: 3, Depth: 0, Title: "Chapter Two", Pages: &book.PageRange{Start: 5, End: 5}, Text: "2 Chapter Two\ntext of c"},
	}
	if !reflect.DeepEqual(got.Sections, want) {
		t.Errorf("Parse() sections =\n%s\nwant\n%s", dump(got.Sections), dump(want))
	}
}

func TestParsePDFWithoutOutlineFallsBackToPageChunks(t *testing.T) {
	pages := make([][]string, 23)
	for i := range pages {
		pages[i] = []string{fmt.Sprintf("Page %d body", i+1)}
	}

	got, err := pdfParser().Parse(context.Background(), buildPDF("", pages, nil))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if got.Source != book.SourceFallback || got.PageCount != 23 {
		t.Errorf("Parse() source %q pages %d, want fallback and 23", got.Source, got.PageCount)
	}
	wantRanges := []struct {
		title      string
		start, end int
	}{
		{"Pages 1–10", 1, 10},
		{"Pages 11–20", 11, 20},
		{"Pages 21–23", 21, 23},
	}
	if len(got.Sections) != len(wantRanges) {
		t.Fatalf("Parse() sections =\n%s\nwant %d", dump(got.Sections), len(wantRanges))
	}
	for i, w := range wantRanges {
		s := got.Sections[i]
		if s.Title != w.title || s.Depth != 0 || *s.Pages != (book.PageRange{Start: w.start, End: w.end}) {
			t.Errorf("section %d = %q depth %d pages %+v, want %q pages %d-%d", i, s.Title, s.Depth, *s.Pages, w.title, w.start, w.end)
		}
		first, last := fmt.Sprintf("Page %d body", w.start), fmt.Sprintf("Page %d body", w.end)
		if !strings.HasPrefix(s.Text, first) || !strings.HasSuffix(s.Text, last) {
			t.Errorf("section %d text = %q, want %q through %q", i, s.Text, first, last)
		}
	}
}

func TestParsePDFReportsGarbageAsUnreadable(t *testing.T) {
	_, err := pdfParser().Parse(context.Background(), []byte("%PDF-1.7\nthis is not really a pdf"))
	if !errors.Is(err, book.ErrUnreadable) {
		t.Errorf("Parse() error = %v, want ErrUnreadable", err)
	}
}

func TestParsePDFHonorsContextWhileWaitingForPDFium(t *testing.T) {
	p := &Parser{ready: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := p.Parse(ctx, buildPDF("", [][]string{{"x"}}, nil))
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Parse() error = %v, want context.Canceled", err)
	}
}

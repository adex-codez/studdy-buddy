package parse

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"backend/internal/book"
)

func TestPartition(t *testing.T) {
	tests := []struct {
		name string
		in   linearBook
		want []book.Section
	}{
		{
			name: "splits text at headings without overlap",
			in: linearBook{
				text: "Intro\nOne body\nTwo body",
				headings: []heading{
					{title: "One", offset: 6},
					{title: "Two", offset: 15},
				},
			},
			want: []book.Section{
				{Position: 0, Title: "One", Text: "One body"},
				{Position: 1, Title: "Two", Text: "Two body"},
			},
		},
		{
			name: "removes NUL bytes and invalid UTF-8 that PostgreSQL rejects",
			in: linearBook{
				text:     "Body\x00 text\xff",
				headings: []heading{{title: "Ti\x00tle", offset: 0}},
			},
			want: []book.Section{{Position: 0, Title: "Title", Text: "Body text�"}},
		},
		{
			name: "drops text before the first heading",
			in: linearBook{
				text:     "front matter\nchapter",
				headings: []heading{{title: "Ch", offset: 13}},
			},
			want: []book.Section{{Position: 0, Title: "Ch", Text: "chapter"}},
		},
		{
			name: "normalizes depth to start at zero and rise by one",
			in: linearBook{
				text: "abcdef",
				headings: []heading{
					{title: "a", depth: 2, offset: 0},
					{title: "b", depth: 5, offset: 1},
					{title: "c", depth: 4, offset: 2},
					{title: "d", depth: 0, offset: 3},
					{title: "e", depth: 3, offset: 4},
				},
			},
			want: []book.Section{
				{Position: 0, Depth: 0, Title: "a", Text: "a"},
				{Position: 1, Depth: 1, Title: "b", Text: "b"},
				{Position: 2, Depth: 2, Title: "c", Text: "c"},
				{Position: 3, Depth: 0, Title: "d", Text: "d"},
				{Position: 4, Depth: 1, Title: "e", Text: "ef"},
			},
		},
		{
			name: "clamps offsets that go backwards",
			in: linearBook{
				text: "aaaa bbbb",
				headings: []heading{
					{title: "A", offset: 5},
					{title: "B", offset: 0},
					{title: "C", offset: 99},
				},
			},
			want: []book.Section{
				{Position: 0, Title: "A", Text: ""},
				{Position: 1, Title: "B", Text: "bbbb"},
				{Position: 2, Title: "C", Text: ""},
			},
		},
		{
			name: "computes page ranges from page starts",
			in: linearBook{
				text:       "p1 a\n\np2 b\n\np3 c\n\np4",
				pageStarts: []int{0, 6, 12, 18},
				headings: []heading{
					{title: "A", offset: 3},
					{title: "B", offset: 9},
					{title: "C", offset: 12},
				},
			},
			want: []book.Section{
				{Position: 0, Title: "A", Pages: &book.PageRange{Start: 1, End: 2}, Text: "a\n\np2"},
				{Position: 1, Title: "B", Pages: &book.PageRange{Start: 2, End: 2}, Text: "b"},
				{Position: 2, Title: "C", Pages: &book.PageRange{Start: 3, End: 4}, Text: "p3 c\n\np4"},
			},
		},
		{
			name: "gives an empty section the page it starts on",
			in: linearBook{
				text:       "p1\n\np2",
				pageStarts: []int{0, 4},
				headings: []heading{
					{title: "A", offset: 4},
					{title: "B", offset: 4},
				},
			},
			want: []book.Section{
				{Position: 0, Title: "A", Pages: &book.PageRange{Start: 2, End: 2}, Text: ""},
				{Position: 1, Title: "B", Pages: &book.PageRange{Start: 2, End: 2}, Text: "p2"},
			},
		},
		{
			name: "names untitled sections and collapses title whitespace",
			in: linearBook{
				text: "xy",
				headings: []heading{
					{title: "  ", offset: 0},
					{title: " Two\n words ", offset: 1},
				},
			},
			want: []book.Section{
				{Position: 0, Title: "Untitled section", Text: "x"},
				{Position: 1, Title: "Two words", Text: "y"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := partition(tt.in)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("partition() =\n%s\nwant\n%s", dump(got), dump(tt.want))
			}
		})
	}
}

func dump(sections []book.Section) string {
	var b strings.Builder
	for _, s := range sections {
		pages := "-"
		if s.Pages != nil {
			pages = fmt.Sprintf("%d-%d", s.Pages.Start, s.Pages.End)
		}
		fmt.Fprintf(&b, "  %d depth=%d %q pages=%s text=%q\n", s.Position, s.Depth, s.Title, pages, s.Text)
	}
	return b.String()
}

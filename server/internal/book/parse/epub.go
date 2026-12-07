package parse

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"net/url"
	"path"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"backend/internal/book"
)

type opfPackage struct {
	Title    []string `xml:"metadata>title"`
	Manifest []struct {
		ID         string `xml:"id,attr"`
		Href       string `xml:"href,attr"`
		MediaType  string `xml:"media-type,attr"`
		Properties string `xml:"properties,attr"`
	} `xml:"manifest>item"`
	Spine struct {
		TOC   string `xml:"toc,attr"`
		Items []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}

type ncxPoint struct {
	Label    string     `xml:"navLabel>text"`
	Src      ncxContent `xml:"content"`
	Children []ncxPoint `xml:"navPoint"`
}

type ncxContent struct {
	Src string `xml:"src,attr"`
}

type tocEntry struct {
	title string
	href  string
	depth int
}

type epubText struct {
	b        strings.Builder
	anchors  map[string]int
	space    bool
	newlines int
	pre      int
}

func parseEPUB(zr *zip.Reader) (book.Structure, linearBook, error) {
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[f.Name] = f
	}
	read := func(name string) ([]byte, error) {
		f, ok := files[name]
		if !ok {
			return nil, fmt.Errorf("epub is missing %s: %w", name, book.ErrUnreadable)
		}
		b, err := readZipFile(f)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w: %w", name, book.ErrUnreadable, err)
		}
		return b, nil
	}

	containerXML, err := read("META-INF/container.xml")
	if err != nil {
		return book.Structure{}, linearBook{}, err
	}
	var container struct {
		Rootfiles []struct {
			FullPath string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := xml.Unmarshal(containerXML, &container); err != nil || len(container.Rootfiles) == 0 {
		return book.Structure{}, linearBook{}, fmt.Errorf("epub container has no rootfile: %w", book.ErrUnreadable)
	}
	opfPath := container.Rootfiles[0].FullPath
	opfXML, err := read(opfPath)
	if err != nil {
		return book.Structure{}, linearBook{}, err
	}
	var opf opfPackage
	if err := xml.Unmarshal(opfXML, &opf); err != nil {
		return book.Structure{}, linearBook{}, fmt.Errorf("parse %s: %w: %w", opfPath, book.ErrUnreadable, err)
	}

	hrefs := make(map[string]string, len(opf.Manifest))
	var navPath, ncxPath string
	for _, item := range opf.Manifest {
		p := resolveHref(path.Dir(opfPath), item.Href)
		hrefs[item.ID] = p
		if navPath == "" && slices.Contains(strings.Fields(item.Properties), "nav") {
			navPath = p
		}
		if ncxPath == "" && item.MediaType == "application/x-dtbncx+xml" {
			ncxPath = p
		}
	}
	if p, ok := hrefs[opf.Spine.TOC]; ok {
		ncxPath = p
	}

	t := &epubText{anchors: map[string]int{}}
	var docs []string
	docTitles := map[string]string{}
	for _, ref := range opf.Spine.Items {
		p, ok := hrefs[ref.IDRef]
		if !ok || files[p] == nil {
			continue
		}
		raw, err := read(p)
		if err != nil {
			return book.Structure{}, linearBook{}, err
		}
		root, err := html.Parse(bytes.NewReader(raw))
		if err != nil {
			return book.Structure{}, linearBook{}, fmt.Errorf("parse %s: %w: %w", p, book.ErrUnreadable, err)
		}
		docs = append(docs, p)
		t.breakLine(2)
		t.anchors[p] = t.b.Len()
		t.walk(root, p)
		docTitles[p] = documentTitle(root)
	}

	s := book.Structure{Format: book.FormatEPUB, Source: book.SourceOutline}
	if len(opf.Title) > 0 {
		s.Title = strings.TrimSpace(opf.Title[0])
	}
	lb := linearBook{text: t.b.String()}

	var entries []tocEntry
	if navPath != "" {
		if raw, err := read(navPath); err == nil {
			entries = navEntries(raw, navPath)
		}
	}
	if len(entries) == 0 && ncxPath != "" {
		if raw, err := read(ncxPath); err == nil {
			entries = ncxEntries(raw, ncxPath)
		}
	}
	for _, e := range entries {
		doc, frag, _ := strings.Cut(e.href, "#")
		off, ok := t.anchors[doc]
		if !ok {
			continue
		}
		if a, ok := t.anchors[doc+"#"+frag]; ok && frag != "" {
			off = a
		}
		lb.headings = append(lb.headings, heading{title: e.title, depth: e.depth, offset: off})
	}

	if len(lb.headings) == 0 {
		s.Source = book.SourceFallback
		for i, doc := range docs {
			end := len(lb.text)
			if i+1 < len(docs) {
				end = t.anchors[docs[i+1]]
			}
			start := t.anchors[doc]
			if strings.TrimSpace(lb.text[start:end]) == "" {
				continue
			}
			title := docTitles[doc]
			if title == "" {
				title = fmt.Sprintf("Part %d", len(lb.headings)+1)
			}
			lb.headings = append(lb.headings, heading{title: title, offset: start})
		}
	}
	return s, lb, nil
}

func readZipFile(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(rc)
}

// resolveHref turns an href relative to dir into a zip entry name, keeping a
// "#fragment" if present.
func resolveHref(dir, href string) string {
	p, frag, hasFrag := strings.Cut(href, "#")
	if u, err := url.PathUnescape(p); err == nil {
		p = u
	}
	if f, err := url.PathUnescape(frag); err == nil {
		frag = f
	}
	p = path.Join(dir, p)
	if hasFrag && frag != "" {
		return p + "#" + frag
	}
	return p
}

func navEntries(raw []byte, navPath string) []tocEntry {
	root, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	nav := findNode(root, func(n *html.Node) bool {
		return n.DataAtom == atom.Nav && slices.Contains(strings.Fields(attr(n, "epub:type")), "toc")
	})
	if nav == nil {
		return nil
	}
	var entries []tocEntry
	var walkList func(ol *html.Node, depth int)
	walkList = func(ol *html.Node, depth int) {
		for li := ol.FirstChild; li != nil; li = li.NextSibling {
			if li.DataAtom != atom.Li {
				continue
			}
			for c := li.FirstChild; c != nil; c = c.NextSibling {
				switch c.DataAtom {
				case atom.A:
					entries = append(entries, tocEntry{
						title: nodeText(c),
						href:  resolveHref(path.Dir(navPath), attr(c, "href")),
						depth: depth,
					})
				case atom.Ol, atom.Ul:
					walkList(c, depth+1)
				}
			}
		}
	}
	if ol := findNode(nav, func(n *html.Node) bool { return n.DataAtom == atom.Ol }); ol != nil {
		walkList(ol, 0)
	}
	return entries
}

func ncxEntries(raw []byte, ncxPath string) []tocEntry {
	var ncx struct {
		Points []ncxPoint `xml:"navMap>navPoint"`
	}
	if err := xml.Unmarshal(raw, &ncx); err != nil {
		return nil
	}
	var entries []tocEntry
	var walk func(points []ncxPoint, depth int)
	walk = func(points []ncxPoint, depth int) {
		for _, p := range points {
			entries = append(entries, tocEntry{
				title: p.Label,
				href:  resolveHref(path.Dir(ncxPath), p.Src.Src),
				depth: depth,
			})
			walk(p.Children, depth+1)
		}
	}
	walk(ncx.Points, 0)
	return entries
}

// documentTitle names a spine document for the no-TOC fallback.
func documentTitle(root *html.Node) string {
	h := findNode(root, func(n *html.Node) bool {
		return n.DataAtom == atom.H1 || n.DataAtom == atom.H2 || n.DataAtom == atom.H3
	})
	if h != nil {
		if s := nodeText(h); s != "" {
			return s
		}
	}
	if t := findNode(root, func(n *html.Node) bool { return n.DataAtom == atom.Title }); t != nil {
		return nodeText(t)
	}
	return ""
}

func (t *epubText) walk(n *html.Node, doc string) {
	switch n.Type {
	case html.TextNode:
		t.write(n.Data)
		return
	case html.ElementNode:
		switch n.DataAtom {
		case atom.Head, atom.Script, atom.Style:
			return
		case atom.Br:
			t.breakLine(1)
			return
		case atom.Img:
			// Drop caps are often images whose alt text is the first letter.
			t.write(attr(n, "alt"))
		}
		if id := attr(n, "id"); id != "" {
			t.anchors[doc+"#"+id] = t.b.Len()
		}
	}
	block := isBlock(n)
	if block {
		t.breakLine(1)
	}
	if n.DataAtom == atom.Pre {
		t.pre++
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		t.walk(c, doc)
	}
	if n.DataAtom == atom.Pre {
		t.pre--
	}
	if block {
		t.breakLine(1)
	}
}

func (t *epubText) breakLine(n int) {
	t.newlines = max(t.newlines, n)
}

func (t *epubText) write(s string) {
	if t.pre > 0 {
		for i, line := range strings.Split(s, "\n") {
			if i > 0 {
				t.breakLine(1)
				t.flush()
			}
			if line != "" {
				t.flush()
				t.b.WriteString(line)
			}
		}
		return
	}
	for i, word := range strings.Fields(s) {
		if i > 0 || startsWithSpace(s) {
			t.space = true
		}
		t.flush()
		t.b.WriteString(word)
	}
	if endsWithSpace(s) {
		t.space = true
	}
}

func (t *epubText) flush() {
	switch {
	case t.b.Len() == 0:
	case t.newlines > 0:
		t.b.WriteString(strings.Repeat("\n", t.newlines))
	case t.space:
		t.b.WriteByte(' ')
	}
	t.newlines = 0
	t.space = false
}

func startsWithSpace(s string) bool {
	return strings.TrimLeftFunc(s, unicode.IsSpace) != s
}

func endsWithSpace(s string) bool {
	return strings.TrimRightFunc(s, unicode.IsSpace) != s
}

func isBlock(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	switch n.DataAtom {
	case atom.P, atom.Div, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6,
		atom.Li, atom.Tr, atom.Section, atom.Blockquote, atom.Pre, atom.Body:
		return true
	}
	return false
}

func findNode(n *html.Node, match func(*html.Node) bool) *html.Node {
	if n.Type == html.ElementNode && match(n) {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findNode(c, match); found != nil {
			return found
		}
	}
	return nil
}

func nodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		switch {
		case n.Type == html.TextNode:
			b.WriteString(n.Data)
		case n.DataAtom == atom.Br:
			b.WriteByte(' ')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

package parse

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"reflect"
	"testing"

	"backend/internal/book"
)

type zipEntry struct {
	name, body string
}

func buildZip(t *testing.T, entries ...zipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, e := range entries {
		method := zip.Deflate
		if e.name == "mimetype" {
			method = zip.Store
		}
		f, err := w.CreateHeader(&zip.FileHeader{Name: e.name, Method: method})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const containerXML = `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`

func xhtml(title, body string) string {
	return `<?xml version="1.0" encoding="utf-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">
<head><title>` + title + `</title><style>p { color: red }</style></head>
<body>` + body + `</body></html>`
}

var chapterDocs = []zipEntry{
	{"OEBPS/cover.xhtml", xhtml("Cover", `<p>Cover page</p>`)},
	{"OEBPS/text/ch 1.xhtml", xhtml("One", `
<h1>Chapter   1</h1>
<p>Intro <em>text</em>
   here.</p>
<script>ignored()</script>
<h2 id="s11">Section 1.1</h2>
<p>Section text.<br/>Next line.</p>
<pre>code  line
second</pre>`)},
	{"OEBPS/text/ch2.xhtml", xhtml("Two", `<h1>Chapter 2</h1><ul><li>alpha</li><li>beta</li></ul><p><img alt="D" src="d.png"/>rop cap</p>`)},
}

var chapterSections = []book.Section{
	{Position: 0, Depth: 0, Title: "Chapter 1", Text: "Chapter 1\nIntro text here."},
	{Position: 1, Depth: 1, Title: "Section 1.1", Text: "Section 1.1\nSection text.\nNext line.\ncode  line\nsecond"},
	{Position: 2, Depth: 0, Title: "Chapter 2", Text: "Chapter 2\nalpha\nbeta\nDrop cap"},
}

func opf(manifestExtra, spineAttr string) string {
	return `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title> A Small Book </dc:title></metadata>
  <manifest>
    <item id="cover" href="cover.xhtml" media-type="application/xhtml+xml"/>
    <item id="ch1" href="text/ch%201.xhtml" media-type="application/xhtml+xml"/>
    <item id="ch2" href="text/ch2.xhtml" media-type="application/xhtml+xml"/>
    ` + manifestExtra + `
  </manifest>
  <spine` + spineAttr + `>
    <itemref idref="cover"/><itemref idref="ch1"/><itemref idref="ch2"/>
  </spine>
</package>`
}

func epubFiles(extra ...zipEntry) []zipEntry {
	files := []zipEntry{{"mimetype", "application/epub+zip"}, {"META-INF/container.xml", containerXML}}
	files = append(files, extra...)
	return append(files, chapterDocs...)
}

func TestParseEPUB3NavigationDocument(t *testing.T) {
	nav := xhtml("Contents", `
<nav epub:type="landmarks"><ol><li><a href="../cover.xhtml">Cover</a></li></ol></nav>
<nav epub:type="toc"><h1>Contents</h1><ol>
  <li><a href="ch%201.xhtml">Chapter 1</a>
    <ol><li><a href="ch%201.xhtml#s11">Section <b>1.1</b></a></li></ol>
  </li>
  <li><a href="ch2.xhtml">Chapter 2</a></li>
  <li><a href="../notes.xhtml">Not in spine</a></li>
</ol></nav>`)
	data := buildZip(t, epubFiles(
		zipEntry{"OEBPS/content.opf", opf(`<item id="nav" href="text/nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>`, "")},
		zipEntry{"OEBPS/text/nav.xhtml", nav},
	)...)

	assertStructure(t, data, book.Structure{
		Format:   book.FormatEPUB,
		Title:    "A Small Book",
		Source:   book.SourceOutline,
		Sections: chapterSections,
	})
}

func TestParseEPUB2NCX(t *testing.T) {
	ncx := `<?xml version="1.0"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1"><navMap>
  <navPoint id="n1"><navLabel><text>Chapter 1</text></navLabel><content src="text/ch%201.xhtml"/>
    <navPoint id="n2"><navLabel><text>Section 1.1</text></navLabel><content src="text/ch%201.xhtml#s11"/></navPoint>
  </navPoint>
  <navPoint id="n3"><navLabel><text>Chapter 2</text></navLabel><content src="text/ch2.xhtml"/></navPoint>
</navMap></ncx>`
	data := buildZip(t, epubFiles(
		zipEntry{"OEBPS/content.opf", opf(`<item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>`, ` toc="ncx"`)},
		zipEntry{"OEBPS/toc.ncx", ncx},
	)...)

	assertStructure(t, data, book.Structure{
		Format:   book.FormatEPUB,
		Title:    "A Small Book",
		Source:   book.SourceOutline,
		Sections: chapterSections,
	})
}

func TestParseEPUBWithoutTOCFallsBackToSpineDocuments(t *testing.T) {
	manifest := `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <metadata/>
  <manifest>
    <item id="a" href="a.xhtml" media-type="application/xhtml+xml"/>
    <item id="b" href="b.xhtml" media-type="application/xhtml+xml"/>
    <item id="c" href="c.xhtml" media-type="application/xhtml+xml"/>
    <item id="d" href="d.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine><itemref idref="a"/><itemref idref="b"/><itemref idref="c"/><itemref idref="d"/></spine>
</package>`
	data := buildZip(t,
		zipEntry{"mimetype", "application/epub+zip"},
		zipEntry{"META-INF/container.xml", containerXML},
		zipEntry{"OEBPS/content.opf", manifest},
		zipEntry{"OEBPS/a.xhtml", xhtml("Ignored", `<div><h2>First Heading</h2><p>aaa</p></div>`)},
		zipEntry{"OEBPS/b.xhtml", xhtml("Doc Title", `<p>bbb</p>`)},
		zipEntry{"OEBPS/c.xhtml", xhtml("Blank", `<p> </p>`)},
		zipEntry{"OEBPS/d.xhtml", xhtml("", `<p>ddd</p>`)},
	)

	assertStructure(t, data, book.Structure{
		Format: book.FormatEPUB,
		Source: book.SourceFallback,
		Sections: []book.Section{
			{Position: 0, Title: "First Heading", Text: "First Heading\naaa"},
			{Position: 1, Title: "Doc Title", Text: "bbb"},
			{Position: 2, Title: "Part 3", Text: "ddd"},
		},
	})
}

func TestParseRejectsUnsupportedFormats(t *testing.T) {
	tests := map[string][]byte{
		"plain text":   []byte("just some text"),
		"empty":        nil,
		"ordinary zip": buildZip(t, zipEntry{"readme.txt", "hello"}),
	}
	for name, data := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := (&Parser{}).Parse(context.Background(), data)
			if !errors.Is(err, book.ErrUnsupportedFormat) {
				t.Errorf("Parse() error = %v, want ErrUnsupportedFormat", err)
			}
		})
	}
}

func TestParseReportsBrokenEPUBAsUnreadable(t *testing.T) {
	tests := map[string][]byte{
		"missing container": buildZip(t, zipEntry{"mimetype", "application/epub+zip"}),
		"no text": buildZip(t,
			zipEntry{"mimetype", "application/epub+zip"},
			zipEntry{"META-INF/container.xml", containerXML},
			zipEntry{"OEBPS/content.opf", opf("", "")},
		),
	}
	whole := buildZip(t, epubFiles(zipEntry{"OEBPS/content.opf", opf("", "")})...)
	tests["truncated"] = whole[:len(whole)/2]
	for name, data := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := (&Parser{}).Parse(context.Background(), data)
			if !errors.Is(err, book.ErrUnreadable) {
				t.Errorf("Parse() error = %v, want ErrUnreadable", err)
			}
		})
	}
}

func assertStructure(t *testing.T, data []byte, want book.Structure) {
	t.Helper()
	got, err := (&Parser{}).Parse(context.Background(), data)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	gotSections, wantSections := got.Sections, want.Sections
	got.Sections, want.Sections = nil, nil
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Parse() structure = %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(gotSections, wantSections) {
		t.Errorf("Parse() sections =\n%s\nwant\n%s", dump(gotSections), dump(wantSections))
	}
}

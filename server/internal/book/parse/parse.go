// Package parse turns an uploaded book file into its section tree.
package parse

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/webassembly"

	"backend/internal/book"
)

// Parser extracts book structure from PDF and EPUB files. It owns a PDFium
// pool, so create one per process and Close it on shutdown.
type Parser struct {
	ready chan struct{}
	pool  pdfium.Pool
	err   error
}

// New returns a Parser and starts PDFium in the background, because
// initializing the WebAssembly runtime takes several seconds.
func New() *Parser {
	p := &Parser{ready: make(chan struct{})}
	go func() {
		defer close(p.ready)
		p.pool, p.err = webassembly.Init(webassembly.Config{MinIdle: 1, MaxIdle: 1, MaxTotal: 2})
	}()
	return p
}

// Parse detects the format of data and extracts its structure.
func (p *Parser) Parse(ctx context.Context, data []byte) (book.Structure, error) {
	var (
		s   book.Structure
		lb  linearBook
		err error
	)
	switch {
	case bytes.HasPrefix(data, []byte("%PDF-")):
		s, lb, err = p.parsePDF(ctx, data)
	default:
		zr, zerr := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		switch {
		case zerr == nil && isEPUB(zr):
			s, lb, err = parseEPUB(zr)
		case zerr != nil && hasEPUBSignature(data):
			return book.Structure{}, fmt.Errorf("open epub: %w: %w", book.ErrUnreadable, zerr)
		default:
			return book.Structure{}, book.ErrUnsupportedFormat
		}
	}
	if err != nil {
		return book.Structure{}, err
	}
	if strings.TrimSpace(lb.text) == "" {
		return book.Structure{}, fmt.Errorf("%s has no text: %w", s.Format, book.ErrUnreadable)
	}
	s.Sections = partition(lb)
	return s, nil
}

// Close shuts down the PDFium pool, waiting for initialization if it is still
// running.
func (p *Parser) Close() error {
	<-p.ready
	if p.pool == nil {
		return nil
	}
	return p.pool.Close()
}

func (p *Parser) instance(ctx context.Context) (pdfium.Pdfium, error) {
	select {
	case <-p.ready:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if p.err != nil {
		return nil, fmt.Errorf("init pdfium: %w", p.err)
	}
	inst, err := p.pool.GetInstanceWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("get pdfium instance: %w", err)
	}
	return inst, nil
}

// hasEPUBSignature recognizes an EPUB whose zip directory is damaged, such as
// a truncated upload, by the uncompressed mimetype entry the spec puts first.
func hasEPUBSignature(data []byte) bool {
	return bytes.HasPrefix(data, []byte("PK\x03\x04")) &&
		bytes.Contains(data[:min(len(data), 128)], []byte("mimetypeapplication/epub+zip"))
}

func isEPUB(zr *zip.Reader) bool {
	for _, f := range zr.File {
		switch f.Name {
		case "META-INF/container.xml":
			return true
		case "mimetype":
			b, err := readZipFile(f)
			if err == nil && strings.TrimSpace(string(b)) == "application/epub+zip" {
				return true
			}
		}
	}
	return false
}

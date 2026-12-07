// Package book holds the domain types for uploaded books and the sections
// extracted from them.
package book

import (
	"errors"
	"time"
)

type Format string

const (
	FormatPDF  Format = "pdf"
	FormatEPUB Format = "epub"
)

// Status is where a book sits in the ingest pipeline. Extraction leaves every
// book in StatusPendingReview until the reader confirms its sections.
type Status string

const StatusPendingReview Status = "pending_review"

// Source records how the section tree was found, so the review screen can ask
// for a closer look when it was guessed rather than read from the book.
type Source string

const (
	// SourceOutline means the tree came from the book's own table of contents:
	// PDF bookmarks or the EPUB navigation document.
	SourceOutline Source = "outline"
	// SourceFallback means the book had no usable table of contents and the
	// tree was cut mechanically: fixed page ranges for a PDF, one section per
	// spine document for an EPUB.
	SourceFallback Source = "fallback"
)

type Book struct {
	ID        int64
	UserID    int64
	Title     string
	Format    Format
	Status    Status
	Source    Source
	PageCount int
	CreatedAt time.Time
}

// Section is one node of a book's structure. Sections are stored in reading
// order, and Depth encodes the tree: a section's parent is the nearest earlier
// section with a smaller depth. The first section has depth 0, and depth rises
// by at most one from one section to the next.
//
// Text runs from the section's heading up to the next section's heading, so
// the sections partition the book without overlap and a parent holds only the
// text before its first child.
type Section struct {
	ID       int64
	Position int
	Depth    int
	Title    string
	Pages    *PageRange
	Text     string
}

// PageRange is a 1-based, inclusive span of PDF pages. EPUB sections have none.
type PageRange struct {
	Start int
	End   int
}

// Structure is what a parser extracts from a book file.
type Structure struct {
	Format    Format
	Title     string
	PageCount int
	Source    Source
	Sections  []Section
}

var (
	ErrUnsupportedFormat = errors.New("unsupported book format")
	ErrUnreadable        = errors.New("book could not be read")
	ErrNotFound          = errors.New("book not found")
)

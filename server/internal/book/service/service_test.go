package service_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"backend/internal/book"
	"backend/internal/book/service"
	"backend/internal/book/storefake"
)

type fakeParser struct {
	structure book.Structure
	err       error
	calls     int
}

func (p *fakeParser) Parse(context.Context, []byte) (book.Structure, error) {
	p.calls++
	return p.structure, p.err
}

// racingStore misses the first file lookup, as when a concurrent upload of the
// same file commits between the service's lookup and its insert.
type racingStore struct {
	*storefake.Store
	missed bool
}

func (s *racingStore) BookByFile(ctx context.Context, userID int64, digest []byte) (book.Book, bool, error) {
	if !s.missed {
		s.missed = true
		return book.Book{}, false, nil
	}

	return s.Store.BookByFile(ctx, userID, digest)
}

func sampleStructure() book.Structure {
	return book.Structure{
		Format:    book.FormatPDF,
		Title:     "Physics",
		PageCount: 12,
		Source:    book.SourceOutline,
		Sections: []book.Section{
			{Position: 0, Depth: 0, Title: "Motion", Pages: &book.PageRange{Start: 1, End: 6}, Text: "Things move."},
			{Position: 1, Depth: 1, Title: "Speed", Pages: &book.PageRange{Start: 7, End: 12}, Text: "Fast."},
		},
	}
}

func TestUploadCreatesThenReturnsExisting(t *testing.T) {
	store := storefake.New()
	parser := &fakeParser{structure: sampleStructure()}
	svc := service.New(store, parser)
	ctx := context.Background()

	first, sections, created, err := svc.Upload(ctx, 1, "physics.pdf", []byte("pdf bytes"))
	if err != nil {
		t.Fatalf("first Upload() error = %v", err)
	}
	if !created {
		t.Fatal("first Upload() created = false, want true")
	}
	if first.Status != book.StatusPendingReview || first.Title != "Physics" || first.PageCount != 12 {
		t.Fatalf("first book = %+v", first)
	}
	if len(sections) != 2 || sections[1].Title != "Speed" {
		t.Fatalf("sections = %+v", sections)
	}

	second, sections, created, err := svc.Upload(ctx, 1, "renamed.pdf", []byte("pdf bytes"))
	if err != nil {
		t.Fatalf("second Upload() error = %v", err)
	}
	if created {
		t.Fatal("second Upload() created = true, want false")
	}
	if second.ID != first.ID || len(sections) != 2 {
		t.Fatalf("second Upload() = %+v with %d sections, want book %d with 2", second, len(sections), first.ID)
	}
	if parser.calls != 1 {
		t.Fatalf("parser ran %d times, want 1", parser.calls)
	}

	_, _, created, err = svc.Upload(ctx, 2, "physics.pdf", []byte("pdf bytes"))
	if err != nil || !created {
		t.Fatalf("other user Upload() created = %v, err = %v, want a new book", created, err)
	}
}

func TestUploadReturnsBookCreatedConcurrently(t *testing.T) {
	store := storefake.New()
	ctx := context.Background()

	first, _, _, err := service.New(store, &fakeParser{structure: sampleStructure()}).
		Upload(ctx, 1, "physics.pdf", []byte("pdf bytes"))
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}

	parser := &fakeParser{structure: sampleStructure()}
	racing := service.New(&racingStore{Store: store}, parser)
	again, sections, created, err := racing.Upload(ctx, 1, "physics.pdf", []byte("pdf bytes"))
	if err != nil {
		t.Fatalf("racing Upload() error = %v", err)
	}
	if created || again.ID != first.ID || len(sections) != 2 {
		t.Fatalf("racing Upload() = %+v, created = %v, want existing book %d", again, created, first.ID)
	}
}

func TestUploadTitleFallback(t *testing.T) {
	tests := []struct {
		extracted string
		filename  string
		want      string
	}{
		{extracted: "  Real Title ", filename: "file.pdf", want: "Real Title"},
		{extracted: " ", filename: "Calculus Notes.epub", want: "Calculus Notes"},
		{extracted: "", filename: `C:\books\Biology.pdf`, want: "Biology"},
		{extracted: "", filename: ".pdf", want: "Untitled book"},
		{extracted: "", filename: "", want: "Untitled book"},
	}

	for i, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			structure := sampleStructure()
			structure.Title = tt.extracted
			svc := service.New(storefake.New(), &fakeParser{structure: structure})

			got, _, _, err := svc.Upload(context.Background(), 1, tt.filename, fmt.Appendf(nil, "file %d", i))
			if err != nil {
				t.Fatalf("Upload() error = %v", err)
			}
			if got.Title != tt.want {
				t.Fatalf("title = %q, want %q", got.Title, tt.want)
			}
		})
	}
}

func TestUploadPropagatesParserError(t *testing.T) {
	store := storefake.New()
	parseErr := fmt.Errorf("read zip: %w", book.ErrUnsupportedFormat)
	svc := service.New(store, &fakeParser{err: parseErr})

	_, _, _, err := svc.Upload(context.Background(), 1, "notes.txt", []byte("plain text"))
	if !errors.Is(err, book.ErrUnsupportedFormat) {
		t.Fatalf("Upload() error = %v, want ErrUnsupportedFormat", err)
	}
	if store.BookCount() != 0 {
		t.Fatalf("store has %d books after a failed parse, want 0", store.BookCount())
	}
}

func TestBookHidesOtherUsersBooks(t *testing.T) {
	svc := service.New(storefake.New(), &fakeParser{structure: sampleStructure()})
	ctx := context.Background()

	created, _, _, err := svc.Upload(ctx, 1, "physics.pdf", []byte("pdf bytes"))
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}

	got, sections, err := svc.Book(ctx, 1, created.ID)
	if err != nil || got.ID != created.ID || len(sections) != 2 {
		t.Fatalf("owner Book() = %+v, %d sections, err %v", got, len(sections), err)
	}

	if _, _, err := svc.Book(ctx, 2, created.ID); !errors.Is(err, book.ErrNotFound) {
		t.Fatalf("other user Book() error = %v, want ErrNotFound", err)
	}
	if _, _, err := svc.Book(ctx, 1, created.ID+1); !errors.Is(err, book.ErrNotFound) {
		t.Fatalf("missing Book() error = %v, want ErrNotFound", err)
	}
}

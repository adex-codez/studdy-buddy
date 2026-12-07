package service

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"path"
	"strings"

	"backend/internal/book"
)

const untitledBook = "Untitled book"

// ErrDuplicateFile is returned by Store.CreateBook when the user already has a
// book made from the same file.
var ErrDuplicateFile = errors.New("book file already uploaded")

type CreateBookParams struct {
	UserID     int64
	Title      string
	Format     book.Format
	Status     book.Status
	Source     book.Source
	PageCount  int
	FileSHA256 []byte
	File       []byte
	Sections   []book.Section
}

// Store is the persistence port for the book service. It returns found=false
// for a missing row so a zero value is never mistaken for a real record.
type Store interface {
	// CreateBook stores the book, its file, and its sections atomically and
	// returns them with their assigned IDs.
	CreateBook(context.Context, CreateBookParams) (book.Book, []book.Section, error)
	BookByFile(ctx context.Context, userID int64, digest []byte) (book.Book, bool, error)
	BookByID(ctx context.Context, userID, bookID int64) (book.Book, bool, error)
	BooksByUser(ctx context.Context, userID int64) ([]book.Book, error)
	Sections(ctx context.Context, bookID int64) ([]book.Section, error)
}

type Parser interface {
	Parse(ctx context.Context, data []byte) (book.Structure, error)
}

type Service struct {
	store  Store
	parser Parser
}

func New(store Store, parser Parser) *Service {
	return &Service{store: store, parser: parser}
}

// Upload extracts and stores a book. Uploading a file the user already has
// returns that book with created=false, so a retried upload is harmless.
func (s *Service) Upload(ctx context.Context, userID int64, filename string, data []byte) (book.Book, []book.Section, bool, error) {
	digest := sha256.Sum256(data)

	existing, sections, found, err := s.byFile(ctx, userID, digest[:])
	if err != nil || found {
		return existing, sections, false, err
	}

	structure, err := s.parser.Parse(ctx, data)
	if err != nil {
		return book.Book{}, nil, false, fmt.Errorf("parse book: %w", err)
	}

	created, sections, err := s.store.CreateBook(ctx, CreateBookParams{
		UserID:     userID,
		Title:      bookTitle(structure.Title, filename),
		Format:     structure.Format,
		Status:     book.StatusPendingReview,
		Source:     structure.Source,
		PageCount:  structure.PageCount,
		FileSHA256: digest[:],
		File:       data,
		Sections:   structure.Sections,
	})
	if errors.Is(err, ErrDuplicateFile) {
		// A concurrent upload of the same file won the insert; return its book.
		existing, sections, found, err := s.byFile(ctx, userID, digest[:])
		if err != nil {
			return book.Book{}, nil, false, err
		}
		if !found {
			return book.Book{}, nil, false, fmt.Errorf("duplicate book file is missing: %w", ErrDuplicateFile)
		}
		return existing, sections, false, nil
	}
	if err != nil {
		return book.Book{}, nil, false, err
	}

	return created, sections, true, nil
}

// Books lists the user's books, newest first.
func (s *Service) Books(ctx context.Context, userID int64) ([]book.Book, error) {
	return s.store.BooksByUser(ctx, userID)
}

// Book returns one of the user's books with its sections. Another user's book
// is reported as book.ErrNotFound so its existence does not leak.
func (s *Service) Book(ctx context.Context, userID, bookID int64) (book.Book, []book.Section, error) {
	found, ok, err := s.store.BookByID(ctx, userID, bookID)
	if err != nil {
		return book.Book{}, nil, err
	}
	if !ok {
		return book.Book{}, nil, book.ErrNotFound
	}

	sections, err := s.store.Sections(ctx, found.ID)
	if err != nil {
		return book.Book{}, nil, err
	}

	return found, sections, nil
}

func (s *Service) byFile(ctx context.Context, userID int64, digest []byte) (book.Book, []book.Section, bool, error) {
	existing, found, err := s.store.BookByFile(ctx, userID, digest)
	if err != nil || !found {
		return book.Book{}, nil, false, err
	}

	sections, err := s.store.Sections(ctx, existing.ID)
	if err != nil {
		return book.Book{}, nil, false, err
	}

	return existing, sections, true, nil
}

func bookTitle(extracted, filename string) string {
	if title := strings.TrimSpace(extracted); title != "" {
		return title
	}

	// Browsers send a bare name, but older clients may send a Windows path.
	base := path.Base(strings.ReplaceAll(filename, `\`, "/"))
	if title := strings.TrimSpace(strings.TrimSuffix(base, path.Ext(base))); title != "" && title != "." && title != "/" {
		return title
	}

	return untitledBook
}

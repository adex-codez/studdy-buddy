// Package storefake provides an in-memory book store for tests. It is not used
// by the running server.
package storefake

import (
	"context"
	"slices"
	"sync"

	"backend/internal/book"
	"backend/internal/book/service"
)

type Store struct {
	mu sync.Mutex

	books    []book.Book
	digests  map[int64]string
	sections map[int64][]book.Section

	nextBook    int64
	nextSection int64
}

func New() *Store {
	return &Store{
		digests:  make(map[int64]string),
		sections: make(map[int64][]book.Section),
	}
}

func (s *Store) CreateBook(_ context.Context, params service.CreateBookParams) (book.Book, []book.Section, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, found := s.bookByFile(params.UserID, params.FileSHA256); found {
		return book.Book{}, nil, service.ErrDuplicateFile
	}

	s.nextBook++
	created := book.Book{
		ID:        s.nextBook,
		UserID:    params.UserID,
		Title:     params.Title,
		Format:    params.Format,
		Status:    params.Status,
		Source:    params.Source,
		PageCount: params.PageCount,
	}

	sections := make([]book.Section, len(params.Sections))
	for i, section := range params.Sections {
		s.nextSection++
		section.ID = s.nextSection
		sections[i] = section
	}

	s.books = append(s.books, created)
	s.digests[created.ID] = string(params.FileSHA256)
	s.sections[created.ID] = sections

	return created, slices.Clone(sections), nil
}

func (s *Store) BookByFile(_ context.Context, userID int64, digest []byte) (book.Book, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	found, ok := s.bookByFile(userID, digest)

	return found, ok, nil
}

func (s *Store) BookByID(_ context.Context, userID, bookID int64) (book.Book, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, b := range s.books {
		if b.ID == bookID && b.UserID == userID {
			return b, true, nil
		}
	}

	return book.Book{}, false, nil
}

func (s *Store) BooksByUser(_ context.Context, userID int64) ([]book.Book, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var books []book.Book
	for i := len(s.books) - 1; i >= 0; i-- {
		if s.books[i].UserID == userID {
			books = append(books, s.books[i])
		}
	}

	return books, nil
}

func (s *Store) Sections(_ context.Context, bookID int64) ([]book.Section, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.sections[bookID]), nil
}

func (s *Store) BookCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.books)
}

func (s *Store) bookByFile(userID int64, digest []byte) (book.Book, bool) {
	for _, b := range s.books {
		if b.UserID == userID && s.digests[b.ID] == string(digest) {
			return b, true
		}
	}

	return book.Book{}, false
}

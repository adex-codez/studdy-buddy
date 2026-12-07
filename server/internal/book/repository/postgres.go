package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"backend/internal/book"
	"backend/internal/book/service"
	"backend/internal/database"
	dbgen "backend/internal/database/generated"
)

// Postgres is the pgx adapter for the book service's store port.
type Postgres struct {
	pool    *pgxpool.Pool
	queries *dbgen.Queries
}

func New(pool *pgxpool.Pool) *Postgres {
	return &Postgres{pool: pool, queries: dbgen.New(pool)}
}

var _ service.Store = (*Postgres)(nil)

func (r *Postgres) CreateBook(ctx context.Context, params service.CreateBookParams) (book.Book, []book.Section, error) {
	var (
		created  book.Book
		sections []book.Section
	)

	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		queries := r.queries.WithTx(tx)

		row, err := queries.CreateBook(ctx, dbgen.CreateBookParams{
			UserID:     params.UserID,
			Title:      params.Title,
			Format:     string(params.Format),
			Status:     string(params.Status),
			Source:     string(params.Source),
			PageCount:  int32(params.PageCount),
			FileSha256: params.FileSHA256,
		})
		if err != nil {
			return err
		}
		created = newBook(row)

		err = queries.CreateBookFile(ctx, dbgen.CreateBookFileParams{BookID: row.ID, Content: params.File})
		if err != nil {
			return err
		}

		rows := make([]dbgen.CreateBookSectionsParams, len(params.Sections))
		for i, section := range params.Sections {
			rows[i] = dbgen.CreateBookSectionsParams{
				BookID:   row.ID,
				Position: int32(section.Position),
				Depth:    int32(section.Depth),
				Title:    section.Title,
				Text:     section.Text,
			}
			if section.Pages != nil {
				rows[i].PageStart = pgtype.Int4{Int32: int32(section.Pages.Start), Valid: true}
				rows[i].PageEnd = pgtype.Int4{Int32: int32(section.Pages.End), Valid: true}
			}
		}
		if _, err := queries.CreateBookSections(ctx, rows); err != nil {
			return err
		}

		sections, err = sectionsByBook(ctx, queries, row.ID)
		return err
	})
	if database.IsUniqueViolation(err, "books_user_file_key") {
		return book.Book{}, nil, service.ErrDuplicateFile
	}
	if err != nil {
		return book.Book{}, nil, err
	}

	return created, sections, nil
}

func (r *Postgres) BookByFile(ctx context.Context, userID int64, digest []byte) (book.Book, bool, error) {
	row, err := r.queries.BookByFile(ctx, dbgen.BookByFileParams{UserID: userID, FileSha256: digest})
	if errors.Is(err, pgx.ErrNoRows) {
		return book.Book{}, false, nil
	}
	if err != nil {
		return book.Book{}, false, err
	}

	return newBook(row), true, nil
}

func (r *Postgres) BookByID(ctx context.Context, userID, bookID int64) (book.Book, bool, error) {
	row, err := r.queries.BookByID(ctx, dbgen.BookByIDParams{ID: bookID, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return book.Book{}, false, nil
	}
	if err != nil {
		return book.Book{}, false, err
	}

	return newBook(row), true, nil
}

func (r *Postgres) BooksByUser(ctx context.Context, userID int64) ([]book.Book, error) {
	rows, err := r.queries.BooksByUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	books := make([]book.Book, len(rows))
	for i, row := range rows {
		books[i] = newBook(row)
	}

	return books, nil
}

func (r *Postgres) Sections(ctx context.Context, bookID int64) ([]book.Section, error) {
	return sectionsByBook(ctx, r.queries, bookID)
}

func sectionsByBook(ctx context.Context, queries *dbgen.Queries, bookID int64) ([]book.Section, error) {
	rows, err := queries.SectionsByBook(ctx, bookID)
	if err != nil {
		return nil, err
	}

	sections := make([]book.Section, len(rows))
	for i, row := range rows {
		sections[i] = book.Section{
			ID:       row.ID,
			Position: int(row.Position),
			Depth:    int(row.Depth),
			Title:    row.Title,
			Text:     row.Text,
		}
		if row.PageStart.Valid && row.PageEnd.Valid {
			sections[i].Pages = &book.PageRange{Start: int(row.PageStart.Int32), End: int(row.PageEnd.Int32)}
		}
	}

	return sections, nil
}

func newBook(row dbgen.Book) book.Book {
	return book.Book{
		ID:        row.ID,
		UserID:    row.UserID,
		Title:     row.Title,
		Format:    book.Format(row.Format),
		Status:    book.Status(row.Status),
		Source:    book.Source(row.Source),
		PageCount: int(row.PageCount),
		CreatedAt: row.CreatedAt.Time,
	}
}

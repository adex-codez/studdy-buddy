-- name: CreateBook :one
INSERT INTO books (user_id, title, format, status, source, page_count, file_sha256)
VALUES (
    sqlc.arg('user_id'),
    sqlc.arg('title'),
    sqlc.arg('format'),
    sqlc.arg('status'),
    sqlc.arg('source'),
    sqlc.arg('page_count'),
    sqlc.arg('file_sha256')
)
RETURNING id, user_id, title, format, status, source, page_count, file_sha256, created_at;

-- name: CreateBookFile :exec
INSERT INTO book_files (book_id, content)
VALUES (sqlc.arg('book_id'), sqlc.arg('content'));

-- name: CreateBookSections :copyfrom
INSERT INTO book_sections (book_id, position, depth, title, page_start, page_end, text)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: BookByFile :one
SELECT id, user_id, title, format, status, source, page_count, file_sha256, created_at
FROM books
WHERE user_id = sqlc.arg('user_id')
  AND file_sha256 = sqlc.arg('file_sha256');

-- name: BookByID :one
SELECT id, user_id, title, format, status, source, page_count, file_sha256, created_at
FROM books
WHERE id = sqlc.arg('id')
  AND user_id = sqlc.arg('user_id');

-- name: BooksByUser :many
SELECT id, user_id, title, format, status, source, page_count, file_sha256, created_at
FROM books
WHERE user_id = sqlc.arg('user_id')
ORDER BY created_at DESC, id DESC;

-- name: SectionsByBook :many
SELECT id, book_id, position, depth, title, page_start, page_end, text
FROM book_sections
WHERE book_id = sqlc.arg('book_id')
ORDER BY position;

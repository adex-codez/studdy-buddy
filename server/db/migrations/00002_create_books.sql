-- +goose Up
CREATE TABLE books (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title text NOT NULL,
    format text NOT NULL,
    status text NOT NULL,
    source text NOT NULL,
    page_count integer NOT NULL DEFAULT 0,
    file_sha256 bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT books_user_file_key UNIQUE (user_id, file_sha256),
    CONSTRAINT books_format_check CHECK (format IN ('pdf', 'epub')),
    CONSTRAINT books_status_check CHECK (status IN ('pending_review')),
    CONSTRAINT books_source_check CHECK (source IN ('outline', 'fallback'))
);

-- The original file is kept so a parser fix can re-extract sections without a
-- new upload. It lives apart from books so listing books never reads it.
CREATE TABLE book_files (
    book_id bigint PRIMARY KEY REFERENCES books (id) ON DELETE CASCADE,
    content bytea NOT NULL
);

CREATE TABLE book_sections (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    book_id bigint NOT NULL REFERENCES books (id) ON DELETE CASCADE,
    position integer NOT NULL,
    depth integer NOT NULL,
    title text NOT NULL,
    page_start integer,
    page_end integer,
    text text NOT NULL,
    CONSTRAINT book_sections_book_position_key UNIQUE (book_id, position),
    CONSTRAINT book_sections_depth_check CHECK (depth >= 0),
    CONSTRAINT book_sections_pages_check CHECK ((page_start IS NULL) = (page_end IS NULL))
);

-- +goose Down
DROP TABLE book_sections;
DROP TABLE book_files;
DROP TABLE books;

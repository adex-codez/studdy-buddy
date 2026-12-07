package handler

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"backend/internal/auth"
	"backend/internal/book"
	"backend/internal/book/service"
	"backend/internal/response"
)

const (
	defaultMaxUploadBytes = 50 << 20
	uploadTimeout         = 2 * time.Minute
	snippetRunes          = 240
)

type Config struct {
	// MaxUploadBytes caps the upload request body. Zero means 50 MiB.
	MaxUploadBytes int64
}

type Handler struct {
	service *service.Service
	config  Config
}

func New(svc *service.Service, cfg Config) *Handler {
	if cfg.MaxUploadBytes <= 0 {
		cfg.MaxUploadBytes = defaultMaxUploadBytes
	}

	return &Handler{service: svc, config: cfg}
}

// Register adds the book routes. requireUser must reject anonymous requests
// and store the user for auth.UserFromContext.
func (h *Handler) Register(r *gin.RouterGroup, requireUser gin.HandlerFunc) {
	group := r.Group("/books")
	group.Use(noStore, requireUser)

	group.POST("", h.upload)
	group.GET("", h.list)
	group.GET("/:id", h.get)
}

type bookResponse struct {
	ID        int64       `json:"id"`
	Title     string      `json:"title"`
	Format    book.Format `json:"format"`
	Status    book.Status `json:"status"`
	Source    book.Source `json:"source"`
	PageCount int         `json:"pageCount"`
	CreatedAt time.Time   `json:"createdAt"`
}

type sectionResponse struct {
	ID         int64  `json:"id"`
	Position   int    `json:"position"`
	Depth      int    `json:"depth"`
	Title      string `json:"title"`
	PageStart  *int   `json:"pageStart,omitempty"`
	PageEnd    *int   `json:"pageEnd,omitempty"`
	Snippet    string `json:"snippet"`
	Characters int    `json:"characters"`
}

type bookDetailResponse struct {
	Book     bookResponse      `json:"book"`
	Sections []sectionResponse `json:"sections"`
}

type booksResponse struct {
	Books []bookResponse `json:"books"`
}

func (h *Handler) upload(c *gin.Context) {
	user, _ := auth.UserFromContext(c.Request.Context())

	// The server's 15-second timeouts cannot fit a large upload plus parsing.
	// Writers that cannot move deadlines, such as test recorders, return
	// http.ErrNotSupported, and the server timeouts then still apply.
	controller := http.NewResponseController(c.Writer)
	deadline := time.Now().Add(uploadTimeout)
	_ = controller.SetReadDeadline(deadline)
	_ = controller.SetWriteDeadline(deadline)

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.config.MaxUploadBytes)

	data, filename, err := readUpload(c)
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		response.FailCode(c, response.CodeBookTooLarge)
		return
	case errors.Is(err, http.ErrMissingFile) || (err == nil && len(data) == 0):
		response.Validation(c, map[string]string{"file": "choose a PDF or EPUB file to upload"})
		return
	case err != nil:
		response.Validation(c, map[string]string{"file": "upload must be multipart form data with a file field"})
		return
	}

	created, sections, isNew, err := h.service.Upload(c.Request.Context(), user.ID, filename, data)
	if err != nil {
		response.Fail(c, err)
		return
	}

	body := toBookDetailResponse(created, sections)
	if isNew {
		response.Created(c, body)
		return
	}
	response.Success(c, body)
}

func (h *Handler) list(c *gin.Context) {
	user, _ := auth.UserFromContext(c.Request.Context())

	books, err := h.service.Books(c.Request.Context(), user.ID)
	if err != nil {
		response.Fail(c, err)
		return
	}

	body := booksResponse{Books: make([]bookResponse, len(books))}
	for i, b := range books {
		body.Books[i] = toBookResponse(b)
	}
	response.Success(c, body)
}

func (h *Handler) get(c *gin.Context) {
	user, _ := auth.UserFromContext(c.Request.Context())

	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, book.ErrNotFound)
		return
	}

	found, sections, err := h.service.Book(c.Request.Context(), user.ID, id)
	if err != nil {
		response.Fail(c, err)
		return
	}

	response.Success(c, toBookDetailResponse(found, sections))
}

func readUpload(c *gin.Context) ([]byte, string, error) {
	header, err := c.FormFile("file")
	if err != nil {
		return nil, "", err
	}

	file, err := header.Open()
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(file)
	if err != nil {
		return nil, "", err
	}

	return data, header.Filename, nil
}

func toBookDetailResponse(b book.Book, sections []book.Section) bookDetailResponse {
	body := bookDetailResponse{
		Book:     toBookResponse(b),
		Sections: make([]sectionResponse, len(sections)),
	}
	for i, section := range sections {
		body.Sections[i] = toSectionResponse(section)
	}

	return body
}

func toBookResponse(b book.Book) bookResponse {
	return bookResponse{
		ID:        b.ID,
		Title:     b.Title,
		Format:    b.Format,
		Status:    b.Status,
		Source:    b.Source,
		PageCount: b.PageCount,
		CreatedAt: b.CreatedAt,
	}
}

func toSectionResponse(section book.Section) sectionResponse {
	body := sectionResponse{
		ID:         section.ID,
		Position:   section.Position,
		Depth:      section.Depth,
		Title:      section.Title,
		Snippet:    snippet(section.Text),
		Characters: utf8.RuneCountInString(section.Text),
	}
	if section.Pages != nil {
		body.PageStart = &section.Pages.Start
		body.PageEnd = &section.Pages.End
	}

	return body
}

// snippet returns the start of text with runs of whitespace collapsed to one
// space. It stops early instead of normalizing the whole section.
func snippet(text string) string {
	var b strings.Builder
	count := 0
	pendingSpace := false

	for _, r := range text {
		if unicode.IsSpace(r) {
			pendingSpace = count > 0
			continue
		}
		if pendingSpace {
			if count+1 >= snippetRunes {
				break
			}
			b.WriteByte(' ')
			count++
			pendingSpace = false
		}
		b.WriteRune(r)
		count++
		if count == snippetRunes {
			break
		}
	}

	return b.String()
}

func noStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	c.Next()
}

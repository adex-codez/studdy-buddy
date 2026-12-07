package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"backend/internal/auth"
	authhandler "backend/internal/auth/handler"
	authservice "backend/internal/auth/service"
	authstorefake "backend/internal/auth/storefake"
	"backend/internal/book"
	"backend/internal/book/handler"
	"backend/internal/book/service"
	"backend/internal/book/storefake"
	"backend/internal/response"
)

const maxUploadBytes = 4 << 10

type fakeParser struct {
	structure book.Structure
	err       error
}

func (p *fakeParser) Parse(context.Context, []byte) (book.Structure, error) {
	return p.structure, p.err
}

type envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Code    string          `json:"code"`
}

type detailBody struct {
	Book struct {
		ID        int64  `json:"id"`
		Title     string `json:"title"`
		Format    string `json:"format"`
		Status    string `json:"status"`
		Source    string `json:"source"`
		PageCount int    `json:"pageCount"`
	} `json:"book"`
	Sections []map[string]any `json:"sections"`
}

type testServer struct {
	engine *gin.Engine
	parser *fakeParser
	cookie *http.Cookie
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()

	gin.SetMode(gin.TestMode)

	authService := authservice.New(authservice.Config{
		Store: authstorefake.New(),
		Hasher: auth.PasswordHasher{
			Memory:      64,
			Iterations:  1,
			Parallelism: 1,
			SaltLength:  8,
			KeyLength:   16,
		},
		SessionTTL: time.Hour,
	})
	_, token, err := authService.SignUp(context.Background(), authservice.Credentials{
		Email:    "reader@example.com",
		Password: "correct horse battery",
	})
	if err != nil {
		t.Fatalf("SignUp() error = %v", err)
	}

	parser := &fakeParser{structure: book.Structure{
		Format:    book.FormatPDF,
		Title:     "Physics",
		PageCount: 3,
		Source:    book.SourceOutline,
		Sections: []book.Section{
			{Position: 0, Depth: 0, Title: "Motion", Pages: &book.PageRange{Start: 1, End: 3}, Text: "Things\n\n  move   fast."},
		},
	}}

	engine := gin.New()
	api := engine.Group("/api")
	authHandler := authhandler.New(authService, authhandler.Config{WebAppURL: "http://web.test", SessionTTL: time.Hour})
	authHandler.Register(api)
	handler.New(service.New(storefake.New(), parser), handler.Config{MaxUploadBytes: maxUploadBytes}).
		Register(api, authHandler.RequireUser)

	return &testServer{
		engine: engine,
		parser: parser,
		cookie: &http.Cookie{Name: "sb_session", Value: token},
	}
}

func (s *testServer) do(request *http.Request, signedIn bool) *httptest.ResponseRecorder {
	if signedIn {
		request.AddCookie(s.cookie)
	}
	recorder := httptest.NewRecorder()
	s.engine.ServeHTTP(recorder, request)

	return recorder
}

func uploadRequest(t *testing.T, filename string, content []byte) *http.Request {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("CreateFormFile() error = %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write part: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/books", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("Origin", "http://web.test")

	return request
}

func decode(t *testing.T, recorder *httptest.ResponseRecorder, data any) envelope {
	t.Helper()

	var body envelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response %q: %v", recorder.Body.String(), err)
	}
	if data != nil {
		if err := json.Unmarshal(body.Data, data); err != nil {
			t.Fatalf("decode data %q: %v", body.Data, err)
		}
	}

	return body
}

func TestBooksRequireSession(t *testing.T) {
	server := newTestServer(t)

	for _, request := range []*http.Request{
		uploadRequest(t, "physics.pdf", []byte("pdf")),
		httptest.NewRequest(http.MethodGet, "/api/books", nil),
		httptest.NewRequest(http.MethodGet, "/api/books/1", nil),
	} {
		recorder := server.do(request, false)
		if recorder.Code != http.StatusUnauthorized {
			t.Errorf("%s %s status = %d, want 401", request.Method, request.URL.Path, recorder.Code)
		}
		if body := decode(t, recorder, nil); body.Code != response.CodeUnauthorized {
			t.Errorf("%s %s code = %q, want %q", request.Method, request.URL.Path, body.Code, response.CodeUnauthorized)
		}
	}
}

func TestUploadRejectsCrossSiteRequest(t *testing.T) {
	server := newTestServer(t)

	request := uploadRequest(t, "physics.pdf", []byte("pdf"))
	request.Header.Set("Origin", "http://evil.test")
	recorder := server.do(request, true)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", recorder.Code)
	}
}

func TestUploadCreatesThenReturnsExisting(t *testing.T) {
	server := newTestServer(t)

	first := server.do(uploadRequest(t, "physics.pdf", []byte("pdf bytes")), true)
	if first.Code != http.StatusCreated {
		t.Fatalf("first upload status = %d, want 201: %s", first.Code, first.Body.String())
	}
	if got := first.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}

	var created detailBody
	decode(t, first, &created)
	if created.Book.Title != "Physics" || created.Book.Status != "pending_review" || created.Book.Format != "pdf" ||
		created.Book.Source != "outline" || created.Book.PageCount != 3 {
		t.Fatalf("book = %+v", created.Book)
	}
	if len(created.Sections) != 1 {
		t.Fatalf("sections = %v, want 1", created.Sections)
	}
	section := created.Sections[0]
	if section["snippet"] != "Things move fast." || section["characters"] != float64(22) ||
		section["pageStart"] != float64(1) || section["pageEnd"] != float64(3) {
		t.Fatalf("section = %v", section)
	}
	if _, ok := section["text"]; ok {
		t.Fatal("section exposes full text")
	}

	second := server.do(uploadRequest(t, "physics-copy.pdf", []byte("pdf bytes")), true)
	if second.Code != http.StatusOK {
		t.Fatalf("second upload status = %d, want 200: %s", second.Code, second.Body.String())
	}
	var existing detailBody
	decode(t, second, &existing)
	if existing.Book.ID != created.Book.ID {
		t.Fatalf("second upload book id = %d, want %d", existing.Book.ID, created.Book.ID)
	}

	list := server.do(httptest.NewRequest(http.MethodGet, "/api/books", nil), true)
	var books struct {
		Books []struct {
			ID int64 `json:"id"`
		} `json:"books"`
	}
	decode(t, list, &books)
	if list.Code != http.StatusOK || len(books.Books) != 1 || books.Books[0].ID != created.Book.ID {
		t.Fatalf("list status = %d, books = %+v", list.Code, books.Books)
	}

	get := server.do(httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/books/%d", created.Book.ID), nil), true)
	var fetched detailBody
	decode(t, get, &fetched)
	if get.Code != http.StatusOK || fetched.Book.ID != created.Book.ID || len(fetched.Sections) != 1 {
		t.Fatalf("get status = %d, body = %s", get.Code, get.Body.String())
	}
}

func TestListWithoutBooksReturnsEmptyArray(t *testing.T) {
	server := newTestServer(t)

	recorder := server.do(httptest.NewRequest(http.MethodGet, "/api/books", nil), true)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"books":[]`) {
		t.Fatalf("body = %s, want an empty books array", recorder.Body.String())
	}
}

func TestEPUBSectionsOmitPages(t *testing.T) {
	server := newTestServer(t)
	server.parser.structure.Format = book.FormatEPUB
	server.parser.structure.Sections[0].Pages = nil

	recorder := server.do(uploadRequest(t, "novel.epub", []byte("epub bytes")), true)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", recorder.Code, recorder.Body.String())
	}

	var created detailBody
	decode(t, recorder, &created)
	if _, ok := created.Sections[0]["pageStart"]; ok {
		t.Fatalf("EPUB section has pageStart: %v", created.Sections[0])
	}
}

func TestUploadOverCapIsTooLarge(t *testing.T) {
	server := newTestServer(t)

	recorder := server.do(uploadRequest(t, "huge.pdf", bytes.Repeat([]byte("a"), maxUploadBytes+1)), true)
	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413: %s", recorder.Code, recorder.Body.String())
	}
	if body := decode(t, recorder, nil); body.Code != response.CodeBookTooLarge {
		t.Fatalf("code = %q, want %q", body.Code, response.CodeBookTooLarge)
	}
}

func TestUploadParserErrors(t *testing.T) {
	tests := []struct {
		err    error
		status int
		code   string
	}{
		{fmt.Errorf("sniff: %w", book.ErrUnsupportedFormat), http.StatusUnsupportedMediaType, response.CodeUnsupportedBookFormat},
		{fmt.Errorf("open pdf: %w", book.ErrUnreadable), http.StatusUnprocessableEntity, response.CodeBookUnreadable},
	}

	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			server := newTestServer(t)
			server.parser.err = tt.err

			recorder := server.do(uploadRequest(t, "notes.txt", []byte("plain text")), true)
			if recorder.Code != tt.status {
				t.Fatalf("status = %d, want %d", recorder.Code, tt.status)
			}
			if body := decode(t, recorder, nil); body.Code != tt.code {
				t.Fatalf("code = %q, want %q", body.Code, tt.code)
			}
		})
	}
}

func TestUploadWithoutFileIsValidationError(t *testing.T) {
	server := newTestServer(t)

	recorder := server.do(uploadRequest(t, "empty.pdf", nil), true)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
	if body := decode(t, recorder, nil); body.Code != response.CodeValidationFailed {
		t.Fatalf("code = %q, want %q", body.Code, response.CodeValidationFailed)
	}
}

func TestGetMissingBookIsNotFound(t *testing.T) {
	server := newTestServer(t)

	for _, path := range []string{"/api/books/42", "/api/books/not-a-number"} {
		recorder := server.do(httptest.NewRequest(http.MethodGet, path, nil), true)
		if recorder.Code != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404", path, recorder.Code)
			continue
		}
		if body := decode(t, recorder, nil); body.Code != response.CodeBookNotFound {
			t.Errorf("GET %s code = %q, want %q", path, body.Code, response.CodeBookNotFound)
		}
	}
}

func TestSnippetIsCapped(t *testing.T) {
	server := newTestServer(t)
	server.parser.structure.Sections[0].Text = strings.Repeat("é word\n", 100)

	recorder := server.do(uploadRequest(t, "long.pdf", []byte("long bytes")), true)
	var created detailBody
	decode(t, recorder, &created)

	snippet, _ := created.Sections[0]["snippet"].(string)
	if got := len([]rune(snippet)); got < 230 || got > 240 {
		t.Fatalf("snippet has %d runes, want at most 240: %q", got, snippet)
	}
	if strings.HasSuffix(snippet, " ") || strings.Contains(snippet, "\n") {
		t.Fatalf("snippet is not collapsed: %q", snippet)
	}
	if created.Sections[0]["characters"] != float64(700) {
		t.Fatalf("characters = %v, want 700", created.Sections[0]["characters"])
	}
}

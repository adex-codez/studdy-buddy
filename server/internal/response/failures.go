package response

import (
	"errors"
	"net/http"

	"backend/internal/auth"
	"backend/internal/book"
	"backend/internal/service"
)

type failure struct {
	status  int
	message string
}

var failures = map[string]failure{
	CodeValidationFailed:      {http.StatusBadRequest, "validation failed"},
	CodeServiceUnavailable:    {http.StatusServiceUnavailable, "service unavailable"},
	CodeInternalError:         {http.StatusInternalServerError, "something went wrong"},
	CodeForbidden:             {http.StatusForbidden, "request origin is not allowed"},
	CodeUnauthorized:          {http.StatusUnauthorized, "authentication required"},
	CodeInvalidCredentials:    {http.StatusUnauthorized, "invalid email or password"},
	CodeEmailTaken:            {http.StatusConflict, "email is already registered"},
	CodeAccountConflict:       {http.StatusConflict, "account exists with a different sign-in method"},
	CodeProviderUnavailable:   {http.StatusServiceUnavailable, "sign-in provider is unavailable"},
	CodeOAuthFailed:           {http.StatusBadRequest, "social sign-in failed"},
	CodeBookNotFound:          {http.StatusNotFound, "book not found"},
	CodeUnsupportedBookFormat: {http.StatusUnsupportedMediaType, "upload a PDF or EPUB file"},
	CodeBookUnreadable:        {http.StatusUnprocessableEntity, "the book could not be read"},
	CodeBookTooLarge:          {http.StatusRequestEntityTooLarge, "the book file is too large"},
}

type Problem struct {
	Status  int
	Code    string
	Message string
	Fields  map[string]string
}

// From maps a domain error to the failure the client sees.
func From(err error) Problem {
	var validation service.ValidationError
	if errors.As(err, &validation) {
		return Problem{Code: CodeValidationFailed, Fields: validation.Fields}
	}

	switch {
	case errors.Is(err, auth.ErrEmailTaken):
		return Problem{Code: CodeEmailTaken}
	case errors.Is(err, auth.ErrInvalidCredentials):
		return Problem{Code: CodeInvalidCredentials}
	case errors.Is(err, auth.ErrUnauthorized):
		return Problem{Code: CodeUnauthorized}
	case errors.Is(err, auth.ErrAccountNotLinked):
		return Problem{Code: CodeAccountConflict}
	case errors.Is(err, auth.ErrProviderUnavailable):
		return Problem{Code: CodeProviderUnavailable}
	case errors.Is(err, auth.ErrOAuthFailed):
		return Problem{Code: CodeOAuthFailed}
	case errors.Is(err, book.ErrNotFound):
		return Problem{Code: CodeBookNotFound}
	case errors.Is(err, book.ErrUnsupportedFormat):
		return Problem{Code: CodeUnsupportedBookFormat}
	case errors.Is(err, book.ErrUnreadable):
		return Problem{Code: CodeBookUnreadable}
	}

	return Problem{Code: CodeInternalError}
}

func resolve(problem Problem) Problem {
	entry, known := failures[problem.Code]
	if !known {
		entry = failures[CodeInternalError]
		problem.Code = CodeInternalError
		problem.Fields = nil
	}

	problem.Status = entry.status
	problem.Message = entry.message

	return problem
}

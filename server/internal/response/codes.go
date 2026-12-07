package response

// The machine-readable failure codes the API returns. Clients branch on these,
// so the values are part of the wire contract: renaming one is a breaking
// change, and adding one obliges the client to handle it.
//
// This file is the only place a code is written down. Every exported string
// constant whose name starts with Code is a code. `server/cmd/apicodes`
// generates `web/src/lib/api-codes.ts` from this file, so the two cannot drift.
const (
	CodeValidationFailed      = "validation_failed"
	CodeServiceUnavailable    = "service_unavailable"
	CodeInternalError         = "internal_error"
	CodeForbidden             = "forbidden"
	CodeUnauthorized          = "unauthorized"
	CodeInvalidCredentials    = "invalid_credentials"
	CodeEmailTaken            = "email_taken"
	CodeAccountConflict       = "account_conflict"
	CodeProviderUnavailable   = "provider_unavailable"
	CodeOAuthFailed           = "oauth_failed"
	CodeBookNotFound          = "book_not_found"
	CodeUnsupportedBookFormat = "unsupported_book_format"
	CodeBookUnreadable        = "book_unreadable"
	CodeBookTooLarge          = "book_too_large"
)

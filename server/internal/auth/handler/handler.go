package handler

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"backend/internal/auth"
	"backend/internal/auth/service"
	"backend/internal/response"
)

const (
	sessionCookieBase = "sb_session"
	oauthCookieBase   = "sb_oauth"
	oauthCookiePath   = "/api/auth/oauth"
	oauthStateTTL     = 10 * time.Minute
	maxRequestBody    = 1 << 20
)

type Config struct {
	WebAppURL  string
	Secure     bool
	SessionTTL time.Duration
}

type Handler struct {
	service *service.Service
	config  Config
}

func New(svc *service.Service, cfg Config) *Handler {
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = 30 * 24 * time.Hour
	}

	return &Handler{service: svc, config: cfg}
}

func (h *Handler) Register(r *gin.RouterGroup) {
	group := r.Group("/auth")
	group.Use(noStore)

	group.POST("/signup", h.signUp)
	group.POST("/login", h.signIn)
	group.POST("/logout", h.signOut)
	group.GET("/session", h.session)
	group.GET("/providers", h.providers)
	group.GET("/oauth/:provider/start", h.oauthStart)
	group.GET("/oauth/:provider/callback", h.oauthCallback)
	group.POST("/oauth/:provider/callback", h.oauthCallback)
}

type signUpRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"displayName"`
}

type signInRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userResponse struct {
	ID            int64  `json:"id"`
	Email         string `json:"email"`
	DisplayName   string `json:"displayName"`
	EmailVerified bool   `json:"emailVerified"`
	HasPassword   bool   `json:"hasPassword"`
}

type sessionResponse struct {
	User userResponse `json:"user"`
}

func (h *Handler) signUp(c *gin.Context) {
	if !h.requireJSON(c) || !h.requireSameOrigin(c) {
		return
	}

	var request signUpRequest
	if err := bindJSON(c, &request); err != nil {
		return
	}

	user, token, err := h.service.SignUp(c.Request.Context(), service.Credentials{
		Email:       request.Email,
		Password:    request.Password,
		DisplayName: request.DisplayName,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}

	h.setSessionCookie(c, token)
	response.Created(c, sessionResponse{User: toUserResponse(user)})
}

func (h *Handler) signIn(c *gin.Context) {
	if !h.requireJSON(c) || !h.requireSameOrigin(c) {
		return
	}

	var request signInRequest
	if err := bindJSON(c, &request); err != nil {
		return
	}

	user, token, err := h.service.SignIn(c.Request.Context(), request.Email, request.Password)
	if err != nil {
		response.Fail(c, err)
		return
	}

	h.setSessionCookie(c, token)
	response.Success(c, sessionResponse{User: toUserResponse(user)})
}

func (h *Handler) signOut(c *gin.Context) {
	if !h.requireSameOrigin(c) {
		return
	}

	token, _ := c.Cookie(h.sessionCookieName())
	if err := h.service.SignOut(c.Request.Context(), token); err != nil {
		response.Fail(c, err)
		return
	}

	h.clearSessionCookie(c)
	response.Success(c, nil)
}

func (h *Handler) session(c *gin.Context) {
	token, err := c.Cookie(h.sessionCookieName())
	if err != nil {
		response.Fail(c, auth.ErrUnauthorized)
		return
	}

	user, err := h.service.Session(c.Request.Context(), token)
	if err != nil {
		response.Fail(c, err)
		return
	}

	response.Success(c, sessionResponse{User: toUserResponse(user)})
}

// RequireUser is middleware for routes that need a signed-in user. It stores
// the user on the request context for auth.UserFromContext. Unsafe methods
// also get the same-origin check the auth routes use, since the session cookie
// authorizes them.
func (h *Handler) RequireUser(c *gin.Context) {
	if !isSafeMethod(c.Request.Method) && !h.requireSameOrigin(c) {
		c.Abort()
		return
	}

	token, err := c.Cookie(h.sessionCookieName())
	if err != nil {
		response.Fail(c, auth.ErrUnauthorized)
		c.Abort()
		return
	}

	user, err := h.service.Session(c.Request.Context(), token)
	if err != nil {
		response.Fail(c, err)
		c.Abort()
		return
	}

	c.Request = c.Request.WithContext(auth.WithUser(c.Request.Context(), user))
	c.Next()
}

func isSafeMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

func (h *Handler) providers(c *gin.Context) {
	response.Success(c, h.service.Providers())
}

type oauthStateCookie struct {
	State    string `json:"state"`
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
	Provider string `json:"provider"`
}

func (h *Handler) oauthStart(c *gin.Context) {
	provider := c.Param("provider")

	start, err := h.service.BeginOAuth(c.Request.Context(), provider)
	if err != nil {
		slog.WarnContext(c.Request.Context(), "oauth start failed", "provider", provider, "error", err)
		h.redirectError(c, "provider_unavailable")
		return
	}

	payload, err := json.Marshal(oauthStateCookie{
		State:    start.State,
		Nonce:    start.Nonce,
		Verifier: start.Verifier,
		Provider: provider,
	})
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "encode oauth state", "error", err)
		h.redirectError(c, "oauth_failed")
		return
	}

	http.SetCookie(c.Writer, &http.Cookie{
		Name:     h.oauthCookieName(),
		Value:    base64.RawURLEncoding.EncodeToString(payload),
		Path:     oauthCookiePath,
		MaxAge:   int(oauthStateTTL.Seconds()),
		Expires:  time.Now().Add(oauthStateTTL),
		HttpOnly: true,
		Secure:   h.config.Secure,
		SameSite: h.oauthSameSite(),
	})

	c.Redirect(http.StatusFound, start.URL)
}

func (h *Handler) oauthCallback(c *gin.Context) {
	provider := c.Param("provider")
	ctx := c.Request.Context()

	encodedState, cookieErr := c.Cookie(h.oauthCookieName())
	h.clearOAuthCookie(c)

	if cookieErr != nil {
		h.redirectError(c, "invalid_state")
		return
	}

	payload, err := base64.RawURLEncoding.DecodeString(encodedState)
	if err != nil {
		h.redirectError(c, "invalid_state")
		return
	}

	var saved oauthStateCookie
	if err := json.Unmarshal(payload, &saved); err != nil {
		h.redirectError(c, "invalid_state")
		return
	}

	state := c.Request.FormValue("state")
	if saved.Provider != provider || subtle.ConstantTimeCompare([]byte(state), []byte(saved.State)) != 1 {
		h.redirectError(c, "invalid_state")
		return
	}

	if providerError := c.Request.FormValue("error"); providerError != "" {
		slog.WarnContext(ctx, "oauth provider returned an error", "provider", provider, "error", providerError)
		h.redirectError(c, "access_denied")
		return
	}

	code := c.Request.FormValue("code")
	if code == "" {
		h.redirectError(c, "oauth_failed")
		return
	}

	name := ""
	if provider == "apple" {
		name = appleDisplayName(c.Request.FormValue("user"))
	}

	_, token, err := h.service.FinishOAuth(ctx, service.FinishOAuthInput{
		Provider: provider,
		Code:     code,
		Nonce:    saved.Nonce,
		Verifier: saved.Verifier,
		Name:     name,
	})
	if err != nil {
		slog.WarnContext(ctx, "oauth callback failed", "provider", provider, "error", err)
		h.redirectError(c, oauthErrorCode(err))
		return
	}

	h.setSessionCookie(c, token)
	c.Redirect(http.StatusSeeOther, h.config.WebAppURL)
}

func (h *Handler) setSessionCookie(c *gin.Context, token string) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     h.sessionCookieName(),
		Value:    token,
		Path:     "/",
		MaxAge:   int(h.config.SessionTTL.Seconds()),
		Expires:  time.Now().Add(h.config.SessionTTL),
		HttpOnly: true,
		Secure:   h.config.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearSessionCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     h.sessionCookieName(),
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
		HttpOnly: true,
		Secure:   h.config.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearOAuthCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     h.oauthCookieName(),
		Value:    "",
		Path:     oauthCookiePath,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
		HttpOnly: true,
		Secure:   h.config.Secure,
		SameSite: h.oauthSameSite(),
	})
}

func (h *Handler) sessionCookieName() string {
	if h.config.Secure {
		return "__Host-" + sessionCookieBase
	}

	return sessionCookieBase
}

func (h *Handler) oauthCookieName() string {
	if h.config.Secure {
		return "__Secure-" + oauthCookieBase
	}

	return oauthCookieBase
}

func (h *Handler) oauthSameSite() http.SameSite {
	// Apple posts the callback cross-site, so only a SameSite=None cookie is
	// sent back. Browsers reject that mode without Secure, so local HTTP
	// development falls back to Lax and cannot complete an Apple sign-in.
	if h.config.Secure {
		return http.SameSiteNoneMode
	}

	return http.SameSiteLaxMode
}

func (h *Handler) requireJSON(c *gin.Context) bool {
	mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || mediaType != "application/json" {
		response.Validation(c, map[string]string{"body": "Content-Type must be application/json"})
		return false
	}

	return true
}

func (h *Handler) requireSameOrigin(c *gin.Context) bool {
	if c.GetHeader("Sec-Fetch-Site") == "cross-site" {
		response.FailCode(c, response.CodeForbidden)
		return false
	}

	origin := c.GetHeader("Origin")
	if origin == "" {
		origin = c.GetHeader("Referer")
	}
	if origin == "" {
		return true
	}

	got, err := url.Parse(origin)
	allowed, allowedErr := url.Parse(h.config.WebAppURL)
	if err != nil || allowedErr != nil || got.Scheme != allowed.Scheme || got.Host != allowed.Host {
		response.FailCode(c, response.CodeForbidden)
		return false
	}

	return true
}

func (h *Handler) redirectError(c *gin.Context, code string) {
	c.Redirect(http.StatusSeeOther, h.config.WebAppURL+"/login?error="+url.QueryEscape(code))
}

func bindJSON(c *gin.Context, target any) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBody)
	if err := c.ShouldBindJSON(target); err != nil {
		response.Validation(c, map[string]string{"body": "request body must be valid JSON"})
		return err
	}

	return nil
}

func oauthErrorCode(err error) string {
	if errors.Is(err, auth.ErrAccountNotLinked) {
		return "account_exists"
	}
	if errors.Is(err, auth.ErrProviderUnavailable) {
		return "provider_unavailable"
	}

	return "oauth_failed"
}

func toUserResponse(user auth.User) userResponse {
	return userResponse{
		ID:            user.ID,
		Email:         user.Email,
		DisplayName:   user.DisplayName,
		EmailVerified: user.EmailVerified,
		HasPassword:   user.HasPassword(),
	}
}

func appleDisplayName(raw string) string {
	if raw == "" {
		return ""
	}

	var payload struct {
		Name struct {
			FirstName string `json:"firstName"`
			LastName  string `json:"lastName"`
		} `json:"name"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return ""
	}

	return strings.TrimSpace(payload.Name.FirstName + " " + payload.Name.LastName)
}

func noStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	c.Next()
}

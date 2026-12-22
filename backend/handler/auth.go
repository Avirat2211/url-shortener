package handler

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Avirat2211/url-shortener/auth"
	"github.com/Avirat2211/url-shortener/store"
	"github.com/gin-gonic/gin"
)

const (
	sessionCookie = "urlshort_session"
	userKey       = "user"

	maxEmailLen    = 254
	minPasswordLen = 8
	maxPasswordLen = 128
)

// Accounts stores users and their sessions.
type Accounts interface {
	CreateUser(ctx context.Context, email, passwordHash string) (store.User, error)
	UserByEmail(ctx context.Context, email string) (store.User, error)
	CreateSession(ctx context.Context, userID int64, tokenHash []byte, expiresAt time.Time) error
	SessionUser(ctx context.Context, tokenHash []byte) (store.User, error)
	DeleteSession(ctx context.Context, tokenHash []byte) error
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) Signup(c *gin.Context) {
	req, ok := h.bindCredentials(c)
	if !ok {
		return
	}
	if err := validateEmail(req.Email); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := validatePassword(req.Password); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	hash, err := h.hasher.Hash(c.Request.Context(), req.Password)
	if err != nil {
		h.internalError(c, "hash password", err)
		return
	}
	user, err := h.accounts.CreateUser(c.Request.Context(), req.Email, hash)
	if errors.Is(err, store.ErrEmailTaken) {
		c.JSON(http.StatusConflict, gin.H{"error": "an account with this email already exists"})
		return
	}
	if err != nil {
		h.internalError(c, "create user", err)
		return
	}
	h.startSession(c, user, http.StatusCreated)
}

func (h *Handler) Login(c *gin.Context) {
	req, ok := h.bindCredentials(c)
	if !ok {
		return
	}
	// A longer password can't be right, and isn't worth hashing.
	if len(req.Password) > maxPasswordLen {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "wrong email or password"})
		return
	}
	// For an unknown email user is empty, and Verify handles that.
	user, err := h.accounts.UserByEmail(c.Request.Context(), req.Email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		h.internalError(c, "look up user", err)
		return
	}
	match, err := h.hasher.Verify(c.Request.Context(), req.Password, user.PasswordHash)
	if err != nil {
		h.internalError(c, "verify password", err)
		return
	}
	if !match {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "wrong email or password"})
		return
	}
	h.startSession(c, user, http.StatusOK)
}

func (h *Handler) Logout(c *gin.Context) {
	if token, err := c.Cookie(sessionCookie); err == nil {
		// Keep the cookie if this fails: the session is still valid, and the
		// client needs the token to try again.
		if err := h.accounts.DeleteSession(c.Request.Context(), auth.HashToken(token)); err != nil {
			h.internalError(c, "delete session", err)
			return
		}
	}
	h.setSessionCookie(c, "", -1)
	c.Status(http.StatusNoContent)
}

// Me returns the signed-in user, or null.
func (h *Handler) Me(c *gin.Context) {
	user := currentUser(c)
	if user == nil {
		c.JSON(http.StatusOK, gin.H{"user": nil})
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": userJSON(*user)})
}

func (h *Handler) bindCredentials(c *gin.Context) (credentials, bool) {
	var req credentials
	if err := c.ShouldBindJSON(&req); err != nil {
		bindError(c, err, "request body must be JSON with email and password")
		return req, false
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	return req, true
}

func (h *Handler) startSession(c *gin.Context, user store.User, status int) {
	ctx := c.Request.Context()
	// The new cookie replaces any current one, so end that session too.
	if old, err := c.Cookie(sessionCookie); err == nil {
		if err := h.accounts.DeleteSession(ctx, auth.HashToken(old)); err != nil {
			h.internalError(c, "delete previous session", err)
			return
		}
	}
	token := auth.NewToken()
	if err := h.accounts.CreateSession(ctx, user.ID, auth.HashToken(token), time.Now().Add(h.sessionTTL)); err != nil {
		h.internalError(c, "create session", err)
		return
	}
	h.setSessionCookie(c, token, int(h.sessionTTL.Seconds()))
	c.JSON(status, gin.H{"user": userJSON(user)})
}

func (h *Handler) setSessionCookie(c *gin.Context, value string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		Secure:   h.secureCookies,
		HttpOnly: true,
		// Not sent on cross-site POST or DELETE, which prevents CSRF.
		SameSite: http.SameSiteLaxMode,
	})
}

// loadUser attaches the session's user to the request, if there is one. A
// request with a dead session cookie continues as signed out when optional is
// set. Otherwise it fails, so a client that believes it is signed in finds out.
func (h *Handler) loadUser(optional bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(sessionCookie)
		if err != nil {
			return
		}
		user, err := h.accounts.SessionUser(c.Request.Context(), auth.HashToken(token))
		if errors.Is(err, store.ErrNotFound) {
			h.setSessionCookie(c, "", -1)
			if !optional {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "your session has expired"})
			}
			return
		}
		if err != nil {
			h.internalError(c, "look up session", err)
			return
		}
		c.Set(userKey, &user)
	}
}

func requireUser(c *gin.Context) {
	if currentUser(c) == nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "sign in first"})
	}
}

// currentUser returns the user set by loadUser, or nil when signed out.
func currentUser(c *gin.Context) *store.User {
	if v, ok := c.Get(userKey); ok {
		return v.(*store.User)
	}
	return nil
}

func userJSON(u store.User) gin.H { return gin.H{"email": u.Email} }

func validateEmail(email string) error {
	if email == "" {
		return errors.New("email is required")
	}
	// ParseAddress also accepts forms like "Name <a@b.c>"; requiring the result
	// to equal the input leaves only bare addresses.
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > maxEmailLen {
		return errors.New("email is not a valid address")
	}
	return nil
}

func validatePassword(password string) error {
	if utf8.RuneCountInString(password) < minPasswordLen {
		return errors.New("password must be at least 8 characters")
	}
	if len(password) > maxPasswordLen {
		return errors.New("password is too long")
	}
	return nil
}

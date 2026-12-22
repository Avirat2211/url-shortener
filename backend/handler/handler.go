// Package handler exposes the HTTP API.
package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Avirat2211/url-shortener/auth"
	"github.com/Avirat2211/url-shortener/ratelimit"
	"github.com/Avirat2211/url-shortener/store"
	"github.com/gin-gonic/gin"
)

// Check reports whether a dependency is healthy.
type Check func(ctx context.Context) error

type Handler struct {
	store    store.Store
	accounts Accounts
	hasher   *auth.Hasher
	baseURL  string
	ownHost  string
	log      *slog.Logger

	sessionTTL    time.Duration
	secureCookies bool
	authLimit     *ratelimit.Limiter
	createLimit   *ratelimit.Limiter

	// ready must all pass for /readyz; info is reported but non-fatal.
	ready map[string]Check
	info  map[string]Check
}

type Options struct {
	Store      store.Store
	Accounts   Accounts
	BaseURL    string
	Log        *slog.Logger
	SessionTTL time.Duration
	// Requests per minute per client; 0 disables the limit.
	AuthRateLimit   int
	CreateRateLimit int
	Ready           map[string]Check
	Info            map[string]Check
}

func New(o Options) *Handler {
	h := &Handler{
		store:       o.Store,
		accounts:    o.Accounts,
		hasher:      auth.NewHasher(),
		baseURL:     strings.TrimRight(o.BaseURL, "/"),
		log:         o.Log,
		sessionTTL:  o.SessionTTL,
		authLimit:   ratelimit.New(o.AuthRateLimit),
		createLimit: ratelimit.New(o.CreateRateLimit),
		ready:       o.Ready,
		info:        o.Info,
	}
	if u, err := url.Parse(h.baseURL); err == nil {
		h.ownHost = u.Host
		h.secureCookies = u.Scheme == "https"
	}
	return h
}

func (h *Handler) Register(r gin.IRouter) {
	r.GET("/", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "Hey Go URL Shortener !"}) })
	r.GET("/healthz", h.Healthz)
	r.GET("/readyz", h.Readyz)
	r.POST("/create-short-url", h.loadUser(false), limit(h.createLimit), h.CreateShortURL)
	r.GET("/:shortUrl", h.Redirect)

	api := r.Group("/api", func(c *gin.Context) { c.Header("Cache-Control", "no-store") })
	api.POST("/signup", limit(h.authLimit), h.Signup)
	api.POST("/login", limit(h.authLimit), h.Login)
	api.POST("/logout", h.Logout)
	api.GET("/me", h.loadUser(true), h.Me)

	links := api.Group("/links", h.loadUser(false), requireUser)
	links.GET("", h.ListLinks)
	links.DELETE("/:code", h.DeleteLink)
}

func (h *Handler) shortURL(code string) string { return h.baseURL + "/" + code }

// internalError logs err and ends the request with a generic 500, so that
// details never reach the client.
func (h *Handler) internalError(c *gin.Context, op string, err error) {
	h.log.Error(op, "err", err)
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "something went wrong, try again"})
}

// bindError reports a body that could not be parsed.
func bindError(c *gin.Context, err error, message string) {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
		return
	}
	c.JSON(http.StatusBadRequest, gin.H{"error": message})
}

type createReq struct {
	LongURL string `json:"long_url"`
	UserID  string `json:"user_id"`
}

// CreateShortURL shortens a URL for the signed-in account, or for the anonymous
// user_id in the body when signed out.
func (h *Handler) CreateShortURL(c *gin.Context) {
	var req createReq
	if err := c.ShouldBindJSON(&req); err != nil {
		bindError(c, err, "request body must be JSON with long_url and user_id")
		return
	}
	var owner store.Owner
	if user := currentUser(c); user != nil {
		owner.AccountID = user.ID
	} else {
		owner.AnonID = strings.TrimSpace(req.UserID)
		if err := validateUserID(owner.AnonID); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}
	longURL := strings.TrimSpace(req.LongURL)
	if err := validateLongURL(longURL, h.ownHost); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	code, err := h.store.Create(c.Request.Context(), owner, longURL)
	if err != nil {
		h.log.Error("create short url", "err", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create short url"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"message":   "short url created successfully",
		"short_url": h.shortURL(code),
	})
}

// Redirect uses 302 (not 301) on purpose: browsers cache 301s permanently,
// which would hide future clicks from the server (analytics, expiry, edits).
func (h *Handler) Redirect(c *gin.Context) {
	code := c.Param("shortUrl")
	if !validCode(code) {
		c.JSON(http.StatusNotFound, gin.H{"error": "short url not found"})
		return
	}
	longURL, err := h.store.Resolve(c.Request.Context(), code)
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "short url not found"})
		return
	}
	if err != nil {
		h.log.Error("resolve short url", "code", code, "err", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "temporarily unavailable"})
		return
	}
	c.Redirect(http.StatusFound, longURL)
}

// Healthz reports that the process is up (liveness).
func (h *Handler) Healthz(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// Readyz reports whether the instance can serve traffic (readiness).
func (h *Handler) Readyz(c *gin.Context) {
	ctx := c.Request.Context()
	status, deps := http.StatusOK, gin.H{}
	for name, check := range h.ready {
		if err := check(ctx); err != nil {
			status = http.StatusServiceUnavailable
			deps[name] = "down"
		} else {
			deps[name] = "up"
		}
	}
	for name, check := range h.info {
		if err := check(ctx); err != nil {
			deps[name] = "degraded"
		} else {
			deps[name] = "up"
		}
	}
	c.JSON(status, gin.H{"dependencies": deps})
}

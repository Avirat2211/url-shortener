// Package handler exposes the HTTP API.
package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/Avirat2211/url-shortener/store"
	"github.com/gin-gonic/gin"
)

// Check reports whether a dependency is healthy.
type Check func(ctx context.Context) error

type Handler struct {
	store   store.Store
	baseURL string
	ownHost string
	log     *slog.Logger
	// ready must all pass for /readyz; info is reported but non-fatal.
	ready map[string]Check
	info  map[string]Check
}

type Options struct {
	Store   store.Store
	BaseURL string
	Log     *slog.Logger
	Ready   map[string]Check
	Info    map[string]Check
}

func New(o Options) *Handler {
	h := &Handler{store: o.Store, baseURL: strings.TrimRight(o.BaseURL, "/"), log: o.Log, ready: o.Ready, info: o.Info}
	if u, err := url.Parse(h.baseURL); err == nil {
		h.ownHost = u.Host
	}
	return h
}

func (h *Handler) Register(r gin.IRouter) {
	r.GET("/", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "Hey Go URL Shortener !"}) })
	r.GET("/healthz", h.Healthz)
	r.GET("/readyz", h.Readyz)
	r.POST("/create-short-url", h.CreateShortURL)
	r.GET("/:shortUrl", h.Redirect)
}

type createReq struct {
	LongURL string `json:"long_url"`
	UserID  string `json:"user_id"`
}

func (h *Handler) CreateShortURL(c *gin.Context) {
	var req createReq
	if err := c.ShouldBindJSON(&req); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "request body must be JSON with long_url and user_id"})
		return
	}
	req.LongURL = strings.TrimSpace(req.LongURL)
	req.UserID = strings.TrimSpace(req.UserID)
	if err := validateUserID(req.UserID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := validateLongURL(req.LongURL, h.ownHost); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	code, err := h.store.Create(c.Request.Context(), req.UserID, req.LongURL)
	if err != nil {
		h.log.Error("create short url", "err", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create short url"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"message":   "short url created successfully",
		"short_url": h.baseURL + "/" + code,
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

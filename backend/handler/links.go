package handler

import (
	"errors"
	"net/http"
	"time"

	"github.com/Avirat2211/url-shortener/store"
	"github.com/gin-gonic/gin"
)

const linksPerPage = 50

type linkJSON struct {
	Code      string    `json:"code"`
	ShortURL  string    `json:"short_url"`
	LongURL   string    `json:"long_url"`
	CreatedAt time.Time `json:"created_at"`
}

// ListLinks returns a page of the user's links, newest first. next is the
// ?before= value for the following page, or null on the last one.
func (h *Handler) ListLinks(c *gin.Context) {
	// One extra row tells us whether there is another page.
	links, err := h.store.List(c.Request.Context(), currentUser(c).ID, c.Query("before"), linksPerPage+1)
	if errors.Is(err, store.ErrBadCursor) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "before is not a valid cursor"})
		return
	}
	if err != nil {
		h.internalError(c, "list links", err)
		return
	}
	var next *string
	if len(links) > linksPerPage {
		links = links[:linksPerPage]
		next = &links[linksPerPage-1].Code
	}
	out := make([]linkJSON, len(links))
	for i, l := range links {
		out[i] = linkJSON{Code: l.Code, ShortURL: h.shortURL(l.Code), LongURL: l.LongURL, CreatedAt: l.CreatedAt}
	}
	c.JSON(http.StatusOK, gin.H{"links": out, "next": next})
}

func (h *Handler) DeleteLink(c *gin.Context) {
	err := h.store.Delete(c.Request.Context(), currentUser(c).ID, c.Param("code"))
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "link not found"})
		return
	}
	if err != nil {
		h.internalError(c, "delete link", err)
		return
	}
	c.Status(http.StatusNoContent)
}

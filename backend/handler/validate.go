package handler

import (
	"errors"
	"net/url"
	"strings"
)

const (
	maxURLLen    = 2048
	maxUserIDLen = 128
	maxCodeLen   = 16
)

// validateLongURL rejects anything that is not an absolute http(s) URL, and
// links pointing back at this service (which would create redirect loops).
// The returned error message is safe to show to clients.
func validateLongURL(raw, ownHost string) error {
	if raw == "" {
		return errors.New("long_url is required")
	}
	if len(raw) > maxURLLen {
		return errors.New("long_url is too long")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("long_url is not a valid URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("long_url must use http or https")
	}
	if u.Hostname() == "" {
		return errors.New("long_url must include a host")
	}
	if strings.EqualFold(u.Host, ownHost) || strings.EqualFold(u.Hostname(), ownHost) {
		return errors.New("long_url cannot point to this service")
	}
	return nil
}

func validateUserID(id string) error {
	if id == "" {
		return errors.New("user_id is required")
	}
	if len(id) > maxUserIDLen {
		return errors.New("user_id is too long")
	}
	return nil
}

// validCode cheaply rejects paths that cannot be a short code before touching
// the cache or database. Accepts legacy 8-char base58 codes and new base62.
func validCode(code string) bool {
	if code == "" || len(code) > maxCodeLen {
		return false
	}
	for i := 0; i < len(code); i++ {
		c := code[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return true
}

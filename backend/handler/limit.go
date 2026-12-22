package handler

import (
	"math"
	"net/http"
	"net/netip"
	"strconv"

	"github.com/Avirat2211/url-shortener/ratelimit"
	"github.com/gin-gonic/gin"
)

// limit refuses requests over l's rate: per account when signed in (which needs
// loadUser to run first), and per address otherwise.
func limit(l *ratelimit.Limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := "ip:" + clientPrefix(c.ClientIP())
		if u := currentUser(c); u != nil {
			key = "account:" + strconv.FormatInt(u.ID, 10)
		}
		ok, retryAfter := l.Allow(key)
		if !ok {
			c.Header("Retry-After", strconv.Itoa(int(math.Ceil(retryAfter.Seconds()))))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many requests, wait a minute and try again"})
		}
	}
}

// clientPrefix groups IPv6 addresses by /64, the smallest block one customer
// normally gets. Otherwise a single client could use a new address per request.
func clientPrefix(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil || addr.Unmap().Is4() {
		return ip
	}
	return netip.PrefixFrom(addr.WithZone(""), 64).Masked().String()
}

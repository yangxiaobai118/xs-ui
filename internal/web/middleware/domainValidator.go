// Package middleware provides HTTP middleware functions for the xs-ui web panel,
// including domain validation utilities.
package middleware

import (
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/yangxiaobai118/xs-ui/v3/internal/util/common"
)

// DomainValidatorMiddleware returns a Gin middleware that validates the request domain.
// It extracts the host from the request, strips any port number, and compares it
// against the configured domain. Requests from unauthorized domains are rejected
// with HTTP 403 Forbidden status.
func DomainValidatorMiddleware(domain string) gin.HandlerFunc {
	domain = normalizeHost(domain)
	return func(c *gin.Context) {
		host := c.Request.Host
		if literal, ok := bracketedIPv6(host); ok {
			host = literal
		} else if colonIndex := strings.LastIndex(host, ":"); colonIndex != -1 {
			host, _, _ = net.SplitHostPort(c.Request.Host)
		}

		if normalizeHost(host) != domain {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}

		c.Next()
	}
}

// bracketedIPv6 unwraps "[2001:db8::1]", the Host a browser sends for an IPv6
// literal on the scheme's default port. Brackets around anything else are refused.
func bracketedIPv6(host string) (string, bool) {
	if !strings.HasPrefix(host, "[") || !strings.HasSuffix(host, "]") {
		return "", false
	}
	literal := host[1 : len(host)-1]
	addr, err := netip.ParseAddr(literal)
	return literal, err == nil && addr.Is6()
}

// Host names are case-insensitive and may end with the root's dot (RFC 4343, 1034).
func normalizeHost(host string) string {
	host = strings.TrimSpace(host)
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	return common.NormalizeHostForCompare(host)
}

package handler

import (
	"context"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/netip"
)

// StatsReader returns the number of URLs and users.
type StatsReader interface {
	Stats(context.Context) (int, int, error)
}

// Stats requires a single X-Real-IP supplied by a trusted reverse proxy.
func Stats(reader StatsReader, subnet string) gin.HandlerFunc {
	prefix, parseErr := netip.ParsePrefix(subnet)
	return func(c *gin.Context) {
		headers := c.Request.Header.Values("X-Real-IP")
		if parseErr != nil || len(headers) != 1 {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		addr, err := netip.ParseAddr(headers[0])
		if err != nil || !prefix.Contains(addr) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		urls, users, err := reader.Stats(c.Request.Context())
		if err != nil {
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}
		c.JSON(http.StatusOK, gin.H{"urls": urls, "users": users})
	}
}

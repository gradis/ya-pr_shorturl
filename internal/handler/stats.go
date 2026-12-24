package handler

import (
	"context"
	"net/http"
	"net/netip"

	"github.com/gin-gonic/gin"
)

// StatsReader returns the number of URLs and users.
type StatsReader interface {
	Stats(context.Context) (int, int, error)
}

// Stats requires a single X-Real-IP supplied by a trusted reverse proxy.
func Stats(reader StatsReader, subnet, proxySubnet string) gin.HandlerFunc {
	clients, _ := netip.ParsePrefix(subnet)
	proxies, _ := netip.ParsePrefix(proxySubnet)
	return func(c *gin.Context) {
		peer, err := netip.ParseAddrPort(c.Request.RemoteAddr)
		if err != nil || !proxies.Contains(peer.Addr().Unmap()) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		headers := c.Request.Header.Values("X-Real-IP")
		if len(headers) != 1 {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		addr, err := netip.ParseAddr(headers[0])
		if err != nil || !clients.Contains(addr.Unmap()) {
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

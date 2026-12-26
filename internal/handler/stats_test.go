package handler

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gradis/ya-pr_shorturl/internal/repository"
)

func TestStatsAccess(t *testing.T) {
	for _, tc := range []struct {
		subnet, ip string
		status     int
	}{
		{"", "127.0.0.1", 403}, {"bad", "10.0.0.1", 403}, {"10.0.0.0/8", "", 403}, {"10.0.0.0/8", "bad", 403}, {"10.0.0.0/8", "11.0.0.1", 403}, {"10.0.0.0/8", "duplicate", 403}, {"10.0.0.0/8", "10.1.2.3", 200}, {"::1/128", "::1", 200}, {"::1/128", "::1", 500},
	} {
		for _, proxy := range []string{"", "192.0.2.1/32"} {
			r := gin.New()
			repo := repository.NewMemoryRepository()
			if _, err := repo.SaveBatch(t.Context(), []repository.URLRecord{{ID: "a", OriginalURL: "u", UserID: "one"}, {ID: "b", OriginalURL: "v", UserID: "one"}}); err != nil {
				t.Fatal(err)
			}
			r.GET("/api/internal/stats", Stats(repo, tc.subnet, proxy))
			req := httptest.NewRequest("GET", "/api/internal/stats", nil)
			req.RemoteAddr = "192.0.2.1:1234"
			if tc.ip == "duplicate" {
				req.Header["X-Real-Ip"] = []string{"10.1.1.1", "10.1.1.2"}
			} else if tc.ip != "" {
				req.Header.Set("X-Real-IP", tc.ip)
			}
			if tc.status == 500 {
				ctx, cancel := context.WithCancel(req.Context())
				cancel()
				req = req.WithContext(ctx)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tc.status || rec.Code == 200 && rec.Body.String() != `{"urls":2,"users":1}` {
				t.Errorf("proxy %q, %+v: %d %s", proxy, tc, rec.Code, rec.Body)
			}
		}
	}
}

func TestStatsRejectsForgedClientIP(t *testing.T) {
	for _, tc := range []struct{ proxy, peer string }{
		{"invalid", "192.0.2.1:443"}, {"192.0.2.1/32", "192.0.2.2:443"}, {"192.0.2.1/32", "bad"}, {"192.0.2.1/32", "10.1.1.1:443"},
	} {
		r := gin.New()
		r.GET("/api/internal/stats", Stats(repository.NewMemoryRepository(), "10.0.0.0/8", tc.proxy))
		req := httptest.NewRequest("GET", "/api/internal/stats", nil)
		req.RemoteAddr = tc.peer
		req.Header.Set("X-Real-IP", "10.1.1.1")
		req.Header.Set("X-Forwarded-For", "192.0.2.1")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != 403 {
			t.Errorf("%+v: status %d", tc, rec.Code)
		}
	}
}

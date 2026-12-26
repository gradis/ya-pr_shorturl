package middleware

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestGzipRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		accept, typ string
		compress    bool
	}{
		{"br, GZIP", "application/json; charset=utf-8", true},
		{"gzip;q=1", "text/html", true},
		{"gzip;q=0", "text/html", false},
		{"gzip", "", false},
		{"gzip", "invalid;", false},
	} {
		var payload bytes.Buffer
		writer := gzip.NewWriter(&payload)
		if _, err := writer.Write([]byte("body")); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		router := gin.New()
		router.Use(Gzip())
		router.POST("/", func(c *gin.Context) {
			b, err := io.ReadAll(c.Request.Body)
			if err != nil || string(b) != "body" {
				t.Fatal("request decompression failed")
			}
			c.Header("Content-Type", tc.typ)
			if _, err := c.Writer.WriteString("one"); err != nil {
				t.Fatal(err)
			}
			if _, err := c.Writer.WriteString("two"); err != nil {
				t.Fatal(err)
			}
		})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/", &payload)
		req.Header.Set("Accept-Encoding", tc.accept)
		req.Header.Set("Content-Encoding", "gzip")
		router.ServeHTTP(rec, req)
		if (rec.Header().Get("Content-Encoding") == "gzip") != tc.compress {
			t.Fatalf("encoding for %+v", tc)
		}
		var reader io.Reader = rec.Body
		if tc.compress {
			gz, err := gzip.NewReader(reader)
			if err != nil {
				t.Fatal(err)
			}
			reader = gz
			t.Cleanup(func() {
				if err := gz.Close(); err != nil {
					t.Error(err)
				}
			})
		}
		b, err := io.ReadAll(reader)
		if err != nil || string(b) != "onetwo" {
			t.Fatalf("response %s: %v", b, err)
		}
	}
}

package middleware

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func newGzipTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Gzip())
	big := strings.Repeat("影视", 2000)
	r.GET("/big", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"data": big}) })
	r.GET("/big401", func(c *gin.Context) { c.JSON(http.StatusUnauthorized, gin.H{"data": big}) })
	r.GET("/small", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	r.GET("/img", func(c *gin.Context) { c.Data(http.StatusOK, "image/png", bytes.Repeat([]byte{1}, 5000)) })
	r.GET("/text", func(c *gin.Context) { c.String(http.StatusOK, strings.Repeat("CCTV1,http://x/1.m3u8\n", 200)) })
	r.GET("/empty", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	return r
}

func doGzipReq(r *gin.Engine, path string, acceptGzip bool) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if acceptGzip {
		req.Header.Set("Accept-Encoding", "gzip, deflate")
	}
	r.ServeHTTP(w, req)
	return w
}

func gunzip(t *testing.T, b []byte) string {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("not gzip: %v", err)
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("gunzip: %v", err)
	}
	return string(out)
}

func TestGzipMiddleware(t *testing.T) {
	r := newGzipTestRouter()

	w := doGzipReq(r, "/big", true)
	if w.Code != 200 || w.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("big json should be gzipped, code=%d enc=%q", w.Code, w.Header().Get("Content-Encoding"))
	}
	if body := gunzip(t, w.Body.Bytes()); !strings.Contains(body, "影视影视") || w.Body.Len() >= len(body) {
		t.Fatalf("gzip body wrong: compressed=%d raw=%d", w.Body.Len(), len(body))
	}

	if w := doGzipReq(r, "/big401", true); w.Code != 401 || w.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("status must be preserved, code=%d", w.Code)
	}
	if w := doGzipReq(r, "/text", true); w.Header().Get("Content-Encoding") != "gzip" || !strings.HasPrefix(gunzip(t, w.Body.Bytes()), "CCTV1") {
		t.Fatalf("text should be gzipped")
	}
	if w := doGzipReq(r, "/big", false); w.Header().Get("Content-Encoding") != "" || !strings.Contains(w.Body.String(), "影视") {
		t.Fatalf("no gzip without Accept-Encoding")
	}
	if w := doGzipReq(r, "/small", true); w.Header().Get("Content-Encoding") != "" || w.Body.String() != `{"ok":true}` {
		t.Fatalf("small response should be sent raw, got %q", w.Body.String())
	}
	if w := doGzipReq(r, "/img", true); w.Header().Get("Content-Encoding") != "" || w.Body.Len() != 5000 {
		t.Fatalf("images must not be gzipped")
	}
	if w := doGzipReq(r, "/empty", true); w.Code != http.StatusNoContent || w.Body.Len() != 0 {
		t.Fatalf("204 must pass through, code=%d", w.Code)
	}
}

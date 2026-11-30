package middleware

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

// gzipMinSize 小于该大小的响应不压缩（压缩收益抵不过开销）
const gzipMinSize = 1024

var gzipWriterPool = sync.Pool{
	New: func() any {
		w, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		return w
	},
}

// Gzip 对 JSON / 文本类响应做 gzip 压缩。
// TVBox 等客户端直连 18080 时没有 Next.js 代为压缩，影片列表、详情响应可减小约 5 倍，
// 跨地域或电视 Wi-Fi 较慢时能明显缩短加载时间。图片等已压缩内容不处理。
func Gzip() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodHead ||
			!strings.Contains(c.GetHeader("Accept-Encoding"), "gzip") ||
			c.GetHeader("Upgrade") != "" {
			c.Next()
			return
		}
		gw := &gzipResponseWriter{ResponseWriter: c.Writer}
		c.Writer = gw
		defer gw.finish()
		c.Next()
	}
}

type gzipResponseWriter struct {
	gin.ResponseWriter
	decided bool
	enabled bool
	gz      *gzip.Writer
	buf     []byte
	status  int
}

func compressibleType(ct string) bool {
	ct = strings.ToLower(ct)
	for _, t := range []string{"application/json", "text/", "application/javascript", "application/xml", "application/x-mpegurl"} {
		if strings.Contains(ct, t) {
			return true
		}
	}
	return false
}

func (w *gzipResponseWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
}

func (w *gzipResponseWriter) WriteHeaderNow() {
	w.flushHeader()
}

func (w *gzipResponseWriter) flushHeader() {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	w.ResponseWriter.WriteHeader(w.status)
	w.ResponseWriter.WriteHeaderNow()
}

// decide 在第一次写入且数据足够判断时决定是否压缩
func (w *gzipResponseWriter) decide(final bool) {
	if w.decided {
		return
	}
	h := w.Header()
	if h.Get("Content-Encoding") != "" || !compressibleType(h.Get("Content-Type")) ||
		w.status == http.StatusNoContent || w.status == http.StatusNotModified {
		w.decided = true
		return
	}
	if len(w.buf) < gzipMinSize && !final {
		return // 继续缓冲，等数据足够再决定
	}
	w.decided = true
	w.enabled = len(w.buf) >= gzipMinSize
	if w.enabled {
		h.Del("Content-Length")
		h.Set("Content-Encoding", "gzip")
		h.Add("Vary", "Accept-Encoding")
		w.gz = gzipWriterPool.Get().(*gzip.Writer)
		w.gz.Reset(w.ResponseWriter)
	}
}

func (w *gzipResponseWriter) Write(data []byte) (int, error) {
	if !w.decided {
		w.buf = append(w.buf, data...)
		w.decide(false)
		if !w.decided {
			return len(data), nil
		}
		pending := w.buf
		w.buf = nil
		w.flushHeader()
		if err := w.writeOut(pending); err != nil {
			return 0, err
		}
		return len(data), nil
	}
	return len(data), w.writeOut(data)
}

func (w *gzipResponseWriter) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

func (w *gzipResponseWriter) writeOut(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	if w.enabled {
		_, err := w.gz.Write(data)
		return err
	}
	_, err := w.ResponseWriter.Write(data)
	return err
}

// Written 在缓冲尚未写出时也视为已写，避免 gin 再次写默认状态码
func (w *gzipResponseWriter) Written() bool {
	return w.decided || len(w.buf) > 0 || w.ResponseWriter.Written()
}

func (w *gzipResponseWriter) Status() int {
	if w.status != 0 {
		return w.status
	}
	return w.ResponseWriter.Status()
}

func (w *gzipResponseWriter) finish() {
	if !w.decided {
		if len(w.buf) == 0 && w.status == 0 {
			return // handler 没有写任何内容，交给 gin 默认处理
		}
		w.decide(true)
		pending := w.buf
		w.buf = nil
		w.flushHeader()
		_ = w.writeOut(pending)
	}
	if w.enabled && w.gz != nil {
		_ = w.gz.Close()
		w.gz.Reset(io.Discard)
		gzipWriterPool.Put(w.gz)
		w.gz = nil
	}
}

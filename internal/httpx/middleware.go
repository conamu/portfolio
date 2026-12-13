// Package httpx provides response middleware for the portfolio server:
// Cache-Control headers and stdlib gzip compression for text responses.
package httpx

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// buffer captures a response written by next so the outer middleware can
// decide how to replay it (cache headers, Content-Encoding, etc.).
type buffer struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (b *buffer) Header() http.Header {
	if b.header == nil {
		b.header = http.Header{}
	}
	return b.header
}

func (b *buffer) WriteHeader(code int) {
	if b.status == 0 {
		b.status = code
	}
}

func (b *buffer) Write(p []byte) (int, error) {
	if b.status == 0 {
		b.status = http.StatusOK
	}
	return b.body.Write(p)
}

// WriteString satisfies io.WriterString for common servers.
func (b *buffer) WriteString(s string) (int, error) {
	if b.status == 0 {
		b.status = http.StatusOK
	}
	return b.body.WriteString(s)
}

func (b *buffer) Flush() {}

// capture runs next and returns the final header, status, and body.
func capture(next http.Handler, w http.ResponseWriter, r *http.Request) (http.Header, int, []byte) {
	b := &buffer{}
	next.ServeHTTP(b, r)
	if b.status == 0 {
		b.status = http.StatusOK
	}
	header := http.Header{}
	for k, vals := range b.header {
		header[k] = append([]string(nil), vals...)
	}
	return header, b.status, b.body.Bytes()
}

func setHeader(w http.ResponseWriter, header http.Header) {
	for k, vals := range header {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
}

func writeBody(w http.ResponseWriter, header http.Header, status int, body []byte) {
	setHeader(w, header)
	// Preserve a handler-set Content-Length (e.g. static file HEAD requests).
	if header.Get("Content-Length") == "" {
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	}
	w.WriteHeader(status)
	w.Write(body)
}

// CacheControl sets short-lived caching on HTML/404 responses and immutable
// long-max-age on /static/ 200 responses. Buffers the body so the status is
// known before headers are written.
func CacheControl(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header, status, body := capture(next, w, r)
		if strings.HasPrefix(r.URL.Path, "/static/") && status == http.StatusOK {
			header.Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			header.Set("Cache-Control", "public, max-age=60")
		}
		writeBody(w, header, status, body)
	})
}

func acceptsGzip(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")
}

func compressible(contentType string) bool {
	mediaType := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	return strings.HasPrefix(mediaType, "text/") || mediaType == "application/json"
}

// Gzip compresses text/* and application/json responses when the client
// accepts gzip, and skips already-encoded or non-compressible responses.
func Gzip(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header, status, body := capture(next, w, r)
		if !acceptsGzip(r) || header.Get("Content-Encoding") != "" {
			writeBody(w, header, status, body)
			return
		}
		contentType := header.Get("Content-Type")
		if contentType == "" {
			contentType = http.DetectContentType(body)
		}
		if !compressible(contentType) {
			writeBody(w, header, status, body)
			return
		}
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		if _, err := zw.Write(body); err != nil {
			writeBody(w, header, status, body)
			return
		}
		if err := zw.Close(); err != nil {
			writeBody(w, header, status, body)
			return
		}
		header.Set("Content-Type", contentType)
		header.Set("Content-Encoding", "gzip")
		header.Del("Content-Length")
		setHeader(w, header)
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", strconv.Itoa(len(buf.Bytes())))
		w.WriteHeader(status)
		if _, err := w.Write(buf.Bytes()); err != nil {
			// Log-free fallback: nothing sensible to do after WriteHeader.
			fmt.Println("gzip write error:", err)
		}
	})
}

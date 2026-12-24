package app

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// The largest body read by a handler that takes neither a file nor a list of records.
	maxRequestBytes = 256 << 10
	// Imports and the notices of other services.
	maxLargeRequestBytes = culturalImportMaxRequestBytes
	// Upload handlers set their own, smaller limits.
	maxUploadRequestBytes = maxEventImageBytes + (1 << 20)
)

// limitBody refuses an oversized request before a handler reads it.
func (a *App) limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit, upload := int64(maxRequestBytes), strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data")
		switch {
		case upload:
			limit = maxUploadRequestBytes
		case strings.Contains(r.URL.Path, "/cultural-imports/"), strings.HasSuffix(r.URL.Path, "/webhook"):
			limit = maxLargeRequestBytes
		}
		if r.ContentLength > limit {
			w.Header().Set("Connection", "close")
			writeError(w, http.StatusRequestEntityTooLarge, "request is too large")
			return
		}
		body := r.Body
		r.Body = http.MaxBytesReader(w, body, limit)
		if r.ContentLength < 0 && !upload {
			// The size is not declared, so read the body to learn it.
			data, err := io.ReadAll(io.LimitReader(body, limit+1))
			if err != nil {
				writeError(w, http.StatusBadRequest, "could not read request")
				return
			}
			if int64(len(data)) > limit {
				w.Header().Set("Connection", "close")
				writeError(w, http.StatusRequestEntityTooLarge, "request is too large")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(data))
		}
		next.ServeHTTP(w, r)
	})
}

// NewHTTPServer returns the API server with limits on slow connections. The
// read limit leaves time for a full event image on a poor mobile connection.
func NewHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       3 * time.Minute,
		WriteTimeout:      4 * time.Minute,
		IdleTimeout:       3 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
}

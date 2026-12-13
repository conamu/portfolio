package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/conamu/portfolio"
	"github.com/conamu/portfolio/internal/config"
	"github.com/conamu/portfolio/internal/handler"
	"github.com/conamu/portfolio/internal/httpx"
)

// Server timeouts: short ReadHeaderTimeout to bound slow-header attacks,
// moderate Read/Write timeouts, and a long IdleTimeout for keep-alive reuse.
const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 90 * time.Second
	shutdownTimeout   = 10 * time.Second
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	// The embed FS roots at the repo root, so data files live at "data/...".
	dataFS, err := fs.Sub(portfolio.FS, "data")
	if err != nil {
		logger.Error("assets sub data", "err", err)
		os.Exit(1)
	}

	theme, err := config.LoadTheme(dataFS, "theme.json")
	if err != nil {
		logger.Error("load theme", "err", err)
		os.Exit(1)
	}

	projects, err := config.LoadProjects(dataFS, "projects.json")
	if err != nil {
		logger.Error("load projects", "err", err)
		os.Exit(1)
	}

	about, err := config.LoadAbout(dataFS, "about.json")
	if err != nil {
		logger.Error("load about", "err", err)
		os.Exit(1)
	}

	// The CV is a committed snapshot, refreshed by scripts/refresh-cv.sh.
	cv, err := config.LoadCV(dataFS, "cv.json")
	if err != nil {
		logger.Error("load cv", "err", err)
		os.Exit(1)
	}

	h := handler.New(portfolio.FS, theme, projects, about, cv)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.Home)
	mux.HandleFunc("GET /robots.txt", h.RobotsTxt)
	mux.HandleFunc("GET /healthz", h.Health)
	mux.HandleFunc("GET /sitemap.xml", h.SitemapXML)
	mux.HandleFunc("GET /about", h.About)
	mux.HandleFunc("GET /cv", h.CV)
	mux.Handle("GET /static/", http.StripPrefix("/static/", h.Static()))
	mux.HandleFunc("GET /", h.NotFound)

	srv := &http.Server{
		Addr:              ":8080",
		Handler:           loggingMiddleware(httpx.Gzip(httpx.CacheControl(mux)), logger),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	// Catch SIGINT/SIGTERM for graceful shutdown.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server listening", "addr", "http://localhost:8080")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		if err != nil {
			logger.Error("server error", "err", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		logger.Info("shutdown signal received, draining in-flight requests")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown failed", "err", err)
		}
		// Wait for the listener goroutine to return.
		if err := <-errCh; err != nil {
			logger.Error("server error during shutdown", "err", err)
			os.Exit(1)
		}
		logger.Info("server stopped cleanly")
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
		r.ResponseWriter.WriteHeader(code)
	}
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *statusRecorder) ReadFrom(src io.Reader) (int64, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	if rf, ok := r.ResponseWriter.(io.ReaderFrom); ok {
		return rf.ReadFrom(src)
	}
	return io.Copy(r.ResponseWriter, src)
}

func (r *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if hj, ok := r.ResponseWriter.(http.Hijacker); ok {
		return hj.Hijack()
	}
	return nil, nil, errors.New("underlying writer does not implement http.Hijacker")
}

// loggingMiddleware logs method, path, status, and duration for each request.
func loggingMiddleware(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		logger.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration", time.Since(start).Round(time.Microsecond).String(),
		)
	})
}

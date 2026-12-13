package handler

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/conamu/portfolio"
	"github.com/conamu/portfolio/internal/config"
)

func newTestHandler(t *testing.T) *Handler {
	t.Helper()
	theme, err := config.LoadTheme(portfolio.FS, "data/theme.json")
	// portfolio.FS roots at repo root; handler expects full FS (it subs web/...)
	if err != nil {
		t.Fatalf("LoadTheme: %v", err)
	}
	projects, err := config.LoadProjects(portfolio.FS, "data/projects.json")
	if err != nil {
		t.Fatalf("LoadProjects: %v", err)
	}
	about, err := config.LoadAbout(portfolio.FS, "data/about.json")
	if err != nil {
		t.Fatalf("LoadAbout: %v", err)
	}
	return New(portfolio.FS, theme, projects, about)
}

func TestHomeRenders200(t *testing.T) {
	h := newTestHandler(t)
	rec := httptest.NewRecorder()
	h.Home(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(strings.ToLower(body), "<!doctype") {
		t.Error("body missing doctype")
	}
	if len(body) < 100 {
		t.Errorf("body too short: %d bytes", len(body))
	}
}

func TestNotFoundRenders404(t *testing.T) {
	h := newTestHandler(t)
	rec := httptest.NewRecorder()
	h.NotFound(rec, httptest.NewRequest(http.MethodGet, "/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(strings.ToLower(rec.Body.String()), "<!doctype") {
		t.Error("expected HTML doctype in 404 body")
	}
}

func TestHealth(t *testing.T) {
	h := newTestHandler(t)
	rec := httptest.NewRecorder()
	h.Health(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if strings.TrimSpace(rec.Body.String()) != "ok" {
		t.Errorf("body = %q", rec.Body.String())
	}
}

func TestCVSuccess(t *testing.T) {
	// Stub CV API stub on a fresh httptest server; first call populates the
	// shared config cache with this stub's URL (test binary starts with empty cache).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":{"basics":{"name":"Stub Person"},"sections":{"experience":{"items":[]},"skills":{"items":[]},"languages":{"items":[]},"certifications":{"items":[]},"projects":{"items":[]}}}}`)
	}))
	defer srv.Close()

	theme, _ := config.LoadTheme(portfolio.FS, "data/theme.json")
	about, err := config.LoadAbout(portfolio.FS, "data/about.json")
	if err != nil {
		t.Fatal(err)
	}
	about.CVApiURL = srv.URL
	h := New(portfolio.FS, theme, nil, about)

	rec := httptest.NewRecorder()
	h.CV(rec, httptest.NewRequest(http.MethodGet, "/cv", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body: %s", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); !strings.Contains(body, "Stub Person") {
		t.Errorf("expected stub CV name in body, got %q", body[:min(200, len(body))])
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

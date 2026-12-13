package handler

import (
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
	cv, err := config.LoadCV(portfolio.FS, "data/cv.json")
	if err != nil {
		t.Fatalf("LoadCV: %v", err)
	}
	return New(portfolio.FS, theme, projects, about, cv)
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
	theme, _ := config.LoadTheme(portfolio.FS, "data/theme.json")
	about, err := config.LoadAbout(portfolio.FS, "data/about.json")
	if err != nil {
		t.Fatal(err)
	}
	cv := config.CVData{
		Basics: config.CVBasics{
			Name:     "Stub Person",
			Headline: "Tester",
			Email:    "stub@example.com",
			Location: "Berlin",
		},
	}
	h := New(portfolio.FS, theme, nil, about, cv)

	rec := httptest.NewRecorder()
	h.CV(rec, httptest.NewRequest(http.MethodGet, "/cv", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body: %s", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); !strings.Contains(body, "Stub Person") {
		t.Errorf("expected fixture CV name in body, got %q", body[:min(200, len(body))])
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

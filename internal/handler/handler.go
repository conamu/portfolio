package handler

import (
	"bytes"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"strings"

	"github.com/conamu/portfolio/internal/config"
)

// TemplateData is the common envelope passed to every template.
type TemplateData struct {
	Theme    config.Theme
	Page     string // "home" | "about" | "cv"
	Projects []config.Project
	About    config.About
	CV       config.CVData
}

// Handler holds shared dependencies for all HTTP handlers.
type Handler struct {
	templates *template.Template
	static    http.Handler
	theme     config.Theme
	projects  []config.Project
	about     config.About
}

func New(fsys fs.FS, theme config.Theme, projects []config.Project, about config.About) *Handler {
	funcMap := template.FuncMap{
		"nl2br": func(s string) template.HTML {
			escaped := template.HTMLEscapeString(s)
			return template.HTML(strings.ReplaceAll(escaped, "\n", "<br>"))
		},
		"safeHTML": func(s string) template.HTML {
			return template.HTML(s)
		},
	}

	tmplFS, err := fs.Sub(fsys, "web/templates")
	if err != nil {
		panic("assets: cannot sub into web/templates: " + err.Error())
	}
	tmpl := template.Must(
		template.New("").Funcs(funcMap).ParseFS(tmplFS, "*.html"),
	)

	staticFS, err := fs.Sub(fsys, "web/static")
	if err != nil {
		panic("assets: cannot sub into web/static: " + err.Error())
	}

	return &Handler{
		templates: tmpl,
		static:    http.FileServerFS(staticFS),
		theme:     theme,
		projects:  projects,
		about:     about,
	}
}

// Static returns the embedded static file handler (strip /static/ before using).
func (h *Handler) Static() http.Handler { return h.static }

func (h *Handler) Home(w http.ResponseWriter, r *http.Request) {
	h.render(w, "home.html", TemplateData{
		Theme:    h.theme,
		Page:     "home",
		Projects: h.projects,
	}, http.StatusOK)
}

func (h *Handler) About(w http.ResponseWriter, r *http.Request) {
	h.render(w, "about.html", TemplateData{
		Theme: h.theme,
		Page:  "about",
		About: h.about,
	}, http.StatusOK)
}

func (h *Handler) CV(w http.ResponseWriter, r *http.Request) {
	cv, stale, err := config.FetchCV(h.about.CVApiURL)
	if err != nil {
		log.Printf("cv fetch error: %v", err)
		http.Error(w, "Could not load CV data. Please try again later.", http.StatusBadGateway)
		return
	}
	if stale {
		log.Printf("cv: serving stale cached data")
	}
	h.render(w, "cv.html", TemplateData{
		Theme: h.theme,
		Page:  "cv",
		About: h.about,
		CV:    cv,
	}, http.StatusOK)
}

func (h *Handler) NotFound(w http.ResponseWriter, r *http.Request) {
	h.render(w, "404.html", TemplateData{
		Theme: h.theme,
		Page:  "notfound",
	}, http.StatusNotFound)
}

func (h *Handler) render(w http.ResponseWriter, name string, data TemplateData, status int) {
	var buf bytes.Buffer
	if err := h.templates.ExecuteTemplate(&buf, name, data); err != nil {
		log.Printf("template error (%s): %v", name, err)
		if status == http.StatusOK {
			status = http.StatusInternalServerError
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		w.Write([]byte(fallbackHTML(status)))
		return
	}
	w.WriteHeader(status)
	w.Write(buf.Bytes())
}

func fallbackHTML(status int) string {
	msg := "Internal Server Error"
	if status == http.StatusNotFound {
		msg = "Not Found"
	}
	return `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>` + msg + `</title></head><body><h1>` + msg + `</h1></body></html>`
}

package handler

import (
	"bytes"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"path"
	"strings"

	"github.com/conamu/portfolio/internal/config"
)

// TemplateData is the common envelope passed to every template.
type TemplateData struct {
	Theme       config.Theme
	Page        string // "home" | "about" | "cv"
	Projects    []config.Project
	About       config.About
	CV          config.CVData
	Description string
	SiteURL     string
}

// Handler holds shared dependencies for all HTTP handlers.
type Handler struct {
	templates *template.Template
	staticFS  fs.FS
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
		staticFS:  staticFS,
		static:    http.FileServerFS(staticFS),
		theme:     theme,
		projects:  projects,
		about:     about,
	}
}

// Static returns a handler for embedded static files (strip /static/ before using).
// Valid files are served by the FileServer; anything else (missing, directory,
// traversal attempt) renders the styled 404 page instead of a FileServer text error.
func (h *Handler) Static() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if p == "" || p == "." {
			h.NotFound(w, r)
			return
		}
		f, err := h.staticFS.Open(p)
		if err != nil {
			h.NotFound(w, r)
			return
		}
		st, err := f.Stat()
		f.Close()
		if err != nil || st.IsDir() {
			h.NotFound(w, r)
			return
		}
		h.static.ServeHTTP(w, r)
	})
}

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

// Health responds with 200 "ok" text/plain; no template rendering or data fetches.
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write([]byte("ok"))
}

// RobotsTxt serves /robots.txt: allow all routes and point at the sitemap.
func (h *Handler) RobotsTxt(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write([]byte("User-agent: *\nAllow: /\n\nSitemap: " + config.SiteBaseURL + "/sitemap.xml\n"))
}

// SitemapXML serves /sitemap.xml: the three routes with priority/changefreq.
func (h *Handler) SitemapXML(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>` + config.SiteBaseURL + `/</loc><priority>1.0</priority><changefreq>monthly</changefreq></url>
  <url><loc>` + config.SiteBaseURL + `/about</loc><priority>0.8</priority><changefreq>monthly</changefreq></url>
  <url><loc>` + config.SiteBaseURL + `/cv</loc><priority>0.8</priority><changefreq>monthly</changefreq></url>
</urlset>
`))
}

func (h *Handler) NotFound(w http.ResponseWriter, r *http.Request) {
	h.render(w, "404.html", TemplateData{
		Theme: h.theme,
		Page:  "notfound",
	}, http.StatusNotFound)
}

func (h *Handler) render(w http.ResponseWriter, name string, data TemplateData, status int) {
	data.Description = config.Description
	data.SiteURL = config.SiteBaseURL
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

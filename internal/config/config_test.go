package config

import (
	"io/fs"
	"testing"
	"testing/fstest"

	portfolio "github.com/conamu/portfolio"
)

func dataFS(t *testing.T) fs.FS {
	t.Helper()
	sub, err := fs.Sub(portfolio.FS, "data")
	if err != nil {
		t.Fatalf("sub data: %v", err)
	}
	return sub
}

func TestLoadThemeFromEmbeddedData(t *testing.T) {
	theme, err := LoadTheme(dataFS(t), "theme.json")
	if err != nil {
		t.Fatalf("LoadTheme: %v", err)
	}
	if theme.SiteTitle == "" {
		t.Error("SiteTitle empty")
	}
	if theme.Light.Background == "" || theme.Dark.Background == "" {
		t.Error("light/dark backgrounds empty")
	}
	if theme.FontFamily == "" || theme.LogoText == "" {
		t.Error("font family / logo text empty")
	}
}

func TestLoadProjectsFromEmbeddedData(t *testing.T) {
	projects, err := LoadProjects(dataFS(t), "projects.json")
	if err != nil {
		t.Fatalf("LoadProjects: %v", err)
	}
	if len(projects) == 0 {
		t.Fatal("no projects loaded")
	}
	for _, p := range projects {
		if p.ID == "" || p.Title == "" {
			t.Errorf("project missing id/title: %+v", p)
		}
	}
}

func TestLoadAboutFromEmbeddedData(t *testing.T) {
	about, err := LoadAbout(dataFS(t), "about.json")
	if err != nil {
		t.Fatalf("LoadAbout: %v", err)
	}
	if about.Name == "" || about.CVApiURL == "" {
		t.Errorf("about missing name/cv_api_url: %+v", about)
	}
	if !about.ShowCV {
		t.Error("expected show_cv=true in embedded data")
	}
}

func TestLoadTheme_MissingFile(t *testing.T) {
	_, err := LoadTheme(fstest.MapFS{}, "nope.json")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestLoadProjects_InvalidJSON(t *testing.T) {
	fsys := fstest.MapFS{"projects.json": &fstest.MapFile{Data: []byte("{not json")}}
	_, err := LoadProjects(fsys, "projects.json")
	if err == nil {
		t.Fatal("expected decode error")
	}
}

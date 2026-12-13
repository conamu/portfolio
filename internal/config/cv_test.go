package config

import (
	"testing"
	"testing/fstest"

	"github.com/conamu/portfolio"
)

func validPayload(t *testing.T) string {
	t.Helper()
	return `{"data":{"basics":{"name":"Test Person","headline":"Tester","email":"t@example.com","location":"Berlin"},"sections":{"experience":{"items":[{"company":"Acme","position":"Dev","period":"2024","location":"Berlin","description":"Did things","website":{"url":"https://example.com","label":"Acme"}}]},"skills":{"items":[{"name":"Go","proficiency":"3 Years","keywords":["API"]}]},"languages":{"items":[{"language":"English","fluency":"Native"}]},"certifications":{"items":[{"title":"Cert","issuer":"Acme","date":"2024","website":{"url":"https://example.com/cert"}}]},"projects":{"items":[{"name":"Proj","period":"2024","description":"Did things","website":{"url":"https://example.com/proj"}}]}}}}`
}

func TestLoadCV_ValidPayload(t *testing.T) {
	fsys := fstest.MapFS{"cv.json": {Data: []byte(validPayload(t))}}
	d, err := LoadCV(fsys, "cv.json")
	if err != nil {
		t.Fatalf("LoadCV: %v", err)
	}
	if d.Basics.Name != "Test Person" {
		t.Errorf("unexpected name %q", d.Basics.Name)
	}
	if d.Basics.Email != "t@example.com" {
		t.Errorf("unexpected email %q", d.Basics.Email)
	}
	if len(d.Sections.Experience.Items) != 1 || d.Sections.Experience.Items[0].Company != "Acme" {
		t.Errorf("unexpected experience %+v", d.Sections.Experience.Items)
	}
	if d.Sections.Experience.Items[0].URL.Href != "https://example.com" {
		t.Errorf("unexpected experience URL %q", d.Sections.Experience.Items[0].URL.Href)
	}
	if len(d.Sections.Skills.Items) != 1 || d.Sections.Skills.Items[0].Name != "Go" {
		t.Errorf("unexpected skills %+v", d.Sections.Skills.Items)
	}
	if d.Sections.Skills.Items[0].Keywords[0] != "API" {
		t.Errorf("unexpected skill keywords %+v", d.Sections.Skills.Items[0].Keywords)
	}
	if d.Sections.Languages.Items[0].Name != "English" {
		t.Errorf("unexpected languages %+v", d.Sections.Languages.Items)
	}
	if d.Sections.Certs.Items[0].Name != "Cert" {
		t.Errorf("unexpected certs %+v", d.Sections.Certs.Items)
	}
	if d.Sections.Projects.Items[0].Name != "Proj" {
		t.Errorf("unexpected projects %+v", d.Sections.Projects.Items)
	}
}

func TestLoadCV_HiddenItemsFiltered(t *testing.T) {
	payload := `{"data":{"basics":{"name":"Test Person"},"sections":{"experience":{"items":[{"company":"Visible","position":"Dev","hidden":false},{"company":"Secret","position":"Dev","hidden":true}]},"skills":{"items":[]},"languages":{"items":[{"language":"Hidden","fluency":"Native","hidden":true}]},"certifications":{"items":[]},"projects":{"items":[]}}}}`
	fsys := fstest.MapFS{"cv.json": {Data: []byte(payload)}}
	d, err := LoadCV(fsys, "cv.json")
	if err != nil {
		t.Fatalf("LoadCV: %v", err)
	}
	if len(d.Sections.Experience.Items) != 1 {
		t.Fatalf("expected 1 visible experience item, got %d", len(d.Sections.Experience.Items))
	}
	if d.Sections.Experience.Items[0].Company != "Visible" {
		t.Errorf("unexpected company %q", d.Sections.Experience.Items[0].Company)
	}
	if len(d.Sections.Languages.Items) != 0 {
		t.Fatalf("expected hidden languages filtered out, got %d", len(d.Sections.Languages.Items))
	}
}

func TestLoadCV_EmptyPayloadRejected(t *testing.T) {
	payload := `{"data":{"basics":{},"sections":{"experience":{"items":[]},"skills":{"items":[]}}}}`
	fsys := fstest.MapFS{"cv.json": {Data: []byte(payload)}}
	if _, err := LoadCV(fsys, "cv.json"); err == nil {
		t.Fatal("expected error for payload with no usable content")
	}
}

func TestLoadCV_MissingFile(t *testing.T) {
	fsys := fstest.MapFS{}
	if _, err := LoadCV(fsys, "cv.json"); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestLoadCV_CommittedSnapshot(t *testing.T) {
	// The committed data/cv.json must always load and pass validation.
	// This guards against shipping a snapshot the app cannot decode.
	d, err := LoadCV(portfolio.FS, "data/cv.json")
	if err != nil {
		t.Fatalf("LoadCV on embedded data/cv.json: %v", err)
	}
	if d.Basics.Name == "" {
		t.Error("embedded data/cv.json has empty basics.name")
	}
}

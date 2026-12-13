package config

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
)

// cvAPIResponse is the raw envelope returned by the public rxresume API.
// The actual content sits one level down inside "data".
type cvAPIResponse struct {
	Data CVData `json:"data"`
}

// CVData holds the resume content unpacked from the API envelope.
type CVData struct {
	Basics   CVBasics   `json:"basics"`
	Sections CVSections `json:"sections"`
}

type CVBasics struct {
	Name     string `json:"name"`
	Headline string `json:"headline"`
	Email    string `json:"email"`
	Location string `json:"location"`
}

// CVLink is an external link on a resume entry. The API exposes
// website objects with a "url" and an optional "label"; we only need the URL.
type CVLink struct {
	Href string `json:"url"`
}

type CVSections struct {
	Experience CVSection[CVExperienceItem] `json:"experience"`
	Skills     CVSection[CVSkillItem]      `json:"skills"`
	Languages  CVSection[CVLanguageItem]   `json:"languages"`
	Certs      CVSection[CVCertItem]       `json:"certifications"`
	Projects   CVSection[CVProjectItem]    `json:"projects"`
}

type CVSection[T any] struct {
	Items []T `json:"items"`
}

type CVExperienceItem struct {
	Hidden   bool   `json:"hidden"`
	Company  string `json:"company"`
	Position string `json:"position"`
	Date     string `json:"period"`
	Location string `json:"location"`
	Summary  string `json:"description"`
	URL      CVLink `json:"website"`
}

type CVSkillItem struct {
	Hidden      bool     `json:"hidden"`
	Name        string   `json:"name"`
	Description string   `json:"proficiency"`
	Keywords    []string `json:"keywords"`
}

type CVLanguageItem struct {
	Hidden      bool   `json:"hidden"`
	Name        string `json:"language"`
	Description string `json:"fluency"`
}

type CVCertItem struct {
	Hidden bool   `json:"hidden"`
	Name   string `json:"title"`
	Issuer string `json:"issuer"`
	Date   string `json:"date"`
	URL    CVLink `json:"website"`
}

type CVProjectItem struct {
	Hidden  bool   `json:"hidden"`
	Name    string `json:"name"`
	Summary string `json:"description"`
	Date    string `json:"period"`
	URL     CVLink `json:"website"`
}

// LoadCV reads and unpacks the committed snapshot (data/cv.json) into CVData.
// The snapshot is refreshed by scripts/refresh-cv.sh; see data/cv.json.
// It is kept in the raw public-API envelope shape, which is validated and
// hidden-filtered by decodeCV.
func LoadCV(fsys fs.FS, path string) (CVData, error) {
	f, err := fsys.Open(path)
	if err != nil {
		return CVData{}, err
	}
	defer f.Close()
	body, err := io.ReadAll(f)
	if err != nil {
		return CVData{}, err
	}
	return decodeCV(body)
}

// --- decode/validate/filter helpers used by scripts and tests ---

// decodeCV parses an API body, validates it, and drops hidden items.
// It returns an error if the payload has no usable CV content.
func decodeCV(body []byte) (CVData, error) {
	var envelope cvAPIResponse
	if err := json.Unmarshal(body, &envelope); err != nil {
		return CVData{}, fmt.Errorf("decode cv: %w", err)
	}
	if envelope.Data.Basics.Name == "" && len(envelope.Data.Sections.Experience.Items) == 0 && len(envelope.Data.Sections.Skills.Items) == 0 {
		return CVData{}, fmt.Errorf("decode cv: payload has no usable CV content")
	}

	env := envelope.Data
	sec := &env.Sections
	sec.Experience.Items = filterItems(sec.Experience.Items, func(i CVExperienceItem) bool { return i.Hidden })
	sec.Skills.Items = filterItems(sec.Skills.Items, func(i CVSkillItem) bool { return i.Hidden })
	sec.Languages.Items = filterItems(sec.Languages.Items, func(i CVLanguageItem) bool { return i.Hidden })
	sec.Certs.Items = filterItems(sec.Certs.Items, func(i CVCertItem) bool { return i.Hidden })
	sec.Projects.Items = filterItems(sec.Projects.Items, func(i CVProjectItem) bool { return i.Hidden })
	return env, nil
}

func filterItems[T any](items []T, hidden func(T) bool) []T {
	out := make([]T, 0, len(items))
	for _, it := range items {
		if hidden(it) {
			continue
		}
		out = append(out, it)
	}
	return out
}

package config

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// cvAPIResponse is the raw envelope returned by the rxresume public API.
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

var cvClient = &http.Client{Timeout: 25 * time.Second}

// now is time.Now; it is a variable so tests can substitute a fixed clock.
var now = time.Now

const (
	cacheTTL     = 10 * time.Minute
	maxBodyBytes = 1 << 20 // 1 MiB
)

// FetchError describes a failed CV fetch with a typed reason.
type FetchError struct {
	Op         string
	StatusCode int // 0 when no HTTP response was received
	Err        error
}

func (e *FetchError) Error() string {
	if e.StatusCode != 0 {
		return fmt.Sprintf("fetch cv: %s: unexpected status %d", e.Op, e.StatusCode)
	}
	if e.Err != nil {
		return fmt.Sprintf("fetch cv: %s: %v", e.Op, e.Err)
	}
	return fmt.Sprintf("fetch cv: %s", e.Op)
}

func (e *FetchError) Unwrap() error { return e.Err }

type cacheEntry struct {
	data      CVData
	fetchedAt time.Time
}

var (
	cacheMu sync.Mutex
	cache   *cacheEntry
)

// FetchCV returns CV data for the given API URL. If fresh cached data
// exists it is returned without hitting the network. On fetch failure,
// stale cached data is returned with stale=true; when no cache exists a
// non-nil error is returned.
func FetchCV(apiURL string) (data CVData, stale bool, err error) {
	cacheMu.Lock()
	if cache != nil && now().Sub(cache.fetchedAt) < cacheTTL {
		data = cache.data
		cacheMu.Unlock()
		return data, false, nil
	}
	cacheMu.Unlock()

	live, err := fetchCV(apiURL)
	if err != nil {
		cacheMu.Lock()
		defer cacheMu.Unlock()
		if cache != nil {
			return cache.data, true, nil
		}
		return CVData{}, false, err
	}

	cacheMu.Lock()
	cache = &cacheEntry{data: live, fetchedAt: now()}
	cacheMu.Unlock()
	return live, false, nil
}

func fetchCV(apiURL string) (CVData, error) {
	resp, err := cvClient.Get(apiURL)
	if err != nil {
		return CVData{}, &FetchError{Op: "get", Err: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return CVData{}, &FetchError{Op: "status", StatusCode: resp.StatusCode}
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		return CVData{}, &FetchError{Op: "read", Err: err}
	}
	if len(body) > maxBodyBytes {
		return CVData{}, &FetchError{Op: "read", Err: fmt.Errorf("body exceeds %d bytes", maxBodyBytes)}
	}

	var envelope cvAPIResponse
	if err := json.Unmarshal(body, &envelope); err != nil {
		return CVData{}, &FetchError{Op: "decode", Err: err}
	}
	if envelope.Data.Basics.Name == "" && len(envelope.Data.Sections.Experience.Items) == 0 && len(envelope.Data.Sections.Skills.Items) == 0 {
		return CVData{}, &FetchError{Op: "decode", Err: fmt.Errorf("payload has no usable CV content")}
	}

	// Drop entries explicitly hidden in the resume; they must not be
	// rendered on the public site.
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

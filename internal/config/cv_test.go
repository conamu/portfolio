package config

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func resetCache(t *testing.T) {
	t.Helper()
	cacheMu.Lock()
	cache = nil
	cacheMu.Unlock()
	orig := now
	t.Cleanup(func() { now = orig })
}

func setClock(t *testing.T, base time.Time) *time.Time {
	t.Helper()
	current := base
	now = func() time.Time { return current }
	return &current
}

func validPayload(t *testing.T) string {
	t.Helper()
	return `{"data":{"basics":{"name":"Test Person","headline":"Tester","email":"t@example.com","location":"Berlin"},"sections":{"experience":{"items":[{"company":"Acme","position":"Dev","period":"2024","location":"Berlin","description":"Did things","website":{"url":"https://example.com","label":"Acme"}}]},"skills":{"items":[{"name":"Go","proficiency":"3 Years","keywords":["API"]}]},"languages":{"items":[{"language":"English","fluency":"Native"}]},"certifications":{"items":[{"title":"Cert","issuer":"Acme","date":"2024","website":{"url":"https://example.com/cert"}}]},"projects":{"items":[{"name":"Proj","period":"2024","description":"Did things","website":{"url":"https://example.com/proj"}}]}}}}`
}

func TestFetchCV_FreshCacheShortCircuit(t *testing.T) {
	resetCache(t)
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, validPayload(t))
	}))
	defer srv.Close()

	setClock(t, time.Now())
	d1, stale1, err := FetchCV(srv.URL)
	if err != nil || stale1 {
		t.Fatalf("first fetch: data=%+v stale=%v err=%v", d1, stale1, err)
	}
	if d1.Basics.Name != "Test Person" {
		t.Errorf("unexpected name %q", d1.Basics.Name)
	}
	d2, stale2, err := FetchCV(srv.URL)
	if err != nil || stale2 {
		t.Fatalf("second fetch: stale=%v err=%v", stale2, err)
	}
	if d2.Basics.Name != d1.Basics.Name {
		t.Errorf("unexpected data mismatch: %q vs %q", d1.Basics.Name, d2.Basics.Name)
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Errorf("expected 1 network hit, got %d", got)
	}
}

func TestFetchCV_NoCacheErrorThenStaleFallback(t *testing.T) {
	resetCache(t)
	var fail atomic.Bool
	fail.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, validPayload(t))
	}))
	defer srv.Close()

	current := setClock(t, time.Now())

	// First call: no cache, fetch fails -> error.
	_, _, err := FetchCV(srv.URL)
	if err == nil {
		t.Fatal("expected error with no cache")
	}
	var fe *FetchError
	if !errors.As(err, &fe) {
		t.Fatalf("expected *FetchError, got %T: %v", err, err)
	}
	if fe.StatusCode != http.StatusBadGateway {
		t.Errorf("expected status 502, got %d", fe.StatusCode)
	}

	// Second call: fetch succeeds -> populates cache.
	fail.Store(false)
	d, stale, err := FetchCV(srv.URL)
	if err != nil || stale {
		t.Fatalf("success fetch: stale=%v err=%v", stale, err)
	}
	if d.Basics.Name != "Test Person" {
		t.Errorf("unexpected data %+v", d.Basics)
	}

	// Expire TTL, then fail: stale data returned, no error.
	*current = current.Add(cacheTTL + time.Minute)
	fail.Store(true)
	d, stale, err = FetchCV(srv.URL)
	if err != nil {
		t.Fatalf("stale path: expected no error, got %v", err)
	}
	if !stale {
		t.Error("expected stale=true")
	}
	if d.Basics.Name != "Test Person" {
		t.Errorf("expected cached data, got %+v", d.Basics)
	}
}

func TestFetchCV_OversizedBodyRejected(t *testing.T) {
	resetCache(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(make([]byte, maxBodyBytes+10))
	}))
	defer srv.Close()
	setClock(t, time.Now())
	_, _, err := FetchCV(srv.URL)
	if err == nil {
		t.Fatal("expected oversized body error")
	}
}

func TestFetchCV_EmptyPayloadRejected(t *testing.T) {
	resetCache(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":{"basics":{},"sections":{"experience":{"items":[]},"skills":{"items":[]}}}}`)
	}))
	defer srv.Close()
	setClock(t, time.Now())
	_, _, err := FetchCV(srv.URL)
	if err == nil {
		t.Fatal("expected decode/content error")
	}
}

func TestFetchCV_HiddenItemsFiltered(t *testing.T) {
	resetCache(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":{"basics":{"name":"Test Person"},"sections":{"experience":{"items":[{"company":"Visible","position":"Dev","hidden":false},{"company":"Secret","position":"Dev","hidden":true}]},"skills":{"items":[]},"languages":{"items":[{"language":"Hidden","fluency":"Native","hidden":true}]},"certifications":{"items":[]},"projects":{"items":[]}}}}`)
	}))
	defer srv.Close()
	setClock(t, time.Now())
	d, stale, err := FetchCV(srv.URL)
	if err != nil || stale {
		t.Fatalf("fetch: stale=%v err=%v", stale, err)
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

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTimeoutPersistsAndOnlyChangesNewSessions(t *testing.T) {
	store := testPasswordStore(t)
	if got := store.currentSessionTimeout(); got != 480 {
		t.Fatalf("default session timeout = %d minutes", got)
	}
	issue := func() time.Time {
		t.Helper()
		token, err := store.newSession("operator", oldFixture)
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.AddCookie(&http.Cookie{Name: operatorSessionName, Value: token})
		digest, ok := sessionDigest(request)
		if !ok {
			t.Fatal("expected session digest")
		}
		return store.sessions[digest].expires
	}
	firstExpiry := issue()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/settings/session-timeout", strings.NewReader(`{"minutes":15}`))
	response := httptest.NewRecorder()
	store.changeSessionTimeout(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("timeout change returned HTTP %d", response.Code)
	}
	newExpiry := issue()
	if d := time.Until(newExpiry); d < 14*time.Minute || d > 15*time.Minute {
		t.Fatalf("new session expires in %s", d)
	}
	var foundOld bool
	for _, session := range store.sessions {
		foundOld = foundOld || session.expires.Equal(firstExpiry)
	}
	if !foundOld || time.Until(firstExpiry) < 7*time.Hour {
		t.Fatal("timeout change altered the existing session")
	}
	reopened, err := openPasswordStore(store.path)
	if err != nil || reopened.currentSessionTimeout() != 15 {
		t.Fatalf("timeout did not persist: %v", err)
	}
	if !reopened.authenticate(oldFixture) {
		t.Fatal("timeout change altered the password verifier")
	}
}

func TestTimeoutRejectsOutOfRangeValues(t *testing.T) {
	store := testPasswordStore(t)
	for _, body := range []string{`{"minutes":0}`, `{"minutes":1441}`, `{"minutes":1.5}`, `{}`} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/session-timeout", strings.NewReader(body))
		res := httptest.NewRecorder()
		store.changeSessionTimeout(res, req)
		if res.Code != http.StatusBadRequest {
			t.Fatalf("invalid timeout returned HTTP %d: %s", res.Code, body)
		}
	}
	if got := store.currentSessionTimeout(); got != 480 {
		t.Fatalf("invalid request changed timeout to %d", got)
	}
}

func TestOriginFallbackOnlyForSameOriginFormNavigation(t *testing.T) {
	for _, tt := range []struct {
		path, header, site, mode, destination string
		allowed                               bool
	}{
		{"/signin", "https://keymaster.example.org:8443", "", "", "", true},
		{"/signin", "null", "same-origin", "navigate", "document", true},
		{"/signout", "", "same-origin", "navigate", "document", true},
		{"/signin", "null", "same-site", "navigate", "document", false},
		{"/signin", "null", "cross-site", "navigate", "document", false},
		{"/signin", "https://sibling.invalid", "same-origin", "navigate", "document", false},
		{"/signin", "null", "same-origin", "cors", "empty", false},
		{"/api/v1/settings/session-timeout", "null", "same-origin", "navigate", "document", false},
		{"/api/v1/settings/session-timeout", "https://keymaster.example.org:8443", "same-origin", "cors", "empty", true},
	} {
		req := httptest.NewRequest(http.MethodPost, tt.path, nil)
		req.Header.Set("Origin", tt.header)
		req.Header.Set("Sec-Fetch-Site", tt.site)
		req.Header.Set("Sec-Fetch-Mode", tt.mode)
		req.Header.Set("Sec-Fetch-Dest", tt.destination)
		if got := sameOriginPost(req, "https://keymaster.example.org:8443"); got != tt.allowed {
			t.Errorf("sameOriginPost(%+v) = %v", tt, got)
		}
	}
}

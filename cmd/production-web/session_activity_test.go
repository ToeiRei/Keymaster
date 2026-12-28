package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestActivityRenewsIdleTimeoutWithoutRevivingExpiredSession(t *testing.T) {
	store := testPasswordStore(t)
	store.sessionMinutes = 1
	start := time.Now()
	token, err := newOperatorToken()
	if err != nil {
		t.Fatal(err)
	}
	store.rememberSessionLocked(token, start)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/session/activity", nil)
	request.AddCookie(&http.Cookie{Name: operatorSessionName, Value: token})
	digest, _ := sessionDigest(request)

	if !store.checkSession(request, start.Add(30*time.Second), false) {
		t.Fatal("idle session expired early")
	}
	if expiry := store.sessions[digest].expires; !expiry.Equal(start.Add(time.Minute)) {
		t.Fatalf("ordinary read extended the session to %v", expiry)
	}
	for _, elapsed := range []time.Duration{50 * time.Second, 100 * time.Second, 150 * time.Second} {
		if !store.checkSession(request, start.Add(elapsed), true) {
			t.Fatalf("active session expired after %v", elapsed)
		}
	}
	if !store.checkSession(request, start.Add(209*time.Second), false) {
		t.Fatal("session expired less than one minute after its last activity")
	}
	if store.checkSession(request, start.Add(210*time.Second), true) {
		t.Fatal("an expired session was renewed")
	}
	if _, exists := store.sessions[digest]; exists {
		t.Fatal("expired token remained in the session map")
	}
}

func TestActivityRequiresSessionCookie(t *testing.T) {
	store := testPasswordStore(t)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/session/activity", nil)
	request.SetBasicAuth("operator", oldFixture)
	response := httptest.NewRecorder()
	store.browserActivity(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("activity without a session cookie returned HTTP %d", response.Code)
	}
}

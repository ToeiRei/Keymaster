package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	oldFixture = "fixture-original-password-622c74ca"
	newFixture = "s3eD7Q"
)

func testPasswordStore(t *testing.T) *passwordStore {
	t.Helper()
	path := filepath.Join(t.TempDir(), "operator.verifier")
	hash := sha256.Sum256([]byte(oldFixture))
	if err := os.WriteFile(path, []byte(hex.EncodeToString(hash[:])+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := openPasswordStore(path)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func requestPasswordChange(t *testing.T, store *passwordStore, current, next string) int {
	t.Helper()
	payload, err := json.Marshal(map[string]string{"current": current, "next": next})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/operator/password", strings.NewReader(string(payload)))
	response := httptest.NewRecorder()
	store.changePassword(response, req)
	return response.Code
}

func TestPasswordRotationPersistsAndRejectsOldPassword(t *testing.T) {
	store := testPasswordStore(t)
	if code := requestPasswordChange(t, store, "wrong current password", newFixture); code != http.StatusForbidden {
		t.Fatalf("wrong current password returned HTTP %d", code)
	}
	if code := requestPasswordChange(t, store, oldFixture, "short"); code != http.StatusBadRequest {
		t.Fatalf("five-character password returned HTTP %d", code)
	}
	if !store.authenticate(oldFixture) {
		t.Fatal("failed requests changed the credential")
	}
	if code := requestPasswordChange(t, store, oldFixture, newFixture); code != http.StatusNoContent {
		t.Fatalf("valid password change returned HTTP %d", code)
	}
	if store.authenticate(oldFixture) || !store.authenticate(newFixture) {
		t.Fatal("running server did not switch credentials")
	}
	next, err := openPasswordStore(store.path)
	if err != nil {
		t.Fatal(err)
	}
	if next.authenticate(oldFixture) || !next.authenticate(newFixture) {
		t.Fatal("saved verifier did not survive reopen")
	}
	data, err := os.ReadFile(store.path)
	if err != nil || !strings.HasPrefix(string(data), passwordFormat+":") ||
		strings.Contains(string(data), oldFixture) || strings.Contains(string(data), newFixture) {
		t.Fatal("unexpected verifier encoding")
	}
	stat, err := os.Stat(store.path)
	if err != nil || stat.Mode().Perm() != 0600 {
		t.Fatalf("verifier permissions not private: %v", err)
	}
}

func TestOnlyOneConcurrentChangeCanUseOldPassword(t *testing.T) {
	store := testPasswordStore(t)
	statuses := make(chan error, 2)
	var group sync.WaitGroup
	for _, password := range []string{newFixture, newFixture + "-second"} {
		group.Go(func() { _, err := store.rotate(oldFixture, password); statuses <- err })
	}
	group.Wait()
	close(statuses)
	var success int
	for err := range statuses {
		if err == nil {
			success++
		} else if err != errCurrentPassword {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatalf("expected one rotation, got %d", success)
	}
}

func TestFailedPersistKeepsCurrentPassword(t *testing.T) {
	store := testPasswordStore(t)
	store.path = filepath.Join(store.path, "nonexistent", "operator.verifier")
	if code := requestPasswordChange(t, store, oldFixture, newFixture); code != http.StatusInternalServerError {
		t.Fatalf("write error returned HTTP %d", code)
	}
	if !store.authenticate(oldFixture) || store.authenticate(newFixture) {
		t.Fatal("failed persistence changed the running verifier")
	}
}

func TestPasswordChangeContinuesOnlyIssuingBrowserSession(t *testing.T) {
	store := testPasswordStore(t)
	payload, err := json.Marshal(map[string]string{"current": oldFixture, "next": newFixture})
	if err != nil {
		t.Fatal(err)
	}
	change := httptest.NewRequest(http.MethodPost, "/api/v1/operator/password", strings.NewReader(string(payload)))
	original, err := store.newSession("operator", oldFixture)
	if err != nil {
		t.Fatal(err)
	}
	change.AddCookie(&http.Cookie{Name: operatorSessionName, Value: original})
	response := httptest.NewRecorder()
	if !store.requireOperator(response, change) {
		t.Fatal("original password could not authenticate")
	}
	store.changePassword(response, change)
	cookies := response.Result().Cookies()
	if response.Code != http.StatusNoContent || len(cookies) != 1 {
		t.Fatalf("rotation did not issue one continuation cookie: %d, %d", response.Code, len(cookies))
	}
	cookie := cookies[0]
	if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode ||
		cookie.Path != "/" || cookie.Domain != "" || cookie.Name != operatorSessionName {
		t.Fatal("continuation cookie is not host-bound and protected")
	}

	other := httptest.NewRequest(http.MethodGet, "/api/v1/snapshot", nil)
	other.SetBasicAuth("operator", oldFixture)
	other.Header.Set("Sec-Fetch-Mode", "cors")
	other.AddCookie(&http.Cookie{Name: operatorSessionName, Value: original})
	background := httptest.NewRecorder()
	if store.requireOperator(background, other) || background.Code != http.StatusUnauthorized ||
		background.Header().Get("WWW-Authenticate") != "" {
		t.Fatal("a stale background request authenticated or triggered a browser prompt")
	}
	browser := httptest.NewRequest(http.MethodGet, "/api/v1/snapshot", nil)
	browser.Header.Set("Sec-Fetch-Mode", "cors")
	browser.SetBasicAuth("operator", oldFixture)
	browser.AddCookie(cookie)
	if !store.requireOperator(httptest.NewRecorder(), browser) {
		t.Fatal("browser lost access despite its continuation cookie")
	}
	if _, err := store.rotate(newFixture, oldFixture); err != nil {
		t.Fatal(err)
	}
	browser = httptest.NewRequest(http.MethodGet, "/api/v1/snapshot", nil)
	browser.AddCookie(cookie)
	if store.requireOperator(httptest.NewRecorder(), browser) {
		t.Fatal("old continuation cookie survived a second rotation")
	}
	page := httptest.NewRecorder()
	if store.requireOperator(page, httptest.NewRequest(http.MethodGet, "/", nil)) ||
		page.Code != http.StatusSeeOther || page.Header().Get("Location") != "/signin" {
		t.Fatal("top-level navigation did not offer sign-in")
	}
}

func TestSignOutRevokesSessionAndRequiresFreshBrowserSignIn(t *testing.T) {
	store := testPasswordStore(t)
	form := url.Values{"username": {"operator"}, "password": {oldFixture}}
	login := httptest.NewRequest(http.MethodPost, "/signin", strings.NewReader(form.Encode()))
	login.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	signedIn := httptest.NewRecorder()
	store.signIn(signedIn, login)
	cookies := signedIn.Result().Cookies()
	if signedIn.Code != http.StatusSeeOther || signedIn.Header().Get("Location") != "/" || len(cookies) != 1 {
		t.Fatalf("sign-in did not set a browser session, HTTP %d", signedIn.Code)
	}
	cookie := cookies[0]
	if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("sign-in cookie is not protected")
	}
	other, err := store.newSession("operator", oldFixture)
	if err != nil {
		t.Fatal(err)
	}
	out := httptest.NewRequest(http.MethodPost, "/signout", nil)
	out.AddCookie(cookie)
	signedOut := httptest.NewRecorder()
	store.signOut(signedOut, out)
	if signedOut.Code != http.StatusSeeOther || signedOut.Header().Get("Location") != "/signin" ||
		len(signedOut.Result().Cookies()) != 1 || signedOut.Result().Cookies()[0].MaxAge != -1 {
		t.Fatal("sign out did not clear the browser session")
	}
	replay := httptest.NewRequest(http.MethodGet, "/api/v1/snapshot", nil)
	replay.Header.Set("Sec-Fetch-Mode", "cors")
	replay.SetBasicAuth("operator", oldFixture)
	replay.AddCookie(cookie)
	if store.requireOperator(httptest.NewRecorder(), replay) {
		t.Fatal("logged-out browser could still authenticate")
	}
	unrelated := httptest.NewRequest(http.MethodGet, "/api/v1/snapshot", nil)
	unrelated.AddCookie(&http.Cookie{Name: operatorSessionName, Value: other})
	if !store.hasSession(unrelated) {
		t.Fatal("sign out revoked an unrelated session")
	}
	digest, _ := sessionDigest(unrelated)
	store.sessions[digest] = operatorSession{expires: time.Now().Add(-time.Second), idleTimeout: time.Minute}
	if store.hasSession(unrelated) {
		t.Fatal("expired session authenticated")
	}
}

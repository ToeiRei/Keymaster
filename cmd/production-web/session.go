package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"html/template"
	"net/http"
	"strings"
	"time"
)

func newOperatorToken() (string, error) {
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(token[:]), nil
}

func sessionDigest(r *http.Request) ([sha256.Size]byte, bool) {
	cookie, err := r.Cookie(operatorSessionName)
	if err != nil || len(cookie.Value) != 43 {
		return [sha256.Size]byte{}, false
	}
	return sha256.Sum256([]byte(cookie.Value)), true
}

type operatorSession struct {
	expires     time.Time
	idleTimeout time.Duration
}

func (s *passwordStore) hasSession(r *http.Request) bool {
	return s.checkSession(r, time.Now(), false)
}

// Only the browser activity endpoint renews a session. Ordinary requests
// (including page loads and hypothetical polling) merely check expiration.
func (s *passwordStore) checkSession(r *http.Request, now time.Time, active bool) bool {
	digest, ok := sessionDigest(r)
	if !ok {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	session, exists := s.sessions[digest]
	if !exists {
		return false
	}
	if !now.Before(session.expires) {
		delete(s.sessions, digest)
		return false
	}
	if active {
		session.expires = now.Add(session.idleTimeout)
		s.sessions[digest] = session
	}
	return true
}

func (s *passwordStore) browserActivity(w http.ResponseWriter, r *http.Request) {
	if !s.checkSession(r, time.Now(), true) {
		http.Error(w, "Sign in to Keymaster", http.StatusUnauthorized)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *passwordStore) rememberSessionLocked(token string, now time.Time) {
	const maxSessions = 64
	if s.sessions == nil {
		s.sessions = make(map[[sha256.Size]byte]operatorSession)
	}
	var oldestKey [sha256.Size]byte
	var oldest time.Time
	for key, session := range s.sessions {
		if !now.Before(session.expires) {
			delete(s.sessions, key)
		} else if oldest.IsZero() || session.expires.Before(oldest) {
			oldestKey, oldest = key, session.expires
		}
	}
	if len(s.sessions) >= maxSessions {
		delete(s.sessions, oldestKey)
	}
	timeout := time.Duration(s.sessionMinutes) * time.Minute
	s.sessions[sha256.Sum256([]byte(token))] = operatorSession{
		expires: now.Add(timeout), idleTimeout: timeout,
	}
}

func writeSessionCookie(w http.ResponseWriter, token string) {
	cookie := http.Cookie{
		Name: operatorSessionName, Value: token, Path: "/",
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	}
	if token == "" {
		cookie.MaxAge = -1
		cookie.Expires = time.Unix(1, 0)
	}
	http.SetCookie(w, &cookie)
}

func (s *passwordStore) requireOperator(w http.ResponseWriter, r *http.Request) bool {
	if s.hasSession(r) {
		return true
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		// Retain explicitly supplied Basic credentials for non-browser API
		// clients. Edge uses sessions so cached Basic credentials cannot undo logout.
		if r.Header.Get("Sec-Fetch-Site") == "" && r.Header.Get("Sec-Fetch-Mode") == "" {
			user, password, ok := r.BasicAuth()
			if ok && user == "operator" && s.authenticate(password) {
				return true
			}
		}
		http.Error(w, "Sign in to Keymaster", http.StatusUnauthorized)
		return false
	}
	http.Redirect(w, r, "/signin", http.StatusSeeOther)
	return false
}

func (s *passwordStore) showSignIn(w http.ResponseWriter, r *http.Request) {
	if s.hasSession(r) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.renderSignIn(w, "", http.StatusOK)
}

func (s *passwordStore) newSession(user, password string) (string, error) {
	if user != "operator" || len(password) > 256 {
		return "", errCurrentPassword
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.matchLocked(password) {
		return "", errCurrentPassword
	}
	token, err := newOperatorToken()
	if err != nil {
		return "", err
	}
	s.rememberSessionLocked(token, time.Now())
	return token, nil
}

func (s *passwordStore) signIn(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") || r.ParseForm() != nil {
		s.renderSignIn(w, "Enter your Keymaster username and password.", http.StatusBadRequest)
		return
	}
	token, err := s.newSession(r.PostForm.Get("username"), r.PostForm.Get("password"))
	if errors.Is(err, errCurrentPassword) {
		s.renderSignIn(w, "The username or password is incorrect.", http.StatusUnauthorized)
		return
	}
	if err != nil {
		s.renderSignIn(w, "Sign-in is temporarily unavailable.", http.StatusServiceUnavailable)
		return
	}
	if old, ok := sessionDigest(r); ok {
		s.mu.Lock()
		delete(s.sessions, old)
		s.mu.Unlock()
	}
	writeSessionCookie(w, token)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *passwordStore) signOut(w http.ResponseWriter, r *http.Request) {
	if digest, ok := sessionDigest(r); ok {
		s.mu.Lock()
		delete(s.sessions, digest)
		s.mu.Unlock()
	}
	writeSessionCookie(w, "")
	http.Redirect(w, r, "/signin", http.StatusSeeOther)
}

func (s *passwordStore) renderSignIn(w http.ResponseWriter, message string, status int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = signInPage.Execute(w, struct {
		Message string
		Minutes int
	}{message, s.currentSessionTimeout()})
}

var signInPage = template.Must(template.New("signin").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Sign in · Keymaster</title>
<script src="/passkeys.js" defer></script>
<style>
  :root { color-scheme: light dark; font: 16px system-ui, sans-serif; }
  body { margin: 0; background: Canvas; color: CanvasText; }
  main { max-width: 25rem; margin: 10vh auto; padding: 1.5rem; }
  label { display: grid; gap: .4rem; margin: 1rem 0; }
  input, button { box-sizing: border-box; width: 100%; padding: .6rem; font: inherit; }
  #passkey-signin { margin-top: .75rem; }
  [role=alert] { color: light-dark(#9b201a,#ffaca5); }
</style>
</head>
<body><main>
<h1>Sign in to Keymaster</h1>
{{if .Message}}<p role="alert">{{.Message}}</p>{{end}}
<form method="post" action="/signin">
  <label>Username<input name="username" required autocomplete="username" value="operator"></label>
  <label>Password<input name="password" type="password" required maxlength="256" autocomplete="current-password" autofocus></label>
  <button type="submit">Sign in</button>
</form>
<button type="button" id="passkey-signin" hidden>Sign in with a passkey</button>
<p id="passkey-signin-status" role="status"></p>
<p>Sessions expire after {{.Minutes}} minutes of inactivity.</p>
</main></body></html>`))

//go:build linux || darwin

package main

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

//go:embed passkeys.js
var passkeyScript []byte

const (
	passkeyLoginBegin  = "/api/v1/passkey-login/begin"
	passkeyLoginFinish = "/api/v1/passkey-login/finish"
	passkeyCookie      = "__Host-keymaster-passkey"
	passkeyLifetime    = 3 * time.Minute
	maxPasskeys        = 32
	maxCeremonies      = 256
)

type storedPasskey struct {
	Name       string              `json:"name"`
	Created    time.Time           `json:"created"`
	Credential webauthn.Credential `json:"credential"`
}

type passkeyUser struct {
	ID   []byte          `json:"user_id"`
	Keys []storedPasskey `json:"keys"`
}

func (u passkeyUser) WebAuthnID() []byte          { return u.ID }
func (u passkeyUser) WebAuthnName() string        { return "operator" }
func (u passkeyUser) WebAuthnDisplayName() string { return "Keymaster operator" }
func (u passkeyUser) WebAuthnCredentials() []webauthn.Credential {
	credentials := make([]webauthn.Credential, 0, len(u.Keys))
	for _, key := range u.Keys {
		credentials = append(credentials, key.Credential)
	}
	return credentials
}

type passkeyCeremony struct {
	data    webauthn.SessionData
	expires time.Time
	name    string
}

type passkeyStore struct {
	// The operator mutex protects both stores so logout and password rotation
	// cannot race with an authenticated passkey enrollment or removal.
	operator *passwordStore
	rp       *webauthn.WebAuthn
	origin   string
	path     string
	user     passkeyUser
	pending  map[string]passkeyCeremony
}

func openPasskeyStore(operator *passwordStore, webOrigin *url.URL) (*passkeyStore, error) {
	rp, err := webauthn.New(&webauthn.Config{
		RPID: webOrigin.Hostname(), RPDisplayName: "Keymaster", RPOrigins: []string{webOrigin.String()},
	})
	if err != nil {
		return nil, err
	}
	s := &passkeyStore{
		operator: operator, rp: rp, origin: webOrigin.String(), pending: make(map[string]passkeyCeremony),
		path: filepath.Join(filepath.Dir(operator.path), "operator-passkeys.json"),
	}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.user.ID = make([]byte, 64)
		_, err = rand.Read(s.user.ID)
	} else if err == nil {
		err = json.Unmarshal(data, &s.user)
	}
	if err != nil {
		return nil, err
	}
	if len(s.user.ID) != 64 || len(s.user.Keys) > maxPasskeys {
		return nil, errors.New("invalid operator passkey store")
	}
	return s, nil
}

func (s *passkeyStore) save(keys []storedPasskey) error {
	user := passkeyUser{ID: s.user.ID, Keys: keys}
	data, err := json.Marshal(user)
	if err != nil {
		return err
	}
	if err := replacePrivateFile(s.path, string(data)+"\n"); err != nil {
		return err
	}
	s.user = user
	return nil
}

func (s *passkeyStore) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /passkeys.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(passkeyScript)
	})
	mux.HandleFunc("POST "+passkeyLoginBegin, s.handle("login-begin"))
	mux.HandleFunc("POST "+passkeyLoginFinish, s.handle("login-finish"))
	mux.HandleFunc("GET /api/v1/passkeys", s.handle("list"))
	mux.HandleFunc("POST /api/v1/passkeys/register/begin", s.handle("register-begin"))
	mux.HandleFunc("POST /api/v1/passkeys/register/finish", s.handle("register-finish"))
	mux.HandleFunc("POST /api/v1/passkeys/remove", s.handle("remove"))
}

func (s *passkeyStore) handle(action string) http.HandlerFunc {
	login := action == "login-begin" || action == "login-finish"
	return func(w http.ResponseWriter, r *http.Request) {
		if s == nil {
			http.Error(w, "Passkeys are temporarily unavailable.", http.StatusServiceUnavailable)
			return
		}
		if r.Method == http.MethodPost {
			if r.Header.Get("Origin") != s.origin {
				http.Error(w, "Same-origin request required.", http.StatusForbidden)
				return
			}
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
			if err != nil {
				http.Error(w, "Invalid passkey request.", http.StatusBadRequest)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		s.operator.mu.Lock()
		defer s.operator.mu.Unlock()
		digest, _ := sessionDigest(r)
		now := time.Now()
		if !login && !now.Before(s.operator.sessions[digest].expires) {
			http.Error(w, "Sign in to Keymaster.", http.StatusUnauthorized)
			return
		}
		binding := "register:" + base64.RawURLEncoding.EncodeToString(digest[:])
		switch action {
		case "list":
			type summary struct {
				ID      string    `json:"id"`
				Name    string    `json:"name"`
				Created time.Time `json:"created"`
			}
			keys := make([]summary, 0, len(s.user.Keys))
			for _, key := range s.user.Keys {
				keys = append(keys, summary{base64.RawURLEncoding.EncodeToString(key.Credential.ID), key.Name, key.Created})
			}
			writePasskeyJSON(w, keys)
		case "register-begin":
			s.beginRegistration(w, r, binding, now)
		case "register-finish":
			s.finishRegistration(w, r, binding, now)
		case "remove":
			s.remove(w, r)
		case "login-begin":
			s.beginLogin(w, r, now)
		case "login-finish":
			s.finishLogin(w, r, now)
		}
	}
}

func (s *passkeyStore) put(w http.ResponseWriter, binding string, ceremony passkeyCeremony, now time.Time) bool {
	for id, pending := range s.pending {
		if !now.Before(pending.expires) {
			delete(s.pending, id)
		}
	}
	if _, exists := s.pending[binding]; !exists && len(s.pending) >= maxCeremonies {
		http.Error(w, "Too many passkey requests. Try again shortly.", http.StatusTooManyRequests)
		return false
	}
	s.pending[binding] = ceremony
	return true
}

func (s *passkeyStore) take(binding string, now time.Time) (passkeyCeremony, bool) {
	pending, exists := s.pending[binding]
	delete(s.pending, binding)
	return pending, exists && now.Before(pending.expires)
}

func (s *passkeyStore) beginRegistration(w http.ResponseWriter, r *http.Request, binding string, now time.Time) {
	var input struct{ Name, Password string }
	if !decodePasskeyInput(r, &input) {
		http.Error(w, "Invalid passkey request.", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(input.Name)
	if !utf8.ValidString(name) || name == "" || utf8.RuneCountInString(name) > 60 || strings.ContainsFunc(name, unicode.IsControl) {
		http.Error(w, "Enter a passkey name of 1–60 characters.", http.StatusBadRequest)
		return
	}
	if len(input.Password) > 256 || !s.operator.matchLocked(input.Password) {
		http.Error(w, "Current password is incorrect.", http.StatusForbidden)
		return
	}
	if len(s.user.Keys) >= maxPasskeys {
		http.Error(w, "Remove a passkey before adding another.", http.StatusConflict)
		return
	}
	options, data, err := s.rp.BeginRegistration(s.user,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey: protocol.ResidentKeyRequirementRequired, UserVerification: protocol.VerificationRequired,
		}),
		webauthn.WithExclusions(webauthn.Credentials(s.user.WebAuthnCredentials()).CredentialDescriptors()))
	if err != nil {
		passkeyFailure(w, err)
		return
	}
	if s.put(w, binding, passkeyCeremony{*data, now.Add(passkeyLifetime), name}, now) {
		writePasskeyJSON(w, options)
	}
}

func (s *passkeyStore) finishRegistration(w http.ResponseWriter, r *http.Request, binding string, now time.Time) {
	pending, ok := s.take(binding, now)
	if !ok {
		http.Error(w, "Enrollment expired. Start again.", http.StatusBadRequest)
		return
	}
	credential, err := s.rp.FinishRegistration(s.user, pending.data, r)
	if err != nil {
		http.Error(w, "Passkey enrollment could not be verified.", http.StatusBadRequest)
		return
	}
	if len(s.user.Keys) >= maxPasskeys || s.keyIndex(credential.ID) >= 0 {
		http.Error(w, "Passkey already registered or limit reached.", http.StatusConflict)
		return
	}
	if err := s.save(append(slices.Clone(s.user.Keys), storedPasskey{pending.name, now.UTC(), *credential})); err != nil {
		passkeyFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *passkeyStore) remove(w http.ResponseWriter, r *http.Request) {
	var input struct{ ID string }
	if !decodePasskeyInput(r, &input) {
		http.Error(w, "Invalid passkey request.", http.StatusBadRequest)
		return
	}
	id, err := base64.RawURLEncoding.DecodeString(input.ID)
	if err != nil || len(id) == 0 {
		http.Error(w, "Invalid passkey ID.", http.StatusBadRequest)
		return
	}
	index := s.keyIndex(id)
	if index < 0 {
		http.Error(w, "Passkey no longer exists.", http.StatusNotFound)
		return
	}
	if err := s.save(slices.Delete(slices.Clone(s.user.Keys), index, index+1)); err != nil {
		passkeyFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *passkeyStore) beginLogin(w http.ResponseWriter, r *http.Request, now time.Time) {
	options, data, err := s.rp.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		passkeyFailure(w, err)
		return
	}
	token, err := newOperatorToken()
	if err != nil {
		passkeyFailure(w, err)
		return
	}
	if previous, err := r.Cookie(passkeyCookie); err == nil {
		delete(s.pending, "login:"+previous.Value)
	}
	if s.put(w, "login:"+token, passkeyCeremony{data: *data, expires: now.Add(passkeyLifetime)}, now) {
		writePasskeyCookie(w, token, int(passkeyLifetime.Seconds()))
		writePasskeyJSON(w, options)
	}
}

func (s *passkeyStore) finishLogin(w http.ResponseWriter, r *http.Request, now time.Time) {
	cookie, err := r.Cookie(passkeyCookie)
	if err != nil || len(cookie.Value) != 43 {
		http.Error(w, "Passkey sign-in expired. Try again.", http.StatusUnauthorized)
		return
	}
	writePasskeyCookie(w, "", -1)
	pending, ok := s.take("login:"+cookie.Value, now)
	if !ok {
		http.Error(w, "Passkey sign-in expired. Try again.", http.StatusUnauthorized)
		return
	}
	_, credential, err := s.rp.FinishPasskeyLogin(func(id, handle []byte) (webauthn.User, error) {
		if !bytes.Equal(handle, s.user.ID) || s.keyIndex(id) < 0 {
			return nil, errors.New("unknown operator passkey")
		}
		return s.user, nil
	}, pending.data, r)
	if err != nil || credential.Authenticator.CloneWarning {
		http.Error(w, "Passkey sign-in could not be verified.", http.StatusUnauthorized)
		return
	}
	token, err := newOperatorToken()
	if err != nil {
		passkeyFailure(w, err)
		return
	}
	keys := slices.Clone(s.user.Keys)
	keys[s.keyIndex(credential.ID)].Credential = *credential
	if err := s.save(keys); err != nil {
		passkeyFailure(w, err)
		return
	}
	if previous, ok := sessionDigest(r); ok {
		delete(s.operator.sessions, previous)
	}
	s.operator.rememberSessionLocked(token, time.Now())
	writeSessionCookie(w, token)
	w.WriteHeader(http.StatusNoContent)
}

func (s *passkeyStore) keyIndex(id []byte) int {
	return slices.IndexFunc(s.user.Keys, func(key storedPasskey) bool {
		return bytes.Equal(key.Credential.ID, id)
	})
}

func writePasskeyCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: passkeyCookie, Value: token, Path: "/", MaxAge: maxAge,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

func decodePasskeyInput(r *http.Request, target any) bool {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target) == nil && decoder.Decode(new(any)) == io.EOF
}

func writePasskeyJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func passkeyFailure(w http.ResponseWriter, err error) {
	log.Printf("operator passkey operation failed: %v", err)
	http.Error(w, "Passkey operation temporarily unavailable.", http.StatusServiceUnavailable)
}

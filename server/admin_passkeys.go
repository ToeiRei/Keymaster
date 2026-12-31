// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/toeirei/keymaster/v2/api"
)

const (
	passkeyLoginBegin  = "/passkeys/login/begin"
	passkeyLoginFinish = "/passkeys/login/finish"
	passkeyCookie      = "__Host-keymaster-admin-passkey"
	passkeyLifetime    = 3 * time.Minute
	maxPasskeys        = 32
	maxCeremonies      = 256
	// maxAddressSignIns keeps one address from using up all sign-ins.
	maxAddressSignIns = 16
)

type storedPasskey struct {
	Name       string              `json:"name"`
	Created    time.Time           `json:"created"`
	Credential webauthn.Credential `json:"credential"`
}

type passkeyUser struct {
	ID []byte `json:"user_id"`
	// Password marks the server password the keys were added under; they end
	// with it, see [passkeyStore.retire].
	Password string          `json:"password"`
	Keys     []storedPasskey `json:"keys"`
}

func (u passkeyUser) WebAuthnID() []byte          { return u.ID }
func (u passkeyUser) WebAuthnName() string        { return adminUser }
func (u passkeyUser) WebAuthnDisplayName() string { return "Keymaster administrator" }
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
	// password is the mark an enrollment started under.
	password string
	// network is where a sign-in came from, see [addressNetwork].
	network string
	// refused marks a failed sign-in, which cannot be tried again.
	refused bool
}

type passkeyCeremonies map[string]passkeyCeremony

type adminPasskeyGate interface {
	VerifyAdminPassword(context.Context, string) error
	// AdminPasswordMark is another one after each change of the password.
	AdminPasswordMark(context.Context) (string, error)
	AdminPasskeyLoggedIn(context.Context) error
	AdminPasskeyLoginFailed(context.Context) error
	AdminPasskeyChanged(context.Context, string, bool) error
}

type passkeyStore struct {
	mu          sync.Mutex
	admin       *admin
	gate        adminPasskeyGate
	rp          *webauthn.WebAuthn
	origin      string
	path        string
	user        passkeyUser
	signIns     passkeyCeremonies
	enrollments passkeyCeremonies
}

func openAdminPasskeys(a *admin) (*passkeyStore, error) {
	gate, ok := a.Gate.(adminPasskeyGate)
	if !ok {
		return nil, errors.New("admin passkeys require password verification and audit support")
	}
	u, err := url.Parse(a.URL)
	if err != nil || !a.Encrypted || u.Scheme != "https" || u.Hostname() == "" ||
		protocol.ValidateRPID(u.Hostname()) != nil {
		return nil, errors.New("admin passkeys require an HTTPS admin URL with a DNS hostname")
	}
	host := strings.ToLower(u.Hostname())
	authority := host
	if port := u.Port(); port != "" && port != "443" {
		authority = net.JoinHostPort(host, port)
	}
	origin := "https://" + authority
	rp, err := webauthn.New(&webauthn.Config{
		RPID: host, RPDisplayName: "Keymaster", RPOrigins: []string{origin},
	})
	if err != nil {
		return nil, err
	}
	s := &passkeyStore{admin: a, gate: gate, rp: rp, origin: origin, path: a.PasskeyFile, signIns: make(passkeyCeremonies), enrollments: make(passkeyCeremonies)}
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
	return s.store(passkeyUser{s.user.ID, s.user.Password, keys})
}

func (s *passkeyStore) store(user passkeyUser) error {
	data, err := json.Marshal(user)
	if err != nil {
		return err
	}
	if err := saveAdminPasskeyFile(s.path, data); err != nil {
		return err
	}
	s.user = user
	return nil
}

// retire removes the passkeys if the password changed since they were added,
// also while the server was not running: whoever knew the old one may have
// added their own. If it fails, none may be used. The caller holds mu.
func (s *passkeyStore) retire(ctx context.Context) error {
	mark, err := s.gate.AdminPasswordMark(ctx)
	if err != nil || mark == s.user.Password {
		return err
	}
	gone := s.user.Keys
	if len(gone) == 0 {
		s.user.Password = mark
		return nil
	}
	if err := s.store(passkeyUser{s.user.ID, mark, nil}); err != nil {
		return err
	}
	slog.InfoContext(ctx, "admin passkeys removed with the old password", "count", len(gone))
	for _, key := range gone {
		if err := s.gate.AdminPasskeyChanged(ctx, key.Name, false); err != nil {
			slog.ErrorContext(ctx, "admin passkey audit failed", "added", false, "error", err)
		}
	}
	return nil
}

// passwordChanged removes the passkeys at once, in the name of who changed
// the password. If that fails, the next use tries again.
func (s *passkeyStore) passwordChanged(ctx context.Context) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.retire(context.WithoutCancel(ctx)); err != nil {
		slog.ErrorContext(ctx, "admin passkeys not removed yet", "error", err)
	}
}

func (s *passkeyStore) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /passkeys/status", func(w http.ResponseWriter, r *http.Request) {
		writePasskeyJSON(w, struct {
			Enabled bool `json:"enabled"`
		}{s != nil})
	})
	if s == nil {
		return
	}
	mux.HandleFunc("POST "+passkeyLoginBegin, s.handle("login-begin"))
	mux.HandleFunc("POST "+passkeyLoginFinish, s.handle("login-finish"))
	mux.HandleFunc("GET /passkeys", s.handle("list"))
	mux.HandleFunc("POST /passkeys/register/begin", s.handle("register-begin"))
	mux.HandleFunc("POST /passkeys/register/finish", s.handle("register-finish"))
	mux.HandleFunc("POST /passkeys/remove", s.handle("remove"))
}

func (s *passkeyStore) handle(action string) http.HandlerFunc {
	login := action == "login-begin" || action == "login-finish"
	return func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-s.admin.s.ready:
		case <-r.Context().Done():
			return
		}
		if s.admin.s.failed != nil {
			http.Error(w, "Passkeys are temporarily unavailable.", http.StatusServiceUnavailable)
			return
		}
		if r.Method == http.MethodPost {
			if r.Header.Get("Origin") != s.origin {
				http.Error(w, "Same-origin request required.", http.StatusForbidden)
				return
			}
			if r.Header.Get("Content-Type") != "application/json" {
				http.Error(w, "JSON required.", http.StatusUnsupportedMediaType)
				return
			}
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
			if err != nil {
				http.Error(w, "Invalid passkey request.", http.StatusBadRequest)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		sessionID := ""
		if cookie, err := r.Cookie(adminCookie); err == nil {
			sessionID = cookie.Value
		}
		if action == "register-begin" {
			if s.admin.find(sessionID, true) == nil {
				http.Error(w, "Sign in to Keymaster.", http.StatusUnauthorized)
				return
			}
			var input struct{ Name, Password string }
			if !decodePasskeyInput(r, &input) || len(input.Password) > 256 {
				http.Error(w, "Invalid passkey request.", http.StatusBadRequest)
				return
			}
			address, _ := r.Context().Value(adminAddressKey{}).(string)
			actor := api.Actor{User: adminUser, Host: address, Referer: adminReferer}
			mark, err := s.gate.AdminPasswordMark(r.Context())
			if err != nil {
				passkeyFailure(w, err)
				return
			}
			switch err := s.admin.tryPassword(api.WithActor(r.Context(), actor), input.Password, false, s.gate.VerifyAdminPassword); {
			case errors.Is(err, api.ErrAdminPaused):
				http.Error(w, err.Error(), http.StatusForbidden)
				return
			case err != nil:
				http.Error(w, "Could not verify the administrator password.", http.StatusForbidden)
				return
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.admin.find(sessionID, true) == nil {
				http.Error(w, "Sign in to Keymaster.", http.StatusUnauthorized)
				return
			}
			if err := s.retire(context.WithoutCancel(r.Context())); err != nil {
				passkeyFailure(w, err)
				return
			}
			s.beginRegistration(w, input.Name, sessionID, mark, time.Now())
			return
		}

		s.mu.Lock()
		defer s.mu.Unlock()
		if !login && s.admin.find(sessionID, true) == nil {
			http.Error(w, "Sign in to Keymaster.", http.StatusUnauthorized)
			return
		}
		if action != "login-begin" {
			if err := s.retire(context.WithoutCancel(r.Context())); err != nil {
				passkeyFailure(w, err)
				return
			}
		}
		now := time.Now()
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
		case "register-finish":
			s.finishRegistration(w, r, sessionID, now)
		case "remove":
			s.remove(w, r)
		case "login-begin":
			s.beginLogin(w, r, now)
		case "login-finish":
			s.finishLogin(w, r, now)
		}
	}
}

func (pendingByID passkeyCeremonies) put(w http.ResponseWriter, binding string, ceremony passkeyCeremony, now time.Time) bool {
	for id, pending := range pendingByID {
		if !now.Before(pending.expires) {
			delete(pendingByID, id)
		}
	}
	if _, exists := pendingByID[binding]; !exists && len(pendingByID) >= maxCeremonies {
		http.Error(w, "Too many passkey requests. Try again shortly.", http.StatusTooManyRequests)
		return false
	}
	pendingByID[binding] = ceremony
	return true
}

func (pendingByID passkeyCeremonies) take(binding string, now time.Time) (passkeyCeremony, bool) {
	pending, exists := pendingByID[binding]
	delete(pendingByID, binding)
	return pending, exists && now.Before(pending.expires)
}

// from counts the unexpired ceremonies of a network.
func (pendingByID passkeyCeremonies) from(network string, now time.Time) int {
	count := 0
	for _, pending := range pendingByID {
		if pending.network == network && now.Before(pending.expires) {
			count++
		}
	}
	return count
}

// addressNetwork is what a sign-in limit applies to: an IPv4 address or the
// /64 of an IPv6 address, as one host can use all addresses in it.
func addressNetwork(address string) string {
	ip, err := netip.ParseAddr(address)
	if err != nil {
		return address
	}
	if ip = ip.Unmap(); ip.Is6() {
		return netip.PrefixFrom(ip.WithZone(""), 64).Masked().String()
	}
	return ip.String()
}

func (s *passkeyStore) beginRegistration(w http.ResponseWriter, name, binding, mark string, now time.Time) {
	name = strings.TrimSpace(name)
	if !utf8.ValidString(name) || name == "" || utf8.RuneCountInString(name) > 60 || strings.ContainsFunc(name, unicode.IsControl) {
		http.Error(w, "Enter a passkey name of 1–60 characters.", http.StatusBadRequest)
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
	if s.enrollments.put(w, binding, passkeyCeremony{data: *data, expires: now.Add(passkeyLifetime), name: name, password: mark}, now) {
		writePasskeyJSON(w, options)
	}
}

func (s *passkeyStore) finishRegistration(w http.ResponseWriter, r *http.Request, binding string, now time.Time) {
	pending, ok := s.enrollments.take(binding, now)
	if !ok || pending.password != s.user.Password {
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
	s.auditChange(r, pending.name, true)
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
		w.WriteHeader(http.StatusNoContent)
		return
	}
	name := s.user.Keys[index].Name
	if err := s.save(slices.Delete(slices.Clone(s.user.Keys), index, index+1)); err != nil {
		passkeyFailure(w, err)
		return
	}
	s.admin.dropPasskey(r, id)
	s.auditChange(r, name, false)
	w.WriteHeader(http.StatusNoContent)
}

func (s *passkeyStore) beginLogin(w http.ResponseWriter, r *http.Request, now time.Time) {
	options, data, err := s.rp.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		passkeyFailure(w, err)
		return
	}
	token := rand.Text()
	if previous, err := r.Cookie(passkeyCookie); err == nil && !s.signIns[previous.Value].refused {
		delete(s.signIns, previous.Value)
	}
	address, _ := r.Context().Value(adminAddressKey{}).(string)
	network := addressNetwork(address)
	if s.signIns.from(network, now) >= maxAddressSignIns {
		http.Error(w, "Too many passkey requests. Try again shortly.", http.StatusTooManyRequests)
		return
	}
	if s.signIns.put(w, token, passkeyCeremony{data: *data, expires: now.Add(passkeyLifetime), network: network}, now) {
		writePasskeyCookie(w, token, int(passkeyLifetime.Seconds()))
		writePasskeyJSON(w, options)
	}
}

func (s *passkeyStore) finishLogin(w http.ResponseWriter, r *http.Request, now time.Time) {
	cookie, err := r.Cookie(passkeyCookie)
	if err != nil {
		http.Error(w, "Passkey sign-in expired. Try again.", http.StatusUnauthorized)
		return
	}
	writePasskeyCookie(w, "", -1)
	pending, ok := s.signIns.take(cookie.Value, now)
	if pending.refused {
		s.signIns[cookie.Value] = pending
	}
	if !ok || pending.refused {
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
		// Keep its place until it expires, which limits how often one address
		// can fail and fill the audit log.
		s.signIns[cookie.Value] = passkeyCeremony{expires: pending.expires, network: pending.network, refused: true}
		s.auditRefused(r)
		http.Error(w, "Passkey sign-in could not be verified.", http.StatusUnauthorized)
		return
	}
	keys := slices.Clone(s.user.Keys)
	keys[s.keyIndex(credential.ID)].Credential = *credential
	if err := s.save(keys); err != nil {
		passkeyFailure(w, err)
		return
	}
	address, _ := r.Context().Value(adminAddressKey{}).(string)
	actor := api.Actor{User: adminUser, Host: address, Referer: adminReferer}
	if err := s.gate.AdminPasskeyLoggedIn(api.WithActor(r.Context(), actor)); err != nil {
		passkeyFailure(w, err)
		return
	}
	id, err := s.admin.open(actor)
	if err != nil {
		passkeyFailure(w, err)
		return
	}
	// the password may have changed just now, after this looked at the keys
	if err := s.retire(context.WithoutCancel(r.Context())); err != nil || s.keyIndex(credential.ID) < 0 {
		s.admin.end(id)
		http.Error(w, "Passkey sign-in could not be verified.", http.StatusUnauthorized)
		return
	}
	s.admin.openedWith(id, credential.ID)
	if old, err := r.Cookie(adminCookie); err == nil {
		s.admin.end(old.Value)
	}
	http.SetCookie(w, s.admin.cookie(id, int(adminLife/time.Second)))
	w.WriteHeader(http.StatusNoContent)
}

// auditRefused records a refused sign-in. It stays refused if that fails, so
// the service log keeps a record as well.
func (s *passkeyStore) auditRefused(r *http.Request) {
	address, _ := r.Context().Value(adminAddressKey{}).(string)
	ctx := api.WithActor(context.WithoutCancel(r.Context()), api.Actor{User: adminUser, Host: address, Referer: adminReferer})
	slog.WarnContext(ctx, "passkey sign-in to the admin UI refused", "address", address)
	if err := s.gate.AdminPasskeyLoginFailed(ctx); err != nil {
		slog.ErrorContext(ctx, "admin passkey audit failed", "address", address, "error", err)
	}
}

// Audit after the credential file is committed, so failed file writes never
// appear as successful changes. Keep a service-log record if the database is unavailable.
func (s *passkeyStore) auditChange(r *http.Request, name string, added bool) {
	cookie, _ := r.Cookie(adminCookie)
	session := s.admin.find(cookie.Value, true)
	address, _ := r.Context().Value(adminAddressKey{}).(string)
	actor := api.Actor{User: adminUser, Host: address, Referer: adminReferer}
	if session != nil {
		actor.User, actor.Device = session.actor.User, session.actor.Device
	}
	ctx := api.WithActor(context.WithoutCancel(r.Context()), actor)
	if err := s.gate.AdminPasskeyChanged(ctx, name, added); err != nil {
		slog.ErrorContext(ctx, "admin passkey audit failed", "actor", actor.User, "device", actor.Device, "added", added, "error", err)
	}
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
	slog.Error("admin passkey operation failed", "error", err)
	http.Error(w, "Passkey operation temporarily unavailable.", http.StatusServiceUnavailable)
}

func saveAdminPasskeyFile(name string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(name), ".admin-passkeys-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), name)
}

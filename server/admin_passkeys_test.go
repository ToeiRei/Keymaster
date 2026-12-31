// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package server_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"
	"github.com/toeirei/keymaster/v2/api"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"github.com/toeirei/keymaster/v2/server"
)

const testPasskeyOrigin = "https://keys.example.org:8444"

func passkeyBrowser(t *testing.T) (*browser, *gate) {
	t.Helper()
	f := serveFar(t, server.Remote{NoSecondFactor: true})
	f.gate.password = strong
	f.core.Overwrites.ServerFingerprint = func(context.Context) (string, error) { return f.fingerprint(), nil }
	rules := server.Admin{
		Gate: f.gate, URL: testPasskeyOrigin + "/admin/", Encrypted: true,
		PasskeyFile: filepath.Join(t.TempDir(), "passkeys.json"),
		Files:       fstest.MapFS{"index.html": {Data: []byte("page")}},
	}
	handler, err := f.api.Admin(rules)
	if err != nil {
		t.Fatal(err)
	}
	return &browser{t: t, handler: handler, from: "127.0.0.1:1234", header: http.Header{}}, f.gate
}

func TestAdminPasskeyEndpoints(t *testing.T) {
	const origin = testPasskeyOrigin
	b, _ := passkeyBrowser(t)
	post := func(path, from, body string) *http.Response {
		r := httptest.NewRequest(http.MethodPost, origin+path, strings.NewReader(body))
		r.Header.Set("Origin", from)
		r.Header.Set("Content-Type", "application/json")
		return b.request(r)
	}
	check := func(response *http.Response, want int) {
		t.Helper()
		defer func() { _ = response.Body.Close() }()
		if response.StatusCode != want {
			t.Fatalf("status = %d, want %d", response.StatusCode, want)
		}
	}
	check(b.get("/passkeys"), http.StatusUnauthorized)
	check(post("/passkeys/login/begin", "https://other.example.org", "{}"), http.StatusForbidden)
	check(post("/passkeys/register/begin", origin, `{"name":"Laptop","password":"correct horse"}`), http.StatusUnauthorized)

	if err := b.login(withPassword(strong)); err != nil {
		t.Fatal(err)
	}
	check(b.get("/passkeys"), http.StatusOK)
	begin := post("/passkeys/register/begin", origin, `{"name":"Laptop","password":"correct horse"}`)
	var options struct {
		PublicKey struct {
			RP                     struct{ ID string }
			AuthenticatorSelection struct{ UserVerification string }
		}
	}
	if err := json.NewDecoder(begin.Body).Decode(&options); begin.StatusCode != http.StatusOK || err != nil {
		t.Fatalf("registration start: status %d, parse error %v", begin.StatusCode, err)
	}
	_ = begin.Body.Close()
	if options.PublicKey.RP.ID != "keys.example.org" || options.PublicKey.AuthenticatorSelection.UserVerification != "required" {
		t.Fatalf("unexpected registration options: %+v", options)
	}
	check(post("/passkeys/register/finish", origin, "{}"), http.StatusBadRequest)
	check(post("/passkeys/register/finish", origin, "{}"), http.StatusBadRequest)
}

func TestPasskeyEnrollmentReportsPausedPasswordAttempts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, _ := passkeyBrowser(t)
		if err := b.login(withPassword(strong)); err != nil {
			t.Fatal(err)
		}
		for range api.MaxUnlockAttempts {
			if err := b.login(withPassword("wrong password")); !errors.Is(err, api.ErrPasswordWrong) {
				t.Fatalf("wrong password: %v", err)
			}
		}
		r := postPasskey(t, b, "/passkeys/register/begin", map[string]string{"name": "Laptop", "password": strong}, b.cookie)
		body, err := io.ReadAll(r.Body)
		if err != nil || r.StatusCode != http.StatusForbidden || strings.TrimSpace(string(body)) != api.ErrAdminPaused.Error() {
			t.Fatalf("paused enrollment: status %d, body %q, read error %v", r.StatusCode, body, err)
		}
	})
}

// authenticator is a passkey in software.
type authenticator struct {
	t          *testing.T
	b          *browser
	key        *ecdsa.PrivateKey
	credential protocol.PublicKeyCredential
	user       protocol.URLEncodedBase64
}

const verified = byte(protocol.FlagUserPresent | protocol.FlagUserVerified)

func newAuthenticator(t *testing.T, b *browser, id string) *authenticator {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &authenticator{t: t, b: b, key: key, credential: protocol.PublicKeyCredential{
		Credential: protocol.Credential{ID: base64.RawURLEncoding.EncodeToString([]byte(id)), Type: string(protocol.PublicKeyCredentialType)},
		RawID:      []byte(id),
	}}
}

func (a *authenticator) expect(r *http.Response, status int) {
	a.t.Helper()
	if r.StatusCode != status {
		body, _ := io.ReadAll(r.Body)
		a.t.Fatalf("status %d, want %d: %s", r.StatusCode, status, body)
	}
}

func (a *authenticator) data(flags byte, counter uint32) []byte {
	rp := sha256.Sum256([]byte("keys.example.org"))
	return binary.BigEndian.AppendUint32(append(bytes.Clone(rp[:]), flags), counter)
}

func (a *authenticator) clientData(ceremony protocol.CeremonyType, challenge protocol.URLEncodedBase64) protocol.AuthenticatorResponse {
	a.t.Helper()
	body, err := json.Marshal(protocol.CollectedClientData{Type: ceremony, Origin: testPasskeyOrigin, Challenge: challenge.String()})
	if err != nil {
		a.t.Fatal(err)
	}
	return protocol.AuthenticatorResponse{ClientDataJSON: body}
}

// begin starts an enrollment in the session of b and answers its challenge.
func (a *authenticator) begin(password string) protocol.CredentialCreationResponse {
	a.t.Helper()
	creation := postPasskey(a.t, a.b, "/passkeys/register/begin", map[string]string{"name": "Test authenticator", "password": password}, a.b.cookie)
	a.expect(creation, http.StatusOK)
	// The test authenticator only needs the server challenge and user handle.
	var options struct {
		PublicKey struct {
			Challenge protocol.URLEncodedBase64
			User      struct{ ID protocol.URLEncodedBase64 }
		}
	}
	if err := json.NewDecoder(creation.Body).Decode(&options); err != nil {
		a.t.Fatal(err)
	}
	a.user = options.PublicKey.User.ID
	publicKey, err := webauthncbor.Marshal(webauthncose.EC2PublicKeyData{
		PublicKeyData: webauthncose.PublicKeyData{KeyType: int64(webauthncose.EllipticKey), Algorithm: int64(webauthncose.AlgES256)},
		Curve:         int64(webauthncose.P256),
		XCoord:        a.key.X.FillBytes(make([]byte, 32)),
		YCoord:        a.key.Y.FillBytes(make([]byte, 32)),
	})
	if err != nil {
		a.t.Fatal(err)
	}
	attested := a.data(verified|byte(protocol.FlagAttestedCredentialData), 0)
	attested = append(attested, make([]byte, 16)...) // No authenticator model identifier.
	attested = binary.BigEndian.AppendUint16(attested, uint16(len(a.credential.RawID)))
	attested = append(attested, a.credential.RawID...)
	attested = append(attested, publicKey...)
	attestation, err := webauthncbor.Marshal(map[string]any{"fmt": "none", "authData": attested, "attStmt": map[string]any{}})
	if err != nil {
		a.t.Fatal(err)
	}
	return protocol.CredentialCreationResponse{
		PublicKeyCredential: a.credential,
		AttestationResponse: protocol.AuthenticatorAttestationResponse{
			AuthenticatorResponse: a.clientData("webauthn.create", options.PublicKey.Challenge),
			AttestationObject:     attestation,
		},
	}
}

func (a *authenticator) enroll(password string) {
	a.t.Helper()
	a.expect(postPasskey(a.t, a.b, "/passkeys/register/finish", a.begin(password), a.b.cookie), http.StatusNoContent)
}

// assertion starts a sign-in and signs its challenge.
func (a *authenticator) assertion(counter uint32, flags byte) (protocol.CredentialAssertionResponse, *http.Cookie) {
	a.t.Helper()
	begin := postPasskey(a.t, a.b, "/passkeys/login/begin", struct{}{})
	a.expect(begin, http.StatusOK)
	var request protocol.CredentialAssertion
	if err := json.NewDecoder(begin.Body).Decode(&request); err != nil {
		a.t.Fatal(err)
	}
	client := a.clientData("webauthn.get", request.Response.Challenge)
	data := a.data(flags, counter)
	clientHash := sha256.Sum256(client.ClientDataJSON)
	signedHash := sha256.Sum256(append(bytes.Clone(data), clientHash[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, a.key, signedHash[:])
	if err != nil {
		a.t.Fatal(err)
	}
	return protocol.CredentialAssertionResponse{
		PublicKeyCredential: a.credential,
		AssertionResponse: protocol.AuthenticatorAssertionResponse{
			AuthenticatorResponse: client,
			AuthenticatorData:     data,
			Signature:             signature,
			UserHandle:            a.user,
		},
	}, passkeyResponseCookie(a.t, begin, "__Host-keymaster-admin-passkey")
}

// signIn returns the cookie of the new session, nil if refused.
func (a *authenticator) signIn(counter uint32) *http.Cookie {
	a.t.Helper()
	signed, challenge := a.assertion(counter, verified)
	r := postPasskey(a.t, a.b, "/passkeys/login/finish", signed, challenge)
	if r.StatusCode == http.StatusUnauthorized {
		return nil
	}
	a.expect(r, http.StatusNoContent)
	return passkeyResponseCookie(a.t, r, "keymaster_admin")
}

func TestAdminPasskeyLifecycle(t *testing.T) {
	b, gate := passkeyBrowser(t)
	if err := b.login(withPassword(strong)); err != nil {
		t.Fatal(err)
	}
	a := newAuthenticator(t, b, "test-discoverable-credential")
	registration := a.begin(strong)
	// A challenge issued to one admin session cannot be completed by another.
	other := &browser{t: t, handler: b.handler, from: b.from, header: http.Header{}}
	if err := other.login(withPassword(strong)); err != nil {
		t.Fatal(err)
	}
	a.expect(postPasskey(t, other, "/passkeys/register/finish", registration, other.cookie), http.StatusBadRequest)
	a.expect(postPasskey(t, b, "/passkeys/register/finish", registration, b.cookie), http.StatusNoContent)

	unverified, unverifiedChallenge := a.assertion(1, verified&^byte(protocol.FlagUserVerified))
	a.expect(postPasskey(t, b, "/passkeys/login/finish", unverified, unverifiedChallenge), http.StatusUnauthorized)

	// Failure did not update the credential counter or prevent a fresh sign-in.
	signed, challenge := a.assertion(1, verified)
	finish := postPasskey(t, b, "/passkeys/login/finish", signed, challenge)
	a.expect(finish, http.StatusNoContent)
	session := passkeyResponseCookie(t, finish, "keymaster_admin")
	b.cookie = session
	if err := b.status(); err != nil {
		t.Fatalf("passkey session cannot access admin RPC: %v", err)
	}
	a.expect(postPasskey(t, b, "/passkeys/login/finish", signed, challenge), http.StatusUnauthorized)

	a.expect(postPasskey(t, b, "/passkeys/remove", map[string]string{"id": a.credential.ID}, session), http.StatusNoContent)
	// A second tab may still show the old entry. Its removal succeeds as a
	// no-op, allowing it to fetch the current list without a second audit event.
	a.expect(postPasskey(t, b, "/passkeys/remove", map[string]string{"id": a.credential.ID}, session), http.StatusNoContent)
	list := b.get("/passkeys")
	defer func() { _ = list.Body.Close() }()
	a.expect(list, http.StatusOK)
	if varKeys, err := io.ReadAll(list.Body); err != nil || strings.TrimSpace(string(varKeys)) != "[]" {
		t.Fatalf("passkey list after duplicate removal: %s, %v", varKeys, err)
	}
	gate.mu.Lock()
	if gate.passwordLogins != 2 || !slices.Equal(gate.passkeyChanges, []bool{true, false}) {
		t.Errorf("unexpected events: password logins = %d, passkey changes = %v", gate.passwordLogins, gate.passkeyChanges)
	}
	gate.mu.Unlock()
	signedAgain, newChallenge := a.assertion(2, verified)
	for range 2 {
		a.expect(postPasskey(t, b, "/passkeys/login/finish", signedAgain, newChallenge), http.StatusUnauthorized)
	}
	// Only the unverified assertion and the removed credential count as failures.
	gate.mu.Lock()
	defer gate.mu.Unlock()
	if gate.passkeyFailures != 2 || gate.admin.Host != "127.0.0.1" {
		t.Errorf("refused passkey sign-ins = %d from %q, want 2", gate.passkeyFailures, gate.admin.Host)
	}
}

// Whoever is fired may know the password and have a passkey of their own.
func TestAPasskeyEndsWithThePassword(t *testing.T) {
	for name, password := range map[string]string{"changed": "another horse", "removed": ""} {
		t.Run(name, func(t *testing.T) {
			b, gate := passkeyBrowser(t)
			if err := b.login(withPassword(strong)); err != nil {
				t.Fatal(err)
			}
			mallory := newAuthenticator(t, b, "mallory")
			mallory.enroll(strong)
			inside := &browser{t: t, handler: b.handler, from: b.from, header: http.Header{}, cookie: mallory.signIn(1)}
			if err := inside.status(); err != nil {
				t.Fatal(err)
			}
			halfway := newAuthenticator(t, b, "halfway").begin(strong)
			signed, challenge := mallory.assertion(2, verified)

			b.unlock(strong)
			if _, err := b.calls().SetServerPassword(t.Context(), &pb.SetServerPasswordRequest{Password: password}); err != nil {
				t.Fatal(err)
			}

			if err := inside.status(); !errors.Is(err, api.ErrAdminLogin) {
				t.Errorf("the open browser: %v", err)
			}
			mallory.expect(postPasskey(t, b, "/passkeys/login/finish", signed, challenge), http.StatusUnauthorized)
			if mallory.signIn(3) != nil {
				t.Error("the passkey still works")
			}
			mallory.expect(postPasskey(t, b, "/passkeys/register/finish", halfway, b.cookie), http.StatusBadRequest)
			if err := b.status(); err != nil {
				t.Errorf("who changed it: %v", err)
			}
			gate.mu.Lock()
			defer gate.mu.Unlock()
			if !slices.Equal(gate.passkeyChanges, []bool{true, false}) {
				t.Errorf("audited changes %v", gate.passkeyChanges)
			}
		})
	}
}

// The password can be changed while the server is not running, which leaves
// the file with the passkeys alone.
func TestAPasskeyEndsWithAPasswordChangedOffline(t *testing.T) {
	b, gate := passkeyBrowser(t)
	if err := b.login(withPassword(strong)); err != nil {
		t.Fatal(err)
	}
	a := newAuthenticator(t, b, "mallory")
	a.enroll(strong)
	if a.signIn(1) == nil {
		t.Fatal("the passkey does not work")
	}
	set := func(password string) {
		gate.mu.Lock()
		defer gate.mu.Unlock()
		gate.password = password
	}
	set("another horse")
	if a.signIn(2) != nil {
		t.Error("the passkey still works")
	}
	set(strong)
	if a.signIn(3) != nil {
		t.Error("the passkey came back with the old password")
	}
}

func TestRemovingAPasskeyEndsItsSessions(t *testing.T) {
	b, _ := passkeyBrowser(t)
	if err := b.login(withPassword(strong)); err != nil {
		t.Fatal(err)
	}
	lost, kept := newAuthenticator(t, b, "lost"), newAuthenticator(t, b, "kept")
	lost.enroll(strong)
	kept.enroll(strong)
	open := func(a *authenticator) *browser {
		return &browser{t: t, handler: b.handler, from: b.from, header: http.Header{}, cookie: a.signIn(1)}
	}
	thief, friend := open(lost), open(kept)
	lost.expect(postPasskey(t, b, "/passkeys/remove", map[string]string{"id": lost.credential.ID}, b.cookie), http.StatusNoContent)
	if err := thief.status(); !errors.Is(err, api.ErrAdminLogin) {
		t.Errorf("the browser of the removed passkey: %v", err)
	}
	for who, b := range map[string]*browser{"the other passkey": friend, "the password": b} {
		if err := b.status(); err != nil {
			t.Errorf("the browser of %s: %v", who, err)
		}
	}
}

func TestPasskeySignInsAreLimitedPerAddress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, gate := passkeyBrowser(t)
		begin := func(want int, cookies ...*http.Cookie) *http.Response {
			t.Helper()
			r := postPasskey(t, b, "/passkeys/login/begin", struct{}{}, cookies...)
			if r.StatusCode != want {
				t.Fatalf("status %d, want %d", r.StatusCode, want)
			}
			return r
		}
		const cookie = "__Host-keymaster-admin-passkey"
		refused := passkeyResponseCookie(t, begin(http.StatusOK), cookie)
		if r := postPasskey(t, b, "/passkeys/login/finish", struct{}{}, refused); r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("invalid sign-in: status %d", r.StatusCode)
		}
		var last *http.Cookie
		for range 15 {
			last = passkeyResponseCookie(t, begin(http.StatusOK), cookie)
		}
		begin(http.StatusTooManyRequests)
		// A refused sign-in keeps its place, an abandoned one is replaced.
		begin(http.StatusTooManyRequests, refused)
		begin(http.StatusOK, last)

		b.from = "[::1]:1234"
		begin(http.StatusOK)
		b.from = "127.0.0.1:1234"
		time.Sleep(3 * time.Minute)
		begin(http.StatusOK)
		gate.mu.Lock()
		defer gate.mu.Unlock()
		if gate.passkeyFailures != 1 {
			t.Errorf("refused passkey sign-ins = %d, want 1", gate.passkeyFailures)
		}
	})
}

func postPasskey(t *testing.T, b *browser, path string, value any, cookies ...*http.Cookie) *http.Response {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, testPasskeyOrigin+path, bytes.NewReader(body))
	r.RemoteAddr = b.from
	r.Header.Set("Origin", testPasskeyOrigin)
	r.Header.Set("Content-Type", "application/json")
	for _, cookie := range cookies {
		r.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	b.handler.ServeHTTP(recorder, r)
	response := recorder.Result()
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

func passkeyResponseCookie(t *testing.T, r *http.Response, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range r.Cookies() {
		if cookie.Name == name && cookie.MaxAge > 0 {
			return cookie
		}
	}
	t.Fatalf("response did not set %s", name)
	return nil
}

// Copyright (c) 2026 Keymaster Team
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

func TestAdminPasskeyLifecycle(t *testing.T) {
	b, gate := passkeyBrowser(t)
	if err := b.login(withPassword(strong)); err != nil {
		t.Fatal(err)
	}
	expect := func(r *http.Response, status int) {
		t.Helper()
		if r.StatusCode != status {
			body, _ := io.ReadAll(r.Body)
			t.Fatalf("status %d, want %d: %s", r.StatusCode, status, body)
		}
	}

	creation := postPasskey(t, b, "/passkeys/register/begin", map[string]string{"name": "Test authenticator", "password": strong}, b.cookie)
	expect(creation, http.StatusOK)
	// The test authenticator only needs the server challenge, RP, and user handle.
	var options struct {
		PublicKey struct {
			Challenge protocol.URLEncodedBase64
			RP        protocol.RelyingPartyEntity
			User      struct{ ID protocol.URLEncodedBase64 }
		}
	}
	if err := json.NewDecoder(creation.Body).Decode(&options); err != nil {
		t.Fatal(err)
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	const credentialID = "test-discoverable-credential"
	credential := protocol.PublicKeyCredential{
		Credential: protocol.Credential{ID: base64.RawURLEncoding.EncodeToString([]byte(credentialID)), Type: string(protocol.PublicKeyCredentialType)},
		RawID:      []byte(credentialID),
	}
	publicKey, err := webauthncbor.Marshal(webauthncose.EC2PublicKeyData{
		PublicKeyData: webauthncose.PublicKeyData{KeyType: int64(webauthncose.EllipticKey), Algorithm: int64(webauthncose.AlgES256)},
		Curve:         int64(webauthncose.P256),
		XCoord:        key.X.FillBytes(make([]byte, 32)),
		YCoord:        key.Y.FillBytes(make([]byte, 32)),
	})
	if err != nil {
		t.Fatal(err)
	}
	rpHash := sha256.Sum256([]byte(options.PublicKey.RP.ID))
	flags := byte(protocol.FlagUserPresent | protocol.FlagUserVerified)
	authData := func(authenticatorFlags byte, counter uint32) []byte {
		return binary.BigEndian.AppendUint32(append(bytes.Clone(rpHash[:]), authenticatorFlags), counter)
	}
	attested := authData(flags|byte(protocol.FlagAttestedCredentialData), 0)
	attested = append(attested, make([]byte, 16)...) // No authenticator model identifier.
	attested = binary.BigEndian.AppendUint16(attested, uint16(len(credentialID)))
	attested = append(attested, credentialID...)
	attested = append(attested, publicKey...)
	attestation, err := webauthncbor.Marshal(map[string]any{"fmt": "none", "authData": attested, "attStmt": map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	clientData := func(ceremony protocol.CeremonyType, challenge protocol.URLEncodedBase64) protocol.AuthenticatorResponse {
		body, err := json.Marshal(protocol.CollectedClientData{Type: ceremony, Origin: testPasskeyOrigin, Challenge: challenge.String()})
		if err != nil {
			t.Fatal(err)
		}
		return protocol.AuthenticatorResponse{ClientDataJSON: body}
	}
	registration := protocol.CredentialCreationResponse{
		PublicKeyCredential: credential,
		AttestationResponse: protocol.AuthenticatorAttestationResponse{
			AuthenticatorResponse: clientData("webauthn.create", options.PublicKey.Challenge),
			AttestationObject:     attestation,
		},
	}
	// A challenge issued to one admin session cannot be completed by another.
	other := &browser{t: t, handler: b.handler, from: b.from, header: http.Header{}}
	if err := other.login(withPassword(strong)); err != nil {
		t.Fatal(err)
	}
	expect(postPasskey(t, other, "/passkeys/register/finish", registration, other.cookie), http.StatusBadRequest)
	expect(postPasskey(t, b, "/passkeys/register/finish", registration, b.cookie), http.StatusNoContent)

	assertion := func(counter uint32, authenticatorFlags byte) (protocol.CredentialAssertionResponse, *http.Cookie) {
		t.Helper()
		begin := postPasskey(t, b, "/passkeys/login/begin", struct{}{})
		expect(begin, http.StatusOK)
		var request protocol.CredentialAssertion
		if err := json.NewDecoder(begin.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		client := clientData("webauthn.get", request.Response.Challenge)
		data := authData(authenticatorFlags, counter)
		clientHash := sha256.Sum256(client.ClientDataJSON)
		signedHash := sha256.Sum256(append(bytes.Clone(data), clientHash[:]...))
		signature, err := ecdsa.SignASN1(rand.Reader, key, signedHash[:])
		if err != nil {
			t.Fatal(err)
		}
		return protocol.CredentialAssertionResponse{
			PublicKeyCredential: credential,
			AssertionResponse: protocol.AuthenticatorAssertionResponse{
				AuthenticatorResponse: client,
				AuthenticatorData:     data,
				Signature:             signature,
				UserHandle:            options.PublicKey.User.ID,
			},
		}, passkeyResponseCookie(t, begin, "__Host-keymaster-admin-passkey")
	}

	unverified, unverifiedChallenge := assertion(1, flags&^byte(protocol.FlagUserVerified))
	expect(postPasskey(t, b, "/passkeys/login/finish", unverified, unverifiedChallenge), http.StatusUnauthorized)

	// Failure did not update the credential counter or prevent a fresh sign-in.
	signed, challenge := assertion(1, flags)
	finish := postPasskey(t, b, "/passkeys/login/finish", signed, challenge)
	expect(finish, http.StatusNoContent)
	session := passkeyResponseCookie(t, finish, "keymaster_admin")
	b.cookie = session
	if err := b.status(); err != nil {
		t.Fatalf("passkey session cannot access admin RPC: %v", err)
	}
	expect(postPasskey(t, b, "/passkeys/login/finish", signed, challenge), http.StatusUnauthorized)

	expect(postPasskey(t, b, "/passkeys/remove", map[string]string{"id": credential.ID}, session), http.StatusNoContent)
	// A second tab may still show the old entry. Its removal succeeds as a
	// no-op, allowing it to fetch the current list without a second audit event.
	expect(postPasskey(t, b, "/passkeys/remove", map[string]string{"id": credential.ID}, session), http.StatusNoContent)
	list := b.get("/passkeys")
	defer func() { _ = list.Body.Close() }()
	expect(list, http.StatusOK)
	if varKeys, err := io.ReadAll(list.Body); err != nil || strings.TrimSpace(string(varKeys)) != "[]" {
		t.Fatalf("passkey list after duplicate removal: %s, %v", varKeys, err)
	}
	gate.mu.Lock()
	if gate.passwordLogins != 2 || !slices.Equal(gate.passkeyChanges, []bool{true, false}) {
		t.Errorf("unexpected events: password logins = %d, passkey changes = %v", gate.passwordLogins, gate.passkeyChanges)
	}
	gate.mu.Unlock()
	signedAgain, newChallenge := assertion(2, flags)
	for range 2 {
		expect(postPasskey(t, b, "/passkeys/login/finish", signedAgain, newChallenge), http.StatusUnauthorized)
	}
	// Only the unverified assertion and the removed credential count as failures.
	gate.mu.Lock()
	defer gate.mu.Unlock()
	if gate.passkeyFailures != 2 || gate.admin.Host != "127.0.0.1" {
		t.Errorf("refused passkey sign-ins = %d from %q, want 2", gate.passkeyFailures, gate.admin.Host)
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

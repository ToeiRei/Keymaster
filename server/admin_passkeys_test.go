// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/toeirei/keymaster/v2/server"
)

func TestAdminPasskeyEndpoints(t *testing.T) {
	const origin = "https://keys.example.org:8444"
	f := serveFar(t, server.Remote{NoSecondFactor: true})
	f.gate.password = strong
	rules := server.Admin{
		Gate: f.gate, URL: origin + "/admin/", Encrypted: true,
		PasskeyFile: filepath.Join(t.TempDir(), "passkeys.json"),
		Files:       fstest.MapFS{"index.html": {Data: []byte("page")}},
	}
	handler, err := f.api.Admin(rules)
	if err != nil {
		t.Fatal(err)
	}
	b := &browser{t: t, handler: handler, from: "127.0.0.1:1234", header: http.Header{}}
	post := func(path, from, body string) *http.Response {
		r := httptest.NewRequest(http.MethodPost, origin+path, strings.NewReader(body))
		r.Header.Set("Origin", from)
		r.Header.Set("Content-Type", "application/json")
		return b.request(r)
	}
	check := func(response *http.Response, want int) {
		t.Helper()
		defer response.Body.Close()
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
	begin.Body.Close()
	if options.PublicKey.RP.ID != "keys.example.org" || options.PublicKey.AuthenticatorSelection.UserVerification != "required" {
		t.Fatalf("unexpected registration options: %+v", options)
	}
	check(post("/passkeys/register/finish", origin, "{}"), http.StatusBadRequest)
	check(post("/passkeys/register/finish", origin, "{}"), http.StatusBadRequest)
}

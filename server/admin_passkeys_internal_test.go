// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package server

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

func TestAdminPasskeySignInsDoNotExhaustEnrollmentCapacity(t *testing.T) {
	const origin = "https://keys.example.org"
	rp, err := webauthn.New(&webauthn.Config{
		RPID: "keys.example.org", RPDisplayName: "Keymaster", RPOrigins: []string{origin},
	})
	if err != nil {
		t.Fatal(err)
	}
	store := &passkeyStore{
		rp: rp, user: passkeyUser{ID: make([]byte, 64)},
		signIns: make(passkeyCeremonies), enrollments: make(passkeyCeremonies),
	}
	now := time.Now()
	for i := range maxCeremonies {
		store.signIns[strconv.Itoa(i)] = passkeyCeremony{expires: now.Add(time.Minute)}
	}

	request := httptest.NewRequest(http.MethodPost, origin+passkeyLoginBegin, nil)
	full := httptest.NewRecorder()
	store.beginLogin(full, request, now)
	if full.Code != http.StatusTooManyRequests {
		t.Fatalf("full sign-in queue: status %d", full.Code)
	}
	enrollment := httptest.NewRecorder()
	store.beginRegistration(enrollment, "Laptop", "admin-session", "", now)
	if enrollment.Code != http.StatusOK || len(store.enrollments) != 1 || len(store.signIns) != maxCeremonies {
		t.Fatalf("enrollment with a full sign-in queue: status %d", enrollment.Code)
	}
}

func TestAddressNetworkGroupsIPv6(t *testing.T) {
	for address, want := range map[string]string{
		"192.168.1.7":        "192.168.1.7",
		"::ffff:192.168.1.7": "192.168.1.7",
		"2001:db8:1:2::3":    "2001:db8:1:2::/64",
		"2001:db8:1:2:9::4":  "2001:db8:1:2::/64",
	} {
		if got := addressNetwork(address); got != want {
			t.Errorf("addressNetwork(%s) = %s, want %s", address, got, want)
		}
	}
}

func TestPasskeyChallengeExpiresAtDeadline(t *testing.T) {
	now := time.Now()
	pending := passkeyCeremonies{
		"expired": {expires: now},
		"valid":   {expires: now.Add(time.Second)},
	}
	if _, ok := pending.take("expired", now); ok {
		t.Fatal("accepted a challenge at its expiration deadline")
	}
	if _, exists := pending["expired"]; exists {
		t.Fatal("expired challenge was retained")
	}
	if _, ok := pending.take("valid", now); !ok {
		t.Fatal("unexpired challenge was rejected")
	}
	if _, ok := pending.take("valid", now); ok {
		t.Fatal("accepted a challenge twice")
	}
}

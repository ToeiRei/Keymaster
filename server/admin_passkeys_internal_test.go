// Copyright (c) 2026 Keymaster Team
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
	store.beginRegistration(enrollment, "Laptop", "admin-session", now)
	if enrollment.Code != http.StatusOK || len(store.enrollments) != 1 || len(store.signIns) != maxCeremonies {
		t.Fatalf("enrollment with a full sign-in queue: status %d", enrollment.Code)
	}
}

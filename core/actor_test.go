// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core

import (
	"errors"
	"testing"

	"github.com/toeirei/keymaster/v2/api"
)

func TestAuditNamesTheActorOfTheCall(t *testing.T) {
	c, err := OpenMemory("test.keymaster.actor")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(t.Context()) })
	own := c.origin

	phone := api.WithActor(t.Context(), api.Actor{User: "phone", Host: "100.64.0.7", Referer: "web"})
	tablet := api.WithActor(t.Context(), api.Actor{User: "tablet", Host: "100.64.0.8"})
	if _, err := c.AddAccount(phone, api.AccountData{"root", "one", 22, "", "ssh", map[string]string{"private_key": testPrivateKeyPEM(t)}, nil, nil}); err != nil {
		t.Fatal(err)
	}
	if err := c.UpdateTag(tablet, "lab", "red", ""); err != nil {
		t.Fatal(err)
	}
	if err := c.UpdateTag(t.Context(), "lab", "blue", ""); err != nil {
		t.Fatal(err)
	}

	logs, err := c.ListAuditLogs(t.Context(), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []api.AuditLogMetadata{
		{Hostname: own.hostname, Hostuser: own.username, Referer: "test.keymaster.actor"},
		{Hostname: "100.64.0.8", Hostuser: "tablet", Referer: "test.keymaster.actor"},
		{Hostname: "100.64.0.7", Hostuser: "phone", Referer: "web"},
	}
	if len(logs) != len(want) {
		t.Fatalf("%d entries, want %d", len(logs), len(want))
	}
	for i, log := range logs {
		if log.Metadata != want[i] {
			t.Errorf("%s names %+v, want %+v", log.Action, log.Metadata, want[i])
		}
	}
}

// A process that cannot tell its own user still records a known actor.
func TestAnActorNeedsNoLocalUser(t *testing.T) {
	c := &Core{referer: "server", origin: auditOrigin{"", "", errors.New("no user")}}
	if _, err := c.newAuditLog(t.Context(), "x", nil); err == nil {
		t.Fatal("an entry without an origin was made")
	}
	entry, err := c.newAuditLog(api.WithActor(t.Context(), api.Actor{User: "phone"}), "x", nil)
	if err != nil || entry.Username != "phone" || entry.Hostname.Valid || entry.Referrer.String != "server" {
		t.Fatalf("entry %+v, %v", entry, err)
	}
	// an actor without a name is a bug of the server, not the local user
	if _, err := c.newAuditLog(api.WithActor(t.Context(), api.Actor{Host: "h"}), "x", nil); err == nil {
		t.Fatal("an entry for a nameless actor was made")
	}
}

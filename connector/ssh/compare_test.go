// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file tests how the SSH connector reads a host's keys and tells whose
// each one is.

package ssh

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
	"github.com/toeirei/keymaster/v2/util/security"
)

const (
	keyA = "AAAAC3NzaC1lZDI1NTE5AAAAIHNZuTjW6AbvvMeio0XRGrHNAKEnf5x5iIIYZJ5wni1J"
	keyB = "AAAAC3NzaC1lZDI1NTE5AAAAIJI8TO82AhJlhSiPbvNt5NqWK94ukqZ44aUmH+ejagRI"
)

func compareWith(t *testing.T, deployer *fakeSSHDeployer, records ...connector.DeployRecord) (connector.Comparison, connector.Cache, error) {
	t.Helper()
	data, _ := rotationFixture(t)
	data.Records = records
	old := newDeployer
	t.Cleanup(func() { newDeployer = old })
	newDeployer = func(string, string, security.Secret, []byte, *transport.ConnectionConfig) (deployerClient, error) {
		return deployer, nil
	}
	return (&Connector{}).Compare(context.Background(), data, connector.ConnectionData{User: "root", Host: "host.example", Port: 22}, nil, make(chan connector.Progress, 32))
}

func TestCompareReadsBothSidesAndWritesNothing(t *testing.T) {
	soon := time.Date(2027, 1, 4, 23, 59, 0, 0, time.UTC)
	deployer := &fakeSSHDeployer{remote: []byte("# by hand\r\nssh-ed25519 " + keyB + " bob\r\nnot a key\r\n")}
	got, newCache, err := compareWith(t, deployer,
		connector.DeployRecord{Algorithm: "ssh-ed25519", Data: keyA, Comment: "alice", IsGlobal: true, ExpiresAt: soon})
	if err != nil {
		t.Fatal(err)
	}
	if deployer.writes != 0 || !deployer.closed || newCache == nil {
		t.Fatalf("writes %d, closed %t, cache %v", deployer.writes, deployer.closed, newCache)
	}
	if got.InSync || len(got.Held) != 1 || got.Held[0] != (connector.TargetKey{Algorithm: "ssh-ed25519", Data: keyB, Comment: "bob"}) {
		t.Errorf("held = %+v", got.Held)
	}
	if len(got.Wanted) != 2 || !got.Wanted[0].System || got.Wanted[1] != (connector.TargetKey{Algorithm: "ssh-ed25519", Data: keyA, Comment: "alice", ExpiresAt: soon}) {
		t.Errorf("wanted = %+v", got.Wanted)
	}

	// what a deploy would write is in sync with itself
	got, _, err = compareWith(t, &fakeSSHDeployer{remote: []byte("x")})
	if err != nil || got.InSync || len(got.Wanted) != 1 {
		t.Fatalf("system key only: %+v, %v", got, err)
	}
}

func TestCompareWithoutAFileHoldsNothing(t *testing.T) {
	got, _, err := compareWith(t, &fakeSSHDeployer{readErr: fmt.Errorf("open: %w", fs.ErrNotExist)})
	if err != nil || got.InSync || len(got.Held) != 0 || got.HeldFile != "" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, _, err := compareWith(t, &fakeSSHDeployer{readErr: errors.New("permission denied")}); err == nil {
		t.Fatal("an unreadable file must not pass as an empty one")
	}
}

func TestTargetKeysSplitsOptions(t *testing.T) {
	for line, want := range map[string]connector.TargetKey{
		`expiry-time="20270104235900Z" ssh-ed25519 ` + keyA + ` a b`: {Comment: "a b", ExpiresAt: time.Date(2027, 1, 4, 23, 59, 0, 0, time.UTC)},
		`expiry-time="20270104235900utc" ssh-ed25519 ` + keyA + ` a`: {Comment: "a", ExpiresAt: time.Date(2027, 1, 4, 23, 59, 0, 0, time.UTC)},
		`expiry-time="20270104Z",no-pty ssh-ed25519 ` + keyA:         {Options: "no-pty", ExpiresAt: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)},
		`ssh-ed25519 ` + keyA + ` GLOBAL-KEY a`:                      {Comment: "a"},
		`ssh-ed25519 ` + keyA + ` GLOBAL-KEYRING`:                    {Comment: "GLOBAL-KEYRING"},
		// the time zone of the host is not known: it ends no later than there,
		// and the option stays, for it is not what Keymaster writes
		`expiry-time="20270104" ssh-ed25519 ` + keyA + ` a`: {Comment: "a", Options: `expiry-time="20270104"`, ExpiresAt: time.Date(2027, 1, 3, 10, 0, 0, 0, time.UTC)},
		// sshd takes the first end there is
		`expiry-time="20280104Z",expiry-time="202701040000Z" ssh-ed25519 ` + keyA: {Options: `expiry-time="202701040000Z"`, ExpiresAt: time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)},
	} {
		want.Algorithm, want.Data = "ssh-ed25519", keyA
		if got := targetKeys(line, "ssh-ed25519 "+keyB); len(got) != 1 || got[0] != want {
			t.Errorf("%s:\n got %+v\nwant %+v", line, got, want)
		}
	}
}

// A key someone else commented "do not remove" is not taken for Keymaster's:
// that would remove it without a word.
func TestTargetKeysTellsWhoseAKeyIs(t *testing.T) {
	const a, b = "ssh-ed25519 " + keyA, "ssh-ed25519 " + keyB
	type whose struct{ system, marked bool }
	for line, want := range map[string]whose{
		a + " do not remove":             {},
		"no-pty " + a + " do not remove": {},
		`command="/usr/bin/backup",` + sshRestrictOptions + " " + a + " do not remove":      {},
		`command="/opt/not-sftp-server",` + sshRestrictOptions + " " + a + " do not remove": {},
		// the account's own, however it is written
		b + " do not remove": {system: true},
		b + " renamed":       {system: true},
		// one from before, or a stranger's in what only Keymaster writes
		hardening{}.line(a, sshInternalKeyComment):                                          {marked: true},
		hardening{profileSFTPServer, "/usr/lib/sftp-server"}.line(a, sshInternalKeyComment): {marked: true},
		hardening{Profile: profileRestricted}.line(a, sshInternalKeyComment):                {marked: true},
		hardening{Profile: profilePlain}.line(a, sshRetiringKeyComment):                     {marked: true},
	} {
		if got := targetKeys(line, b); len(got) != 1 || (whose{got[0].System, got[0].Marked}) != want {
			t.Errorf("%s: %+v, want %+v", line, got, want)
		}
	}
}

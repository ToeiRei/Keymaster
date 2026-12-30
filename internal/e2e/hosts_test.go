// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build e2e

package e2e_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestTheLifeOfAnAccount(t *testing.T) {
	for name, k := range farm {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			alice, bob, stranger := newKey(t, "alice"), newKey(t, "bob"), newKey(t, "stranger")
			h, km := newHost(t, k, []key{stranger}), newKeymaster(t, "", "")
			web := km.addHost(t, h, h.name, h.port)
			km.allow(t, alice, web)
			bobs := km.allow(t, bob, web)

			km.run(t, trust, "deploy", web)
			h.shouldAdmit(t, alice, bob)
			h.shouldRefuse(t, stranger)
			km.run(t, "", "audit", web)

			km.run(t, "", "rule", "delete", bobs)
			km.run(t, "", "deploy")
			h.shouldAdmit(t, alice)
			h.shouldRefuse(t, bob)

			km.run(t, "", "rotate-key", web)
			h.shouldAdmit(t, alice)
			if strings.Contains(h.read(t), h.first.data()) {
				t.Error("the old system key is still on the host after the rotation")
			}
			km.run(t, "", "audit", web)

			// a change by hand is noticed, and a deploy puts it right
			h.write(t, h.read(t)+stranger.line()+"\n")
			h.shouldAdmit(t, stranger)
			km.shouldFail(t, "", "drift detected", "audit", web)
			km.run(t, "", "deploy", web)
			h.shouldRefuse(t, stranger)

			km.run(t, "", "decommission", "--yes", web)
			h.shouldAdmit(t, alice)
			if left := h.read(t); strings.Contains(strings.ToLower(left), "keymaster") || strings.Contains(left, "do not remove") {
				t.Errorf("Keymaster is still on the host:\n%s", left)
			}
		})
	}
}

func TestTheSystemKeyGetsNoShell(t *testing.T) {
	for name, k := range farm {
		if name == "tinyssh" {
			continue // it cannot restrict a key
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, km := newHost(t, k, nil), newKeymaster(t, "", "")
			web := km.addHost(t, h, h.name, h.port)
			h.shouldAdmit(t, h.first)

			km.run(t, trust, "deploy", web)

			h.shouldRefuse(t, h.first)
		})
	}
}

func TestAKeyTypeTheHostDoesNotKnowIsNeverInstalled(t *testing.T) {
	t.Parallel()
	alice := newKey(t, "alice")
	h, km := newHost(t, oldOpenSSH, nil), newKeymaster(t, "", "")
	web := km.addHost(t, h, h.name, h.port)
	km.allow(t, alice, web)
	km.run(t, trust, "deploy", web)
	before := h.read(t)

	// this server is too old for such a key
	km.shouldFail(t, "", "could not rotate key", "rotate-key", "--type", "mldsa44-ed25519", web)

	if after := h.read(t); after != before {
		t.Errorf("authorized_keys changed\nbefore:\n%s\nafter:\n%s", before, after)
	}
	h.shouldAdmit(t, alice)
	km.run(t, "", "audit", web)
	km.run(t, "", "rotate-key", web)
}

func TestARotationTheHostRefusesIsUndone(t *testing.T) {
	t.Parallel()
	h, km := newHost(t, readsACopy, nil), newKeymaster(t, "", "")
	h.sh(t, h.read(t), "mkdir -p /etc/ssh/keys; cat > /etc/ssh/keys/deploy")
	web := km.addHost(t, h, h.name, h.port)
	km.run(t, trust, "deploy", web)
	before := h.read(t)

	km.shouldFail(t, "", "could not rotate key", "rotate-key", web)

	if after := h.read(t); after != before {
		t.Errorf("authorized_keys was not restored\nbefore:\n%s\nafter:\n%s", before, after)
	}
	km.run(t, "", "audit", web)
}

func TestAnotherHostKeyStopsADeploy(t *testing.T) {
	t.Parallel()
	alice, bob := newKey(t, "alice"), newKey(t, "bob")
	h, km := newHost(t, openSSH, nil), newKeymaster(t, "", "")
	web := km.addHost(t, h, h.name, h.port)
	km.allow(t, alice, web)

	// nobody is there to trust the host
	km.shouldFail(t, "", "deploy failed", "deploy", web)
	km.run(t, trust, "deploy", web)

	h.sh(t, "", `rm /etc/ssh/ssh_host_*; ssh-keygen -A; kill -HUP 1; sleep 1`)
	before := h.read(t)
	km.allow(t, bob, web)
	km.shouldFail(t, "", "deploy failed", "deploy", web)

	if h.read(t) != before {
		t.Error("Keymaster wrote to a host it should not trust")
	}
	h.shouldRefuse(t, bob)
}

func TestAHostThatIsDownDoesNotStopTheOthers(t *testing.T) {
	t.Parallel()
	alice := newKey(t, "alice")
	up, down, km := newHost(t, openSSH, nil), newHost(t, openSSH, nil), newKeymaster(t, "", "")
	web, db := km.addHost(t, up, up.name, up.port), km.addHost(t, down, down.name, down.port)
	km.allow(t, alice, web)
	km.run(t, "", "rule", "add", "--key", "1", "--account", db)
	if out, err := docker(t, "", "stop", "-t", "1", down.container.GetContainerID()); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	km.shouldFail(t, trust, "1 of 2 accounts failed", "deploy")

	up.shouldAdmit(t, alice)
	km.run(t, "", "audit", web)
}

// Newer OpenSSH blocks an address that connects without logging in too often.
func TestAStrictHostDoesNotBlockKeymaster(t *testing.T) {
	strict := kind{dockerfile: "openssh.Dockerfile", base: "debian:13-slim"}

	t.Run("one account, many times", func(t *testing.T) {
		t.Parallel()
		h, km := newHost(t, strict, nil), newKeymaster(t, "", "")
		web := km.addHost(t, h, h.name, h.port)
		km.run(t, trust, "deploy", web)
		for range 40 {
			km.run(t, "", "audit", web)
		}
	})

	t.Run("many accounts at once", func(t *testing.T) {
		t.Parallel()
		const accounts = 20
		h, km := newHost(t, strict, nil), newKeymaster(t, "", "")
		h.sh(t, "", fmt.Sprintf(`for i in $(seq %d); do
			useradd -m -s /bin/sh u$i; usermod -p '*' u$i
			cp -r /home/deploy/.ssh /home/u$i/; chown -R u$i:u$i /home/u$i/.ssh
		done`, accounts))
		for i := range accounts {
			km.run(t, "", "account", "create", "--username", fmt.Sprintf("u%d", i+1), "--hostname", h.name, "--port", h.port,
				"--secret-file", "private_key="+h.first.file(t))
		}
		// a first contact has to look at the host key, which counts; leave time in between
		for i := range accounts {
			km.run(t, trust, "deploy", fmt.Sprintf("u%d@%s:%s", i+1, h.name, h.port))
			time.Sleep(time.Second / 2)
		}
		km.run(t, "", "audit")
		km.run(t, "", "audit")
	})
}

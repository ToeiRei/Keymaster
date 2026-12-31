// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package ssh

import (
	"bytes"
	"net"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
	"golang.org/x/crypto/ssh"
)

const (
	fuzzSystemKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGPKSUHSaFmKPvnvSqcTZbPTgs8EVKkhCsHF5pPQW4lG"
	fuzzUserKey   = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
)

// Every line of a host's file is a key, skipped, a comment or Keymaster's own,
// and the keys are still the same ones after a deploy.
func FuzzExistingKeys(f *testing.F) {
	own := (&Connector{}).makeAuthorizedKeys(3, hardening{}, fuzzSystemKey, []connector.DeployRecord{{Algorithm: "ssh-ed25519", Data: strings.Fields(fuzzUserKey)[1], Comment: "me"}})
	for _, content := range []string{own, fuzzUserKey, fuzzUserKey + " a\r\n" + fuzzUserKey + " b", `from="x" ` + fuzzUserKey, fuzzUserKey + " do not remove", "broken\n#c\n\n\t" + fuzzUserKey + "\t x \x00", `command="a#b" ` + fuzzUserKey} {
		f.Add(content)
	}
	c := &Connector{}
	f.Fuzz(func(t *testing.T, content string) {
		records, skipped := parseExistingKeys(content)
		for line := range strings.SplitSeq(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, sshInternalKeyOptions) || isOwnLine(line) || slices.Contains(skipped, line) {
				continue
			}
			key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
			if err != nil || !slices.ContainsFunc(records, func(r connector.DeployRecord) bool { return r.Algorithm+" "+r.Data == marshalKnownHost(key) }) {
				t.Fatalf("lost without a word: %q", line)
			}
		}
		written := c.makeAuthorizedKeys(1, hardening{}, fuzzSystemKey, records)
		again, unread := parseExistingKeys(written)
		id := func(r connector.DeployRecord) string { return r.Algorithm + " " + r.Data }
		for _, r := range records {
			if !slices.ContainsFunc(again, func(a connector.DeployRecord) bool { return id(a) == id(r) }) {
				t.Fatalf("%q is not in what was written:\n%s", id(r), written)
			}
		}
		if len(again) != len(records) || len(unread) != 0 {
			t.Fatalf("%d keys became %d, not readable: %q", len(records), len(again), unread)
		}
	})
}

// Taking Keymaster off a host leaves every line of others as it is.
func FuzzWithoutManagedBlock(f *testing.F) {
	c := &Connector{}
	own := c.makeAuthorizedKeys(3, hardening{}, fuzzSystemKey, nil)
	f.Add(own + "\n" + fuzzUserKey + " me\n")
	f.Add("# mine\n" + fuzzSystemKey + "\r\n" + fuzzUserKey + " keymaster-rotating")
	f.Add("#" + fuzzSystemKey + "\n" + fuzzSystemKey)
	f.Fuzz(func(t *testing.T, content string) {
		remaining, removed := c.withoutManagedBlock(content, fuzzSystemKey)
		if !removed {
			if remaining != content {
				t.Fatal("changed without the system key in it")
			}
			return
		}
		kept := strings.Split(remaining, "\n")
		for i := range kept {
			kept[i] = strings.TrimSpace(kept[i])
		}
		for line := range strings.SplitSeq(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
			line = strings.TrimSpace(line)
			key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
			if err != nil || strings.HasPrefix(line, "#") {
				continue
			}
			system := marshalKnownHost(key) == fuzzSystemKey
			if here := slices.Contains(kept, line); here == system && !isOwnLine(line) {
				t.Fatalf("system key %v, still there %v: %q", system, here, line)
			}
		}
	})
}

// Whatever a server says about itself, reading it ends and what is kept can be
// shown.
func FuzzServerAnswers(f *testing.F) {
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(fuzzSystemKey))
	if err != nil {
		f.Fatal(err)
	}
	info := ssh.Marshal(&sigAlgsExtInfo{NumExtensions: 1, Payload: ssh.Marshal(&sigAlgsExtension{Name: "server-sig-algs", Value: []byte("ssh-ed25519,rsa-sha2-256")})})
	init := ssh.Marshal(&sigAlgsKexInit{KexAlgos: []string{"curve25519-sha256"}, ServerHostKeyAlgos: []string{"ssh-ed25519"}, CiphersClientServer: []string{"aes128-ctr"}, CiphersServerClient: []string{"aes128-ctr"}, MACsClientServer: []string{sigAlgsMAC}, MACsServerClient: []string{sigAlgsMAC}, CompressionClientServer: []string{"none"}, CompressionServerClient: []string{"none"}})
	f.Add([]byte("SSH-2.0-OpenSSH_10.0p2 Debian-5\r\n"), init, info)
	f.Add([]byte("hello\nSSH-2.0-PKIX_SSH[20.1]\n"), init[:20], info[:9])
	f.Add([]byte("SSH-2.0-wolfSSHv1.4.12\r\n"), []byte{sigAlgsMsgDisconnect}, []byte{7, 255, 255, 255, 255})
	f.Fuzz(func(t *testing.T, ident, packet, info []byte) {
		if len(packet) > 0 && len(packet) < 30000 {
			_, _ = readServerSigAlgs(&answers{bytes.NewReader(slices.Concat(ident, sigAlgsFrame(packet, 8, true), sigAlgsFrame(packet, 8, true)))}, key)
		}
		_, _ = readServerSigAlgs(&answers{bytes.NewReader(slices.Concat(ident, packet))}, key)
		names, _ := parseServerSigAlgs(info)
		if len(names) > sigAlgsMaxNames {
			t.Fatalf("%d names", len(names))
		}
		version := cleanServerVersion(strings.TrimRight(string(ident), "\r\n"))
		name, number := splitSoftware(serverSoftware(version))
		for _, shown := range append(names, version, name, number) {
			if strings.ContainsFunc(shown, func(r rune) bool { return r < ' ' || r > '~' }) {
				t.Fatalf("shown as it came: %q", shown)
			}
		}
	})
}

// answers is a server that says its part whatever it is told.
type answers struct{ *bytes.Reader }

func (*answers) Write(p []byte) (int, error) { return len(p), nil }

// What the database stores survives reading and writing.
func FuzzStoredState(f *testing.F) {
	for _, raw := range []string{`{}`, `{"authorized_keys_hash":"` + strings.Repeat("a", 64) + `","known_host":"` + fuzzSystemKey + `","managed_keys_path":""}`,
		`{"last_seen":{"at":"2026-01-02T03:04:05Z","server_version":"SSH-2.0-OpenSSH_9","addr":"h:22","auth_key_type":"ssh-ed25519","probe":{},"key_sources":{}}}`,
		`{"private_key":"k","public_key":"` + fuzzSystemKey + `","hardening":{"profile":"plain"},"authorized_keys_path":"/x"}`, `null`, `[]`} {
		f.Add(raw)
	}
	c := &Connector{}
	f.Fuzz(func(t *testing.T, raw string) {
		if parsed, err := c.ParseCache(raw); err == nil {
			info := parsed.(*cache)
			info.Findings(&secret{})
			info.HostInfo(&secret{})
			stable(t, parsed, func(raw string) (interface{ Serialize() (string, error) }, error) { return c.ParseCache(raw) })
		}
		if parsed, err := c.ParseSecret(raw); err == nil {
			parsed.Fields()
			stable(t, parsed, func(raw string) (interface{ Serialize() (string, error) }, error) { return c.ParseSecret(raw) })
		}
	})
}

func stable(t *testing.T, first interface{ Serialize() (string, error) }, parse func(string) (interface{ Serialize() (string, error) }, error)) {
	t.Helper()
	stored, err := first.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	second, err := parse(stored)
	if err != nil {
		t.Fatalf("stored, but not readable: %v\n%s", err, stored)
	}
	if again, err := second.Serialize(); err != nil || again != stored {
		t.Fatalf("%v\n%s\n%s", err, stored, again)
	}
}

// An account's host is the one that is dialed, and none is not dialed at all.
func FuzzAddress(f *testing.F) {
	for _, host := range []string{"example.org", "192.0.2.1", "2001:db8::1", "[2001:db8::1]", "fe80::1%eth0", "user@host", "host:22", " h ", "[", "a]b", "[]", " "} {
		f.Add(host, 22)
	}
	f.Fuzz(func(t *testing.T, host string, port int) {
		want := strings.TrimSpace(transport.StripIPv6Brackets(strings.TrimSpace(host)))
		if port < 1 || port > 65535 {
			return
		}
		addr, err := canonicalSSHAddress(host, port)
		if err != nil {
			if want != "" && !strings.ContainsAny(want, "[]") {
				t.Fatalf("%q: %v", host, err)
			}
			return // nothing is dialed
		}
		got, gotPort, err := net.SplitHostPort(addr)
		if err != nil {
			return
		}
		if strings.TrimSpace(got) == "" || got != want || gotPort != strconv.Itoa(port) {
			t.Fatalf("%q port %d dials %q port %s", host, port, got, gotPort)
		}
	})
}

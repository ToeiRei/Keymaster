// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"net"
	"slices"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// stubSigAlgs makes the server-sig-algs probe return algs (or err) instead of
// dialing.
func stubSigAlgs(t *testing.T, algs []string, err error) {
	t.Helper()
	old := sigAlgsProbe
	t.Cleanup(func() { sigAlgsProbe = old })
	sigAlgsProbe = func(context.Context, string, ssh.PublicKey, time.Duration) ([]string, error) { return algs, err }
}

// serveSSH runs a golang.org/x/crypto/ssh server on a loopback port that
// handshakes with config and lets nobody in. It returns the address.
func serveSSH(t *testing.T, config *ssh.ServerConfig) string {
	t.Helper()
	config.PublicKeyCallback = func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) {
		return nil, net.ErrClosed
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close() //nolint:errcheck // test server
				// The probe leaves before it authenticates, so this fails.
				_, _, _, _ = ssh.NewServerConn(conn, config)
			}()
		}
	}()
	return listener.Addr().String()
}

func TestProbeServerSigAlgs_ReadsWhatTheServerAccepts(t *testing.T) {
	_, ed25519Key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	accepted := []string{ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA384, ssh.KeyAlgoRSASHA512}

	for _, tc := range []struct {
		name    string
		hostKey any
		config  ssh.Config
	}{
		{"AES-GCM after Curve25519, Ed25519 host key", ed25519Key, ssh.Config{
			KeyExchanges: []string{ssh.KeyExchangeCurve25519}, Ciphers: []string{ssh.CipherAES256GCM},
		}},
		{"AES-CTR with HMAC after ECDH P-256, RSA host key", rsaKey, ssh.Config{
			KeyExchanges: []string{ssh.KeyExchangeECDHP256}, Ciphers: []string{ssh.CipherAES128CTR}, MACs: []string{ssh.HMACSHA256},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			signer, err := ssh.NewSignerFromKey(tc.hostKey)
			if err != nil {
				t.Fatal(err)
			}
			config := &ssh.ServerConfig{Config: tc.config, PublicKeyAuthAlgorithms: accepted}
			config.AddHostKey(signer)
			addr := serveSSH(t, config)

			got, err := probeServerSigAlgs(t.Context(), addr, signer.PublicKey(), 5*time.Second)
			if err != nil {
				t.Fatalf("probe: %v", err)
			}
			if !slices.Equal(got, accepted) {
				t.Errorf("server-sig-algs = %v, want %v", got, accepted)
			}

			// A list from a host other than the pinned one is not handed out.
			if got, err := probeServerSigAlgs(t.Context(), addr, testHostKey(t), 5*time.Second); err == nil || got != nil {
				t.Errorf("with another pinned host key: got %v, %v, want an error", got, err)
			}
		})
	}

	t.Run("no cipher in common", func(t *testing.T) {
		signer, err := ssh.NewSignerFromKey(ed25519Key)
		if err != nil {
			t.Fatal(err)
		}
		config := &ssh.ServerConfig{Ciphers: []string{ssh.CipherChaCha20Poly1305}}
		config.AddHostKey(signer)
		if got, err := probeServerSigAlgs(t.Context(), serveSSH(t, config), signer.PublicKey(), 5*time.Second); err == nil || got != nil {
			t.Errorf("got %v, %v, want an error", got, err)
		}
	})
}

func TestParseServerSigAlgs(t *testing.T) {
	extInfo := func(pairs ...string) []byte {
		payload := []byte{sigAlgsMsgExtInfo, 0, 0, 0, byte(len(pairs) / 2)}
		for _, field := range pairs {
			payload = append(payload, 0, 0, 0, byte(len(field)))
			payload = append(payload, field...)
		}
		return payload
	}
	announcing := func(count byte, payload []byte) []byte {
		payload[4] = count
		return payload
	}
	for name, tc := range map[string]struct {
		payload []byte
		want    []string
		wantErr bool
	}{
		"only other extensions":                 {extInfo("ping@openssh.com", "0"), nil, false},
		"after another extension":               {extInfo("ping@openssh.com", "0", "server-sig-algs", "ssh-ed25519,rsa-sha2-512"), []string{"ssh-ed25519", "rsa-sha2-512"}, false},
		"unsafe and repeated names are dropped": {extInfo("server-sig-algs", "ssh-ed25519,\x1b[2J,,evil name,ssh-ed25519,ecdsa-sha2-nistp384"), []string{"ssh-ed25519", "ecdsa-sha2-nistp384"}, false},
		"empty list":                            {extInfo("server-sig-algs", ""), nil, false},
		"fewer extensions than announced":       {announcing(9, extInfo("ping@openssh.com", "0")), nil, false},
		"truncated":                             {extInfo("server-sig-algs", "ssh-ed25519")[:12], nil, true},
		"another message":                       {[]byte{6, 0, 0, 0, 0}, nil, true},
	} {
		got, err := parseServerSigAlgs(tc.payload)
		if (err != nil) != tc.wantErr || !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, %v, want %v, error %v", name, got, err, tc.want, tc.wantErr)
		}
	}
}

func TestListsKeyType(t *testing.T) {
	const mldsa = "ssh-mldsa44-ed25519"
	openSSH := []string{ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA384, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSASHA512}
	for name, tc := range map[string]struct {
		algs              []string
		authenticatedWith string
		wanted            string
		settled, accepted bool
	}{
		"listed":                          {openSSH, ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA384, true, true},
		"RSA listed under its signatures": {openSSH, ssh.KeyAlgoED25519, ssh.KeyAlgoRSA, true, true},
		"not listed":                      {openSSH, ssh.KeyAlgoED25519, mldsa, true, false},
		"only the vendor's variant":       {append([]string{mldsa + "@openssh.com"}, openSSH...), ssh.KeyAlgoED25519, mldsa, true, false},
		"an RSA key proves the list too":  {openSSH, ssh.KeyAlgoRSA, mldsa, true, false},
		"no list":                         {nil, ssh.KeyAlgoED25519, mldsa, false, false},
		// RFC 8308 section 3.1: some servers do not name all they accept.
		"list without the algorithm that logged in": {[]string{ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSASHA512}, ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA384, false, false},
		"RSA signatures only, RSA key logged in":    {[]string{ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSASHA512}, ssh.KeyAlgoRSA, ssh.KeyAlgoED25519, false, false},
		"login algorithm not known":                 {openSSH, "", mldsa, true, false},
	} {
		if settled, accepted := listsKeyType(tc.algs, tc.authenticatedWith, tc.wanted); settled != tc.settled || accepted != tc.accepted {
			t.Errorf("%s: settled %v, accepted %v, want %v, %v", name, settled, accepted, tc.settled, tc.accepted)
		}
	}
}

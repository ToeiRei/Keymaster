// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
	"github.com/toeirei/keymaster/v2/util/security"
	"golang.org/x/crypto/ssh"
)

// fakeUserRequester answers every choice with choice and records what it was
// asked, so tests can assert on the wording the connector offered.
type fakeUserRequester struct {
	choice int
	asked  []askedChoice
}

type askedChoice struct {
	question fmt.Stringer
	choices  []fmt.Stringer
}

func (f *fakeUserRequester) RequestText(fmt.Stringer) string { return "" }

func (f *fakeUserRequester) RequestChoice(question fmt.Stringer, choices []fmt.Stringer) int {
	f.asked = append(f.asked, askedChoice{question, choices})
	return f.choice
}

func testHostKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	publicKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate host key: %v", err)
	}
	key, err := ssh.NewPublicKey(publicKey)
	if err != nil {
		t.Fatalf("ssh.NewPublicKey: %v", err)
	}
	return key
}

// stubHostKeyProbe makes the probe return key (or err) instead of dialing.
func stubHostKeyProbe(t *testing.T, key ssh.PublicKey, err error) {
	t.Helper()
	old := hostKeyProbe
	t.Cleanup(func() { hostKeyProbe = old })
	hostKeyProbe = func(context.Context, string, time.Duration) (ssh.PublicKey, error) { return key, err }
}

func TestProbeHostKey_CapturesPresentedKey(t *testing.T) {
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate host key: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(privateKey)
	if err != nil {
		t.Fatalf("ssh.NewSignerFromKey: %v", err)
	}
	serverConfig := &ssh.ServerConfig{NoClientAuth: true}
	serverConfig.AddHostKey(signer)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close() //nolint:errcheck // test server connection
		_, _, _, _ = ssh.NewServerConn(conn, serverConfig)
	}()

	got, err := probeHostKey(t.Context(), listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatalf("probeHostKey: %v", err)
	}
	if marshalKnownHost(got) != marshalKnownHost(signer.PublicKey()) {
		t.Fatalf("probeHostKey returned %s, want %s", marshalKnownHost(got), marshalKnownHost(signer.PublicKey()))
	}
}

func TestResolveKnownHost_MatchNeedsNoPrompt(t *testing.T) {
	key := testHostKey(t)
	stubHostKeyProbe(t, key, nil)

	requester := &fakeUserRequester{choice: hostKeyTrust}
	// A key stored with the trailing newline MarshalAuthorizedKey appends still
	// counts as a match.
	stored := marshalKnownHost(key) + "\n"

	hostKey, knownHost, err := resolveKnownHost(t.Context(), "host.example:22", stored, requester, time.Second)
	if err != nil {
		t.Fatalf("resolveKnownHost: %v", err)
	}
	if knownHost != stored {
		t.Fatalf("expected the stored known host to be returned untouched, got %q", knownHost)
	}
	if marshalKnownHost(hostKey) != marshalKnownHost(key) {
		t.Fatalf("expected the presented key to be pinned for the connection")
	}
	if len(requester.asked) != 0 {
		t.Fatalf("expected no user request for a matching host key, got %d", len(requester.asked))
	}
}

func TestResolveKnownHost_UserChoices(t *testing.T) {
	key := testHostKey(t)
	presented := marshalKnownHost(key)
	other := marshalKnownHost(testHostKey(t))

	for _, tc := range []struct {
		name       string
		stored     string
		choice     int
		want       string
		wantPrompt string
	}{
		{"unknown allow once", "", hostKeyAllowOnce, "", "is not known yet"},
		{"unknown trust", "", hostKeyTrust, presented, "is not known yet"},
		{"mismatch allow once", other, hostKeyAllowOnce, other, "CHANGED"},
		{"mismatch trust", other, hostKeyTrust, presented, "CHANGED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stubHostKeyProbe(t, key, nil)
			requester := &fakeUserRequester{choice: tc.choice}

			hostKey, knownHost, err := resolveKnownHost(t.Context(), "host.example:22", tc.stored, requester, time.Second)
			if err != nil {
				t.Fatalf("resolveKnownHost: %v", err)
			}
			if knownHost != tc.want {
				t.Fatalf("known host = %q, want %q", knownHost, tc.want)
			}
			// Allowing once leaves the cache alone but still has to let the
			// connection through with the key the user just approved.
			if marshalKnownHost(hostKey) != presented {
				t.Fatalf("pinned key = %q, want the presented %q", marshalKnownHost(hostKey), presented)
			}
			if len(requester.asked) != 1 {
				t.Fatalf("expected exactly one user request, got %d", len(requester.asked))
			}
			asked := requester.asked[0]
			if len(asked.choices) != 2 {
				t.Fatalf("expected an allow-once and a trust choice, got %d", len(asked.choices))
			}
			if !strings.Contains(asked.question.String(), tc.wantPrompt) {
				t.Errorf("question %q does not describe the situation (%q)", asked.question, tc.wantPrompt)
			}
			if !strings.Contains(asked.question.String(), ssh.FingerprintSHA256(key)) {
				t.Errorf("question %q does not show the presented fingerprint", asked.question)
			}
			for _, choice := range asked.choices {
				if len(choice.String()) > 30 {
					t.Errorf("choice %q should be a short label", choice)
				}
			}
		})
	}
}

func TestResolveKnownHost_AbortsWithoutConsent(t *testing.T) {
	key := testHostKey(t)
	other := marshalKnownHost(testHostKey(t))

	for _, tc := range []struct {
		name      string
		stored    string
		requester connector.UserRequester
	}{
		{"cancelled first contact", "", &fakeUserRequester{choice: -1}},
		{"cancelled mismatch", other, &fakeUserRequester{choice: -1}},
		{"unattended first contact", "", nil},
		{"unattended mismatch", other, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stubHostKeyProbe(t, key, nil)

			hostKey, knownHost, err := resolveKnownHost(t.Context(), "host.example:22", tc.stored, tc.requester, time.Second)
			if err == nil {
				t.Fatalf("expected an error, got known host %q", knownHost)
			}
			if knownHost != "" {
				t.Fatalf("expected no known host on abort, got %q", knownHost)
			}
			if hostKey != nil {
				t.Fatalf("expected no pinned host key on abort")
			}
		})
	}
}

func TestResolveKnownHost_ProbeFailurePropagates(t *testing.T) {
	stubHostKeyProbe(t, nil, errors.New("dial tcp: connection refused"))

	requester := &fakeUserRequester{choice: hostKeyTrust}
	if _, _, err := resolveKnownHost(t.Context(), "host.example:22", "", requester, time.Second); err == nil {
		t.Fatal("expected the probe failure to propagate")
	}
	if len(requester.asked) != 0 {
		t.Fatal("expected no user request when the host key could not be read")
	}
}

func TestConnectKnownHost(t *testing.T) {
	pinned, other := testHostKey(t), testHostKey(t)
	refused := errors.New("refused")
	for _, tc := range []struct {
		name      string
		presented ssh.PublicKey
		login     error
		requester *fakeUserRequester
		dials     int
		probes    int
		known     ssh.PublicKey
		wantErr   string
	}{
		{"known key takes one connection", pinned, nil, &fakeUserRequester{}, 1, 0, pinned, ""},
		{"a refused login is not a changed key", pinned, refused, &fakeUserRequester{}, 1, 0, nil, "refused"},
		{"changed key, trusted", other, nil, &fakeUserRequester{choice: hostKeyTrust}, 2, 1, other, ""},
		{"changed key, declined", other, nil, &fakeUserRequester{choice: -1}, 1, 1, nil, "host key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dials, probes := 0, 0
			old := hostKeyProbe
			t.Cleanup(func() { hostKeyProbe = old })
			hostKeyProbe = func(context.Context, string, time.Duration) (ssh.PublicKey, error) {
				probes++
				return tc.presented, nil
			}
			config := transport.DefaultConnectionConfig()

			_, hostKey, known, err := connectKnownHost(t.Context(), "host.example:22", "root", marshalKnownHost(pinned), tc.requester, config, func() (deployerClient, error) {
				dials++
				if err := config.HostKeyCallback("host.example:22", nil, tc.presented); err != nil {
					return nil, err
				}
				return nil, tc.login
			})

			if dials != tc.dials || probes != tc.probes {
				t.Errorf("%d logins and %d probes, want %d and %d", dials, probes, tc.dials, tc.probes)
			}
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.wantErr) {
					t.Fatalf("got error %v, want one about %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if want := marshalKnownHost(tc.known); known != want || marshalKnownHost(hostKey) != want {
				t.Errorf("stored %q, want %q", known, want)
			}
		})
	}
}

// Otherwise the core counts the cancel as a failed contact.
func TestProbeHostKey_CancelIsACancel(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close() //nolint:errcheck // test server
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()                         //nolint:errcheck // test server connection
		_, _ = conn.Read(make([]byte, len("SSH"))) // the handshake is under way
		cancel()
		<-t.Context().Done()
	}()
	if _, err := probeHostKey(ctx, listener.Addr().String(), time.Minute); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

// An empty host would be this machine, so nothing may be dialed for one, not
// even to look at its key.
func TestNoHostIsNeverDialed(t *testing.T) {
	oldProbe, oldDeployer, oldAuth := hostKeyProbe, newDeployer, newAuthDeployer
	t.Cleanup(func() { hostKeyProbe, newDeployer, newAuthDeployer = oldProbe, oldDeployer, oldAuth })
	dialed := errors.New("dialed")
	hostKeyProbe = func(context.Context, string, time.Duration) (ssh.PublicKey, error) { return nil, dialed }
	newDeployer = func(string, string, security.Secret, []byte, *transport.ConnectionConfig) (deployerClient, error) {
		return nil, dialed
	}
	newAuthDeployer = func(string, string, []ssh.AuthMethod, *transport.ConnectionConfig) (deployerClient, error) {
		return nil, dialed
	}

	c, ctx := &Connector{}, t.Context()
	data, _ := rotationFixture(t)
	progress := make(chan connector.Progress, 100)
	for _, host := range []string{"", " ", "[]", " [ ] ", "[[]]"} {
		to := connector.ConnectionData{Host: host, Port: 22, User: "root"}
		for name, run := range map[string]func() error{
			"deploy":       func() error { _, err := c.Deploy(ctx, data, to, nil, progress); return err },
			"verify":       func() error { _, _, err := c.Verify(ctx, data, to, nil, progress); return err },
			"decommission": func() error { return c.Decommission(ctx, data, to, nil, progress) },
			"probe":        func() error { _, err := c.ProbeHost(ctx, data, to, nil, progress); return err },
			"rotate":       func() error { _, _, err := c.RotateKey(ctx, data, to, "", nil, progress); return err },
			"transfer": func() error {
				_, err := c.PrepareTransfer(ctx, data, to, time.Now().Add(time.Hour), nil, progress)
				return err
			},
			"onboard": func() error {
				_, err := c.BeginOnboarding(ctx, to, nil, &connector.BootstrapCredentials{Password: []byte("x")}, nil, progress)
				return err
			},
		} {
			if err := run(); err == nil || errors.Is(err, dialed) {
				t.Errorf("%s with the host %q: %v", name, host, err)
			}
			for len(progress) > 0 {
				<-progress
			}
		}
	}
}

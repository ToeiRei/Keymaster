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
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
	"github.com/toeirei/keymaster/v2/i18n"
	"golang.org/x/crypto/ssh"
)

func testAuthorizedKeyLine(t *testing.T, comment string) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub))) + " " + comment
}

func TestParseExistingKeys(t *testing.T) {
	alice := testAuthorizedKeyLine(t, "alice")
	restricted := `command="backup",no-pty ` + testAuthorizedKeyLine(t, "backup")
	system := sshInternalKeyOptions + " " + testAuthorizedKeyLine(t, sshInternalKeyComment)

	content := "# a comment\n\n" + alice + "\r\n" + alice + "\n" + restricted + "\n" + system + "\nnot a key\n"
	records, skipped := parseExistingKeys(content)

	if len(records) != 1 || records[0].Comment != "alice" || records[0].Algorithm != "ssh-ed25519" || records[0].Data == "" {
		t.Fatalf("records = %+v", records)
	}
	if len(skipped) != 2 || skipped[0] != restricted || skipped[1] != "not a key" {
		t.Fatalf("skipped = %q", skipped)
	}
}

// Keymaster's own lines are recognised in every hardening; a user's key is
// not Keymaster's just because its comment sounds like one.
func TestIsOwnLine(t *testing.T) {
	for _, tc := range []struct {
		line string
		own  bool
	}{
		{sshInternalKeyOptions + " " + testAuthorizedKeyLine(t, sshInternalKeyComment), true},
		{hardening{profileSFTPServer, "/usr/lib/sftp-server"}.line(testAuthorizedKeyLine(t, ""), sshInternalKeyComment), true},
		{sshRestrictOptions + " " + testAuthorizedKeyLine(t, sshRetiringKeyComment), true},
		{testAuthorizedKeyLine(t, sshInternalKeyComment), true}, // plain
		{`expiry-time="20300102030405Z",` + sshInternalKeyOptions + " " + testAuthorizedKeyLine(t, "keymaster-transfer"), true},
		{testAuthorizedKeyLine(t, "backup admin key - do not remove"), false},
		{testAuthorizedKeyLine(t, "old keymaster-rotating"), false},
		{`from="10.0.0.1" ` + testAuthorizedKeyLine(t, sshInternalKeyComment), false},
		{"# " + testAuthorizedKeyLine(t, sshInternalKeyComment), false},
		{"not a key do not remove", false},
	} {
		if got := isOwnLine(tc.line); got != tc.own {
			t.Errorf("isOwnLine(%q) = %v, want %v", tc.line, got, tc.own)
		}
	}
	records, _ := parseExistingKeys(testAuthorizedKeyLine(t, "backup admin key - do not remove"))
	if len(records) != 1 {
		t.Errorf("a user's key with a lookalike comment was dropped: %+v", records)
	}
	// a plain line commented just "do not remove" is Keymaster's or a user's:
	// it is offered for import like any key, and the review decides
	plain := testAuthorizedKeyLine(t, sshInternalKeyComment)
	restricted := sshInternalKeyOptions + " " + testAuthorizedKeyLine(t, sshInternalKeyComment)
	records, skipped := parseExistingKeys(plain + "\n" + restricted + "\n")
	if len(records) != 1 || records[0].Comment != sshInternalKeyComment || len(skipped) != 0 {
		t.Errorf("records %+v, skipped %q; want only the plain line offered", records, skipped)
	}
}

func TestBootstrapAuthMethods(t *testing.T) {
	if _, err := bootstrapAuthMethods(nil); err == nil {
		t.Error("nil credentials must be rejected")
	}
	if _, err := bootstrapAuthMethods(&connector.BootstrapCredentials{}); err == nil {
		t.Error("empty credentials must be rejected")
	}

	// password and keyboard-interactive
	methods, err := bootstrapAuthMethods(&connector.BootstrapCredentials{Password: []byte("pw")})
	if err != nil || len(methods) != 2 {
		t.Fatalf("password: methods=%d err=%v", len(methods), err)
	}

	privateKey, err := generateEncryptedTestPrivateKeyPEM("secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bootstrapAuthMethods(&connector.BootstrapCredentials{PrivateKey: []byte(privateKey)}); err == nil {
		t.Error("encrypted key without passphrase must be rejected")
	}
	if methods, err := bootstrapAuthMethods(&connector.BootstrapCredentials{PrivateKey: []byte(privateKey), Passphrase: []byte("secret")}); err != nil || len(methods) != 1 {
		t.Fatalf("encrypted key: methods=%d err=%v", len(methods), err)
	}
}

// fakeHost is a target that onboarding talks to through newAuthDeployer.
type fakeHost struct {
	hostKey    ssh.PublicKey // what the host presents; nil: not checked
	original   string
	takeover   *fakeSSHDeployer
	verifyErr  error
	verifyHash string // when set, the verifier reads this instead of what was written
	// sigAlgs is the target's server-sig-algs list; nil sends none.
	sigAlgs []string
}

func (h *fakeHost) install(t *testing.T) {
	t.Helper()
	stubSigAlgs(t, h.sigAlgs, nil)
	h.takeover = &fakeSSHDeployer{remote: []byte(h.original)}
	calls := 0
	old := newAuthDeployer
	t.Cleanup(func() { newAuthDeployer = old })
	newAuthDeployer = func(addr, user string, auth []ssh.AuthMethod, config *transport.ConnectionConfig) (deployerClient, error) {
		if config.HostKeyCallback == nil || len(auth) == 0 {
			t.Fatal("host key callback and auth methods are required")
		}
		if h.hostKey != nil {
			if err := config.HostKeyCallback("", nil, h.hostKey); err != nil {
				return nil, err
			}
		}
		calls++
		if calls == 1 {
			return h.takeover, nil
		}
		if h.verifyErr != nil {
			return nil, h.verifyErr
		}
		remote := h.takeover.deployed
		if h.verifyHash != "" {
			remote = h.verifyHash
		}
		return &fakeSSHDeployer{remote: []byte(remote)}, nil
	}
}

func beginTestOnboarding(t *testing.T, h *fakeHost) (connector.OnboardingSession, *connector.BootstrapCredentials) {
	t.Helper()
	stubHostKeyProbe(t, testHostKey(t), nil)
	h.install(t)

	creds := &connector.BootstrapCredentials{Password: []byte("hunter2")}
	progress := make(chan connector.Progress, 16)
	session, err := (&Connector{}).BeginOnboarding(context.Background(), connector.ConnectionData{User: "root", Host: "host.example", Port: 22}, nil, creds, trustFirstContact{}, progress)
	if err != nil {
		t.Fatalf("BeginOnboarding: %v", err)
	}
	return session, creds
}

// trustFirstContact trusts and pins the host key on first contact.
type trustFirstContact struct{}

func (trustFirstContact) RequestText(fmt.Stringer) string                { return "" }
func (trustFirstContact) RequestChoice(fmt.Stringer, []fmt.Stringer) int { return hostKeyTrust }

func TestOnboardingSession(t *testing.T) {
	alice := testAuthorizedKeyLine(t, "alice")
	h := &fakeHost{original: alice + "\n"}
	session, creds := beginTestOnboarding(t, h)
	defer session.Close()

	if creds.Password != nil {
		t.Error("password must be dropped after BeginOnboarding")
	}
	existing := session.ExistingKeys()
	if len(existing) != 1 || existing[0].Comment != "alice" {
		t.Fatalf("ExistingKeys = %+v", existing)
	}

	progress := make(chan connector.Progress, 16)
	newSecret, newCache, err := session.Complete(context.Background(), existing, 1, progress)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}

	s := newSecret.(*secret)
	if s.PublicKey == "" || !strings.Contains(h.takeover.deployed, s.PublicKey) || !strings.Contains(h.takeover.deployed, "alice") {
		t.Fatalf("deployed file misses the new key or the imported key:\n%s", h.takeover.deployed)
	}
	if !h.takeover.closed {
		t.Error("takeover connection must be closed after Complete")
	}
	c := newCache.(*cache)
	if c.AuthorizedKeysHash != (&Connector{}).hashAuthorizedKeys(h.takeover.deployed) || c.KnownHost == "" {
		t.Fatalf("cache = %+v", c)
	}
	if c.LastSeen == nil || c.LastSeen.Addr != "host.example:22" || c.LastSeen.AuthKeyType != ssh.KeyAlgoED25519 {
		t.Fatalf("the cache must record the login with the new key, got %+v", c.LastSeen)
	}
	if _, _, err := session.Complete(context.Background(), existing, 1, progress); err == nil {
		t.Error("a completed session must not complete again")
	}
}

// Without a host test, the account's key line is the one known for the
// server's family.
func TestOnboarding_RestrictionFollowsTheServer(t *testing.T) {
	h := &fakeHost{original: ""}
	session, _ := beginTestOnboarding(t, h)
	defer session.Close()
	h.takeover.serverVersion = "SSH-2.0-dropbear_2025.89"

	newSecret, _, err := session.Complete(context.Background(), nil, 1, make(chan connector.Progress, 16))
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if got := newSecret.(*secret).Hardening; got != (hardening{profileSFTPServer, "/usr/lib/sftp-server"}) {
		t.Fatalf("restriction %+v", got)
	}
	if !strings.Contains(h.takeover.deployed, `command="/usr/lib/sftp-server",`) {
		t.Fatalf("deployed:\n%s", h.takeover.deployed)
	}
}

// A host test during onboarding decides the key type and the restriction,
// leaves the file as it was until Complete, and is kept in the cache.
func TestOnboarding_ProbeDecides(t *testing.T) {
	alice := testAuthorizedKeyLine(t, "alice")
	h := &fakeHost{original: alice + "\n"}
	session, _ := beginTestOnboarding(t, h)
	defer session.Close()
	h.takeover.serverVersion = "SSH-2.0-tinyssh_noversion"
	h.takeover.deployed = h.original
	host := &fakeProbeHost{main: h.takeover, rejectsOptions: true, refuses: []string{ssh.KeyAlgoED25519}}
	oldConnect, oldPause := probeConnect, probePause
	t.Cleanup(func() { probeConnect, probePause = oldConnect, oldPause })
	probeConnect, probePause = host.connect, 0

	prober, ok := session.(connector.ProbingSession)
	if !ok {
		t.Fatal("the SSH onboarding session must offer a host test")
	}
	requester := &fakeUserRequester{choice: 0}
	info, err := prober.Probe(context.Background(), requester, make(chan connector.Progress, 64))
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if len(requester.asked) != 1 || len(info) == 0 {
		t.Fatalf("asked %d times, info %v", len(requester.asked), info)
	}
	if h.takeover.deployed != h.original {
		t.Fatalf("the test must leave the file as it was:\n%s", h.takeover.deployed)
	}

	newSecret, newCache, err := session.Complete(context.Background(), session.ExistingKeys(), 1, make(chan connector.Progress, 16))
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	s := newSecret.(*secret)
	if s.Hardening.profile() != profilePlain || !strings.HasPrefix(s.PublicKey, ssh.KeyAlgoECDSA384+" ") {
		t.Fatalf("key %q restricted %+v, want the preferred type that logged in, on a plain line", s.PublicKey, s.Hardening)
	}
	if p := newCache.(*cache).LastSeen.Probe; p == nil || p.Restriction != profilePlain || p.Refused != "ed25519" {
		t.Fatalf("probe in the cache: %+v", p)
	}
}

// The target's server-sig-algs list decides the type of the new system key.
func TestOnboarding_KeyTypeFollowsTheServer(t *testing.T) {
	h := &fakeHost{original: "", sigAlgs: []string{ssh.KeyAlgoECDSA256, ssh.KeyAlgoRSASHA512}}
	session, _ := beginTestOnboarding(t, h)
	defer session.Close()

	newSecret, newCache, err := session.Complete(context.Background(), nil, 1, make(chan connector.Progress, 16))
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if algorithm, _, _ := strings.Cut(newSecret.(*secret).PublicKey, " "); algorithm != ssh.KeyAlgoECDSA256 {
		t.Fatalf("new key is %s, want the type the server names", algorithm)
	}
	if got := newCache.(*cache).LastSeen.AuthKeyType; got != ssh.KeyAlgoECDSA256 {
		t.Fatalf("last seen key type = %s", got)
	}
	if got := newCache.(*cache).LastSeen.SigAlgs; got != ssh.KeyAlgoECDSA256+","+ssh.KeyAlgoRSASHA512 {
		t.Fatalf("server-sig-algs recorded as %q", got)
	}
}

func TestChooseKeyType(t *testing.T) {
	const mldsa = ssh.KeyAlgoMLDSA44Ed25519
	for name, tc := range map[string]struct {
		algs              []string
		authenticatedWith string
		want              string
	}{
		"no list: the default":                       {nil, "", ssh.KeyAlgoED25519},
		"the first type Keymaster prefers":           {[]string{ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384}, "", ssh.KeyAlgoECDSA384},
		"RSA where the server names only that":       {[]string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoECDSA256 + "-not"}, "", ssh.KeyAlgoRSA},
		"post-quantum only after everything else":    {[]string{mldsa, ssh.KeyAlgoED25519}, "", ssh.KeyAlgoED25519},
		"post-quantum when it is all the server has": {[]string{mldsa}, "", mldsa},
		// RFC 8308 section 3.1: such lists may leave things out.
		"RSA signatures only settle nothing":   {[]string{ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSASHA512}, "", ssh.KeyAlgoED25519},
		"list without the login's type":        {[]string{mldsa}, ssh.KeyAlgoECDSA384, ssh.KeyAlgoED25519},
		"nothing Keymaster generates: default": {[]string{"sk-ssh-ed25519@openssh.com"}, "", ssh.KeyAlgoED25519},
	} {
		if got := chooseKeyType(tc.algs, tc.authenticatedWith).algorithm; got != tc.want {
			t.Errorf("%s: got %s, want %s", name, got, tc.want)
		}
	}
}

func TestOnboardingRestoresOriginalWhenNewKeyFails(t *testing.T) {
	original := testAuthorizedKeyLine(t, "alice") + "\n"
	for name, h := range map[string]*fakeHost{
		"login fails":     {original: original, verifyErr: errors.New("permission denied")},
		"content differs": {original: original, verifyHash: "something else"},
	} {
		t.Run(name, func(t *testing.T) {
			session, _ := beginTestOnboarding(t, h)
			defer session.Close()

			progress := make(chan connector.Progress, 16)
			if _, _, err := session.Complete(context.Background(), session.ExistingKeys(), 1, progress); err == nil {
				t.Fatal("expected Complete to fail")
			}
			if h.takeover.deployed != original {
				t.Fatalf("original file not restored, got %q", h.takeover.deployed)
			}
		})
	}
}

func TestNewBootstrapKey(t *testing.T) {
	privatePEM, line, err := (&Connector{}).NewBootstrapKey()
	if err != nil {
		t.Fatalf("NewBootstrapKey: %v", err)
	}
	signer, err := ssh.ParsePrivateKey(privatePEM)
	if err != nil {
		t.Fatalf("private key does not parse: %v", err)
	}
	pub := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
	if !strings.Contains(line, pub) || !strings.HasSuffix(line, "keymaster-bootstrap") {
		t.Fatalf("authorized line does not match the private key: %q", line)
	}
}

func TestBeginOnboarding_ChecksHostKeyKnownFromOtherAccounts(t *testing.T) {
	presented := testHostKey(t)
	for _, tc := range []struct {
		name     string
		known    ssh.PublicKey
		mismatch bool
	}{
		{name: "same key", known: presented},
		{name: "changed key", known: testHostKey(t), mismatch: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stubHostKeyProbe(t, presented, nil)
			(&fakeHost{hostKey: presented}).install(t)
			requester := &fakeUserRequester{choice: -1}
			known := []connector.Cache{&cache{}, &cache{KnownHost: marshalKnownHost(tc.known)}}

			progress := make(chan connector.Progress, 16)
			session, err := (&Connector{}).BeginOnboarding(context.Background(), connector.ConnectionData{User: "deploy", Host: "host.example", Port: 22}, known, &connector.BootstrapCredentials{Password: []byte("pw")}, requester, progress)

			if !tc.mismatch {
				if err != nil || len(requester.asked) != 0 {
					t.Fatalf("a host key known from another account needs no prompt: err=%v asked=%d", err, len(requester.asked))
				}
				session.Close()
				return
			}
			if err == nil {
				session.Close()
				t.Fatal("a declined changed host key must abort")
			}
			want := i18n.Text("connector.ssh.hostkey.mismatch.question", "host.example:22", ssh.FingerprintSHA256(presented)).String()
			if len(requester.asked) != 1 || requester.asked[0].question.String() != want {
				t.Fatalf("a changed host key must be asked as a mismatch, got %v", requester.asked)
			}
		})
	}
}

// After a test that saw nothing work, onboarding stops before it writes.
func TestOnboarding_ProbeFoundNothing(t *testing.T) {
	alice := testAuthorizedKeyLine(t, "alice")
	h := &fakeHost{original: alice + "\n"}
	session, _ := beginTestOnboarding(t, h)
	defer session.Close()
	h.takeover.deployed = h.original
	host := &fakeProbeHost{main: h.takeover, refusesAll: true}
	oldConnect, oldPause := probeConnect, probePause
	t.Cleanup(func() { probeConnect, probePause = oldConnect, oldPause })
	probeConnect, probePause = host.connect, 0

	if _, err := session.(connector.ProbingSession).Probe(context.Background(), &fakeUserRequester{choice: 0}, make(chan connector.Progress, 64)); err != nil {
		t.Fatalf("Probe: %v", err)
	}
	writes := h.takeover.writes
	_, _, err := session.Complete(context.Background(), session.ExistingKeys(), 1, make(chan connector.Progress, 16))
	var localized *i18n.LocalizedError
	if !errors.As(err, &localized) || localized.MessageID() != "errors.connector.probe_nothing_works" {
		t.Fatalf("Complete: %v", err)
	}
	if h.takeover.writes != writes || h.takeover.deployed != h.original {
		t.Fatal("nothing may be written")
	}
}

// followingDeployer fails once a context it follows has ended.
type followingDeployer struct {
	*fakeSSHDeployer
	ctx  context.Context
	gone bool
}

func (d *followingDeployer) Follow(ctx context.Context) {
	d.gone = d.gone || d.ctx != nil && d.ctx.Err() != nil
	d.ctx = ctx
}

func (d *followingDeployer) Outlast(context.Context) { d.Follow(context.Background()) }

func (d *followingDeployer) DeployAuthorizedKeys(content string) error {
	if d.Follow(d.ctx); d.gone {
		return context.Canceled
	}
	return d.fakeSSHDeployer.DeployAuthorizedKeys(content)
}

// cancelling cancels the operation in place of an answer.
type cancelling struct {
	trustFirstContact
	cancel context.CancelFunc
}

func (c cancelling) RequestChoice(fmt.Stringer, []fmt.Stringer) int { c.cancel(); return -1 }

func TestOnboarding_GoesOnAfterACancelledProbe(t *testing.T) {
	h := &fakeHost{original: testAuthorizedKeyLine(t, "alice") + "\n"}
	begun, _ := beginTestOnboarding(t, h)
	defer begun.Close()
	session := begun.(*onboardingSession)
	session.client = &followingDeployer{fakeSSHDeployer: h.takeover}

	ctx, cancel := context.WithCancel(t.Context())
	if _, err := session.Probe(ctx, cancelling{cancel: cancel}, make(chan connector.Progress, 64)); err == nil {
		t.Fatal("the test was cancelled")
	}
	if _, _, err := session.Complete(t.Context(), session.ExistingKeys(), 1, make(chan connector.Progress, 16)); err != nil {
		t.Errorf("finishing after a cancelled test: %v", err)
	}
}

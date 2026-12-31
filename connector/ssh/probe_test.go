// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/connector/ssh/transport"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/util/security"
	"golang.org/x/crypto/ssh"
)

// fakeProbeHost answers the test logins of a host test from what the main
// connection last wrote.
type fakeProbeHost struct {
	main *fakeSSHDeployer
	// refuses are key algorithms the host does not take; refusesAll takes
	// none.
	refuses    []string
	refusesAll bool
	// sftpCommands are the forced commands that give SFTP; internal-sftp only
	// on OpenSSH.
	sftpCommands []string
	// rejectsOptions refuses any line with options (TinySSH).
	rejectsOptions bool
	// lines are the lines the test logins used, in order.
	lines []string
	// drops are key algorithms the host hangs up on instead of refusing them,
	// as an old server may do with a type it does not know.
	drops []string
	// blockAfter blocks this address after so many test logins (fail2ban);
	// 0 never does. blocked is set once it does.
	blockAfter int
	blocked    bool
}

func (h *fakeProbeHost) connect(_ context.Context, _, _ string, _ ssh.PublicKey, signer ssh.Signer, _ string) (deployerClient, error) {
	key := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
	refused := errors.New("ssh: handshake failed: ssh: unable to authenticate")
	var line string
	for l := range strings.SplitSeq(h.main.deployed, "\n") {
		if strings.Contains(l, key) {
			line = l
		}
	}
	if h.blockAfter > 0 && len(h.lines) >= h.blockAfter {
		h.blocked = true
	}
	if h.blocked {
		return nil, errors.New("dial tcp: connection refused")
	}
	h.lines = append(h.lines, line)
	if slices.Contains(h.drops, signer.PublicKey().Type()) {
		return nil, errors.New("ssh: handshake failed: EOF")
	}
	if line == "" || h.refusesAll || slices.Contains(h.refuses, signer.PublicKey().Type()) {
		return nil, refused
	}
	options := strings.TrimSpace(line[:strings.Index(line, key)])
	if options != "" && h.rejectsOptions {
		return nil, refused
	}
	if _, rest, ok := strings.Cut(options, `command="`); ok {
		command, _, _ := strings.Cut(rest, `"`)
		if !slices.Contains(h.sftpCommands, command) {
			return &fakeSSHDeployer{readErr: errors.New("subsystem request failed")}, nil
		}
	}
	return &fakeSSHDeployer{remote: []byte(h.main.deployed)}, nil
}

// probeFixture is a managed account on a host reporting version and algs;
// authKeyType empty means the agent logged in.
func probeFixture(t *testing.T, keyLine hardening, version, authKeyType string, algs []string) (connector.DeployData, *fakeProbeHost) {
	t.Helper()
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(privateKey, "")
	if err != nil {
		t.Fatal(err)
	}
	privatePEM := string(pem.EncodeToMemory(block))
	publicKey, _, err := publicKeyFromPrivateKey(privatePEM, "")
	if err != nil {
		t.Fatal(err)
	}
	hostKey := testHostKey(t)
	stubHostKeyProbe(t, hostKey, nil)
	data := connector.DeployData{
		Records:         []connector.DeployRecord{{Algorithm: "ssh-ed25519", Data: "AAAAC3NzaC1lZDI1NTE5AAAAIexample", Comment: "alice"}},
		Secret:          &secret{PrivateKey: privatePEM, PublicKey: publicKey, Hardening: keyLine},
		SystemKeySerial: 3,
	}
	original := (&Connector{}).makeAuthorizedKeys(3, keyLine, publicKey, data.Records)
	data.Cache = &cache{AuthorizedKeysHash: (&Connector{}).hashAuthorizedKeys(original), KnownHost: marshalKnownHost(hostKey)}

	main := &fakeSSHDeployer{remote: []byte(original), deployed: original, serverVersion: version, authKeyType: authKeyType}
	host := &fakeProbeHost{main: main}
	oldDeployer, oldConnect, oldPause, oldAnswers := newDeployer, probeConnect, probePause, probeAnswers
	t.Cleanup(func() {
		newDeployer, probeConnect, probePause, probeAnswers = oldDeployer, oldConnect, oldPause, oldAnswers
	})
	newDeployer = func(string, string, security.Secret, []byte, *transport.ConnectionConfig) (deployerClient, error) {
		return main, nil
	}
	probeConnect, probePause = host.connect, 0
	probeAnswers = func(string) bool { return !host.blocked }
	stubSigAlgs(t, algs, nil)
	return data, host
}

func probe(data connector.DeployData, requester connector.UserRequester) (connector.Cache, error) {
	target := connector.ConnectionData{User: "root", Host: "host.example", Port: 22}
	return (&Connector{}).ProbeHost(context.Background(), data, target, requester, make(chan connector.Progress, 64))
}

// checkRestored fails unless the host test left the file as it found it and
// the account as dirty or clean as before.
func checkRestored(t *testing.T, data connector.DeployData, host *fakeProbeHost, got connector.Cache) {
	t.Helper()
	if host.main.deployed != string(host.main.remote) {
		t.Fatalf("file not restored:\n%s", host.main.deployed)
	}
	if got.(*cache).AuthorizedKeysHash != data.Cache.(*cache).AuthorizedKeysHash {
		t.Fatal("the test changed the deployed hash")
	}
}

// Without a usable key type there is nothing to test restrictions with.
func TestPlanProbe_NoTypeNoRestrictions(t *testing.T) {
	plan := planProbe([]string{"ssh-dss"}, "", "SSH-2.0-OpenSSH_10.0", hardening{}, false)
	if plan.known != nil || len(plan.types) != 0 || len(plan.restrictions) != 0 || plan.logins() != 0 {
		t.Fatalf("plan %+v, %d logins; want nothing to test", plan, plan.logins())
	}
	if len(plan.notListed) != len(keyTypes) {
		t.Fatalf("not listed: %d types, want all %d", len(plan.notListed), len(keyTypes))
	}
}

func TestProbeHost(t *testing.T) {
	openSSHAlgs := []string{ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA256, ssh.KeyAlgoRSASHA512}
	dropbearAlgs := []string{ssh.KeyAlgoED25519, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
	for _, tc := range []struct {
		name           string
		keyLine        hardening
		version        string
		authKeyType    string
		algs           []string
		refuses        []string
		sftpCommands   []string
		rejectsOptions bool
		// asked is the number of logins the question names, logins the
		// number made.
		asked, logins int
		want          probeResult
	}{
		{
			// The system key proved its type and its line: only the other
			// listed types are tried.
			name: "OpenSSH with the default line", version: "SSH-2.0-OpenSSH_10.0", authKeyType: ssh.KeyAlgoED25519, algs: openSSHAlgs,
			refuses: []string{ssh.KeyAlgoECDSA384}, sftpCommands: []string{"internal-sftp"},
			asked: 3, logins: 3,
			want: probeResult{Accepted: "ed25519,ecdsa-p256,rsa", Refused: "ecdsa-p384", NotListed: "mldsa44-ed25519", Restriction: profileSFTP},
		},
		{
			// Dropbear's sftp-server path first; stronger lines than the
			// account's are tried until one works.
			name: "Dropbear with a plain line", keyLine: hardening{Profile: profilePlain}, version: "SSH-2.0-dropbear_2025.89", authKeyType: ssh.KeyAlgoED25519, algs: dropbearAlgs,
			sftpCommands: []string{"/usr/lib/sftp-server"},
			asked:        1 + 5, logins: 1 + 2,
			want: probeResult{Accepted: "ed25519,rsa", NotListed: "ecdsa-p384,ecdsa-p256,mldsa44-ed25519", Restriction: profileSFTPServer, SFTPServerPath: "/usr/lib/sftp-server"},
		},
		{
			// Unknown server, agent login, no list: everything is tried.
			name: "unknown server through the agent", version: "SSH-2.0-tinyssh_noversion", rejectsOptions: true,
			refuses: []string{ssh.KeyAlgoMLDSA44Ed25519},
			asked:   5 + 6, logins: 5 + 6,
			want: probeResult{Accepted: "ed25519,ecdsa-p384,ecdsa-p256,rsa", Refused: "mldsa44-ed25519", Restriction: profilePlain},
		},
		{
			// A family known to refuse options gets only the plain line, so
			// the test costs no failed logins for restrictions.
			name: "wolfSSH through the agent", version: "SSH-2.0-wolfSSHv1.4.12", rejectsOptions: true,
			refuses: []string{ssh.KeyAlgoMLDSA44Ed25519},
			asked:   5 + 1, logins: 5 + 1,
			want: probeResult{Accepted: "ed25519,ecdsa-p384,ecdsa-p256,rsa", Refused: "mldsa44-ed25519", Restriction: profilePlain},
		},
		{
			// A list that names only the system key's type leaves nothing to
			// try: no question, nothing written.
			name: "nothing to try", version: "SSH-2.0-OpenSSH_10.0", authKeyType: ssh.KeyAlgoED25519, algs: []string{ssh.KeyAlgoED25519},
			want: probeResult{Accepted: "ed25519", NotListed: "ecdsa-p384,ecdsa-p256,rsa,mldsa44-ed25519", Restriction: profileSFTP},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, host := probeFixture(t, tc.keyLine, tc.version, tc.authKeyType, tc.algs)
			host.refuses, host.sftpCommands, host.rejectsOptions = tc.refuses, tc.sftpCommands, tc.rejectsOptions
			requester := &fakeUserRequester{choice: 0}

			got, err := probe(data, requester)
			if err != nil {
				t.Fatalf("ProbeHost: %v", err)
			}
			if tc.asked == 0 {
				if len(requester.asked) != 0 || host.main.writes != 0 {
					t.Fatalf("asked %d times, %d writes, want neither", len(requester.asked), host.main.writes)
				}
			} else if len(requester.asked) != 1 || !strings.Contains(requester.asked[0].question.String(), " "+strconv.Itoa(tc.asked)+" ") {
				t.Fatalf("questions %v, want one naming %d logins", requester.asked, tc.asked)
			}
			if len(host.lines) != tc.logins {
				t.Fatalf("%d logins, want %d: %q", len(host.lines), tc.logins, host.lines)
			}
			for _, line := range host.lines {
				if !strings.HasSuffix(line, " "+probeKeyComment) {
					t.Fatalf("test login with a line that is not a test key: %q", line)
				}
			}
			checkRestored(t, data, host, got)
			result := got.(*cache).LastSeen.Probe
			tc.want.At = result.At
			if *result != tc.want {
				t.Fatalf("result %+v\nwant   %+v", *result, tc.want)
			}
			if !host.main.closed {
				t.Error("connection must be closed")
			}
		})
	}
}

func TestProbeHost_Refuses(t *testing.T) {
	expect := func(t *testing.T, err error, id string) {
		t.Helper()
		var localized *i18n.LocalizedError
		if !errors.As(err, &localized) || localized.MessageID() != id {
			t.Fatalf("error %v, want %s", err, id)
		}
	}
	algs := []string{ssh.KeyAlgoED25519, ssh.KeyAlgoRSASHA512}

	t.Run("without someone to ask", func(t *testing.T) {
		data, host := probeFixture(t, hardening{}, "SSH-2.0-OpenSSH_10.0", ssh.KeyAlgoED25519, algs)
		_, err := probe(data, nil)
		expect(t, err, "errors.connector.probe_unattended")
		if host.main.writes != 0 || len(host.lines) != 0 {
			t.Fatal("nothing may happen on the host")
		}
	})
	t.Run("when the user says no", func(t *testing.T) {
		data, host := probeFixture(t, hardening{}, "SSH-2.0-OpenSSH_10.0", ssh.KeyAlgoED25519, algs)
		_, err := probe(data, &fakeUserRequester{choice: -1})
		expect(t, err, "errors.connector.probe_cancelled")
		if host.main.writes != 0 || len(host.lines) != 0 {
			t.Fatal("nothing may happen on the host")
		}
	})
	t.Run("when the restore fails", func(t *testing.T) {
		data, host := probeFixture(t, hardening{}, "SSH-2.0-OpenSSH_10.0", ssh.KeyAlgoED25519, algs)
		host.main.failWrite = 2 // the test keys, then the restore
		_, err := probe(data, &fakeUserRequester{choice: 0})
		expect(t, err, "errors.connector.probe_restore")
	})
	t.Run("when writing the test keys fails", func(t *testing.T) {
		data, host := probeFixture(t, hardening{}, "SSH-2.0-OpenSSH_10.0", ssh.KeyAlgoED25519, algs)
		host.main.failWrite = 1
		_, err := probe(data, &fakeUserRequester{choice: 0})
		expect(t, err, "errors.connector.deploy_keys")
		if host.main.deployed != string(host.main.remote) || host.main.writes != 2 {
			t.Fatalf("the original must be written back: %d writes", host.main.writes)
		}
	})
	t.Run("when the host stops answering", func(t *testing.T) {
		data, host := probeFixture(t, hardening{}, "SSH-2.0-OpenSSH_10.0", ssh.KeyAlgoED25519, nil)
		host.blockAfter = 2
		_, err := probe(data, &fakeUserRequester{choice: 0})
		expect(t, err, "errors.connector.probe_unreachable")
		if host.main.deployed != string(host.main.remote) {
			t.Fatal("the original must be written back")
		}
	})
}

// A host that hangs up on a key type but still answers refused that type; the
// test goes on.
func TestProbeHost_HangUpIsARefusal(t *testing.T) {
	data, host := probeFixture(t, hardening{}, "SSH-2.0-OpenSSH_6.6", ssh.KeyAlgoED25519, nil)
	host.drops = []string{ssh.KeyAlgoMLDSA44Ed25519}
	tested, err := probe(data, &fakeUserRequester{choice: 0})
	if err != nil {
		t.Fatal(err)
	}
	result := tested.(*cache).LastSeen.Probe
	if !strings.Contains(result.Refused, "mldsa44-ed25519") || strings.Contains(result.Accepted, "mldsa44-ed25519") {
		t.Fatalf("result %+v", result)
	}
}

// A deploy keeps the result of the last test while the same server answers.
func TestProbeResult_IsKeptAndShown(t *testing.T) {
	data, host := probeFixture(t, hardening{Profile: profilePlain}, "SSH-2.0-dropbear_2025.89", ssh.KeyAlgoED25519, []string{ssh.KeyAlgoED25519, ssh.KeyAlgoRSASHA512})
	host.sftpCommands = []string{"/usr/lib/sftp-server"}
	tested, err := probe(data, &fakeUserRequester{choice: 0})
	if err != nil {
		t.Fatal(err)
	}

	raw, err := tested.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := (&Connector{}).ParseCache(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := *parsed.(*cache).LastSeen.Probe, *tested.(*cache).LastSeen.Probe; got != want {
		t.Fatalf("round trip: %+v, want %+v", got, want)
	}

	text := map[string]string{}
	for _, i := range parsed.(*cache).HostInfo(data.Secret) {
		text[i.Label.String()] = i.Value.String()
	}
	if text["Strongest key restriction that worked"] != "sftp-server /usr/lib/sftp-server" || !strings.Contains(text["Suggestion"], "host test found sftp-server /usr/lib/sftp-server") {
		t.Fatalf("host info %v", text)
	}

	stubVerifier(t, host.main, nil)
	data.Cache = parsed
	deployed, err := (&Connector{}).Deploy(context.Background(), data, connector.ConnectionData{User: "root", Host: "host.example", Port: 22}, nil, make(chan connector.Progress, 32))
	if err != nil {
		t.Fatal(err)
	}
	if deployed.(*cache).LastSeen.Probe == nil {
		t.Fatal("deploy dropped the test result")
	}
}

func TestParseCache_DropsWhatAProbeCannotHaveFound(t *testing.T) {
	c := &Connector{}
	parsed, err := c.ParseCache(`{"authorized_keys_hash":"","last_seen":{"at":"2026-12-13T16:02:11Z","addr":"h:22","probe":{"at":"2026-12-13T16:02:11Z","accepted":"ed25519,x\u001b[2J,dsa","restriction":"sftp-server","sftp_server_path":"no/abs"}}}`)
	if err != nil {
		t.Fatal(err)
	}
	p := parsed.(*cache).LastSeen.Probe
	if p == nil || p.Accepted != "ed25519" || p.Restriction != "" {
		t.Fatalf("probe = %+v", p)
	}
}

func TestLegacyPathProbePersistsConfirmationBeforeWriting(t *testing.T) {
	const path = "/home/.ssh/authorized_keys"
	for _, scenario := range []string{"restore fails", "cache save fails", "probe declined", "success"} {
		t.Run(scenario, func(t *testing.T) {
			data, host := probeFixture(t, hardening{}, "SSH-2.0-OpenSSH_10.0", ssh.KeyAlgoED25519,
				[]string{ssh.KeyAlgoED25519, ssh.KeyAlgoRSASHA512})
			data.AccountTags = []string{"authorized_keys_path:" + path}
			legacy := data.Cache.(*cache)
			original := string(host.main.remote)
			if scenario == "restore fails" {
				host.main.failWrite = 2
			}
			saveErr := errors.New("cache unavailable")
			var saved connector.Cache
			saves := 0
			data.SaveConfirmedCache = func(_ context.Context, confirmed connector.Cache) error {
				saves++
				if host.main.writes != 0 {
					t.Fatal("path must be saved before the first probe write")
				}
				if scenario == "cache save fails" {
					return saveErr
				}
				saved = confirmed
				return nil
			}
			requester := &fakeUserRequester{choice: 0}
			if scenario == "probe declined" {
				requester.choice = -1
			}
			result, err := probe(data, requester)
			if scenario == "cache save fails" || scenario == "probe declined" {
				if err == nil || result != nil || host.main.writes != 0 || len(host.lines) != 0 {
					t.Fatalf("probe = %v, writes = %d; want failure before any write or login", err, host.main.writes)
				}
				if scenario == "cache save fails" && (!errors.Is(err, saveErr) || saves != 1) ||
					scenario == "probe declined" && saves != 0 {
					t.Fatalf("unexpected probe error %v or save count %d", err, saves)
				}
				return
			}
			confirmed, ok := saved.(*cache)
			if saves != 1 || !ok || confirmed.ManagedKeysPath == nil || *confirmed.ManagedKeysPath != path ||
				confirmed.AuthorizedKeysHash != legacy.AuthorizedKeysHash || legacy.ManagedKeysPath != nil {
				t.Fatalf("expected a copy of the old cache with its confirmed path, got %+v", saved)
			}
			if scenario == "success" {
				if err != nil || result == nil || result.(*cache).ManagedKeysPath == nil ||
					*result.(*cache).ManagedKeysPath != path || host.main.deployed != original {
					t.Fatalf("successful probe must restore the file and return the confirmed path: %v", err)
				}
				return
			}

			var localized *i18n.LocalizedError
			if !errors.As(err, &localized) || localized.MessageID() != "errors.connector.probe_restore" ||
				!strings.Contains(host.main.deployed, probeKeyComment) {
				t.Fatalf("wanted failed restore with temporary keys left in the file, got %v", err)
			}
			host.main.remote = []byte(host.main.deployed)
			data.Cache = confirmed
			target := connector.ConnectionData{User: "root", Host: "host.example", Port: 22}
			if _, err := (&Connector{}).Deploy(t.Context(), data, target, nil, make(chan connector.Progress, 16)); err != nil {
				t.Fatalf("redeploy after failed probe restore: %v", err)
			}
			if strings.Contains(host.main.deployed, probeKeyComment) || saves != 1 {
				t.Fatal("redeploy must remove probe keys without re-saving the confirmed path")
			}
		})
	}
}

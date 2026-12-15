// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/kittest"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
)

// fake logs the calls that change something.
type fake struct {
	mu         sync.Mutex
	accounts   []client.Account
	keys       []client.PublicKey
	rules      []client.Rule
	inspection client.HostInspection
	failOp     error
	// failFor fails decommissioning these accounts
	failFor map[client.AccountId]bool
	// failInspect fails that many inspections first
	failInspect int
	// holdOnboard blocks onboarding until it is closed
	holdOnboard chan struct{}
	log         []string
	copied      string
	// secret is what the last UpdateAccount stored
	secret map[string]string
	// hostInfo is what AccountHostInfo returns
	hostInfo []client.HostInfo
}

func TestListRulesError(t *testing.T) {
	want := errors.New("list rules failed")
	base := (&fake{}).client()
	cl := mock.NewClient(mock.WitchBaseClient(base), mock.WitchOverwrites(mock.ClientOverwrites{
		ListRules: func(context.Context, bool) ([]client.Rule, error) { return nil, want },
	}))
	if _, err := (&store{cl: cl}).list(context.Background()); !errors.Is(err, want) {
		t.Fatalf("list error = %v, want %v", err, want)
	}
}

func (f *fake) record(format string, args ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log = append(f.log, fmt.Sprintf(format, args...))
}

func (f *fake) calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.log)
}

func (f *fake) client() client.Client {
	var cl client.Client
	cl = mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
		WithTransaction:   func(ctx context.Context, fn func(context.Context, client.Client) error) error { return fn(ctx, cl) },
		ListAccounts:      func(context.Context) ([]client.Account, error) { return f.accounts, nil },
		ListAccountsDirty: func(context.Context) ([]client.Account, error) { return nil, nil },
		ListPublicKeys:    func(context.Context) ([]client.PublicKey, error) { return f.keys, nil },
		ListConnectorKeys: func(context.Context) ([]string, error) { return []string{"ssh"}, nil },
		ConnectorSecretFields: func(string) ([]client.SecretField, error) {
			return []client.SecretField{
				{Key: "private_key", Label: i18n.Text("connector.ssh.secret.private_key"), Value: "", Multiline: true},
				{Key: "key_line", Label: i18n.Text("connector.ssh.secret.key_line"), Value: "sftp", Choices: []client.SecretChoice{
					{Value: "sftp", Label: i18n.Text("connector.ssh.hardening.sftp")},
					{Value: "plain", Label: i18n.Text("connector.ssh.hardening.plain")},
				}},
			}, nil
		},
		ListTags:        func(context.Context) ([]client.Tag, error) { return nil, nil },
		ListRules:       func(context.Context, bool) ([]client.Rule, error) { return f.rules, nil },
		ListAccountKeys: func(context.Context, client.AccountId, bool) ([]client.PublicKey, error) { return nil, nil },
		AccountHostInfo: func(context.Context, client.AccountId) ([]client.HostInfo, error) { return f.hostInfo, nil },
		ProbeAccount: func(_ context.Context, ur client.UserRequester, _ chan<- client.ProgressAccount, id client.AccountId) ([]client.HostInfo, error) {
			f.record("probe %d", id)
			if ur.RequestChoice(i18n.RawText("Fail2ban may block you."), []fmt.Stringer{i18n.RawText("Run the test")}) != 0 {
				return nil, errors.New("cancelled")
			}
			return f.hostInfo, nil
		},
		UpdateAccount: func(_ context.Context, id client.AccountId, user, host string, port int, description, connector string, secret map[string]string) (client.Account, error) {
			f.record("update %s@%s:%d %s", user, host, port, connector)
			f.secret = secret
			return client.Account{Id: id, Username: user, Host: host, Port: port, Connector: connector, IsActive: true}, nil
		},
		SetAccountTags: func(_ context.Context, _ client.AccountId, tags []string) error {
			f.record("tags %s", strings.Join(tags, ","))
			return nil
		},
		DecommissionAccount: func(_ context.Context, _ client.UserRequester, _ chan<- client.DecommissionProgressAccount, id client.AccountId, _ bool) error {
			f.record("decommission")
			if f.failFor[id] {
				return errors.New("host unreachable")
			}
			return f.failOp
		},
		SetAccountActive: func(_ context.Context, id client.AccountId, active bool) (client.Account, error) {
			f.record("active %d %v", id, active)
			return client.Account{Id: id, IsActive: active}, nil
		},
		RotateAccountKey: func(_ context.Context, _ client.UserRequester, _ chan<- client.ProgressAccount, id client.AccountId, keyType string) error {
			f.record("rotate %d %q", id, keyType)
			return nil
		},
		DeleteAccounts: func(_ context.Context, ids ...client.AccountId) error {
			f.record("delete %v", ids)
			return nil
		},
		InspectHost: func(_ context.Context, _ client.UserRequester, _ chan<- client.ProgressAccount, _, host string, port int, user string, cred *client.BootstrapCredentials) (client.HostInspection, error) {
			if len(cred.PrivateKey) > 0 {
				f.record("inspect %s@%s:%d key=%s", user, host, port, cred.PrivateKey)
			} else {
				f.record("inspect %s@%s:%d agent=%v", user, host, port, cred.UseAgent)
			}
			cred.Zero()
			if f.failInspect > 0 {
				f.failInspect--
				return client.HostInspection{}, errors.New("no route to host")
			}
			return f.inspection, nil
		},
		CreateAccount: func(_ context.Context, user, host string, port int, _, connector string, secret map[string]string) (client.Account, error) {
			f.record("create %s@%s:%d %s key=%s", user, host, port, connector, secret["private_key"])
			return client.Account{Id: 9, Username: user, Host: host, Port: port, Connector: connector}, nil
		},
		NewBootstrapKey: func(context.Context, string) (client.BootstrapKey, error) {
			f.record("bootstrap")
			return client.BootstrapKey{[]byte("THROWAWAY"), "ssh-ed25519 AAAAboot keymaster"}, nil
		},
		OnboardAccount: func(_ context.Context, _ chan<- client.ProgressAccount, _ client.OnboardingId, description string, _ []string, selected []int) (client.Account, error) {
			f.record("onboard %v", selected)
			if f.holdOnboard != nil {
				<-f.holdOnboard
			}
			a := client.Account{Id: 2, Username: "root", Host: "gamma", Port: 22}
			f.accounts = append(f.accounts, a)
			return a, nil
		},
		CancelOnboarding: func(id client.OnboardingId) { f.record("cancel onboarding %d", id) },
		ProbeOnboarding: func(_ context.Context, ur client.UserRequester, _ chan<- client.ProgressAccount, id client.OnboardingId) (client.OnboardingProbe, error) {
			f.record("probe onboarding %d", id)
			if ur.RequestChoice(i18n.RawText("Fail2ban may block you."), []fmt.Stringer{i18n.RawText("Run the test")}) != 0 {
				return client.OnboardingProbe{}, errors.New("cancelled")
			}
			return client.OnboardingProbe{Found: f.hostInfo, NewKey: []client.HostInfo{{Label: i18n.RawText("Restriction"), Value: i18n.RawText("plain")}}}, nil
		},
		// like the client: install, hand the key over, then deactivate or
		// remove the key again
		CreateAccountTransfer: func(_ context.Context, _ client.UserRequester, _ chan<- client.ProgressAccount, _ client.AccountId, _ time.Duration, w io.Writer) error {
			if _, err := io.WriteString(w, "PRIVATE-KEY"); err != nil {
				f.record("abort")
				return err
			}
			f.record("deactivate")
			return nil
		},
	}))
	return cl
}

func screen(h *kittest.Harness) string { return ansi.Strip(h.View()) }

func start(t *testing.T, f *fake) *kittest.Harness {
	t.Helper()
	i18n.SetLang("en")
	copy := func(s string) error { f.copied = s; return nil }
	h := kittest.New(t, layout.NewRouter(New(f.client(), copy)))
	h.Send(tea.WindowSizeMsg{Width: 140, Height: 45})
	h.Settle()
	return h
}

func oneAccount() *fake {
	return &fake{
		accounts: []client.Account{{Id: 1, Username: "root", Host: "alpha", Port: 22, Connector: "ssh", IsActive: true}},
		keys:     []client.PublicKey{{Id: 7, Algorithm: "ssh-ed25519", Comment: "me@host"}, {Id: 8, Comment: "ci"}},
		rules:    []client.Rule{{Id: 1, PublicKeyId: 8}, {Id: 2, PublicKeyId: 7, AccountId: 1}},
	}
}

func TestEditSavesAccountAndTags(t *testing.T) {
	f := oneAccount()
	h := start(t, f)
	if s := screen(h); !strings.Contains(s, "2/2") {
		t.Fatalf("list misses the rule count:\n%s", s)
	}
	h.Press("e")
	s := screen(h)
	if !strings.Contains(s, "ssh") || strings.Contains(s, "linked") {
		t.Fatalf("edit form misses the connector or still has a keys field:\n%s", s)
	}
	h.Press("ctrl+s")
	h.Settle()
	if got := f.calls(); !slices.Equal(got, []string{"update root@alpha:22 ssh", "tags "}) {
		t.Fatalf("calls %v", got)
	}
}

// The edit page shows what the connector knows about the host, read-only; the
// list flags a server that is not the usual one.
func TestEditShowsHostInfo(t *testing.T) {
	f := oneAccount()
	f.accounts[0].UnusualServer = "dropbear_2025.89"
	f.hostInfo = []client.HostInfo{{Label: i18n.RawText("SSH server"), Value: i18n.RawText("SSH-2.0-dropbear_2025.89")}}
	h := start(t, f)
	if s := screen(h); !strings.Contains(s, "dropbear_2025.89") {
		t.Fatalf("list does not flag the server:\n%s", s)
	}
	h.Press("e")
	if s := screen(h); !strings.Contains(s, "SSH server: SSH-2.0-dropbear_2025.89") {
		t.Fatalf("edit page misses the host info:\n%s", s)
	}
	h.Press("ctrl+s")
	h.Settle()
	if got := f.calls(); !slices.Equal(got, []string{"update root@alpha:22 ssh", "tags "}) {
		t.Fatalf("calls %v", got)
	}
}

// A secret field with choices is a select showing their labels; the chosen
// value is what the client gets.
func TestSecretChoiceIsASelect(t *testing.T) {
	f := oneAccount()
	h := start(t, f)
	h.Press("e")
	for range 4 { // username, host, port, description, connector
		h.Press("tab")
	}
	h.Press("enter") // pick the connector
	h.Press("enter") // ssh, then its secret
	h.Settle()
	if s := screen(h); !strings.Contains(s, "SFTP only, built into OpenSSH") {
		t.Fatalf("the restriction is not offered with its label:\n%s", s)
	}
	h.Press("tab")   // private key -> restriction
	h.Press("enter") // open the choices
	h.Press("down")
	h.Press("enter") // plain
	h.Press("ctrl+s")
	h.Press("ctrl+s")
	h.Settle()
	if f.secret["key_line"] != "plain" {
		t.Fatalf("stored secret %v, calls %v\n%s", f.secret, f.calls(), screen(h))
	}
}

func TestDecommissionOffersDeleteAnyway(t *testing.T) {
	f := oneAccount()
	f.failOp = errors.New("host unreachable")
	h := start(t, f)
	h.Press("delete")
	h.Press("right")
	h.Press("enter") // remove from host and delete
	h.Settle()
	if s := screen(h); !strings.Contains(s, "host unreachable") {
		t.Fatalf("failure not shown:\n%s", s)
	}
	h.Press("right")
	h.Press("enter") // delete anyway
	h.Settle()
	if got := f.calls(); !slices.Equal(got, []string{"decommission", "delete [1]"}) {
		t.Fatalf("calls %v", got)
	}
}

func TestOnboardWithAgent(t *testing.T) {
	f := oneAccount()
	f.inspection = client.HostInspection{Id: 3, Keys: []client.PublicKey{
		{Algorithm: "ssh-ed25519", Data: "AAAAkeepme01", Comment: "alice"},
		{Algorithm: "ssh-rsa", Data: "AAAAdropme02", Comment: "bob"},
	}}
	h := start(t, f)
	h.Press("a")
	h.Press("tab") // method → host
	h.Type("gamma")
	h.Press("ctrl+s")
	h.Settle()
	s := screen(h)
	if !strings.Contains(s, "…keepme01 alice") || !strings.Contains(s, "…dropme02 bob") {
		t.Fatalf("review misses the found keys:\n%s", s)
	}
	h.Press("tab") // first key → second key
	h.Press("space")
	h.Press("ctrl+s")
	h.Settle()
	want := []string{"inspect root@gamma:22 agent=true", "onboard [0]"}
	if got := f.calls(); !slices.Equal(got, want) {
		t.Fatalf("calls %v, want %v", got, want)
	}
	if s := screen(h); !strings.Contains(s, "is now managed by Keymaster") {
		t.Fatalf("no success message:\n%s", s)
	}
}

// Once the host is written the client records the account even if the run is
// cancelled: that is a success, and the list shows the account.
func TestOnboardCancelledTooLateSucceeds(t *testing.T) {
	f := oneAccount()
	f.inspection = client.HostInspection{Id: 3}
	f.holdOnboard = make(chan struct{})
	h := start(t, f)
	h.Press("a")
	h.Press("tab")
	h.Type("gamma")
	h.Press("ctrl+s")
	h.Settle()
	h.Press("ctrl+s") // finish
	h.Press("esc")    // cancel while the client is past the point of no return
	close(f.holdOnboard)
	await(h, "is now managed by Keymaster")
	h.Press("enter") // close the message
	await(h, "gamma")
}

// A host that can be tested offers the test on the review page; the session
// stays open for finishing afterwards.
func TestOnboardOffersTheHostTest(t *testing.T) {
	f := oneAccount()
	f.inspection = client.HostInspection{Id: 3, CanProbe: true, NewKey: []client.HostInfo{{Label: i18n.RawText("Restriction"), Value: i18n.RawText("sftp")}}}
	f.hostInfo = []client.HostInfo{{Label: i18n.RawText("Strongest key restriction that worked"), Value: i18n.RawText("plain")}}
	h := start(t, f)
	h.Press("a")
	h.Press("tab")
	h.Type("gamma")
	h.Press("ctrl+s")
	await(h, "Test host")
	await(h, "Restriction: sftp")
	h.Press("tab") // back -> test host
	h.Press("enter")
	await(h, "Fail2ban may block you.")
	h.Press("enter")
	await(h, "Strongest key restriction that worked: plain")
	h.Press("enter") // close the result
	await(h, "Restriction: plain")
	h.Press("ctrl+s")
	await(h, "is now managed by Keymaster")
	if got := f.calls(); !slices.Equal(got, []string{"inspect root@gamma:22 agent=true", "probe onboarding 3", "onboard []"}) {
		t.Fatalf("calls %v", got)
	}
}

// A doubtful key starts unticked.
func TestOnboardLeavesDoubtfulKeysOut(t *testing.T) {
	f := oneAccount()
	f.inspection = client.HostInspection{Id: 3, Doubtful: []int{1}, Keys: []client.PublicKey{
		{Algorithm: "ssh-ed25519", Data: "AAAAkeepme01", Comment: "alice"},
		{Algorithm: "ssh-ed25519", Data: "AAAAmaybe02", Comment: "do not remove"},
	}}
	h := start(t, f)
	h.Press("a")
	h.Press("tab")
	h.Type("gamma")
	h.Press("ctrl+s")
	await(h, "[ ] ssh-ed25519 …Amaybe02 do not remove")
	h.Press("ctrl+s")
	await(h, "is now managed by Keymaster")
	if got := f.calls(); !slices.Equal(got, []string{"inspect root@gamma:22 agent=true", "onboard [0]"}) {
		t.Fatalf("calls %v", got)
	}
}

func TestOnboardBackCancelsSession(t *testing.T) {
	f := oneAccount()
	f.inspection = client.HostInspection{Id: 3}
	h := start(t, f)
	h.Press("a")
	h.Press("tab")
	h.Type("gamma")
	h.Press("ctrl+s")
	h.Settle()
	h.Press("esc") // back to the host step
	if got := f.calls(); !slices.Equal(got, []string{"inspect root@gamma:22 agent=true", "cancel onboarding 3"}) {
		t.Fatalf("calls %v", got)
	}
	if s := screen(h); !strings.Contains(s, "gamma") {
		t.Fatalf("host step lost its input:\n%s", s)
	}
}

// await settles until text is on screen; the transfer runs in the client's
// goroutine, saving syncs the file.
func await(h *kittest.Harness, text string) {
	h.T.Helper()
	h.Await(func() bool { return strings.Contains(screen(h), text) })
}

func startTransfer(t *testing.T, f *fake) *kittest.Harness {
	t.Helper()
	h := start(t, f)
	h.Press("m")
	h.Press("6") // transfer
	h.Press("right")
	h.Press("enter") // prepare transfer
	await(h, "deactivated only when")
	if s := screen(h); !strings.Contains(s, "PRIVATE-KEY") {
		t.Fatalf("key not offered:\n%s", s)
	}
	return h
}

func TestTransferDeactivatesOnlyAfterKeyTaken(t *testing.T) {
	f := oneAccount()
	h := startTransfer(t, f)
	h.Press("enter") // copy key
	await(h, "Private key copied")
	if f.copied != "PRIVATE-KEY" || len(f.calls()) != 0 {
		t.Fatalf("copied %q, calls %v", f.copied, f.calls())
	}
	press(h, "right", 2)
	h.Press("enter") // done
	await(h, "is deactivated")
	if got := f.calls(); !slices.Equal(got, []string{"deactivate"}) {
		t.Fatalf("calls %v", got)
	}
}

func TestTransferSavesKeyToFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transfer.key")
	f := oneAccount()
	h := startTransfer(t, f)
	h.Press("right")
	h.Press("enter") // save
	await(h, "New key file path")
	h.Type(path)
	h.Press("ctrl+s")
	await(h, "Private key saved to")
	if data, err := os.ReadFile(path); err != nil || string(data) != "PRIVATE-KEY" {
		t.Fatalf("saved %q, %v", data, err)
	}
	press(h, "right", 2)
	h.Press("enter") // done: saved, so no question
	await(h, "is deactivated")
	if got := f.calls(); !slices.Equal(got, []string{"deactivate"}) {
		t.Fatalf("calls %v", got)
	}
}

func TestTransferCancelKeepsAccountActive(t *testing.T) {
	f := oneAccount()
	h := startTransfer(t, f)
	press(h, "right", 2)
	h.Press("enter") // done without the key
	await(h, "neither copied nor saved")
	h.Press("enter") // back
	await(h, "deactivated only when")
	h.Press("esc") // cancel the transfer
	await(h, "account stays active")
	if got := f.calls(); !slices.Equal(got, []string{"abort"}) {
		t.Fatalf("calls %v", got)
	}
}

func TestManualOnboardingKeepsBootstrapKeyForRetries(t *testing.T) {
	f := oneAccount()
	f.failInspect = 1
	f.inspection = client.HostInspection{Id: 3}
	h := start(t, f)
	h.Press("a")
	press(h, "down", 3) // manual
	h.Press("tab")
	h.Type("gamma")
	for range 2 {
		h.Press("ctrl+s")
		if s := screen(h); !strings.Contains(s, "AAAAboot") {
			t.Fatalf("instructions miss the key:\n%s", s)
		}
		h.Press("right")
		h.Press("enter") // connect
		h.Settle()
		if s := screen(h); strings.Contains(s, "no route to host") {
			h.Press("enter") // close the error
		}
	}
	want := []string{"bootstrap", "inspect root@gamma:22 key=THROWAWAY", "inspect root@gamma:22 key=THROWAWAY"}
	if got := f.calls(); !slices.Equal(got, want) {
		t.Fatalf("calls %v, want %v", got, want)
	}
}

func press(h *kittest.Harness, k string, n int) {
	for range n {
		h.Press(k)
	}
}

func TestAddLaterGeneratesLoginKey(t *testing.T) {
	f := oneAccount()
	h := start(t, f)
	h.Press("a")
	press(h, "down", 4) // later
	h.Press("tab")
	h.Type("gamma")
	h.Press("ctrl+s")
	h.Settle()
	want := []string{"bootstrap", "create root@gamma:22 ssh key=THROWAWAY"}
	if got := f.calls(); !slices.Equal(got, want) {
		t.Fatalf("calls %v, want %v", got, want)
	}
	if s := screen(h); !strings.Contains(s, "ssh-ed25519 AAAAboot keymaster") || !strings.Contains(s, "dirty") {
		t.Fatalf("login line not shown:\n%s", s)
	}
	h.Press("right")
	h.Press("enter") // copy line
	if f.copied != "ssh-ed25519 AAAAboot keymaster" {
		t.Fatalf("copied %q", f.copied)
	}
}

func TestAddLaterWithOwnLoginKey(t *testing.T) {
	f := oneAccount()
	h := start(t, f)
	h.Press("a")
	press(h, "down", 4)
	h.Press("tab")
	h.Type("gamma")
	press(h, "tab", 5) // port, user, description, tags, login key
	h.Type("MY-PEM")
	h.Press("ctrl+s")
	h.Settle()
	if got := f.calls(); !slices.Equal(got, []string{"create root@gamma:22 ssh key=MY-PEM"}) {
		t.Fatalf("calls %v", got)
	}
	if s := screen(h); !strings.Contains(s, "stays dirty until the first deploy") || strings.Contains(s, "authorized_keys before") {
		t.Fatalf("wrong confirmation:\n%s", s)
	}
}

func TestNarrowListKeepsTheHost(t *testing.T) {
	f := &fake{accounts: []client.Account{
		{Id: 1, Username: "deployment-user", Host: "2001:db8:1234:5678::abcd", Port: 22, Connector: "ssh", IsActive: true,
			Description: "a rather long description of what this host does"},
		{Id: 2, Username: "root", Host: "192.168.100.200", Port: 2222, Connector: "ssh"},
	}}
	h := start(t, f)
	h.Send(tea.WindowSizeMsg{Width: 80, Height: 30})
	s := screen(h)
	for _, host := range []string{"2001:db8:1234:5678::abcd", "192.168.100.200"} {
		if !strings.Contains(s, host) {
			t.Errorf("host %s cut:\n%s", host, s)
		}
	}
	if strings.Contains(s, "what this host does") {
		t.Errorf("the description should give way:\n%s", s)
	}
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/layout"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/choice"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/message"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/popup/progress"
	"github.com/toeirei/keymaster/v2/ui/tui/run"
	"github.com/toeirei/keymaster/v2/ui/tui/tags"
)

// connectorKey is the only connector onboarding offers so far.
const connectorKey = "ssh"

// method is how Keymaster logs in once to take the host over.
type method string

const (
	methodAgent    method = "agent"
	methodPassword method = "password"
	methodKey      method = "key"
	methodManual   method = "manual"
	// methodLater adds the account without logging in; the first deploy
	// takes the host over
	methodLater method = "later"
)

type hostData struct {
	Method      method   `form:"method"`
	Host        string   `form:"host"`
	Port        int      `form:"port"`
	User        string   `form:"user"`
	Description string   `form:"description"`
	Tags        []string `form:"tags"`
	Password    string   `form:"password"`
	PrivateKey  string   `form:"private_key"`
	Passphrase  string   `form:"passphrase"`
	// LoginKey is the key Keymaster keeps for methodLater
	LoginKey        string `form:"login_key"`
	LoginPassphrase string `form:"login_passphrase"`
}

// credentials are what InspectHost logs in with; it wipes them.
func (d hostData) credentials() *client.BootstrapCredentials {
	switch d.Method {
	case methodPassword:
		return &client.BootstrapCredentials{Password: []byte(d.Password)}
	case methodKey:
		return &client.BootstrapCredentials{PrivateKey: []byte(d.PrivateKey), Passphrase: []byte(d.Passphrase)}
	}
	return &client.BootstrapCredentials{UseAgent: true}
}

func (d hostData) target() string { return client.Address(d.User, d.Host, d.Port) }

// onboarding adds an account in two steps: log in to the host, then pick
// which of the keys found there stay.
type onboarding struct {
	s    *store
	list *kit.Ctx
	// self opens the popups: the forms come and go with the steps
	self *kit.Ctx

	host       *form.Form[hostData]
	method     *form.Radio[method]
	password   *form.Text
	privateKey *form.TextArea
	passphrase *form.Text
	loginKey   *form.TextArea
	loginPass  *form.Text

	// the throwaway key of the manual method, kept for retries
	bootstrap *client.BootstrapKey
	// set while the inspected host waits for the review
	inspection  *client.HostInspection
	description string
	tags        []string
	review      *form.Form[map[string]any]
}

// [onboarding] implements [kit.Component]
var _ kit.Component = (*onboarding)(nil)

// [onboarding] implements [kit.Container]
var _ kit.Container = (*onboarding)(nil)

// [onboarding] implements [kit.Mounter]
var _ kit.Mounter = (*onboarding)(nil)

// [onboarding] implements [kit.Guarded]
var _ kit.Guarded = (*onboarding)(nil)

// [onboarding] implements [kit.Titled]
var _ kit.Titled = (*onboarding)(nil)

// [onboarding] implements [kit.Unmounter]
var _ kit.Unmounter = (*onboarding)(nil)

func (s *store) onboard(c *kit.Ctx) tea.Cmd {
	router, ok := kit.Nearest[*layout.Router](c)
	if !ok {
		return nil
	}
	router.Push(newOnboarding(s, c))
	return nil
}

func newOnboarding(s *store, list *kit.Ctx) *onboarding {
	p := &onboarding{s: s, list: list}
	methods := []method{methodAgent, methodPassword, methodKey, methodManual, methodLater}
	p.method = form.NewRadio("method", i18n.Text("onboarding.method_title"), methods, func(m method) string {
		return i18n.T("onboarding.method_" + string(m))
	}).Vertical()
	p.password = form.NewText("password", i18n.Text("onboarding.password_label")).Password()
	p.privateKey = form.NewTextArea("private_key", i18n.Text("onboarding.private_key_label")).Lines(3, 8)
	p.passphrase = form.NewText("passphrase", i18n.Text("onboarding.passphrase_label")).Password()
	p.loginKey = form.NewTextArea("login_key", i18n.Text("onboarding.login_key_label")).Lines(3, 8).
		Hint(i18n.Text("onboarding.later_hint"))
	p.loginPass = form.NewText("login_passphrase", i18n.Text("onboarding.login_passphrase_label")).Password()
	p.host = form.New[hostData](
		p.method,
		form.NewText("host", i18n.Text("account.form.host_label")).Placeholder(i18n.Text("account.form.host_placeholder")).Required(),
		form.NewNumber("port", i18n.Text("account.form.port_label")).Range(1, 65535).Required(),
		form.NewText("user", i18n.Text("account.form.username_label")).Required(),
		form.NewText("description", i18n.Text("account.form.description_label")).Placeholder(i18n.Text("account.form.description_placeholder")),
		tags.Field("tags", &s.meta),
		p.password,
		p.privateKey,
		p.passphrase,
		p.loginKey,
		p.loginPass,
		form.Row(
			form.NewButton(i18n.Text("crud.btn_cancel"), form.Do(form.Cancel), keys.Cancel()),
			form.NewButton(i18n.Text("onboarding.btn_next"), form.Do(form.Submit), keys.Save()),
		),
	).
		SetInitial(hostData{Method: methodAgent, Port: 22, User: "root"}).
		DiscardGuard(crud.DiscardGuard).
		OnChange(func(*kit.Ctx) tea.Cmd { p.showCredentials(); return nil }).
		OnReset(func(*kit.Ctx) tea.Cmd { p.showCredentials(); return nil }).
		OnCancel(func(*kit.Ctx) tea.Cmd { p.leave(); return nil }).
		OnSubmit(func(_ *kit.Ctx, d hostData, err error) tea.Cmd { return p.connect(d, err) })
	p.showCredentials()
	return p
}

// showCredentials shows the fields the chosen method needs.
func (p *onboarding) showCredentials() {
	m, _ := p.method.Value().(method)
	p.password.Hide(m != methodPassword)
	p.privateKey.Hide(m != methodKey)
	p.passphrase.Hide(m != methodKey)
	p.loginKey.Hide(m != methodLater)
	p.loginPass.Hide(m != methodLater)
}

func (p *onboarding) Title() string { return i18n.T("onboarding.title") }

func (p *onboarding) Mount(c *kit.Ctx) tea.Cmd { p.self = c; return nil }

func (p *onboarding) current() kit.Component {
	if p.review != nil {
		return p.review
	}
	return p.host
}

func (p *onboarding) Children() []kit.Component   { return []kit.Component{p.current()} }
func (p *onboarding) FocusedChild() kit.Component { return p.current() }

func (p *onboarding) Render(c *kit.Ctx, w, h int) string { return c.RenderAt(p.current(), 0, 0, w, h) }

// Unsaved covers both steps: leaving the review drops the inspected host.
func (p *onboarding) Unsaved() bool { return p.inspection != nil || p.host.Changed() }

// Unmount closes an inspected host that was not added and wipes the
// throwaway key.
func (p *onboarding) Unmount(*kit.Ctx) {
	p.dropInspection()
	if p.bootstrap != nil {
		clear(p.bootstrap.PrivateKey)
	}
}

func (p *onboarding) dropInspection() {
	if p.inspection != nil {
		p.s.cl.CancelOnboarding(p.inspection.Id)
	}
	p.inspection, p.review = nil, nil
}

func (p *onboarding) leave() {
	if router, ok := kit.Nearest[*layout.Router](p.self); ok && router.Top() == kit.Component(p) {
		router.Pop()
	}
}

func (p *onboarding) connect(d hostData, err error) tea.Cmd {
	c := p.self
	if err != nil {
		return nil
	}
	d.Host, d.User, d.Description = strings.TrimSpace(d.Host), strings.TrimSpace(d.User), strings.TrimSpace(d.Description)
	switch d.Method {
	case methodLater:
		p.addLater(d)
		return nil
	case methodManual:
	default:
		p.inspect(d, d.credentials())
		return nil
	}
	// one key per page: a retry, after the VPN is up, say, needs no new line
	// in authorized_keys
	if p.bootstrap == nil {
		bootstrap, err := p.s.cl.NewBootstrapKey(c.Context(), connectorKey)
		if err != nil {
			message.Open(c, message.Error, i18n.Text("onboarding.bootstrap_failed", err), nil)
			return nil
		}
		p.bootstrap = &bootstrap
	}
	// a second sshd (e.g. Gitea's) has an authorized_keys of its own
	server := d.Host
	if d.Port != 22 {
		server = net.JoinHostPort(d.Host, strconv.Itoa(d.Port))
	}
	choice.Open(c, i18n.Text("onboarding.manual_instructions", d.User, server, p.bootstrap.AuthorizedKey),
		keep(),
		choice.Choice{Label: i18n.Text("onboarding.btn_connect"), Do: func() tea.Cmd {
			// InspectHost wipes the credentials it gets
			p.inspect(d, &client.BootstrapCredentials{PrivateKey: slices.Clone(p.bootstrap.PrivateKey)})
			return nil
		}},
	)
	return nil
}

// inspect logs in and reads the keys already authorized on the host.
func (p *onboarding) inspect(d hostData, credentials *client.BootstrapCredentials) {
	c := p.self
	var inspection client.HostInspection
	op := func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount) (err error) {
		inspection, err = p.s.cl.InspectHost(ctx, ur, pc, connectorKey, d.Host, d.Port, d.User, credentials)
		return err
	}
	run.OpenSingle(c, i18n.Text("onboarding.inspecting", d.target()), d.target(), op, func(res run.Result) tea.Cmd {
		switch {
		case res.Cancelled:
		case res.Err != nil:
			message.Open(c, message.Error, i18n.Text("onboarding.inspect_failed", res.Err), nil)
		default:
			p.inspection, p.description, p.tags = &inspection, d.Description, d.Tags
			p.review = p.newReview(d.target())
		}
		return nil
	})
}

func reviewID(i int) string { return "k" + strconv.Itoa(i) }

// inspectedLabel shows a key found on the host by the end of its data.
func inspectedLabel(k client.PublicKey) string {
	tail := k.Data
	if len(tail) > 8 {
		tail = tail[len(tail)-8:]
	}
	return strings.TrimSpace(fmt.Sprintf("%s …%s %s", k.Algorithm, tail, k.Comment))
}

// newKeyText lists the key onboarding would write, kept current after a test.
type newKeyText struct{ in *client.HostInspection }

func (t newKeyText) String() string {
	lines := []string{i18n.T("onboarding.new_key")}
	for _, i := range t.in.NewKey {
		lines = append(lines, i18n.T("account.form.host_info_line", i.Label, i.Value))
	}
	return strings.Join(lines, "\n")
}

// newReview lets the user choose which keys found on the host stay: it is a
// takeover, so nobody should be locked out unintentionally.
func (p *onboarding) newReview(target string) *form.Form[map[string]any] {
	in := p.inspection
	intro := i18n.Text("onboarding.review_none")
	if len(in.Keys) > 0 {
		intro = i18n.Text("onboarding.review_keys")
	}
	parts := []form.Part{form.NewLabel(intro)}
	initial := map[string]any{}
	for i, k := range in.Keys {
		parts = append(parts, form.NewCheckbox(reviewID(i), i18n.RawText(inspectedLabel(k))))
		initial[reviewID(i)] = !slices.Contains(in.Doubtful, i)
	}
	if len(in.Skipped) > 0 {
		parts = append(parts, form.NewLabel(i18n.Text("onboarding.review_skipped", len(in.Skipped), strings.Join(in.Skipped, "\n"))))
	}
	if len(in.NewKey) > 0 {
		parts = append(parts, form.NewLabel(newKeyText{in}))
	}
	buttons := []form.Element{form.NewButton(i18n.Text("onboarding.btn_back"), form.Do(form.Cancel), keys.Cancel())}
	if in.CanProbe {
		parts = append(parts, form.NewLabel(i18n.Text("onboarding.probe_hint")))
		buttons = append(buttons, form.NewButton(i18n.Text("onboarding.btn_probe"), func(*kit.Ctx) tea.Cmd { p.probe(target); return nil }))
	}
	buttons = append(buttons, form.NewButton(i18n.Text("onboarding.btn_finish"), form.Do(form.Submit), keys.Save()))
	parts = append(parts, form.Row(buttons...))
	return form.New[map[string]any](parts...).
		SetInitial(initial).
		OnCancel(func(*kit.Ctx) tea.Cmd { p.dropInspection(); return nil }).
		OnSubmit(func(_ *kit.Ctx, data map[string]any, _ error) tea.Cmd {
			var selected []int
			for i := range in.Keys {
				if keep, _ := data[reviewID(i)].(bool); keep {
					selected = append(selected, i)
				}
			}
			p.finish(target, selected)
			return nil
		})
}

// probe tests the inspected host; finishing uses the result.
func (p *onboarding) probe(target string) {
	c := p.self
	id := p.inspection.Id
	var result client.OnboardingProbe
	op := func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount) error {
		var err error
		result, err = p.s.cl.ProbeOnboarding(ctx, ur, pc, id)
		return err
	}
	run.OpenSingle(c, i18n.Text("account.probe.running", target), target, op, func(res run.Result) tea.Cmd {
		switch {
		case res.Cancelled:
		case res.Err != nil:
			message.Open(c, message.Error, i18n.Text("onboarding.probe_failed", res.Err), nil)
		default:
			if p.inspection != nil && result.NewKey != nil {
				p.inspection.NewKey = result.NewKey
			}
			lines := []string{i18n.T("onboarding.probe_done"), ""}
			for _, i := range result.Found {
				lines = append(lines, i18n.T("account.form.host_info_line", i.Label, i.Value))
			}
			message.Open(c, message.Info, i18n.RawText(strings.Join(lines, "\n")), nil)
		}
		return nil
	})
}

// finish writes the managed authorized_keys and records the account. The
// session is closed either way.
func (p *onboarding) finish(target string, selected []int) {
	c := p.self
	id := p.inspection.Id
	var account client.Account
	op := func(ctx context.Context, _ client.UserRequester, pc chan<- client.ProgressAccount) (err error) {
		account, err = p.s.cl.OnboardAccount(ctx, pc, id, p.description, p.tags, selected)
		return err
	}
	run.OpenSingle(c, i18n.Text("onboarding.finishing"), target, op, func(res run.Result) tea.Cmd {
		p.inspection, p.review = nil, nil
		switch {
		case res.Cancelled:
			message.Open(c, message.Warning, i18n.Text("deploy.op_cancelled"), nil)
		case res.Err != nil:
			message.Open(c, message.Error, i18n.Text("onboarding.finish_failed", res.Err), nil)
		default:
			p.leave()
			message.Open(p.list, message.Success, i18n.Text("onboarding.done", account.String()), nil)
			return changed(p.list)
		}
		return nil
	})
}

// addLater records the account without logging in. It is dirty until the
// first deploy, which logs in with the login key; a generated one has to be
// added to the host first, so its line is shown.
func (p *onboarding) addLater(d hostData) {
	c := p.self
	secret := map[string]string{"private_key": d.LoginKey, "passphrase": d.LoginPassphrase}
	line := ""
	if strings.TrimSpace(d.LoginKey) == "" {
		generated, err := p.s.cl.NewBootstrapKey(c.Context(), connectorKey)
		if err != nil {
			message.Open(c, message.Error, i18n.Text("onboarding.bootstrap_failed", err), nil)
			return
		}
		secret["private_key"], line = string(generated.PrivateKey), generated.AuthorizedKey
		clear(generated.PrivateKey)
	}
	type added struct {
		account client.Account
		err     error
	}
	work := func(ctx context.Context, _ progress.Report) added {
		var a client.Account
		err := p.s.cl.WithTransaction(ctx, func(ctx context.Context, cl client.Client) error {
			var err error
			if a, err = cl.CreateAccount(ctx, d.User, d.Host, d.Port, d.Description, connectorKey, secret); err != nil || len(d.Tags) == 0 {
				return err
			}
			return cl.SetAccountTags(ctx, a.Id, d.Tags)
		})
		return added{a, err}
	}
	progress.New(progress.Spinner, i18n.Text("onboarding.adding"), work).Open(c, func(r added) tea.Cmd {
		if r.err != nil {
			message.Open(c, message.Error, i18n.Text("onboarding.finish_failed", r.err), nil)
			return nil
		}
		p.leave()
		if line == "" {
			message.Open(p.list, message.Success, i18n.Text("onboarding.added_later", r.account.String()), nil)
		} else {
			p.showLoginLine(r.account, d.target(), line)
		}
		return changed(p.list)
	})
}

// showLoginLine shows the line the host needs before the first deploy.
func (p *onboarding) showLoginLine(a client.Account, target, line string) {
	copyLine := func() tea.Cmd {
		if err := clipboard.WriteAll(line); err != nil {
			message.Open(p.list, message.Error, i18n.Text("onboarding.copy_failed", err), nil)
		} else {
			message.Open(p.list, message.Info, i18n.Text("onboarding.line_copied"), nil)
		}
		return nil
	}
	choices := []choice.Choice{{Label: i18n.Text("popup.ok"), Keys: []key.Binding{keys.Close()}}}
	if !clipboard.Unsupported {
		choices = append(choices, choice.Choice{Label: i18n.Text("onboarding.btn_copy_line"), Do: copyLine})
	}
	choice.Open(p.list, i18n.Text("onboarding.added_later_key", a.String(), target, line), choices...)
}

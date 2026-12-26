// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"
	"slices"
	"strconv"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/run"
)

// IDs of the onboarding dialog's controls.
const (
	AddID           = "accounts_add"
	MethodID        = "onboard_method"
	HostID          = "onboard_host"
	UserID          = "onboard_user"
	PasswordID      = "onboard_password"
	LoginKeyID      = "onboard_login_key"
	OnboardCancelID = "onboard_cancel"
	NextID          = "onboard_next"
	ConnectID       = "onboard_connect"
	BackID          = "onboard_back"
	ProbeHostID     = "onboard_probe"
	FinishID        = "onboard_finish"
	CopyLineID      = "onboard_copy_line"
	LineOKID        = "onboard_line_ok"
)

// KeepID is the ID of the checkbox keeping the i-th key found on the host.
func KeepID(i int) string { return "onboard_keep_" + strconv.Itoa(i) }

const (
	onboardWidth  = 640
	onboardChrome = 220
)

type step int

const (
	hostStep step = iota
	// manualStep shows the line to add to the host by hand
	manualStep
	reviewStep
)

// onboarding adds an account: log in to the host, then pick which of the
// keys found there stay. It is one dialog whose content follows the step;
// runs replace it for a while and reopen it.
type onboarding struct {
	p    *Page
	o    client.Onboarding
	host *form.Form
	step step

	// the throwaway key of the manual method, kept for retries
	bootstrap *client.BootstrapKey
	// set while the inspected host waits for the review
	inspection *client.HostInspection
	kept       []bool

	status, err string
	busy        bool
	// away is set while another dialog replaced this one
	away  bool
	focus kit.Focuser
}

func (p *Page) onboard(w *gg.Window, _ []record) { p.newOnboarding().show(w) }

func (p *Page) newOnboarding() *onboarding {
	ob := &onboarding{p: p, o: client.Onboarding{Method: client.OnboardAgent, Port: 22, User: "root"}}
	ob.host = ob.hostForm()
	return ob
}

func (ob *onboarding) hostForm() *form.Form {
	o := &ob.o
	methods := make([]form.Option, len(client.OnboardMethods))
	for i, m := range client.OnboardMethods {
		methods[i] = form.Option{Value: string(m), Label: i18n.T("onboarding.method_" + string(m))}
	}
	password := form.NewText(PasswordID, i18n.T("onboarding.password_label"), &o.Password).Masked().Required()
	privateKey := form.NewText("onboard_private_key", i18n.T("onboarding.private_key_label"), &o.PrivateKey).Multiline().Required()
	passphrase := form.NewText("onboard_passphrase", i18n.T("onboarding.passphrase_label"), &o.Passphrase).Masked()
	loginKey := form.NewText(LoginKeyID, i18n.T("onboarding.login_key_label"), &o.LoginKey).Multiline()
	loginPass := form.NewText("onboard_login_passphrase", i18n.T("onboarding.login_passphrase_label"), &o.LoginPassphrase).Masked()
	laterHint := form.Note(func() string { return i18n.T("onboarding.later_hint") })
	return form.New(
		form.NewSelect(MethodID, i18n.T("onboarding.method_title"), (*string)(&o.Method), func() []form.Option { return methods }),
		form.NewText(HostID, i18n.T("account.form.host_label"), &o.Host).Placeholder(i18n.T("account.form.host_placeholder")).Required(),
		form.Number("onboard_port", i18n.T("account.form.port_label"), &o.Port, 1, 65535).Required(),
		form.NewText(UserID, i18n.T("account.form.username_label"), &o.User).Required(),
		form.NewText("onboard_description", i18n.T("account.form.description_label"), &o.Description).
			Placeholder(i18n.T("account.form.description_placeholder")),
		form.NewChoices("onboard_tags", i18n.T("tags.form.label"), &o.Tags, ob.p.knownTags).Colors(ob.p.tags.Color).
			New(client.NormalizeTag).Placeholder(i18n.T("tags.form.placeholder")),
		form.Group(func() []form.Field {
			switch o.Method {
			case client.OnboardPassword:
				return []form.Field{password}
			case client.OnboardKey:
				return []form.Field{privateKey, passphrase}
			case client.OnboardLater:
				return []form.Field{loginKey, loginPass, laterHint}
			}
			return nil
		}),
	)
}

// show opens the dialog at the current step.
func (ob *onboarding) show(w *gg.Window) {
	ob.away, ob.busy = false, false
	ob.focus = kit.Focuser{}
	w.Dialog(gg.DialogCfg{
		DialogType: gg.DialogCustom,
		Title:      i18n.T("onboarding.title"),
		Width:      onboardWidth,
		CustomView: ob.view,
		OnCancelNo: func(*gg.Window) {
			if !ob.away {
				ob.end()
			}
		},
	})
}

// leave replaces the dialog with another one for a while.
func (ob *onboarding) leave() { ob.away = true }

// end closes an inspected host that was not added and wipes the throwaway
// key.
func (ob *onboarding) end() {
	ob.dropInspection()
	if ob.bootstrap != nil {
		clear(ob.bootstrap.PrivateKey)
		ob.bootstrap = nil
	}
}

func (ob *onboarding) dropInspection() {
	if ob.inspection != nil {
		ob.p.cl.CancelOnboarding(context.Background(), ob.inspection.Id)
	}
	ob.inspection, ob.kept = nil, nil
}

func (ob *onboarding) close(w *gg.Window) {
	ob.end()
	ob.leave()
	w.DialogDismiss()
}

func (ob *onboarding) view(w *gg.Window) gg.View {
	t := gg.CurrentTheme()
	var body []gg.View
	var buttons []gg.View
	switch ob.step {
	case manualStep:
		body, buttons = ob.manualView()
	case reviewStep:
		body, buttons = ob.reviewView()
	default:
		ob.focus.Focus(w, MethodID)
		body = []gg.View{ob.host.View(w)}
		buttons = []gg.View{
			kit.Button(OnboardCancelID, i18n.T("crud.btn_cancel"), ob.close),
			kit.PrimaryButton(NextID, i18n.T("onboarding.btn_next"), ob.next, kit.Disabled(ob.busy)),
		}
	}
	content := []gg.View{kit.Scroll(w, "onboard_scroll", onboardChrome, body...)}
	if ob.status != "" {
		content = append(content, kit.Wrapped(ob.status))
	}
	if ob.err != "" {
		content = append(content, kit.Styled(ob.err, t.TextStyleError))
	}
	content = append(content, kit.Buttons(buttons...))
	return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingMedium, Content: content})
}

func (ob *onboarding) next(w *gg.Window) {
	ob.err, ob.status = "", ""
	if !ob.host.Validate() {
		return
	}
	o := ob.o.Trimmed()
	switch o.Method {
	case client.OnboardLater:
		ob.addLater(w, o)
	case client.OnboardManual:
		ob.manual(w)
	default:
		ob.inspect(w, o, o.Credentials())
	}
}

// manual shows the line to add to the host; one key per dialog, so a
// retry, after the VPN is up, say, needs no new line in authorized_keys.
func (ob *onboarding) manual(w *gg.Window) {
	if ob.bootstrap != nil {
		ob.step = manualStep
		return
	}
	ob.busy = true
	kit.Load(w, func(ctx context.Context) (client.BootstrapKey, error) {
		return ob.p.cl.NewBootstrapKey(ctx, client.OnboardingConnector)
	}, func(_ *gg.Window, key client.BootstrapKey, err error) {
		ob.busy = false
		if err != nil {
			ob.err = i18n.T("onboarding.bootstrap_failed", err)
			return
		}
		ob.bootstrap, ob.step = &key, manualStep
	})
}

func (ob *onboarding) manualView() ([]gg.View, []gg.View) {
	o := ob.o.Trimmed()
	line := ob.bootstrap.AuthorizedKey
	// the line in the text is also in a field, to select it
	text := strings.TrimSpace(i18n.T("onboarding.manual_instructions", o.User, o.Server(), ""))
	body := []gg.View{kit.Wrapped(text), gg.Input(gg.InputCfg{ID: "onboard_line", Text: line, ReadOnly: true, Mode: gg.InputMultiline, Sizing: gg.FillFit})}
	buttons := []gg.View{
		kit.Button(BackID, i18n.T("onboarding.btn_back"), func(*gg.Window) { ob.step = hostStep }),
		kit.Button(CopyLineID, i18n.T("onboarding.btn_copy_line"), func(w *gg.Window) {
			w.SetClipboard(line)
			ob.status = i18n.T("onboarding.line_copied")
		}),
		kit.PrimaryButton(ConnectID, i18n.T("onboarding.btn_connect"), func(w *gg.Window) {
			// InspectHost wipes the credentials it gets
			ob.inspect(w, o, &client.BootstrapCredentials{PrivateKey: slices.Clone(ob.bootstrap.PrivateKey)})
		}),
	}
	return body, buttons
}

// inspect logs in and reads the keys already authorized on the host.
func (ob *onboarding) inspect(w *gg.Window, o client.Onboarding, credentials *client.BootstrapCredentials) {
	var inspection client.HostInspection
	op := func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount) (err error) {
		inspection, err = ob.p.cl.InspectHost(ctx, ur, pc, client.OnboardingConnector, o.Host, o.Port, o.User, credentials)
		return err
	}
	ob.leave()
	run.OpenSingle(w, i18n.T("onboarding.inspecting", o.Target()), o.Target(), op, func(w *gg.Window, res run.Result) {
		switch {
		case res.Cancelled:
		case res.Err != nil:
			ob.err = i18n.T("onboarding.inspect_failed", res.Err)
		default:
			ob.inspection, ob.kept, ob.step, ob.status = &inspection, inspection.KeptByDefault(), reviewStep, ""
		}
		ob.show(w)
	})
}

func (ob *onboarding) reviewView() ([]gg.View, []gg.View) {
	in := ob.inspection
	intro := i18n.T("onboarding.review_none")
	if len(in.Keys) > 0 {
		intro = i18n.T("onboarding.review_keys")
	}
	body := []gg.View{kit.Wrapped(intro)}
	for i, k := range in.Keys {
		body = append(body, gg.Checkbox(gg.ToggleCfg{
			ID:       KeepID(i),
			Label:    client.KeyLabel(k),
			Selected: ob.kept[i],
			OnClick:  func(ctx gg.EventCtx) { ob.kept[i] = !ob.kept[i]; ctx.Consume() },
		}))
	}
	if len(in.Skipped) > 0 {
		body = append(body, kit.Wrapped(i18n.T("onboarding.review_skipped", len(in.Skipped), strings.Join(in.Skipped, "\n"))))
	}
	if len(in.NewKey) > 0 {
		body = append(body, kit.Wrapped(strings.Join(append([]string{i18n.T("onboarding.new_key")}, client.HostInfoLines(in.NewKey)...), "\n")))
	}
	buttons := []gg.View{kit.Button(BackID, i18n.T("onboarding.btn_back"), func(*gg.Window) {
		ob.dropInspection()
		ob.step, ob.status, ob.err = hostStep, "", ""
	})}
	if in.CanProbe {
		body = append(body, kit.Muted(i18n.T("onboarding.probe_hint")))
		buttons = append(buttons, kit.Button(ProbeHostID, i18n.T("onboarding.btn_probe"), ob.probe))
	}
	buttons = append(buttons, kit.PrimaryButton(FinishID, i18n.T("onboarding.btn_finish"), ob.finish))
	return body, buttons
}

// probe tests the inspected host; finishing uses the result.
func (ob *onboarding) probe(w *gg.Window) {
	target := ob.o.Trimmed().Target()
	id := ob.inspection.Id
	var result client.OnboardingProbe
	op := func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount) (err error) {
		result, err = ob.p.cl.ProbeOnboarding(ctx, ur, pc, id)
		return err
	}
	ob.leave()
	run.OpenSingle(w, i18n.T("account.probe.running", target), target, op, func(w *gg.Window, res run.Result) {
		ob.status, ob.err = "", ""
		switch {
		case res.Cancelled:
		case res.Err != nil:
			ob.err = i18n.T("onboarding.probe_failed", res.Err)
		default:
			if ob.inspection != nil && result.NewKey != nil {
				ob.inspection.NewKey = result.NewKey
			}
			ob.status = strings.Join(append([]string{i18n.T("onboarding.probe_done")}, client.HostInfoLines(result.Found)...), "\n")
		}
		ob.show(w)
	})
}

// finish writes the managed authorized_keys and records the account. The
// session is closed either way.
func (ob *onboarding) finish(w *gg.Window) {
	o := ob.o.Trimmed()
	id := ob.inspection.Id
	var selected []int
	for i, keep := range ob.kept {
		if keep {
			selected = append(selected, i)
		}
	}
	var account client.Account
	op := func(ctx context.Context, _ client.UserRequester, pc chan<- client.ProgressAccount) (err error) {
		account, err = ob.p.cl.OnboardAccount(ctx, pc, id, o.Description, o.Tags, selected)
		return err
	}
	ob.leave()
	run.OpenSingle(w, i18n.T("onboarding.finishing"), o.Target(), op, func(w *gg.Window, res run.Result) {
		ob.inspection, ob.kept, ob.step, ob.status = nil, nil, hostStep, ""
		switch {
		case res.Cancelled:
			ob.err = i18n.T("deploy.op_cancelled")
		case res.Err != nil:
			ob.err = i18n.T("onboarding.finish_failed", res.Err)
		default:
			ob.end()
			ob.p.list.Reload(w)
			kit.Message(w, i18n.T("onboarding.title"), i18n.T("onboarding.done", account.String()))
			return
		}
		ob.show(w)
	})
}

// addLater records the account without logging in; a generated login key
// has to be added to the host first, so its line is shown.
func (ob *onboarding) addLater(w *gg.Window, o client.Onboarding) {
	type added struct {
		account client.Account
		line    string
	}
	ob.busy = true
	kit.Load(w, func(ctx context.Context) (added, error) {
		a, line, err := client.AddLater(ctx, ob.p.cl, o)
		return added{a, line}, err
	}, func(w *gg.Window, r added, err error) {
		ob.busy = false
		if err != nil {
			ob.err = i18n.T("onboarding.finish_failed", err)
			return
		}
		ob.close(w)
		ob.p.list.Reload(w)
		if r.line == "" {
			kit.Message(w, i18n.T("onboarding.title"), i18n.T("onboarding.added_later", r.account.String()))
			return
		}
		showLoginLine(w, r.account, o, r.line)
	})
}

// showLoginLine shows the line the host needs before the first deploy.
func showLoginLine(w *gg.Window, a client.Account, o client.Onboarding, line string) {
	text := strings.TrimSpace(i18n.T("onboarding.added_later_key", a.String(), o.User, ""))
	status := ""
	w.Dialog(gg.DialogCfg{
		DialogType: gg.DialogCustom,
		Title:      i18n.T("onboarding.title"),
		Width:      onboardWidth,
		FocusID:    LineOKID,
		CustomView: func(*gg.Window) gg.View {
			content := []gg.View{
				kit.Wrapped(text),
				gg.Input(gg.InputCfg{ID: "onboard_login_line", Text: line, ReadOnly: true, Mode: gg.InputMultiline, Sizing: gg.FillFit}),
			}
			if status != "" {
				content = append(content, kit.Muted(status))
			}
			content = append(content, kit.Buttons(
				kit.Button(CopyLineID, i18n.T("onboarding.btn_copy_line"), func(w *gg.Window) {
					w.SetClipboard(line)
					status = i18n.T("onboarding.line_copied")
				}),
				kit.PrimaryButton(LineOKID, i18n.T("popup.ok"), func(w *gg.Window) { w.DialogDismiss() }),
			))
			return gg.Column(gg.ContainerCfg{Sizing: gg.FillFit, Padding: gg.NoPadding, Spacing: gg.SpacingMedium, Content: content})
		},
	})
}

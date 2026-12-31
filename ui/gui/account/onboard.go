// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"context"
	"slices"
	"strconv"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
	"github.com/toeirei/keymaster/v2/ui/gui/run"
)

// IDs of the controls of the setup of a new host.
const (
	MethodID        = "onboard_method"
	HostID          = "onboard_host"
	UserID          = "onboard_user"
	PasswordID      = "onboard_password"
	LoginKeyID      = "onboard_login_key"
	OnboardCancelID = "onboard_cancel"
	CloseSetupID    = "onboard_close"
	PersonNextID    = "onboard_person_next"
	StartID         = "onboard_start"
	RestoreID       = "onboard_restore"
	MoreSetupID     = "onboard_more"
	LaterID         = "onboard_later"
	NextID          = "onboard_next"
	ConnectID       = "onboard_connect"
	BackID          = "onboard_back"
	RetryID         = "onboard_retry"
	StopID          = "onboard_stop"
	ProbeHostID     = "onboard_probe"
	SkippedID       = "onboard_skipped"
	FinishID        = "onboard_finish"
	AnotherID       = "onboard_another"
	CopyLineID      = "onboard_copy_line"
	LineOKID        = "onboard_line_ok"
)

// KeepID is the ID of the checkbox keeping the i-th key found on the host.
func KeepID(i int) string { return "onboard_keep_" + strconv.Itoa(i) }

type step int

const (
	// welcomeStep greets on a start without accounts
	welcomeStep step = iota + 1
	// personStep asks who uses Keymaster, once
	personStep
	hostStep
	// manualStep shows the line to add to the host by hand
	manualStep
	reviewStep
	failedStep
	doneStep
	// addedStep follows an account added without a login
	addedStep
)

// work is what runs for the setup.
type work int

const (
	idle work = iota
	inspecting
	probing
	writing
	adding
)

// patience is how long a run may take before the page says it is under way,
// so a quick one does not flash.
const patience = 400 * time.Millisecond

// failure is why a host could not be connected, and the way on.
type failure struct {
	title, text string
	// checks are questions to go through; detail is the error itself
	checks []string
	detail string
	retry  func(*gg.Window)
}

// onboarding adds an account: log in to the host, then pick which of the
// keys found there stay. It covers the window, one step at a time.
type onboarding struct {
	p *Page
	o client.Onboarding
	// the fields, in the parts the page lays out
	host, user, port, secret, more *form.Form
	step                           step
	// first is set when it opened as there are no accounts yet
	first bool
	// personal is set when the setup asks who uses Keymaster
	personal bool

	// the throwaway key of the manual method, kept for retries
	bootstrap *client.BootstrapKey
	// set while the inspected host waits for the review
	inspection *client.HostInspection
	kept       []bool

	status, err string
	failed      failure
	// running is the work under way; slow is set once it takes a while
	running work
	slow    bool
	stop    func()
	// dots are on their way to the host while connecting
	dots   stage.Rounds
	closed bool

	optional, skipped bool

	// the outcome: the account, its login line and how many keys it took
	account client.Account
	line    string
	taken   int

	focus kit.Focuser
	// back is where the focus was before the setup covered the window
	back string
}

func (p *Page) onboard(w *gg.Window) {
	p.welcomed = true
	p.newOnboarding().show(w)
}

func (p *Page) newOnboarding() *onboarding {
	ob := &onboarding{p: p, step: hostStep, o: client.Onboarding{Method: client.OnboardAgent, Port: 22, User: "root"}}
	ob.forms()
	return ob
}

func (ob *onboarding) forms() {
	o := &ob.o
	password := form.NewText(PasswordID, i18n.T("onboarding.password_label"), &o.Password).Masked().Required()
	loginWith := form.NewPrivateKey("onboard_private_key", i18n.T("onboarding.private_key_label"), &o.PrivateKey).Required()
	passphrase := form.NewText("onboard_passphrase", i18n.T("onboarding.passphrase_label"), &o.Passphrase).Masked()
	loginKey := form.NewPrivateKey(LoginKeyID, i18n.T("onboarding.login_key_label"), &o.LoginKey)
	loginPass := form.NewText("onboard_login_passphrase", i18n.T("onboarding.login_passphrase_label"), &o.LoginPassphrase).Masked()

	ob.host = form.New(form.NewText(HostID, i18n.T("account.form.host_label"), &o.Host).Placeholder(i18n.T("account.form.host_placeholder")).Required())
	ob.user = form.New(form.NewText(UserID, i18n.T("account.form.username_label"), &o.User).Required())
	ob.port = form.New(form.Number("onboard_port", i18n.T("account.form.port_label"), &o.Port, 1, 65535).Required())
	ob.secret = form.New(form.Group(func() []form.Field {
		switch o.Method {
		case client.OnboardPassword:
			return []form.Field{password}
		case client.OnboardKey:
			return []form.Field{loginWith, passphrase}
		}
		return nil
	}))
	ob.more = form.New(
		form.NewText("onboard_description", i18n.T("account.form.description_label"), &o.Description).
			Placeholder(i18n.T("account.form.description_placeholder")),
		form.NewChoices("onboard_tags", i18n.T("tags.form.label"), &o.Tags, ob.p.knownTags).Colors(ob.p.tags.Color).
			New(client.NormalizeTag).Placeholder(i18n.T("tags.form.placeholder")),
		form.Group(func() []form.Field {
			if o.Method == client.OnboardLater {
				return []form.Field{loginKey, loginPass}
			}
			return nil
		}),
	)
}

// valid checks every part, so all of them show what is wrong.
func (ob *onboarding) valid() bool {
	ok := true
	for _, f := range []*form.Form{ob.host, ob.user, ob.port, ob.secret, ob.more} {
		if f == ob.secret && ob.o.Method == client.OnboardLater {
			continue
		}
		if !f.Validate() {
			ok = false
			ob.optional = ob.optional || f == ob.more
		}
	}
	return ok
}

// show covers the window with the current step.
func (ob *onboarding) show(w *gg.Window) {
	ob.closed = false
	ob.back = w.FocusID()
	ob.optional = ob.o.Method == client.OnboardLater
	ob.enter(w, ob.step)
	kit.Cover(w, ob)
}

// enter shows step s, with the focus where one goes on.
func (ob *onboarding) enter(w *gg.Window, s step) {
	ob.step = s
	ob.focus = kit.Focuser{}
	w.InvalidateLayout()
}

// end closes an inspected host that was not added and wipes the throwaway
// key.
func (ob *onboarding) end() {
	ob.dropInspection()
	ob.wipe()
}

func (ob *onboarding) wipe() {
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

// close leaves the setup. A host being written has to be waited for, or
// cancelled first.
func (ob *onboarding) close(w *gg.Window) {
	if ob.running == writing || ob.running == adding || ob.closed {
		return
	}
	ob.closed = true
	// a test of the host under way still uses the session: it ends first
	if ob.running != idle && ob.stop != nil {
		ob.stop()
	}
	if ob.running != probing {
		ob.dropInspection()
	}
	ob.wipe()
	w.AnimationRemove(patienceAnim)
	w.AnimationRemove(connectAnim)
	kit.Uncover(w)
	w.SetFocus(ob.back)
}

const (
	patienceAnim = "onboard_patience"
	connectAnim  = "onboard_connecting"
)

// start runs op, which may ask the user; done follows on the frame thread.
func (ob *onboarding) start(w *gg.Window, what work, title string, op client.SingleOperation, done func(*gg.Window, run.Result)) {
	ob.running, ob.slow = what, false
	ob.patience(w)
	ob.stop = run.Background(w, title, client.AsOperation(op), []client.AccountId{0},
		func(*gg.Window, client.ProgressAccounts) {},
		func(w *gg.Window, res run.Result) {
			ob.finished(w)
			done(w, res)
		})
}

// patience notes that the work takes a while, unless it is done by then.
func (ob *onboarding) patience(w *gg.Window) {
	w.AnimationAdd(&gg.Animate{AnimID: patienceAnim, Delay: patience, Callback: func(_ *gg.Animate, w *gg.Window) {
		if ob.running == idle || ob.closed {
			return
		}
		ob.slow = true
		if ob.running == inspecting || ob.running == writing {
			ob.focus = kit.Focuser{}
			ob.animate(w)
		}
		w.InvalidateLayout()
	}})
}

// animate moves the picture while connecting.
func (ob *onboarding) animate(w *gg.Window) {
	const round = 1200 * time.Millisecond
	ob.dots.Start(w, connectAnim, round, 0, 0, func(*gg.Window) bool { return ob.running != idle && !ob.closed })
}

func (ob *onboarding) finished(w *gg.Window) {
	ob.running, ob.slow, ob.stop = idle, false, nil
	w.AnimationRemove(patienceAnim)
	w.AnimationRemove(connectAnim)
	w.InvalidateLayout()
}

// next goes on from the fields, by the chosen way to log in.
func (ob *onboarding) next(w *gg.Window) {
	ob.err, ob.status = "", ""
	if ob.running != idle || !ob.valid() {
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

// manual shows the line to add to the host; one key per setup, so a retry,
// after the VPN is up, say, needs no new line in authorized_keys.
func (ob *onboarding) manual(w *gg.Window) {
	if ob.bootstrap != nil {
		ob.enter(w, manualStep)
		return
	}
	ob.running = adding
	kit.Load(w, func(ctx context.Context) (client.BootstrapKey, error) {
		return ob.p.cl.NewBootstrapKey(ctx, client.OnboardingConnector)
	}, func(w *gg.Window, key client.BootstrapKey, err error) {
		ob.running = idle
		if ob.closed {
			clear(key.PrivateKey)
			return
		}
		if err != nil {
			ob.err = i18n.T("onboarding.bootstrap_failed", err)
			return
		}
		ob.bootstrap = &key
		ob.enter(w, manualStep)
	})
}

// connect logs in with the throwaway key, once its line is on the host.
func (ob *onboarding) connect(w *gg.Window) {
	if ob.running != idle || ob.bootstrap == nil {
		return
	}
	ob.err, ob.status = "", ""
	// InspectHost wipes the credentials it gets
	ob.inspect(w, ob.o.Trimmed(), &client.BootstrapCredentials{PrivateKey: slices.Clone(ob.bootstrap.PrivateKey)})
}

// inspect logs in and reads the keys already authorized on the host.
func (ob *onboarding) inspect(w *gg.Window, o client.Onboarding, credentials *client.BootstrapCredentials) {
	var inspection client.HostInspection
	op := func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount) (err error) {
		inspection, err = ob.p.cl.InspectHost(ctx, ur, pc, client.OnboardingConnector, o.Host, o.Port, o.User, credentials)
		return err
	}
	ob.start(w, inspecting, i18n.T("onboarding.inspecting", o.Target()), op, func(w *gg.Window, res run.Result) {
		switch {
		case ob.closed:
			if res.Err == nil && !res.Cancelled {
				ob.p.cl.CancelOnboarding(context.Background(), inspection.Id)
			}
		case res.Cancelled:
		case res.Err != nil:
			ob.fail(w, o, res.Err)
		default:
			ob.inspection, ob.kept, ob.status, ob.skipped = &inspection, inspection.KeptByDefault(), "", false
			ob.enter(w, reviewStep)
		}
	})
}

// retry connects once more with what was entered.
func (ob *onboarding) retry(w *gg.Window) {
	if ob.running != idle {
		return
	}
	if ob.o.Method == client.OnboardManual {
		ob.connect(w)
		return
	}
	o := ob.o.Trimmed()
	ob.inspect(w, o, o.Credentials())
}

// fail shows why the host could not be read and what to check.
func (ob *onboarding) fail(w *gg.Window, o client.Onboarding, err error) {
	f := failure{detail: i18n.T("onboarding.inspect_failed", err), retry: ob.retry}
	check := func(keys ...string) {
		for _, k := range keys {
			f.checks = append(f.checks, i18n.T("gui.onboarding.check_"+k))
		}
	}
	kind := client.FailureOf(err)
	f.title = i18n.T("gui.onboarding.fail_"+string(kind), o.Host)
	text := ""
	switch kind {
	case client.FailureName:
		text = i18n.T("gui.onboarding.fail_name_text")
		check("name", "network")
	case client.FailureTimeout:
		text = i18n.T("gui.onboarding.fail_timeout_text", o.Port)
		check("host", "port", "firewall")
	case client.FailureRoute:
		text = i18n.T("gui.onboarding.fail_route_text")
		check("host", "network")
	case client.FailureRefused:
		text = i18n.T("gui.onboarding.fail_refused_text", o.Port)
		check("server", "port", "firewall")
	case client.FailureLogin:
		text = i18n.T("gui.onboarding.fail_login_text")
		check("user")
		switch o.Method {
		case client.OnboardPassword:
			check("password")
		case client.OnboardKey:
			check("key")
		case client.OnboardManual:
			f.checks = append(f.checks, i18n.T("gui.onboarding.check_line", o.User))
		default:
			check("agent")
		}
	case client.FailureHostKey:
		text = i18n.T("gui.onboarding.fail_hostkey_text")
		check("fingerprint")
	default:
		text = i18n.T("gui.onboarding.fail_other_text")
	}
	// the setup only read the host
	f.text = text + " " + i18n.T("gui.onboarding.unchanged")
	ob.failed = f
	ob.enter(w, failedStep)
}

// back returns from the review to the fields.
func (ob *onboarding) toFields(w *gg.Window) {
	ob.dropInspection()
	ob.status, ob.err = "", ""
	ob.enter(w, hostStep)
}

// probe tests the inspected host; finishing uses the result.
func (ob *onboarding) probe(w *gg.Window) {
	if ob.running != idle || ob.inspection == nil {
		return
	}
	target := ob.o.Trimmed().Target()
	id := ob.inspection.Id
	var result client.OnboardingProbe
	op := func(ctx context.Context, ur client.UserRequester, pc chan<- client.ProgressAccount) (err error) {
		result, err = ob.p.cl.ProbeOnboarding(ctx, ur, pc, id)
		return err
	}
	ob.status, ob.err = "", ""
	ob.start(w, probing, i18n.T("account.probe.running", target), op, func(w *gg.Window, res run.Result) {
		switch {
		case ob.closed:
			ob.dropInspection()
		case res.Cancelled:
		case res.Err != nil:
			ob.err = i18n.T("onboarding.probe_failed", res.Err)
		default:
			if ob.inspection != nil && result.NewKey != nil {
				ob.inspection.NewKey = result.NewKey
			}
			ob.status = i18n.T("onboarding.probe_done")
			for _, line := range client.HostInfoLines(result.Found) {
				ob.status += "\n" + line
			}
		}
	})
}

// finish writes the managed authorized_keys and records the account. The
// session is closed either way.
func (ob *onboarding) finish(w *gg.Window) {
	if ob.running != idle || ob.inspection == nil {
		return
	}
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
	ob.status, ob.err = "", ""
	ob.start(w, writing, i18n.T("onboarding.finishing"), op, func(w *gg.Window, res run.Result) {
		ob.inspection, ob.kept, ob.status = nil, nil, ""
		switch {
		case res.Cancelled:
			ob.err = i18n.T("deploy.op_cancelled")
			ob.enter(w, hostStep)
		case res.Err != nil:
			// the host may have been written: claim nothing about it
			ob.failed = failure{title: i18n.T("gui.onboarding.fail_finish", o.Target()), detail: i18n.T("onboarding.finish_failed", res.Err), retry: ob.retry}
			ob.enter(w, failedStep)
		default:
			ob.end()
			ob.p.list.Reload(w)
			ob.account, ob.taken = account, len(selected)
			ob.enter(w, doneStep)
		}
	})
}

// addLater records the account without logging in; a generated login key
// has to be added to the host first, so its line is shown.
func (ob *onboarding) addLater(w *gg.Window, o client.Onboarding) {
	type added struct {
		account client.Account
		line    string
	}
	ob.running = adding
	ob.patience(w)
	kit.Load(w, func(ctx context.Context) (added, error) {
		a, line, err := client.AddLater(ctx, ob.p.cl, o)
		return added{a, line}, err
	}, func(w *gg.Window, r added, err error) {
		ob.finished(w)
		if err != nil {
			ob.err = i18n.T("onboarding.finish_failed", err)
			return
		}
		ob.end()
		ob.p.list.Reload(w)
		ob.account, ob.line, ob.status = r.account, r.line, ""
		ob.enter(w, addedStep)
	})
}

// copyLine puts line in the clipboard.
func (ob *onboarding) copyLine(line string) func(*gg.Window) {
	return func(w *gg.Window) {
		w.SetClipboard(line)
		ob.status = i18n.T("onboarding.line_copied")
	}
}

// restart sets up another host.
func (ob *onboarding) restart(w *gg.Window) {
	next := ob.p.newOnboarding()
	next.back = ob.back
	next.enter(w, hostStep)
	kit.Cover(w, next)
}

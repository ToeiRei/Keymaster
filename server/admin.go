// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect"
	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/api/rpc"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1/keymasterv1connect"
	"github.com/toeirei/keymaster/v2/i18n"
)

const (
	// adminLinkTTL is how long a login link works.
	adminLinkTTL = time.Minute
	// adminIdle and adminLife bound the login of a browser: since its last
	// call, and at all.
	adminIdle = 30 * time.Minute
	adminLife = 12 * time.Hour
	// maxActivity bounds one answer of ListActivity.
	maxActivity = 200
	// maxSearched bounds how many entries one answer looks through, and
	// maxTerms for how many words.
	maxSearched = 5000
	maxTerms    = 10

	adminCookie = "keymaster_admin"
	// adminRefresh is the header of calls a page makes by itself; they do not
	// keep the browser logged in.
	adminRefresh = "Keymaster-Refresh"
	// adminUser is who logged in with the password, for the audit log.
	adminUser = "admin"
	// adminReferer is what the admin UI is called there.
	adminReferer = "admin UI"
)

// Setting is an effective setting of the server, to be shown.
type Setting struct {
	Name   string
	Values []string
}

// Admin are the rules for the admin UI.
type Admin struct {
	Gate api.Gate
	// Files is the UI, with an index.html, and assets whose names change with
	// their content.
	Files fs.FS
	// TrustedNetworks and this machine are where browsers may be.
	TrustedNetworks []netip.Prefix
	// TrustedProxies are as in [Remote].
	TrustedProxies []netip.Prefix
	// URL is where browsers find it, see [api.AdminLink].
	URL string
	// Encrypted tells that browsers only come over HTTPS.
	Encrypted bool
	// PasskeyFile enables WebAuthn for an HTTPS admin URL.
	PasskeyFile string

	Version        string
	NoSecondFactor bool
	// NotEncrypted tells that the server for devices leaves it to a proxy.
	NotEncrypted bool
	// Name is what the server is called.
	Name     string
	Backups  Backups
	Database Database
	// Logs reads the log file, nil if there is none.
	Logs     func(LogQuery) (LogPage, error)
	Settings []Setting
}

// admin is the admin UI and its API.
type admin struct {
	Admin
	s     *Server
	since time.Time
	web   http.Handler
	// turn lets one password at a time be tried.
	turn chan struct{}

	mu sync.Mutex
	// wrong counts wrong passwords in a row.
	wrong    int
	links    map[string]adminLink
	sessions map[string]*adminSession
	// job is the running or the last one, nil before the first.
	job *job
	// passkeys is nil without them.
	passkeys *passkeyStore
}

type adminLink struct {
	actor   api.Actor
	expires time.Time
}

// adminSession is a browser that is logged in.
type adminSession struct {
	id     string
	number int64
	actor  api.Actor
	since  time.Time
	seen   time.Time // guarded by admin.mu
	// unlocked is until when it needs no password, guarded by admin.mu.
	unlocked time.Time
	// passkey is the credential it logged in with, if any, guarded by admin.mu.
	passkey []byte
	ctx     context.Context
	cancel  context.CancelFunc
}

// Admin is the handler for the admin UI. It serves browsers on this machine
// and in trusted networks, on a listener of its own.
func (s *Server) Admin(rules Admin) (http.Handler, error) {
	a := &admin{Admin: rules, s: s, since: time.Now(), turn: make(chan struct{}, 1), links: map[string]adminLink{}, sessions: map[string]*adminSession{}}
	files, err := adminFiles(rules.Files)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	path, calls := keymasterv1connect.NewAdminServiceHandler(&adminHandler{&handler{s}, a},
		connect.WithInterceptors(adminCalls{a}), connect.WithReadMaxBytes(1<<20))
	// other pages in the browser must not use its login
	mux.Handle(path, http.NewCrossOriginProtection().Handler(calls))
	var passkeys *passkeyStore
	if rules.PasskeyFile != "" {
		passkeys, err = openAdminPasskeys(a)
		if err != nil {
			return nil, err
		}
	}
	a.passkeys = passkeys
	passkeys.routes(mux)
	mux.Handle("/", files)
	a.handleBackups(mux)
	a.web = mux
	s.mu.Lock()
	defer s.mu.Unlock()
	s.admin = a
	return a, nil
}

// *[admin] implements [http.Handler]
var _ http.Handler = (*admin)(nil)

type adminAddressKey struct{}
type adminSessionKey struct{}

// ServeHTTP implements [http.Handler].
func (a *admin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cache-Control", "no-store")
	address, ok := a.allowed(r)
	if !ok {
		slog.WarnContext(r.Context(), "admin UI refused", "address", address)
		http.Error(w, "The admin UI is only for this machine and trusted networks (server.trusted_networks). The server sees you at "+address+".", http.StatusForbidden)
		return
	}
	a.web.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), adminAddressKey{}, address)))
}

// allowed tells whether the browser is where administration is allowed.
func (a *admin) allowed(r *http.Request) (address string, ok bool) {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return "?", false
	}
	// a proxy on this machine names whom it brings, so it is not this machine
	forwarded := slices.ContainsFunc([]string{"X-Forwarded-For", "Forwarded", "X-Real-Ip", "Via"}, func(name string) bool { return len(r.Header.Values(name)) > 0 })
	if ip := peer.Addr().Unmap(); ip.IsLoopback() && !forwarded {
		return ip.String(), true
	}
	ip, known := addressOf(r, a.TrustedProxies)
	return ip.String(), known && contains(a.TrustedNetworks, ip)
}

// --- Login ---

// link makes a code that lets a browser in as actor.
func (a *admin) link(actor api.Actor) (code string, expires time.Time) {
	now := time.Now()
	code, expires = rand.Text(), now.Add(adminLinkTTL)
	a.mu.Lock()
	defer a.mu.Unlock()
	for c, l := range a.links {
		if !now.Before(l.expires) {
			delete(a.links, c)
		}
	}
	a.links[code] = adminLink{actor, expires}
	return code, expires
}

// useLink returns who made the link; it works once.
func (a *admin) useLink(code string) (api.Actor, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	l, ok := a.links[code]
	delete(a.links, code)
	if !ok || !time.Now().Before(l.expires) {
		return api.Actor{}, api.ErrAdminLink
	}
	a.wrong = 0
	return l.actor, nil
}

// tryPassword slows down after wrong ones and stops after too many. pin is for
// a browser that is logged in: for it a PIN is as good as for a device.
func (a *admin) tryPassword(ctx context.Context, password string, pin bool, check func(context.Context, string) error) error {
	if !pin {
		if err := api.CheckAdminPassword(password); err != nil {
			return err
		}
	}
	select {
	case a.turn <- struct{}{}:
		defer func() { <-a.turn }()
	case <-ctx.Done():
		return ctx.Err()
	}
	a.mu.Lock()
	wrong := a.wrong
	a.mu.Unlock()
	if wrong >= api.MaxUnlockAttempts {
		return api.ErrAdminPaused
	}
	if wrong > 0 {
		select {
		case <-time.After(min(time.Second<<min(wrong-1, 10), maxUnlockPause)):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	err := check(ctx, password)
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case err == nil:
		a.wrong = 0
	case errors.Is(err, api.ErrPasswordWrong):
		a.wrong++
	}
	return err
}

func (h *adminHandler) Login(ctx context.Context, r *pb.AdminLoginRequest) (*pb.Empty, error) {
	a := h.a
	address, _ := ctx.Value(adminAddressKey{}).(string)
	actor := api.Actor{User: adminUser}
	var err error
	switch with := r.GetWith().(type) {
	case *pb.AdminLoginRequest_Code:
		if actor, err = a.useLink(with.Code); err == nil {
			actor = api.Actor{User: actor.User, Device: actor.Device, Host: address, Referer: adminReferer}
			err = a.Gate.AdminLoggedIn(api.WithActor(ctx, actor))
		}
	case *pb.AdminLoginRequest_Password:
		actor.Host, actor.Referer = address, adminReferer
		err = a.tryPassword(api.WithActor(ctx, actor), with.Password, false, func(ctx context.Context, password string) error {
			return a.Gate.CheckAdminPassword(ctx, password, false)
		})
	default:
		err = api.ErrAdminLogin
	}
	if err != nil {
		slog.WarnContext(ctx, "login to the admin UI refused", "address", address)
		return nil, err
	}
	id, err := a.open(actor)
	if err != nil {
		return nil, err
	}
	// the device may have been removed since it made the link
	if actor.Device != 0 {
		if err := h.s.dropRemoved(ctx); err != nil {
			a.end(id)
			return nil, err
		}
		if a.find(id, true) == nil {
			return nil, api.ErrAdminLink
		}
	}
	slog.InfoContext(ctx, "logged in to the admin UI", "address", address)
	a.setCookie(ctx, id, int(adminLife/time.Second))
	return &pb.Empty{}, nil
}

func (h *adminHandler) Logout(ctx context.Context, _ *pb.AdminLogoutRequest) (*pb.Empty, error) {
	h.a.end(adminSessionOf(ctx).id)
	h.a.setCookie(ctx, "", -1)
	return &pb.Empty{}, nil
}

func (a *admin) setCookie(ctx context.Context, value string, maxAge int) {
	if call, ok := connect.CallInfoForHandlerContext(ctx); ok {
		call.ResponseHeader().Add("Set-Cookie", a.cookie(value, maxAge).String())
	}
}

func (a *admin) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{Name: adminCookie, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: a.Encrypted, SameSite: http.SameSiteStrictMode}
}

// --- Sessions of browsers ---

func adminSessionOf(ctx context.Context) *adminSession {
	sess, _ := ctx.Value(adminSessionKey{}).(*adminSession)
	return sess
}

func (a *admin) open(actor api.Actor) (id string, err error) {
	a.s.mu.Lock()
	defer a.s.mu.Unlock()
	if a.s.closed {
		return "", rpc.ErrSessionUnknown
	}
	a.s.numbers++
	now := time.Now()
	ctx, cancel := context.WithCancel(context.Background())
	sess := &adminSession{id: rand.Text() + rand.Text(), number: a.s.numbers, actor: actor, since: now, seen: now, ctx: ctx, cancel: cancel}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.expire(now)
	a.sessions[sess.id] = sess
	return sess.id, nil
}

// expire forgets browsers that are gone; the caller holds mu.
func (a *admin) expire(now time.Time) {
	for _, sess := range a.sessions {
		if now.Sub(sess.seen) >= adminIdle || now.Sub(sess.since) >= adminLife {
			a.drop(sess)
		}
	}
}

// drop ends a session; the caller holds mu.
func (a *admin) drop(sess *adminSession) {
	delete(a.sessions, sess.id)
	sess.cancel()
}

func (a *admin) end(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if sess := a.sessions[id]; sess != nil {
		a.drop(sess)
	}
}

// find returns the session a browser names in its cookie; used tells that
// someone is at the browser.
func (a *admin) find(id string, used bool) *adminSession {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	a.expire(now)
	sess := a.sessions[id]
	if sess != nil && used {
		sess.seen = now
	}
	return sess
}

// dropDevices ends what the devices that are not allowed anymore opened. The
// call that removed them goes on.
func (a *admin) dropDevices(ctx context.Context, allowed map[api.DeviceId]bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for code, l := range a.links {
		if l.actor.Device != 0 && !allowed[l.actor.Device] {
			delete(a.links, code)
		}
	}
	if a.job != nil && a.job.actor.Device != 0 && !allowed[a.job.actor.Device] {
		a.job.cancel()
	}
	for _, sess := range a.sessions {
		if sess.actor.Device == 0 || allowed[sess.actor.Device] {
			continue
		}
		if sess == adminSessionOf(ctx) {
			delete(a.sessions, sess.id)
		} else {
			a.drop(sess)
		}
	}
}

// dropOthers ends all sessions but the calling one.
func (a *admin) dropOthers(ctx context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, sess := range a.sessions {
		if sess != adminSessionOf(ctx) {
			a.drop(sess)
		}
		sess.unlocked = time.Time{}
	}
}

// opened waits for the service.
func (a *admin) opened(ctx context.Context) error {
	select {
	case <-a.s.ready:
		return a.s.failed
	case <-ctx.Done():
		return ctx.Err()
	}
}

// enter is the context for a call of the browser its cookie names.
func (a *admin) enter(ctx context.Context, header http.Header) (call context.Context, leave func(), err error) {
	var sess *adminSession
	if cookies, err := http.ParseCookie(header.Get("Cookie")); err == nil {
		for _, c := range cookies {
			if c.Name == adminCookie {
				sess = a.find(c.Value, header.Get(adminRefresh) == "")
			}
		}
	}
	if sess == nil {
		return nil, nil, api.ErrAdminLogin
	}
	actor := sess.actor
	// it may have moved to another network
	actor.Host, _ = ctx.Value(adminAddressKey{}).(string)
	call, cancel := context.WithCancel(api.WithSession(api.WithActor(context.WithValue(ctx, adminSessionKey{}, sess), actor), sess.id))
	stop := context.AfterFunc(sess.ctx, cancel)
	return call, func() { stop(); cancel() }, nil
}

// openedWith notes the passkey a session was opened with.
func (a *admin) openedWith(id string, passkey []byte) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if sess := a.sessions[id]; sess != nil {
		sess.passkey = passkey
	}
}

// dropPasskey ends the sessions opened with a passkey, but not the calling one.
func (a *admin) dropPasskey(r *http.Request, passkey []byte) {
	own, _ := r.Cookie(adminCookie)
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, sess := range a.sessions {
		if bytes.Equal(sess.passkey, passkey) && (own == nil || sess.id != own.Value) {
			a.drop(sess)
		}
	}
}

// adminCalls is the interceptor that lets only logged in browsers through.
type adminCalls struct{ a *admin }

// adminCalls implements [connect.Interceptor]
var _ connect.Interceptor = adminCalls{}

func (i adminCalls) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, r connect.AnyRequest) (connect.AnyResponse, error) {
		if err := i.a.opened(ctx); err != nil {
			return nil, failure(err)
		}
		if r.Spec().Procedure != keymasterv1connect.AdminServiceLoginProcedure {
			call, leave, err := i.a.enter(ctx, r.Header())
			if err != nil {
				return nil, failure(err)
			}
			defer leave()
			ctx = call
		}
		res, err := next(ctx, r)
		return res, failure(err)
	}
}

// WrapStreamingHandler refuses streams: the admin UI has none.
func (adminCalls) WrapStreamingHandler(connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(context.Context, connect.StreamingHandlerConn) error { return failure(api.ErrAdminLogin) }
}

func (adminCalls) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

// --- Calls ---

// adminHandler takes what is the same for devices from handler.
type adminHandler struct {
	*handler
	a *admin
}

// *[adminHandler] implements [keymasterv1connect.AdminServiceHandler]
var _ keymasterv1connect.AdminServiceHandler = (*adminHandler)(nil)

func (h *adminHandler) GetStatus(ctx context.Context, _ *pb.GetStatusRequest) (*pb.ServerStatus, error) {
	fingerprint, err := h.s.service.ServerFingerprint(ctx)
	if err != nil {
		return nil, err
	}
	has, err := h.a.Gate.HasServerPassword(ctx)
	if err != nil {
		return nil, err
	}
	devices, err := h.s.service.ListDevices(ctx)
	if err != nil {
		return nil, err
	}
	devices = slices.DeleteFunc(devices, func(d api.Device) bool { return d.Removed })
	var schedule *pb.BackupSchedule
	if h.a.Backups.Schedule != nil {
		s := h.a.Backups.Schedule()
		schedule = &pb.BackupSchedule{Folder: s.Folder, Last: rpc.FromTime(s.Last), Next: rpc.FromTime(s.Next)}
	}
	return &pb.ServerStatus{Name: h.a.Name, Container: h.a.Database.Container, Backups: schedule, Version: h.a.Version, Since: rpc.FromTime(h.a.since), Fingerprint: fingerprint, PasswordSet: has,
		SecondFactor: !h.a.NoSecondFactor, User: adminSessionOf(ctx).actor.User, Devices: int64(len(devices)), Warnings: h.a.warnings(has, devices)}, nil
}

// warnings are what someone should look at, the most serious first.
func (a *admin) warnings(password bool, devices []api.Device) []*pb.Warning {
	var found []*pb.Warning
	if a.NoSecondFactor {
		found = append(found, &pb.Warning{Kind: pb.WarningKind_WARNING_KIND_NO_SECOND_FACTOR})
	} else if !password {
		found = append(found, &pb.Warning{Kind: pb.WarningKind_WARNING_KIND_NO_PASSWORD})
	}
	if a.NotEncrypted {
		found = append(found, &pb.Warning{Kind: pb.WarningKind_WARNING_KIND_NOT_ENCRYPTED})
	}
	for _, d := range devices {
		if d.Locked {
			found = append(found, &pb.Warning{Kind: pb.WarningKind_WARNING_KIND_DEVICE_LOCKED, Device: d.Name})
		}
	}
	if a.Backups.Schedule != nil && a.Backups.Schedule().Failed {
		found = append(found, &pb.Warning{Kind: pb.WarningKind_WARNING_KIND_BACKUP_FAILED})
	}
	return found
}

func (h *adminHandler) ListSettings(context.Context, *pb.ListSettingsRequest) (*pb.ListSettingsResponse, error) {
	return &pb.ListSettingsResponse{Settings: rpc.Each(h.a.Settings, func(s Setting) *pb.Setting {
		return &pb.Setting{Name: s.Name, Values: s.Values}
	})}, nil
}

func (h *adminHandler) ListActivity(ctx context.Context, r *pb.ListActivityRequest) (*pb.ListActivityResponse, error) {
	limit := int(r.GetLimit())
	if limit <= 0 || limit > maxActivity {
		limit = maxActivity
	}
	device := api.DeviceId(r.GetDevice())
	list := h.s.service.ListAuditLogs
	if device != 0 {
		list = func(ctx context.Context, after api.AuditLogId, limit int) ([]api.AuditLog, error) {
			return h.s.service.ListDeviceAuditLogs(ctx, device, after, limit)
		}
	}
	terms := newActivityTerms(r.GetTerms())
	batch := maxActivity
	if len(terms) == 0 && (device != 0 || r.GetAll()) {
		batch = limit + 1 // one more tells whether there is a rest
	}
	res := &pb.ListActivityResponse{}
	after := api.AuditLogId(r.GetAfter())
	for seen := 0; ; {
		page, err := list(ctx, after, batch)
		if err != nil {
			return nil, err
		}
		for _, l := range page {
			after = l.Id
			if device == 0 && !r.GetAll() && !strings.HasPrefix(l.Action, "device.") && !strings.HasPrefix(l.Action, "server.") {
				continue
			}
			if !matchesAll(terms, l) {
				continue
			}
			if len(res.Entries) == limit {
				res.Next = res.Entries[limit-1].Id
				return res, nil
			}
			res.Entries = append(res.Entries, rpc.FromAuditLog(l))
		}
		if len(page) < batch {
			return res, nil
		}
		// a rare word must not read a long log at once
		if seen += len(page); len(terms) > 0 && seen >= maxSearched {
			res.Next = int64(after)
			return res, nil
		}
	}
}

// activityTerm is a word to look for in the activity.
type activityTerm struct {
	text    string
	actions []string
}

func newActivityTerms(terms []*pb.ActivityTerm) []activityTerm {
	return rpc.Each(terms[:min(len(terms), maxTerms)], func(t *pb.ActivityTerm) activityTerm {
		return activityTerm{text: strings.ToLower(t.GetText()), actions: t.GetActions()}
	})
}

// matchesAll tells whether an entry has every term.
func matchesAll(terms []activityTerm, l api.AuditLog) bool {
	if len(terms) == 0 {
		return true
	}
	parts := []string{l.Action, l.Metadata.Hostuser + "@" + l.Metadata.Hostname}
	for _, d := range l.Details {
		parts = append(parts, d.Key+": "+d.Value)
	}
	for _, c := range l.Changes {
		parts = append(parts, c.Record.Name, c.Field)
		if !c.Secret {
			parts = append(parts, c.Before, c.After)
		}
	}
	// a line break is in no search, so that nothing matches across parts
	text := strings.ToLower(strings.Join(parts, "\n"))
	return !slices.ContainsFunc(terms, func(t activityTerm) bool {
		return !slices.Contains(t.actions, l.Action) && (t.text == "" || !strings.Contains(text, t.text))
	})
}

func (h *adminHandler) ListSessions(ctx context.Context, _ *pb.ListSessionsRequest) (*pb.ListSessionsResponse, error) {
	from := func(number int64, actor api.Actor, since time.Time) *pb.Session {
		return &pb.Session{Id: number, User: actor.User, Address: actor.Host, Referer: actor.Referer, Device: int64(actor.Device), Since: rpc.FromTime(since)}
	}
	res := &pb.ListSessionsResponse{}
	h.s.mu.Lock()
	for _, sess := range h.s.sessions {
		p := from(sess.number, sess.caller, sess.since)
		p.Referer = sess.referer
		sess.mu.Lock()
		p.Operations = int64(len(sess.operations))
		sess.mu.Unlock()
		res.Sessions = append(res.Sessions, p)
	}
	h.s.mu.Unlock()
	h.a.mu.Lock()
	h.a.expire(time.Now())
	for _, sess := range h.a.sessions {
		p := from(sess.number, sess.actor, sess.since)
		p.Admin, p.Own = true, sess == adminSessionOf(ctx)
		res.Sessions = append(res.Sessions, p)
	}
	h.a.mu.Unlock()
	slices.SortFunc(res.Sessions, func(a, b *pb.Session) int { return int(a.Id - b.Id) })
	return res, nil
}

func (h *adminHandler) EndSession(ctx context.Context, r *pb.EndSessionRequest) (*pb.Empty, error) {
	var found *session
	h.s.mu.Lock()
	for _, sess := range h.s.sessions {
		if sess.number == r.GetId() {
			found = sess
		}
	}
	h.s.mu.Unlock()
	if found != nil {
		found.end()
		slog.InfoContext(ctx, "session ended in the admin UI")
	}
	h.a.mu.Lock()
	defer h.a.mu.Unlock()
	for _, sess := range h.a.sessions {
		if sess.number == r.GetId() {
			h.a.drop(sess)
		}
	}
	return &pb.Empty{}, nil
}

func (h *adminHandler) ListLocks(context.Context, *pb.ListLocksRequest) (*pb.ListLocksResponse, error) {
	res := &pb.ListLocksResponse{}
	keeper, ok := h.s.service.(api.LockKeeper)
	if !ok {
		return res, nil
	}
	locks := keeper.Locks()
	h.s.mu.Lock()
	defer h.s.mu.Unlock()
	for _, l := range locks {
		what := l.Record.Label()
		if l.Operation != "" {
			what = i18n.Text(l.Operation)
		}
		p := &pb.Lock{Id: int64(l.Lease), What: rpc.FromText(what), Holder: l.Holder, Expires: rpc.FromTime(l.Expires)}
		if sess := h.s.sessions[l.Session]; sess != nil {
			p.Session = sess.number
		}
		res.Locks = append(res.Locks, p)
	}
	return res, nil
}

func (h *adminHandler) BreakLock(ctx context.Context, r *pb.BreakLockRequest) (*pb.Empty, error) {
	if keeper, ok := h.s.service.(api.LockKeeper); ok {
		keeper.BreakLease(api.LeaseId(r.GetId()))
		slog.InfoContext(ctx, "lock ended in the admin UI")
	}
	return &pb.Empty{}, nil
}

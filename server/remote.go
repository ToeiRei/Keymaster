// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package server

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/netip"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/api/rpc"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"golang.org/x/crypto/ssh"
	"google.golang.org/protobuf/types/known/durationpb"
)

const (
	// challengeTTL is how long a login may take; a FIDO key waits for a touch.
	challengeTTL = time.Minute
	// DefaultAskEvery is how long a device needs the password only once,
	// unless configured: a working day.
	DefaultAskEvery = 8 * time.Hour
	// proofTTL is how long the password counts for setting a new one: just
	// long enough to repeat the call that asked for it.
	proofTTL = time.Minute
	// maxUnlockPause bounds the wait after wrong passwords.
	maxUnlockPause = 30 * time.Second
	// readTimeout is how long a device may take to send a request.
	readTimeout = 60 * time.Second
	// dropTimeout bounds waiting for what a removed device still runs.
	dropTimeout = 10 * time.Second
)

// Remote are the rules for paired devices elsewhere.
type Remote struct {
	Gate api.Gate
	// NoSecondFactor lets every paired device make critical calls without the
	// password.
	NoSecondFactor bool
	// AskEvery is how long a device that gave the password does not need
	// it again; zero is [DefaultAskEvery].
	AskEvery time.Duration
	// TrustedNetworks do not need it either.
	TrustedNetworks []netip.Prefix
	// RotateAll names the devices that may rotate many keys with one call.
	RotateAll []string
	// TrustedProxies are believed when they name their caller in
	// X-Forwarded-For. Their own address is never trusted.
	TrustedProxies []netip.Prefix
}

// remote is the way in for devices.
type remote struct {
	Remote
	s        *Server
	identity ssh.Signer
	// secret makes challenges that only this server can have made.
	secret []byte

	mu sync.Mutex
	// used are the challenges of finished logins until they are too old.
	used map[string]time.Time
	// unlocks are the devices that tried a password.
	unlocks map[api.DeviceId]*unlocks
}

// unlocks lets a device try one password at a time.
type unlocks struct {
	turn  chan struct{}
	wrong int // in a row, guarded by turn
}

// Remote is the handler for a listener that others can reach: callers have
// to log in with a paired key, and critical calls need more, see [Critical].
func (s *Server) Remote(ctx context.Context, rules Remote) (http.Handler, error) {
	key, err := rules.Gate.ServerKey(ctx)
	if err != nil {
		return nil, err
	}
	identity, err := ssh.NewSignerFromSigner(key)
	if err != nil {
		return nil, err
	}
	return &remote{Remote: rules, s: s, identity: identity, secret: []byte(rand.Text()),
		used: map[string]time.Time{}, unlocks: map[api.DeviceId]*unlocks{}}, nil
}

// *[remote] implements [http.Handler]
var _ http.Handler = (*remote)(nil)

type remoteKey struct{}

// caller is who makes a request, as far as the network tells.
type caller struct {
	*remote
	address string
	trusted bool
}

// callerOf returns nil for callers that came through the local handler.
func callerOf(ctx context.Context) *caller {
	c, _ := ctx.Value(remoteKey{}).(*caller)
	return c
}

// ServeHTTP implements [http.Handler].
func (m *remote) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	response := http.NewResponseController(w)
	// an operation takes longer, and lifts it
	_ = response.SetReadDeadline(time.Now().Add(readTimeout))
	c := &caller{remote: m}
	address, direct := addressOf(r, m.TrustedProxies)
	if address.IsValid() {
		c.address = address.String()
		c.trusted = direct && contains(m.TrustedNetworks, address)
	}
	ctx := context.WithValue(r.Context(), remoteKey{}, c)
	ctx = context.WithValue(ctx, responseKey{}, response)
	m.s.handler.ServeHTTP(w, r.WithContext(ctx))
}

func contains(networks []netip.Prefix, a netip.Addr) bool {
	return slices.ContainsFunc(networks, func(p netip.Prefix) bool { return p.Contains(a) })
}

// addressOf finds the address of the caller, behind trusted proxies too;
// known is false if all there is is the address of a proxy.
func addressOf(r *http.Request, proxies []netip.Prefix) (_ netip.Addr, known bool) {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}, false
	}
	address := peer.Addr().Unmap().WithZone("")
	if !contains(proxies, address) {
		return address, true
	}
	// each proxy appends its caller; what is left of ours anyone can write
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for _, hop := range slices.Backward(hops) {
		hop = strings.TrimSpace(hop)
		next, err := netip.ParseAddr(strings.Trim(hop, "[]"))
		if err != nil {
			withPort, err := netip.ParseAddrPort(hop)
			if err != nil {
				return address, false
			}
			next = withPort.Addr()
		}
		address = next.Unmap().WithZone("")
		if !contains(proxies, address) {
			return address, true
		}
	}
	return address, false
}

// --- Login ---

func (m *remote) challenge(now time.Time) []byte {
	c := make([]byte, 24, 24+sha256.Size)
	_, _ = rand.Read(c[:16]) // never fails
	binary.BigEndian.PutUint64(c[16:], uint64(now.Unix()))
	return m.seal(c)
}

func (m *remote) seal(c []byte) []byte {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write(c)
	return mac.Sum(c)
}

// fresh tells whether this server made the challenge, and not long ago.
func (m *remote) fresh(challenge []byte, now time.Time) bool {
	if len(challenge) != 24+sha256.Size || !hmac.Equal(m.seal(slices.Clone(challenge[:24])), challenge) {
		return false
	}
	age := now.Unix() - int64(binary.BigEndian.Uint64(challenge[16:24]))
	return age >= 0 && age <= int64(challengeTTL/time.Second)
}

// use lets a challenge through once.
func (m *remote) use(challenge []byte, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for c, at := range m.used {
		if now.Sub(at) > 2*challengeTTL {
			delete(m.used, c)
		}
	}
	if _, used := m.used[string(challenge)]; used {
		return false
	}
	m.used[string(challenge)] = now
	return true
}

func (h *handler) StartLogin(ctx context.Context, _ *pb.StartLoginRequest) (*pb.StartLoginResponse, error) {
	c := callerOf(ctx)
	if c == nil {
		return nil, api.ErrLoginInvalid
	}
	return &pb.StartLoginResponse{Challenge: c.challenge(time.Now()), ServerKey: c.identity.PublicKey().Marshal()}, nil
}

func (h *handler) Login(ctx context.Context, r *pb.LoginRequest) (*pb.LoginResponse, error) {
	c := callerOf(ctx)
	if c == nil {
		return nil, api.ErrLoginInvalid
	}
	device, login, err := c.login(ctx, r)
	if err != nil {
		slog.WarnContext(ctx, "login refused", "address", c.address, "locked", errors.Is(err, api.ErrDeviceLocked))
		return nil, err
	}
	sess, err := h.s.open(ctx, refererOf(r.GetReferer()), &device)
	if err != nil {
		return nil, err
	}
	// it may have been removed meanwhile, when the session was not there yet
	if _, err := c.Gate.FindDevice(ctx, login.DeviceKey); err != nil {
		sess.end()
		return nil, err
	}
	signature, err := login.Welcome(c.identity, sess.id)
	if err != nil {
		sess.end()
		return nil, err
	}
	if err := c.Gate.DeviceSeen(ctx, device.Id, c.address); err != nil {
		slog.WarnContext(ctx, "cannot record the login", "device_id", device.Id)
	}
	slog.InfoContext(ctx, "device logged in", "device_id", device.Id, "address", c.address)
	return &pb.LoginResponse{Session: sess.id, Timeout: durationpb.New(api.LeaseTTL), Signature: signature}, nil
}

func (c *caller) login(ctx context.Context, r *pb.LoginRequest) (api.Device, rpc.Login, error) {
	login := rpc.Login{Challenge: r.GetChallenge(), Nonce: r.GetNonce(), ServerKey: c.identity.PublicKey().Marshal(), DeviceKey: r.GetDeviceKey()}
	now := time.Now()
	if !c.fresh(login.Challenge, now) || len(login.Nonce) < 16 || len(login.Nonce) > 64 || login.Check(r.GetSignature()) != nil {
		return api.Device{}, login, api.ErrLoginInvalid
	}
	// only now, so strangers do not learn which keys are paired
	device, err := c.Gate.FindDevice(ctx, login.DeviceKey)
	if err == nil && !c.use(login.Challenge, now) {
		err = api.ErrLoginInvalid
	}
	return device, login, err
}

// refererOf is what a device calls its frontend, fit for the audit log.
func refererOf(claimed string) string {
	runes := []rune(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, claimed))
	return string(runes[:min(len(runes), 64)])
}

// --- Second factor ---

// mayRotateAll compares names like the core, which keeps them unique.
func (m Remote) mayRotateAll(d *api.Device) bool {
	return d != nil && slices.ContainsFunc(m.RotateAll, func(name string) bool {
		return strings.EqualFold(strings.TrimSpace(name), d.Name)
	})
}

// admit decides about a call of the session. trusted tells that the network
// took the place of the password.
func (c *caller) admit(ctx context.Context, sess *session, procedure string) (trusted bool, err error) {
	call := path.Base(procedure)
	if serverOnly[call] || call == rotateAll && !c.mayRotateAll(sess.device) {
		return false, api.ErrServerOnly
	}
	if !Critical(call) || c.NoSecondFactor {
		return false, nil
	}
	if call == setPassword && c.s.provedNow(sess) || call != setPassword && c.s.unlockedNow(sess.device.Id) {
		return false, nil
	}
	if c.trusted {
		return true, nil
	}
	has, err := c.Gate.HasServerPassword(ctx)
	if err != nil {
		return false, err
	}
	if !has {
		return false, api.ErrNoPassword
	}
	return false, api.ErrPasswordNeeded
}

func (h *handler) Unlock(ctx context.Context, r *pb.UnlockRequest) (*pb.Empty, error) {
	c, sess := callerOf(ctx), sessionOf(ctx)
	if c == nil {
		return &pb.Empty{}, nil
	}
	c.mu.Lock()
	u := c.unlocks[sess.device.Id]
	if u == nil {
		u = &unlocks{turn: make(chan struct{}, 1)}
		c.unlocks[sess.device.Id] = u
	}
	c.mu.Unlock()
	select {
	case u.turn <- struct{}{}:
		defer func() { <-u.turn }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if u.wrong > 0 {
		select {
		case <-time.After(min(time.Second<<min(u.wrong-1, 10), maxUnlockPause)):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	unlock := h.s.unlocking(sess)
	err := c.Gate.CheckServerPassword(ctx, sess.device.Id, r.GetPassword())
	switch {
	case err == nil:
		u.wrong = 0
		unlock(cmp.Or(c.AskEvery, DefaultAskEvery))
	case errors.Is(err, api.ErrPasswordWrong):
		u.wrong++
	case errors.Is(err, api.ErrDeviceLocked):
		return nil, errors.Join(err, h.s.dropRemoved(ctx))
	}
	return empty(err)
}

// unlockedNow tells whether the device gave the password recently enough. Its
// key proves which one it is, so that holds for all its sessions.
func (s *Server) unlockedNow(id api.DeviceId) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Now().Before(s.unlocked[id])
}

// provedNow tells whether this session gave the password just now.
func (s *Server) provedNow(sess *session) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !sess.proved.IsZero() && time.Since(sess.proved) < proofTTL
}

// unlocking returns how to unlock the session's device once its password is checked. It
// does nothing if any were locked meanwhile: this one, or that was the old
// password. Another device is asked again.
func (s *Server) unlocking(sess *session) func(time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	locks := s.locks
	return func(d time.Duration) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.locks == locks {
			sess.proved = time.Now()
			s.unlocked[sess.device.Id] = sess.proved.Add(d)
		}
	}
}

// lockAll makes every device give the password again, and every browser but
// the calling one log in again.
func (s *Server) lockAll(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forgetAll()
	if s.admin != nil {
		s.admin.dropOthers(ctx)
	}
}

// forgetAll makes every device give the password again; s.mu is held.
func (s *Server) forgetAll() {
	clear(s.unlocked)
	for _, sess := range s.sessions {
		sess.proved = time.Time{}
	}
	s.locks++
}

// dropRemoved ends the sessions of devices that may no longer log in. It
// waits for what they run, but not for the calling session.
func (s *Server) dropRemoved(ctx context.Context) error {
	devices, err := s.service.ListDevices(context.WithoutCancel(ctx))
	if err != nil {
		// nobody knows who was locked, so all give the password again
		s.mu.Lock()
		s.forgetAll()
		s.mu.Unlock()
		return err
	}
	allowed := map[api.DeviceId]bool{}
	for _, d := range devices {
		allowed[d.Id] = !d.Removed && !d.Locked
	}
	own, _ := ctx.Value(sessionKey{}).(*session) // none in the admin UI
	var ending sync.WaitGroup
	s.mu.Lock()
	for _, sess := range s.sessions {
		if sess.device == nil || allowed[sess.device.Id] {
			continue
		}
		if sess == own {
			go sess.end()
		} else {
			ending.Go(sess.end)
		}
	}
	s.locks++
	maps.DeleteFunc(s.unlocked, func(id api.DeviceId, _ time.Time) bool { return !allowed[id] })
	if s.admin != nil {
		s.admin.dropDevices(ctx, allowed)
	}
	s.mu.Unlock()
	done := make(chan struct{})
	go func() { ending.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(dropTimeout):
	}
	return nil
}

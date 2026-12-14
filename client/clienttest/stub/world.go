// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package stub

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/toeirei/keymaster/v2/connector"
)

// Op is a kind of call the client makes to a target.
type Op string

const (
	OpDeploy          Op = "deploy"
	OpVerify          Op = "verify"
	OpRotate          Op = "rotate"
	OpDecommission    Op = "decommission"
	OpBeginOnboarding Op = "begin-onboarding"
	OpComplete        Op = "complete"
	OpPrepareTransfer Op = "prepare-transfer"
	OpCommit          Op = "commit"
	OpAbort           Op = "abort"
)

// Call is one thing the client handed to a target, and what came of it.
type Call struct {
	Op     Op
	Target string
	// Records and Serial are what a deploy, verify or onboarding wanted on
	// the target.
	Records []connector.DeployRecord
	Serial  int
	// Gen is the generation of the system key the call logged in with.
	Gen int
	// KeyType is what a rotation asked for.
	KeyType string
	// ExpiresAt is when a transfer key stops working.
	ExpiresAt time.Time
	// Known are the targets of the caches handed to an onboarding, or
	// [NeverDeployed] for an empty cache.
	Known []string
	// Credential is what an onboarding logged in with: agent, key or password.
	Credential string
	Err        error
}

// Temporary is a transfer key on a target.
type Temporary struct {
	// Key is the private key handed to the client.
	Key       string
	ExpiresAt time.Time
	Committed bool
}

// question is a scripted RequestChoice the stub asks before its next call.
type question struct {
	text    string
	choices []string
}

// worlds are the live worlds by id; a world is the stub's state for one test.
var worlds sync.Map

// World is the stub's state for one test: its targets and every call made to
// them. Worlds never see each other's calls.
type World struct {
	id string

	mu       sync.Mutex
	targets  map[string]*Target
	calls    []Call
	sessions int
	nextKey  int
}

// NewWorld registers a world under id, which must be unique among live
// worlds. Close removes it again.
func NewWorld(id string) *World {
	w := &World{id: id, targets: map[string]*Target{}}
	if _, loaded := worlds.LoadOrStore(id, w); loaded {
		panic(fmt.Sprintf("stub: world %q exists", id))
	}
	return w
}

// Close unregisters the world; calls routed to it fail from then on.
func (w *World) Close() { worlds.Delete(w.id) }

// Id is the id calls are routed by.
func (w *World) Id() string { return w.id }

// Calls are all calls made in this world so far, in order.
func (w *World) Calls() []Call {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.calls)
}

// OpenSessions counts onboarding sessions that were begun and not closed.
func (w *World) OpenSessions() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.sessions
}

// Target returns the target named user@host:port, see [TargetName]. A target
// that was never used authorizes the system key of generation 0 and nothing
// else, like a host whose account was set up by hand.
func (w *World) Target(name string) *Target {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.target(name)
}

func (w *World) target(name string) *Target {
	t, ok := w.targets[name]
	if !ok {
		t = &Target{world: w, name: name, systemKeys: map[int]bool{0: true}, failNext: map[Op][]error{}, during: map[Op][]func(){}}
		w.targets[name] = t
	}
	return t
}

// TargetName is how the stub names the target of an account.
func TargetName(user, host string, port int) string {
	return fmt.Sprintf("%s@%s:%d", user, host, port)
}

type worldKey struct{}

// WithWorld routes the onboarding calls made with ctx to w; they carry no
// secret to route by. Other calls are checked against it.
func WithWorld(ctx context.Context, w *World) context.Context {
	return context.WithValue(ctx, worldKey{}, w)
}

func worldOf(ctx context.Context) *World {
	w, _ := ctx.Value(worldKey{}).(*World)
	return w
}

// Target is one user@host:port of a world.
type Target struct {
	world *World
	name  string

	// guarded by world.mu
	authorized      []connector.DeployRecord
	unrepresentable []string
	serial          int
	systemKeys      map[int]bool
	temporary       []Temporary
	down            bool
	failNext        map[Op][]error
	questions       []question
	during          map[Op][]func()
	abortErr        error
	answers         []int
}

// Name is user@host:port.
func (t *Target) Name() string { return t.name }

func (t *Target) locked(fn func()) {
	t.world.mu.Lock()
	defer t.world.mu.Unlock()
	fn()
}

// Down makes every call to the target fail with [ErrDown] until Up.
func (t *Target) Down() { t.locked(func() { t.down = true }) }

// Up makes the target reachable again.
func (t *Target) Up() { t.locked(func() { t.down = false }) }

// FailNext makes the next call of op fail with err, after the call has been
// recorded and before it changes anything. Calls queue up.
func (t *Target) FailNext(op Op, err error) {
	t.locked(func() { t.failNext[op] = append(t.failNext[op], err) })
}

// ChangedByHand replaces what the target authorizes, as someone editing the
// file on the host would. Keymaster's system keys stay.
func (t *Target) ChangedByHand(records ...connector.DeployRecord) {
	t.locked(func() { t.authorized = slices.Clone(records) })
}

// Authorizes sets the keys the target carries before Keymaster takes it
// over; onboarding finds them.
func (t *Target) Authorizes(records ...connector.DeployRecord) {
	t.locked(func() { t.authorized = slices.Clone(records) })
}

// Unrepresentable adds lines onboarding finds but cannot import.
func (t *Target) Unrepresentable(lines ...string) {
	t.locked(func() { t.unrepresentable = append(t.unrepresentable, lines...) })
}

// Asks makes the next call ask the user to choose; a -1 answer aborts the
// call with [ErrAborted]. Questions queue up.
func (t *Target) Asks(text string, choices ...string) {
	t.locked(func() { t.questions = append(t.questions, question{text, choices}) })
}

// During runs fn after the next call of op has had its effect, right before
// it returns to the client.
func (t *Target) During(op Op, fn func()) {
	t.locked(func() { t.during[op] = append(t.during[op], fn) })
}

// FailAbort makes aborting a transfer fail with err, leaving the key.
func (t *Target) FailAbort(err error) { t.locked(func() { t.abortErr = err }) }

// Authorized is what the target authorizes now, besides system keys.
func (t *Target) Authorized() []connector.DeployRecord {
	t.world.mu.Lock()
	defer t.world.mu.Unlock()
	return slices.Clone(t.authorized)
}

// Serial is the system key serial the last deploy or onboarding wrote.
func (t *Target) Serial() int {
	t.world.mu.Lock()
	defer t.world.mu.Unlock()
	return t.serial
}

// SystemKeys are the generations of system keys the target accepts, in
// ascending order.
func (t *Target) SystemKeys() []int {
	t.world.mu.Lock()
	defer t.world.mu.Unlock()
	return slices.Sorted(maps.Keys(t.systemKeys))
}

// Temporary are the transfer keys on the target.
func (t *Target) Temporary() []Temporary {
	t.world.mu.Lock()
	defer t.world.mu.Unlock()
	return slices.Clone(t.temporary)
}

// Answers are the user's answers to the target's questions.
func (t *Target) Answers() []int {
	t.world.mu.Lock()
	defer t.world.mu.Unlock()
	return slices.Clone(t.answers)
}

// Calls are the calls made to this target, in order.
func (t *Target) Calls() []Call {
	var calls []Call
	for _, c := range t.world.Calls() {
		if c.Target == t.name {
			calls = append(calls, c)
		}
	}
	return calls
}

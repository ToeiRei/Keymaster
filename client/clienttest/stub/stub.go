// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package stub is a connector for tests of the client: it remembers what the
// client hands to each target and replays what a test scripted, without a
// network. It decides no policy of its own.
package stub

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
)

// Key is the connector key the stub is registered under. OtherKey is the
// same stub under another key, for what the client keeps apart by
// connector.
const (
	Key      = "stub"
	OtherKey = "stub-other"
)

func init() {
	connector.Register(Key, &Connector{})
	connector.Register(OtherKey, &Connector{})
}

var (
	ErrDown         = errors.New("stub: target unreachable")
	ErrScripted     = errors.New("stub: scripted failure")
	ErrUnauthorized = errors.New("stub: system key not authorized on the target")
	ErrAborted      = errors.New("stub: user aborted")
	ErrCrossWired   = errors.New("stub: secret or context belongs to another target")
	ErrUnknownWorld = errors.New("stub: no such world")
)

// Connector routes every call to the world and target its secret names.
type Connector struct{}

// *[Connector] implements [connector.Connector]
var _ connector.Connector = (*Connector)(nil)

// target resolves the world and target a secret logs in to and checks it is
// the target the client connects to. A call routed wrongly is charged to
// the world of ctx, the scenario that made it, when there is one.
func (c *Connector) target(ctx context.Context, data connector.DeployData, conn connector.ConnectionData) (*Target, *secret, error) {
	s, err := secretOf(data)
	if err != nil {
		return nil, nil, err
	}
	name := TargetName(conn.User, conn.Host, conn.Port)
	caller := worldOf(ctx)
	found, ok := worlds.Load(s.World)
	if !ok {
		err := fmt.Errorf("%w: %q", ErrUnknownWorld, s.World)
		if caller == nil {
			return nil, s, err
		}
		return caller.Target(name), s, err
	}
	w := found.(*World)
	if caller != nil && caller != w {
		return caller.Target(name), s, fmt.Errorf("%w: secret of another world for %s", ErrCrossWired, s.Target)
	}
	t := w.Target(name)
	if s.Target != t.name {
		return t, s, fmt.Errorf("%w: secret for %s", ErrCrossWired, s.Target)
	}
	return t, s, nil
}

// do makes call to t: unless the context is done or something scripted
// fails it first, effect runs under the world's lock. The call is recorded
// either way.
func (t *Target) do(ctx context.Context, call Call, requester connector.UserRequester, progress chan<- connector.Progress, effect func() error) error {
	err := ctx.Err()
	if err == nil {
		progress <- connector.Progress{0.3, i18n.Text("connector.status.connecting")}
		err = t.scripted(call.Op, requester)
	}
	var during []func()
	t.locked(func() {
		if err == nil {
			err = effect()
		}
		if err == nil {
			during = t.during[call.Op]
			delete(t.during, call.Op)
		}
		call.Target, call.Err = t.name, err
		t.world.calls = append(t.world.calls, call)
	})
	if err != nil {
		return err
	}
	for _, fn := range during {
		fn()
	}
	progress <- connector.Progress{1, i18n.Text("connector.status.done")}
	return nil
}

// refuse records a call that could not be routed to its target and returns
// err; t is nil when the call reached no world.
func (t *Target) refuse(call Call, err error) error {
	if t != nil {
		t.locked(func() {
			call.Target, call.Err = t.name, err
			t.world.calls = append(t.world.calls, call)
		})
	}
	return err
}

// scripted applies what the test scripted for the next call of op.
func (t *Target) scripted(op Op, requester connector.UserRequester) error {
	var down bool
	var ask *question
	var fail error
	t.locked(func() {
		down = t.down
		if len(t.questions) > 0 {
			ask = &t.questions[0]
			t.questions = t.questions[1:]
		}
		if queued := t.failNext[op]; len(queued) > 0 {
			fail = queued[0]
			t.failNext[op] = queued[1:]
		}
	})
	if down {
		return ErrDown
	}
	if ask != nil {
		answer := -1
		if requester != nil {
			choices := make([]fmt.Stringer, len(ask.choices))
			for i, choice := range ask.choices {
				choices[i] = i18n.RawText(choice)
			}
			answer = requester.RequestChoice(i18n.RawText(ask.text), choices)
		}
		t.locked(func() { t.answers = append(t.answers, answer) })
		if answer < 0 {
			return ErrAborted
		}
	}
	return fail
}

// login fails unless the target accepts the system key of generation gen.
// Callers hold the world's lock.
func (t *Target) login(gen int) error {
	if !t.systemKeys[gen] {
		return fmt.Errorf("%w: generation %d", ErrUnauthorized, gen)
	}
	return nil
}

// content is the fingerprint of what the target holds as seen with a system
// key of generation gen. A target with another system key besides it holds
// no deploy's content. Callers hold the world's lock.
func (t *Target) content(gen int) string {
	if len(t.systemKeys) != 1 || !t.systemKeys[gen] {
		return rotating
	}
	return fingerprint(t.authorized, t.serial, gen)
}

func (c *Connector) Deploy(ctx context.Context, data connector.DeployData, conn connector.ConnectionData, requester connector.UserRequester, progress chan<- connector.Progress) (connector.Cache, error) {
	t, s, err := c.target(ctx, data, conn)
	call := Call{Op: OpDeploy, Records: slices.Clone(data.Records), Serial: data.SystemKeySerial}
	if err != nil {
		return nil, t.refuse(call, err)
	}
	call.Gen = s.Gen
	var written *cache
	err = t.do(ctx, call, requester, progress, func() error {
		if err := t.login(s.Gen); err != nil {
			return err
		}
		t.authorized, t.serial, t.systemKeys = slices.Clone(data.Records), data.SystemKeySerial, map[int]bool{s.Gen: true}
		written = &cache{t.name, t.content(s.Gen)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return written, nil
}

func (c *Connector) Verify(ctx context.Context, data connector.DeployData, conn connector.ConnectionData, requester connector.UserRequester, progress chan<- connector.Progress) (bool, connector.Cache, error) {
	t, s, err := c.target(ctx, data, conn)
	call := Call{Op: OpVerify, Records: slices.Clone(data.Records), Serial: data.SystemKeySerial}
	if err != nil {
		return false, nil, t.refuse(call, err)
	}
	call.Gen = s.Gen
	var seen *cache
	err = t.do(ctx, call, requester, progress, func() error {
		if err := t.login(s.Gen); err != nil {
			return err
		}
		seen = &cache{t.name, t.content(s.Gen)}
		return nil
	})
	if err != nil {
		return false, nil, err
	}
	return seen.Hash == fingerprint(data.Records, data.SystemKeySerial, s.Gen), seen, nil
}

// *[Connector] implements [connector.Comparer]
var _ connector.Comparer = (*Connector)(nil)

// Compare is Verify with the keys of both sides; it is recorded as [OpVerify].
func (c *Connector) Compare(ctx context.Context, data connector.DeployData, conn connector.ConnectionData, requester connector.UserRequester, progress chan<- connector.Progress) (connector.Comparison, connector.Cache, error) {
	inSync, seen, err := c.Verify(ctx, data, conn, requester, progress)
	if err != nil {
		return connector.Comparison{}, nil, err
	}
	t, _, err := c.target(ctx, data, conn)
	if err != nil {
		return connector.Comparison{}, nil, err
	}
	held, wanted := t.Authorized(), data.Records
	return connector.Comparison{InSync: inSync, Held: targetKeys(held), Wanted: targetKeys(wanted), HeldFile: file(held), WantedFile: file(wanted)}, seen, nil
}

func targetKeys(records []connector.DeployRecord) []connector.TargetKey {
	keys := make([]connector.TargetKey, len(records))
	for i, r := range records {
		keys[i] = connector.TargetKey{Algorithm: r.Algorithm, Data: r.Data, Comment: r.Comment, ExpiresAt: r.ExpiresAt}
	}
	return keys
}

func file(records []connector.DeployRecord) string {
	lines := make([]string, len(records))
	for i, r := range records {
		lines[i] = recordLine(r)
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

func (c *Connector) Decommission(ctx context.Context, data connector.DeployData, conn connector.ConnectionData, requester connector.UserRequester, progress chan<- connector.Progress) error {
	t, s, err := c.target(ctx, data, conn)
	if err != nil {
		return t.refuse(Call{Op: OpDecommission}, err)
	}
	return t.do(ctx, Call{Op: OpDecommission, Gen: s.Gen}, requester, progress, func() error {
		// a target without any system key was decommissioned already
		if len(t.systemKeys) == 0 {
			return nil
		}
		if err := t.login(s.Gen); err != nil {
			return err
		}
		t.systemKeys = map[int]bool{}
		return nil
	})
}

func (c *Connector) RotateKey(ctx context.Context, data connector.DeployData, conn connector.ConnectionData, keyType string, requester connector.UserRequester, progress chan<- connector.Progress) (connector.Secret, connector.Cache, error) {
	t, s, err := c.target(ctx, data, conn)
	if err != nil {
		return nil, nil, t.refuse(Call{Op: OpRotate, KeyType: keyType}, err)
	}
	var rotated *secret
	err = t.do(ctx, Call{Op: OpRotate, Gen: s.Gen, KeyType: keyType, Serial: data.SystemKeySerial}, requester, progress, func() error {
		if err := t.login(s.Gen); err != nil {
			return err
		}
		gen := slices.Max(slices.Collect(maps.Keys(t.systemKeys))) + 1
		t.systemKeys[gen] = true
		t.serial = data.SystemKeySerial
		rotated = &secret{s.World, s.Target, gen}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return rotated, &cache{t.name, rotating}, nil
}

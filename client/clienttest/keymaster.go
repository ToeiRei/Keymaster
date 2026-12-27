// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"context"
	"slices"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
)

// Keymaster is one client on one database, driven by a scenario. Its
// actions fail the test unless they succeed; [Keymaster.Try] has the ones
// expected to fail.
type Keymaster struct {
	t       testing.TB
	ctx     context.Context
	c       client.Client
	engine  Engine
	factory Factory
	way     string
	dsn     string
	scene   *scene
	reg     *registry
	mark    Mark
	// answers is the scripted user of every call that may ask one.
	answers *Answers
	checks  *checks
}

// checks are the results a scenario has to look at.
type checks struct {
	results []*Result
}

// Mark is a point in a scenario: expectations about the audit log and the
// targets only see what happened after it.
type Mark struct {
	audit client.AuditLogId
	calls int
}

// Engine is the engine km's database runs on.
func (km *Keymaster) Engine() Engine { return km.engine }

// Another is a Keymaster on a fresh database of the same engine, reaching
// the same targets.
func (km *Keymaster) Another() *Keymaster { return km.AnotherOn(km.engine) }

// AnotherOn is [Keymaster.Another] on engine, which must be one of
// [Engines].
func (km *Keymaster) AnotherOn(engine Engine) *Keymaster {
	km.t.Helper()
	if !slices.Contains(Engines(), engine) {
		km.t.Fatalf("%s is not among the engines scenarios run on (%v)", engine, Engines())
	}
	return open(km.t, engine, km.factory, km.scene)
}

// Cancelled is km with a context that is cancelled already.
func (km *Keymaster) Cancelled() *Keymaster {
	ctx, cancel := context.WithCancel(km.ctx)
	cancel()
	cancelled := *km
	cancelled.ctx = ctx
	return &cancelled
}

// OnlyDirect skips the scenario on ways other than the first, for one that
// needs what a client of a server cannot do; why says what.
func (km *Keymaster) OnlyDirect(why string) {
	km.t.Helper()
	if km.way != "" {
		km.t.Skip(why)
	}
}

// Mark is the current point of the scenario, see [Keymaster.Given].
func (km *Keymaster) Mark() Mark {
	km.t.Helper()
	m := Mark{calls: len(km.scene.world.Calls())}
	logs, err := km.call().ListAuditLogs(0, 1)
	if err != nil {
		km.fatalf("read the audit log:\n%s", describeError(err))
	}
	if len(logs) > 0 {
		m.audit = logs[0].Id
	}
	return m
}

// Answering scripts the user's answers to the questions the client asks
// next, in order. Unused answers and unexpected questions fail the test.
func (km *Keymaster) Answering(answers ...Answer) {
	km.answers.add(answers...)
}

func (km *Keymaster) fatalf(format string, args ...any) {
	km.t.Helper()
	km.t.Fatalf("[%s] "+format, append([]any{km.engine}, args...)...)
}

func (km *Keymaster) errorf(format string, args ...any) {
	km.t.Helper()
	km.t.Errorf("[%s] "+format, append([]any{km.engine}, args...)...)
}

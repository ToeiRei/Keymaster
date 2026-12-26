// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package clienttest runs scenarios against a [client.Client] on every
// database engine, with the stub connector in place of real targets. See
// README.md.
package clienttest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/clienttest/stub"
)

// Referer is what scenario clients stamp on the audit log.
const Referer = "clienttest"

// Factory opens the client under test on a database. ctx carries the stub
// world, for a client whose calls lose their context on the way.
type Factory func(ctx context.Context, dbType, dsn, referer string) (client.Client, error)

// Way is a way to the client under test, such as over HTTP.
type Way struct {
	Name string
	Open Factory
}

var ways []Way

// Main runs the tests of a package whose scenarios open clients with f, and
// stops the database containers afterwards. Call it from TestMain. Scenarios
// run through the other ways too, on SQLite only: which database is behind
// makes no difference to them.
func Main(m *testing.M, f Factory, others ...Way) {
	ways = append([]Way{{"", f}}, others...)
	code := m.Run()
	if err := stopServers(); err != nil {
		fmt.Fprintln(os.Stderr, "clienttest:", err)
		if code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}

// Engines are the engines scenarios run on.
func Engines() []Engine {
	engines, err := selectedEngines()
	if err != nil {
		panic(err)
	}
	return engines
}

// Run runs scenario on each engine as a parallel subtest, each with a fresh
// database and its own stub world. The scenario runs in parallel with other
// tests.
func Run(t *testing.T, scenario func(t *testing.T, km *Keymaster)) {
	t.Helper()
	t.Parallel()
	if ways == nil {
		t.Fatal("clienttest: call clienttest.Main from TestMain")
	}
	engines, err := selectedEngines()
	if err != nil {
		t.Fatal(err)
	}
	for _, engine := range engines {
		for _, way := range ways {
			name := string(engine)
			if way.Name != "" {
				if engine != SQLite {
					continue
				}
				name += "-" + way.Name
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				takeSlot(t, engine)
				km := open(t, engine, way.Open, newScene(t))
				km.way = way.Name
				scenario(t, km)
			})
		}
	}
}

var worldCount atomic.Int64

// scene is what the Keymasters of one scenario share: the stub world and the
// accounts declared so far.
type scene struct {
	world    *stub.World
	mu       sync.Mutex
	accounts map[string]AccountSpec // by target
}

func (sc *scene) declare(a AccountSpec) {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	sc.accounts[a.target()] = a
}

func (sc *scene) accountAt(target string) (AccountSpec, bool) {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	a, ok := sc.accounts[target]
	return a, ok
}

func newScene(t testing.TB) *scene {
	world := stub.NewWorld(fmt.Sprint(stub.WorldPrefix, worldCount.Add(1)))
	t.Cleanup(world.Close)
	return &scene{world: world, accounts: map[string]AccountSpec{}}
}

// open connects a Keymaster to a fresh database of engine.
func open(t testing.TB, engine Engine, factory Factory, sc *scene) *Keymaster {
	t.Helper()
	dsn := newDatabase(t, engine)
	ctx := stub.WithWorld(context.Background(), sc.world)
	c, err := factory(ctx, string(engine), dsn, Referer)
	if err != nil {
		t.Fatalf("open %s client: %v", engine, err)
	}
	km := &Keymaster{
		t:       t,
		ctx:     ctx,
		c:       c,
		engine:  engine,
		factory: factory,
		dsn:     dsn,
		scene:   sc,
		reg:     newRegistry(),
		checks:  &checks{},
		// a Keymaster opened later sees no calls made before it
		mark: Mark{calls: len(sc.world.Calls())},
	}
	km.answers = &Answers{km: km}
	t.Cleanup(func() {
		closing := *km
		closing.ctx = context.Background()
		if err := closing.call().Close(); err != nil {
			t.Errorf("close %s client: %v", engine, err)
		}
	})
	t.Cleanup(km.checkInvariants)
	return km
}

// checkInvariants checks what every scenario must leave behind.
func (km *Keymaster) checkInvariants() {
	for _, r := range km.checks.results {
		if !r.checked {
			km.errorf("the outcome of %s was never checked; call one of its Should methods", r.what)
		}
	}
	km.answers.checkUsed()
	if n := km.scene.world.OpenSessions(); n > 0 {
		km.errorf("%d onboarding sessions were left open", n)
	}
	for _, call := range km.scene.world.Calls() {
		if errors.Is(call.Err, stub.ErrCrossWired) || errors.Is(call.Err, stub.ErrUnknownWorld) {
			km.errorf("the client sent %s to the wrong target: %v", call.Op, call.Err)
		}
	}
	km.checkAuditInvariants()
}

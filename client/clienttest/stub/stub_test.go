// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package stub

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/connector"
)

var web = connector.ConnectionData{User: "root", Host: "web.example", Port: 22}

func newWorld(t *testing.T) *World {
	t.Helper()
	w := NewWorld(t.Name())
	t.Cleanup(w.Close)
	return w
}

// data is what the client hands to web in w: the secret it would have
// stored, a cache and records.
func data(t *testing.T, w *World, gen int, cached connector.Cache, records ...connector.DeployRecord) connector.DeployData {
	t.Helper()
	s, err := (&Connector{}).ParseSecretFromValues(SecretValues(w.Id(), TargetName(web.User, web.Host, web.Port), gen))
	if err != nil {
		t.Fatal(err)
	}
	return connector.DeployData{Records: records, Secret: s, Cache: cached}
}

func drain() chan connector.Progress {
	progress := make(chan connector.Progress)
	go func() {
		for range progress {
		}
	}()
	return progress
}

var alice = connector.DeployRecord{Algorithm: "ssh-ed25519", Data: "alice", Comment: "alice"}
var bob = connector.DeployRecord{Algorithm: "ssh-ed25519", Data: "bob", Comment: "bob"}

func TestDeployThenVerifyAgrees(t *testing.T) {
	c, w, ctx := &Connector{}, newWorld(t), context.Background()
	written, err := c.Deploy(ctx, data(t, w, 0, nil, alice, bob), web, nil, drain())
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := c.VerifyOffline(ctx, data(t, w, 0, written, bob, alice)); !ok || err != nil {
		t.Fatalf("offline verify of the deployed records in another order: %v %v", ok, err)
	}
	if ok, err := c.VerifyOffline(ctx, data(t, w, 0, written, alice)); ok || err != nil {
		t.Fatalf("offline verify of other records: %v %v", ok, err)
	}
	stray := &cache{TargetName("root", "db.example", 22), written.(*cache).Hash}
	if ok, err := c.VerifyOffline(ctx, data(t, w, 0, stray, alice, bob)); ok || err != nil {
		t.Fatalf("offline verify with the cache of another target: %v %v", ok, err)
	}
	if ok, _, err := c.Verify(ctx, data(t, w, 0, written, alice, bob), web, nil, drain()); !ok || err != nil {
		t.Fatalf("verify after deploy: %v %v", ok, err)
	}

	w.Target(TargetName("root", "web.example", 22)).ChangedByHand(alice)
	ok, seen, err := c.Verify(ctx, data(t, w, 0, written, alice, bob), web, nil, drain())
	if ok || err != nil {
		t.Fatalf("verify after a change by hand: %v %v", ok, err)
	}
	if ok, _ := c.VerifyOffline(ctx, data(t, w, 0, seen, alice, bob)); ok {
		t.Fatal("the cache of a drifted target must not match the deploy data")
	}
}

func TestWorldsAndTargetsAreKeptApart(t *testing.T) {
	c, ctx := &Connector{}, context.Background()
	one, other := NewWorld(t.Name()+"/one"), NewWorld(t.Name()+"/other")
	defer one.Close()
	defer other.Close()

	if _, err := c.Deploy(ctx, data(t, one, 0, nil, alice), web, nil, drain()); err != nil {
		t.Fatal(err)
	}
	if len(other.Calls()) != 0 || len(one.Calls()) != 1 {
		t.Fatalf("calls leaked between worlds: %v / %v", one.Calls(), other.Calls())
	}

	db := connector.ConnectionData{User: "root", Host: "db.example", Port: 22}
	if _, err := c.Deploy(ctx, data(t, one, 0, nil, alice), db, nil, drain()); !errors.Is(err, ErrCrossWired) {
		t.Fatalf("a secret of web used for db: %v", err)
	}
	if _, err := c.Deploy(WithWorld(ctx, other), data(t, one, 0, nil, alice), web, nil, drain()); !errors.Is(err, ErrCrossWired) {
		t.Fatalf("a secret of one world in the context of another: %v", err)
	}
	if calls := one.Calls(); len(calls) != 2 || !errors.Is(calls[1].Err, ErrCrossWired) {
		t.Fatalf("cross-wired calls must be recorded: %+v", calls)
	}
	if calls := other.Calls(); len(calls) != 1 || !errors.Is(calls[0].Err, ErrCrossWired) {
		t.Fatalf("a call from another world's context must be charged to that world: %+v", calls)
	}

	one.Close()
	if _, err := c.Deploy(ctx, data(t, one, 0, nil, alice), web, nil, drain()); !errors.Is(err, ErrUnknownWorld) {
		t.Fatalf("a closed world: %v", err)
	}
}

func TestScriptedBehaviour(t *testing.T) {
	c, w, ctx := &Connector{}, newWorld(t), context.Background()
	target := w.Target(TargetName("root", "web.example", 22))

	target.Down()
	if _, err := c.Deploy(ctx, data(t, w, 0, nil), web, nil, drain()); !errors.Is(err, ErrDown) {
		t.Fatalf("down: %v", err)
	}
	target.Up()

	target.FailNext(OpDeploy, ErrScripted)
	if _, err := c.Deploy(ctx, data(t, w, 0, nil), web, nil, drain()); !errors.Is(err, ErrScripted) {
		t.Fatalf("fail next: %v", err)
	}
	if _, err := c.Deploy(ctx, data(t, w, 0, nil), web, nil, drain()); err != nil {
		t.Fatalf("only the next call fails: %v", err)
	}

	target.Asks("trust?", "yes", "no")
	if _, err := c.Deploy(ctx, data(t, w, 0, nil), web, answer(-1), drain()); !errors.Is(err, ErrAborted) {
		t.Fatalf("aborted question: %v", err)
	}
	target.Asks("trust?", "yes", "no")
	if _, err := c.Deploy(ctx, data(t, w, 0, nil), web, answer(0), drain()); err != nil {
		t.Fatalf("answered question: %v", err)
	}
	if got := target.Answers(); !slices.Equal(got, []int{-1, 0}) {
		t.Fatalf("answers: %v", got)
	}

	ran := false
	target.During(OpVerify, func() { ran = true })
	if _, _, err := c.Verify(ctx, data(t, w, 0, nil), web, nil, drain()); err != nil || !ran {
		t.Fatalf("during: %v %v", ran, err)
	}

	ops := make([]Op, 0)
	for _, call := range target.Calls() {
		ops = append(ops, call.Op)
	}
	if want := []Op{OpDeploy, OpDeploy, OpDeploy, OpDeploy, OpDeploy, OpVerify}; !slices.Equal(ops, want) {
		t.Fatalf("calls: %v, want %v", ops, want)
	}
}

type answer int

func (a answer) RequestText(fmt.Stringer) string                { return "" }
func (a answer) RequestChoice(fmt.Stringer, []fmt.Stringer) int { return int(a) }

func TestRotationKeepsBothKeysUntilTheNextDeploy(t *testing.T) {
	c, w, ctx := &Connector{}, newWorld(t), context.Background()
	target := w.Target(TargetName("root", "web.example", 22))

	rotated, cached, err := c.RotateKey(ctx, data(t, w, 0, nil, alice), web, "ssh-rsa", nil, drain())
	if err != nil {
		t.Fatal(err)
	}
	if rotated.(*secret).Gen != 1 || !slices.Equal(target.SystemKeys(), []int{0, 1}) {
		t.Fatalf("rotation: %+v, keys %v", rotated, target.SystemKeys())
	}
	if ok, _ := c.VerifyOffline(ctx, connector.DeployData{Records: []connector.DeployRecord{alice}, Secret: rotated, Cache: cached}); ok {
		t.Fatal("a rotation must leave the account dirty")
	}
	if _, err := c.Deploy(ctx, data(t, w, 1, cached, alice), web, nil, drain()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(target.SystemKeys(), []int{1}) {
		t.Fatalf("a deploy drops the old key: %v", target.SystemKeys())
	}
	if _, err := c.Deploy(ctx, data(t, w, 0, nil, alice), web, nil, drain()); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("the old key no longer logs in: %v", err)
	}
	if err := c.Decommission(ctx, data(t, w, 0, nil), web, nil, drain()); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("the old key cannot decommission: %v", err)
	}
}

func TestDecommissionIsIdempotent(t *testing.T) {
	c, w, ctx := &Connector{}, newWorld(t), context.Background()
	target := w.Target(TargetName("root", "web.example", 22))
	if _, err := c.Deploy(ctx, data(t, w, 0, nil, alice), web, nil, drain()); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := c.Decommission(ctx, data(t, w, 0, nil), web, nil, drain()); err != nil {
			t.Fatal(err)
		}
	}
	if len(target.SystemKeys()) != 0 || !slices.Equal(target.Authorized(), []connector.DeployRecord{alice}) {
		t.Fatalf("decommission removes the system key only: %v %v", target.SystemKeys(), target.Authorized())
	}
}

func TestOnboardingSessions(t *testing.T) {
	c, w := &Connector{}, newWorld(t)
	ctx := WithWorld(context.Background(), w)
	target := w.Target(TargetName("root", "web.example", 22))
	target.Authorizes(alice)
	target.Unrepresentable(`command="x" ssh-ed25519 AAAA`)

	if _, err := c.BeginOnboarding(ctx, web, nil, nil, nil, drain()); err == nil {
		t.Fatal("onboarding without credentials must fail")
	}
	password := []byte("secret")
	session, err := c.BeginOnboarding(ctx, web, nil, &connector.BootstrapCredentials{Password: password}, nil, drain())
	if err != nil {
		t.Fatal(err)
	}
	if string(password) != "secret" {
		t.Fatalf("wiping credentials is the client's job, not the stub's: %q", password)
	}
	if !slices.Equal(session.ExistingKeys(), []connector.DeployRecord{alice}) || len(session.Skipped()) != 1 || w.OpenSessions() != 1 {
		t.Fatalf("session: %v %v %d", session.ExistingKeys(), session.Skipped(), w.OpenSessions())
	}
	made, cached, err := session.Complete(ctx, []connector.DeployRecord{bob}, 0, drain())
	if err != nil {
		t.Fatal(err)
	}
	session.Close()
	if w.OpenSessions() != 0 {
		t.Fatalf("open sessions: %d", w.OpenSessions())
	}
	if ok, _ := c.VerifyOffline(ctx, connector.DeployData{Records: []connector.DeployRecord{bob}, Secret: made, Cache: cached}); !ok {
		t.Fatal("an onboarded account is clean")
	}
	if _, _, err := session.Complete(ctx, nil, 0, drain()); err == nil {
		t.Fatal("a session completes once")
	}
}

func TestTransfer(t *testing.T) {
	c, w, ctx := &Connector{}, newWorld(t), context.Background()
	target := w.Target(TargetName("root", "web.example", 22))
	expires := time.Now().Add(time.Hour)

	committed, err := c.PrepareTransfer(ctx, data(t, w, 0, nil), web, expires, nil, drain())
	if err != nil {
		t.Fatal(err)
	}
	committed.Commit()
	aborted, err := c.PrepareTransfer(ctx, data(t, w, 0, nil), web, expires, nil, drain())
	if err != nil {
		t.Fatal(err)
	}
	if err := aborted.Abort(); err != nil {
		t.Fatal(err)
	}
	if tmp := target.Temporary(); len(tmp) != 1 || !tmp[0].Committed || tmp[0].Key != string(committed.PrivateKey()) {
		t.Fatalf("temporary keys: %+v", tmp)
	}

	target.FailAbort(ErrScripted)
	stuck, err := c.PrepareTransfer(ctx, data(t, w, 0, nil), web, expires, nil, drain())
	if err != nil {
		t.Fatal(err)
	}
	if err := stuck.Abort(); !errors.Is(err, ErrScripted) || len(target.Temporary()) != 2 {
		t.Fatalf("failed abort keeps the key: %v %+v", err, target.Temporary())
	}
}

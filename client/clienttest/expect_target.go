// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"fmt"
	"slices"

	"github.com/toeirei/keymaster/v2/client/clienttest/stub"
	"github.com/toeirei/keymaster/v2/connector"
)

// TargetView is the stub target of an account: scripting it, and checking
// what the client handed to it since the last [Keymaster.Given].
type TargetView struct {
	*stub.Target
	km      *Keymaster
	account AccountSpec
}

// Target is the target of account.
func (km *Keymaster) Target(a AccountSpec) *TargetView {
	km.scene.declare(a)
	return &TargetView{km.scene.world.Target(a.target()), km, a}
}

// Authorizes sets the keys the target carries before Keymaster takes it
// over.
func (v *TargetView) Authorizes(keys ...KeySpec) {
	v.Target.Authorizes(records(keys)...)
}

// ChangedByHand makes the target hold keys instead of what was deployed.
func (v *TargetView) ChangedByHand(keys ...KeySpec) {
	v.Target.ChangedByHand(records(keys)...)
}

func records(keys []KeySpec) []connector.DeployRecord {
	records := make([]connector.DeployRecord, len(keys))
	for i, k := range keys {
		records[i] = k.Record()
	}
	return records
}

// sinceMark are the calls to the target since the mark; the embedded
// [stub.Target.Calls] are all of them.
func (v *TargetView) sinceMark() []stub.Call {
	all := v.km.scene.world.Calls()
	var calls []stub.Call
	for _, call := range all[min(v.km.mark.calls, len(all)):] {
		if call.Target == v.Name() {
			calls = append(calls, call)
		}
	}
	return calls
}

// ShouldHaveReceived checks the last deploy or onboarding that reached the
// target wrote exactly keys, with their comments, whether a rule for all
// accounts gives them ([ForAllAccounts]) and the expiries given (a [KeySpec]
// never expires, see [KeySpec.Until]).
func (v *TargetView) ShouldHaveReceived(keys ...KeyRef) {
	v.km.t.Helper()
	var last *stub.Call
	for _, call := range v.sinceMark() {
		if (call.Op == stub.OpDeploy || call.Op == stub.OpComplete) && call.Err == nil {
			last = &call
		}
	}
	if last == nil {
		v.km.errorf("nothing was deployed to %s", v.account)
		return
	}
	want := make([]string, len(keys))
	for i, ref := range keys {
		want[i] = describeRecord(ref.record())
	}
	got := make([]string, len(last.Records))
	for i, r := range last.Records {
		got[i] = describeRecord(r)
	}
	if diff := setDiff(want, got); diff != "" {
		v.km.errorf("%s received other keys:\n%s", v.account, diff)
	}
}

// ShouldHaveSerial checks the last deploy wrote system key serial n.
func (v *TargetView) ShouldHaveSerial(n int) {
	v.km.t.Helper()
	if got := v.Serial(); got != n {
		v.km.errorf("%s holds serial %d, want %d", v.account, got, n)
	}
}

// ShouldAcceptSystemKeys checks which generations of system keys log in to
// the target.
func (v *TargetView) ShouldAcceptSystemKeys(gens ...int) {
	v.km.t.Helper()
	if got := v.SystemKeys(); !slices.Equal(got, gens) {
		v.km.errorf("%s accepts system keys %v, want %v", v.account, got, gens)
	}
}

// ShouldHaveSeen checks the calls since the mark, in order.
func (v *TargetView) ShouldHaveSeen(ops ...stub.Op) {
	v.km.t.Helper()
	var got []string
	for _, call := range v.sinceMark() {
		got = append(got, describeCall(call))
	}
	want := make([]string, len(ops))
	for i, op := range ops {
		want[i] = string(op)
	}
	opsOnly := make([]string, len(got))
	for i, call := range v.sinceMark() {
		opsOnly[i] = string(call.Op)
	}
	if !slices.Equal(want, opsOnly) {
		v.km.errorf("%s saw other calls:\n%s", v.account, sequenceDiff(want, got))
	}
}

// ShouldNotHaveBeenContacted checks no call reached the target since the
// mark.
func (v *TargetView) ShouldNotHaveBeenContacted() {
	v.km.t.Helper()
	v.ShouldHaveSeen()
}

func describeCall(call stub.Call) string {
	text := string(call.Op)
	if call.Err != nil {
		text += fmt.Sprintf(" (failed: %v)", call.Err)
	}
	return text
}

// LastCall is the last call of op since the mark.
func (v *TargetView) LastCall(op stub.Op) *CallView {
	v.km.t.Helper()
	calls := v.sinceMark()
	for _, call := range slices.Backward(calls) {
		if call.Op == op {
			return &CallView{call, v}
		}
	}
	v.km.fatalf("%s saw no %s", v.account, op)
	return nil
}

// CallView is one call the target saw.
type CallView struct {
	stub.Call
	target *TargetView
}

// ShouldUseGeneration checks the call logged in with the system key of
// generation gen.
func (c *CallView) ShouldUseGeneration(gen int) {
	c.target.km.t.Helper()
	if c.Gen != gen {
		c.target.km.errorf("%s on %s logged in with generation %d, want %d", c.Op, c.target.account, c.Gen, gen)
	}
}

// ShouldAskForKeyType checks a rotation asked for keyType.
func (c *CallView) ShouldAskForKeyType(keyType string) {
	c.target.km.t.Helper()
	if c.KeyType != keyType {
		c.target.km.errorf("%s on %s asked for key type %q, want %q", c.Op, c.target.account, c.KeyType, keyType)
	}
}

// ShouldKnowAbout checks an onboarding was told what the client knows of
// the targets of accounts: their caches, empty for one never deployed.
func (c *CallView) ShouldKnowAbout(accounts ...AccountSpec) {
	c.target.km.t.Helper()
	want := make([]string, len(accounts))
	for i, a := range accounts {
		want[i] = a.target()
		if !hasCache(c.target.km.scene.world.Target(a.target())) {
			want[i] = stub.NeverDeployed
		}
	}
	if diff := setDiff(want, c.Known); diff != "" {
		c.target.km.errorf("%s on %s knew about other targets:\n%s", c.Op, c.target.account, diff)
	}
}

// hasCache reports whether a call ever handed the client a cache of t.
func hasCache(t *stub.Target) bool {
	return slices.ContainsFunc(t.Calls(), func(c stub.Call) bool {
		return c.Err == nil && (c.Op == stub.OpDeploy || c.Op == stub.OpVerify || c.Op == stub.OpComplete || c.Op == stub.OpRotate)
	})
}

// ShouldLogInWith checks an onboarding logged in with credential: agent,
// key or password.
func (c *CallView) ShouldLogInWith(credential string) {
	c.target.km.t.Helper()
	if c.Credential != credential {
		c.target.km.errorf("%s on %s logged in with %q, want %q", c.Op, c.target.account, c.Credential, credential)
	}
}

// ShouldAuthorize checks the target holds exactly keys now, besides system
// keys and transfer keys, with the expiries given (see
// [TargetView.ShouldHaveReceived]).
func (v *TargetView) ShouldAuthorize(keys ...KeyRef) {
	v.km.t.Helper()
	want := make([]string, len(keys))
	for i, ref := range keys {
		want[i] = describeRecord(ref.record())
	}
	authorized := v.Authorized()
	got := make([]string, len(authorized))
	for i, r := range authorized {
		got[i] = describeRecord(r)
	}
	if diff := setDiff(want, got); diff != "" {
		v.km.errorf("%s authorizes other keys:\n%s", v.account, diff)
	}
}

// ShouldHoldTransferKeys checks the target holds n transfer keys.
func (v *TargetView) ShouldHoldTransferKeys(n int) {
	v.km.t.Helper()
	if got := len(v.Temporary()); got != n {
		v.km.errorf("%s holds %d transfer keys, want %d", v.account, got, n)
	}
}

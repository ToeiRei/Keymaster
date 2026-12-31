// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/clienttest/stub"
)

// Fact is something [Keymaster.Given] and [Keymaster.Create] make true:
// a [KeySpec], [AccountSpec], [TagSpec], [RuleSpec], [Deployed] or
// [Verified].
type Fact interface {
	phase() int
	apply(km *Keymaster) error
}

const (
	phaseKeys = iota
	phaseAccounts
	phaseTags
	phaseRules
	phaseStates
)

// tagged is a fact that gives tags to what it created.
type tagged interface {
	applyTags(km *Keymaster) error
}

// Given makes facts true, whatever order they come in: keys, then accounts,
// then their tags and tag metadata, then rules, then deploys and verifies.
// Expectations about the audit log and the targets see only what happens
// afterwards.
func (km *Keymaster) Given(facts ...Fact) {
	km.t.Helper()
	km.Create(facts...)
	km.mark = km.Mark()
}

// Create makes facts true like [Keymaster.Given], as a step of the scenario.
func (km *Keymaster) Create(facts ...Fact) {
	km.t.Helper()
	if fact, err := km.create(facts); err != nil {
		km.fatalf("create %v:\n%s", fact, describeError(err))
	}
}

// create applies facts phase by phase, and returns the one that failed.
func (km *Keymaster) create(facts []Fact) (Fact, error) {
	km.t.Helper()
	for phase := phaseKeys; phase <= phaseStates; phase++ {
		for _, fact := range facts {
			var err error
			if t, ok := fact.(tagged); ok && phase == phaseTags {
				err = t.applyTags(km)
			} else if fact.phase() == phase {
				err = fact.apply(km)
			}
			if err != nil {
				return fact, err
			}
		}
	}
	return nil, nil
}

func (k KeySpec) phase() int { return phaseKeys }
func (k KeySpec) apply(km *Keymaster) error {
	key, err := km.call().CreatePublicKey(k)
	if err == nil {
		km.reg.addKey(k.alias, key.Id)
	}
	return err
}

func (k KeySpec) applyTags(km *Keymaster) error {
	if len(k.tags) == 0 {
		return nil
	}
	return km.call().SetPublicKeyTags(km.keyId(k), k.tags)
}

func (a AccountSpec) phase() int { return phaseAccounts }
func (a AccountSpec) apply(km *Keymaster) error {
	km.scene.declare(a)
	account, err := km.call().CreateAccount(a, stub.SecretValues(km.scene.world.Id(), a.target(), 0))
	if err != nil {
		return err
	}
	km.reg.addAccount(a.alias, account.Id)
	if a.inactive {
		_, err = km.call().SetAccountActive(account.Id, false)
	}
	return err
}

func (a AccountSpec) applyTags(km *Keymaster) error {
	if len(a.tags) == 0 {
		return nil
	}
	return km.call().SetAccountTags(km.accountId(a), a.tags)
}

func (t TagSpec) phase() int { return phaseTags }
func (t TagSpec) apply(km *Keymaster) error {
	return km.call().UpdateTag(t.name, t.color, t.description)
}

func (r RuleSpec) phase() int { return phaseRules }
func (r RuleSpec) apply(km *Keymaster) error {
	rule, err := km.call().CreateRule(r.rule(km))
	if err == nil {
		km.reg.addRule(r, rule.Id)
	}
	return err
}

type deployed []AccountSpec

// Deployed is a fact: accounts have been deployed successfully.
func Deployed(accounts ...AccountSpec) Fact { return deployed(accounts) }

func (d deployed) phase() int { return phaseStates }
func (d deployed) apply(km *Keymaster) error {
	km.t.Helper()
	return km.deployAll(d).failure()
}
func (d deployed) String() string { return fmt.Sprintf("deployed %v", []AccountSpec(d)) }

type verified []AccountSpec

// Verified is a fact: accounts have been verified successfully.
func Verified(accounts ...AccountSpec) Fact { return verified(accounts) }

func (v verified) phase() int { return phaseStates }
func (v verified) apply(km *Keymaster) error {
	km.t.Helper()
	return km.verifyAll(v).failure()
}
func (v verified) String() string { return fmt.Sprintf("verified %v", []AccountSpec(v)) }

// The specs, [deployed] and [verified] implement [Fact].
var (
	_ Fact = KeySpec{}
	_ Fact = AccountSpec{}
	_ Fact = TagSpec{}
	_ Fact = RuleSpec{}
	_ Fact = deployed{}
	_ Fact = verified{}
)

// [KeySpec] and [AccountSpec] implement [tagged].
var (
	_ tagged = KeySpec{}
	_ tagged = AccountSpec{}
)

// --- changing records ---

// Update stores the specs' attributes over the records of the same alias:
// keys and accounts with their tags (by alias, so user and host may change)
// and whether accounts are active, rule expiries and tag metadata.
func (km *Keymaster) Update(facts ...Fact) {
	km.t.Helper()
	for _, fact := range facts {
		if err := km.update(fact); err != nil {
			km.fatalf("update %v:\n%s", fact, describeError(err))
		}
	}
}

// ReplaceSecret stores the system key of generation gen for a, as a user who
// edits it does.
func (km *Keymaster) ReplaceSecret(a AccountSpec, gen int) {
	km.t.Helper()
	if _, err := km.call().UpdateAccount(km.accountId(a), a, stub.SecretValues(km.scene.world.Id(), a.target(), gen)); err != nil {
		km.fatalf("replace the secret of %s:\n%s", a, describeError(err))
	}
}

func (km *Keymaster) update(fact Fact) error {
	km.t.Helper()
	switch f := fact.(type) {
	case KeySpec:
		id := km.keyId(f)
		_, err := km.call().EditPublicKey(id, f)
		return err
	case AccountSpec:
		id := km.accountId(f)
		current, err := km.call().GetAccount(id)
		if err != nil {
			return err
		}
		km.scene.declare(f)
		if _, err = km.call().EditAccount(id, km.accountData(f, secretGen(current))); err != nil {
			return err
		}
		if current.IsActive == f.inactive {
			_, err = km.call().SetAccountActive(id, !f.inactive)
		}
		return err
	case RuleSpec:
		_, err := km.call().UpdateRule(km.ruleIdOrMissing(f), f.until)
		return err
	case TagSpec:
		return f.apply(km)
	}
	return fmt.Errorf("clienttest: cannot update %T", fact)
}

// accountData are the fields of a with the stub system key of generation gen.
func (km *Keymaster) accountData(a AccountSpec, gen int) client.AccountData {
	return client.AccountData{a.user, a.host, a.port, a.description, a.connector, stub.SecretValues(km.scene.world.Id(), a.target(), gen), a.tags, nil}
}

// Delete deletes keys, accounts and rules, each kind in one call.
func (km *Keymaster) Delete(facts ...Fact) {
	km.t.Helper()
	for _, fact := range facts {
		switch f := fact.(type) {
		case KeySpec:
			km.keyId(f)
		case AccountSpec:
			km.accountId(f)
		}
	}
	if err := km.delete(facts); err != nil {
		km.fatalf("delete %v:\n%s", facts, describeError(err))
	}
}

func (km *Keymaster) delete(facts []Fact) error {
	km.t.Helper()
	km.seeRules()
	var keys []client.PublicKeyId
	var accounts []client.AccountId
	var rules []client.RuleId
	for _, fact := range facts {
		switch f := fact.(type) {
		case KeySpec:
			keys = append(keys, km.keyIdOrMissing(f))
		case AccountSpec:
			accounts = append(accounts, km.accountIdOrMissing(f))
		case RuleSpec:
			rules = append(rules, km.ruleIdOrMissing(f))
		default:
			return fmt.Errorf("clienttest: cannot delete %T", fact)
		}
	}
	if len(rules) == 1 {
		if err := km.call().DeleteRule(rules[0]); err != nil {
			return err
		}
	} else if len(rules) > 1 {
		if err := km.call().DeleteRules(rules...); err != nil {
			return err
		}
	}
	if len(keys) > 0 {
		if err := km.call().DeletePublicKeys(keys...); err != nil {
			return err
		}
	}
	if len(accounts) > 0 {
		return km.call().DeleteAccounts(accounts...)
	}
	return nil
}

// Activate makes an account take part in bulk deploys again.
func (km *Keymaster) Activate(a AccountSpec) {
	km.t.Helper()
	if _, err := km.call().SetAccountActive(km.accountId(a), true); err != nil {
		km.fatalf("activate %s:\n%s", a, describeError(err))
	}
}

// Deactivate keeps an account out of bulk deploys.
func (km *Keymaster) Deactivate(a AccountSpec) {
	km.t.Helper()
	if _, err := km.call().SetAccountActive(km.accountId(a), false); err != nil {
		km.fatalf("deactivate %s:\n%s", a, describeError(err))
	}
}

// SetTags gives a key or an account tags as written, which the client
// normalizes; [Keymaster.Update] with a tagged spec is the usual way.
func (km *Keymaster) SetTags(fact Fact, tags ...string) {
	km.t.Helper()
	if err := km.setTags(fact, tags); err != nil {
		km.fatalf("tag %v with %q:\n%s", fact, tags, describeError(err))
	}
}

func (km *Keymaster) setTags(fact Fact, tags []string) error {
	km.t.Helper()
	switch f := fact.(type) {
	case KeySpec:
		return km.call().SetPublicKeyTags(km.keyIdOrMissing(f), tags)
	case AccountSpec:
		return km.call().SetAccountTags(km.accountIdOrMissing(f), tags)
	}
	return fmt.Errorf("clienttest: cannot tag %T", fact)
}

// RenameTag renames a tag everywhere, merging it into newName if that is in
// use.
func (km *Keymaster) RenameTag(oldName, newName string) {
	km.t.Helper()
	if err := km.renameTag(oldName, newName); err != nil {
		km.fatalf("rename tag %s to %s:\n%s", oldName, newName, describeError(err))
	}
}

// renameTag registers the rules first: a rename may merge some away.
func (km *Keymaster) renameTag(oldName, newName string) error {
	km.t.Helper()
	km.seeRules()
	return km.call().RenameTag(oldName, newName)
}

// transactor is a client that can hold a transaction open: the core itself,
// not one behind a server.
type transactor interface {
	WithTransaction(ctx context.Context, fn func(ctx context.Context, c client.Client) error) error
}

// InTransaction runs fn with a Keymaster bound to one transaction, which
// is committed unless fn returns an error. Return [ErrRollback] to roll back
// on purpose. It skips the test for a client without transactions.
func (km *Keymaster) InTransaction(fn func(tx *Keymaster) error) {
	km.t.Helper()
	if err := km.inTransaction(fn); err != nil && !errors.Is(err, ErrRollback) {
		km.fatalf("transaction:\n%s", describeError(err))
	}
}

// ErrRollback rolls a transaction back, see [Keymaster.InTransaction].
var ErrRollback = errors.New("clienttest: roll back")

// inTransaction forgets the ids the transaction registered when it rolls
// back: the database may give them to other records.
func (km *Keymaster) inTransaction(fn func(tx *Keymaster) error) error {
	km.t.Helper()
	tc, ok := km.c.(transactor)
	if !ok {
		km.t.Skipf("%T has no transactions", km.c)
	}
	saved := km.reg.save()
	err := tc.WithTransaction(km.ctx, func(ctx context.Context, c client.Client) error {
		tx := *km
		tx.ctx, tx.c = ctx, c
		return fn(&tx)
	})
	if err != nil {
		km.reg.restore(saved)
	}
	return err
}

// --- targets ---

// Deploy deploys one account, which must succeed.
func (km *Keymaster) Deploy(a AccountSpec) *Outcome {
	km.t.Helper()
	return km.deploy(a).must()
}

func (km *Keymaster) deploy(a AccountSpec) *Outcome {
	km.t.Helper()
	id := km.accountId(a)
	log, err := km.call().DeployAccount(id)
	return km.outcome("deploy "+a.alias, log, err)
}

// DeployAll deploys accounts in one call; each must succeed.
func (km *Keymaster) DeployAll(accounts ...AccountSpec) *Outcome {
	km.t.Helper()
	return km.deployAll(accounts).must()
}

func (km *Keymaster) deployAll(accounts []AccountSpec) *Outcome {
	km.t.Helper()
	ids := km.accountIds(accounts)
	log, err := km.call().DeployAccounts(ids...)
	return km.outcome("deploy "+strings.Join(aliases(accounts), ", "), log, err, ids...)
}

// Verify verifies one account, which must succeed.
func (km *Keymaster) Verify(a AccountSpec) *Outcome {
	km.t.Helper()
	return km.verify(a).must()
}

func (km *Keymaster) verify(a AccountSpec) *Outcome {
	km.t.Helper()
	log, err := km.call().VerifyAccount(km.accountId(a))
	return km.outcome("verify "+a.alias, log, err)
}

// VerifyAll verifies accounts in one call; each must succeed.
func (km *Keymaster) VerifyAll(accounts ...AccountSpec) *Outcome {
	km.t.Helper()
	return km.verifyAll(accounts).must()
}

func (km *Keymaster) verifyAll(accounts []AccountSpec) *Outcome {
	km.t.Helper()
	ids := km.accountIds(accounts)
	log, err := km.call().VerifyAccounts(ids...)
	return km.outcome("verify "+strings.Join(aliases(accounts), ", "), log, err, ids...)
}

// Compare compares accounts in one call and returns the differences of those
// that could be read.
func (km *Keymaster) Compare(accounts ...AccountSpec) ([]client.Difference, *Outcome) {
	km.t.Helper()
	ids := km.accountIds(accounts)
	differences, log, err := km.call().CompareAccounts(ids...)
	return differences, km.outcome("compare "+strings.Join(aliases(accounts), ", "), log, err, ids...)
}

// Rotate replaces the system key of an account with one of keyType ("" for
// the current type), which must succeed.
func (km *Keymaster) Rotate(a AccountSpec, keyType string) *Outcome {
	km.t.Helper()
	return km.rotate(a, keyType).must()
}

// RotateAll is Rotate for several accounts in one call; each must succeed.
func (km *Keymaster) RotateAll(accounts ...AccountSpec) *Outcome {
	km.t.Helper()
	return km.rotateAll(accounts).must()
}

func (km *Keymaster) rotate(a AccountSpec, keyType string) *Outcome {
	km.t.Helper()
	log, err := km.call().RotateAccountKey(km.accountId(a), keyType)
	return km.outcome("rotate the key of "+a.alias, log, err)
}

func (km *Keymaster) rotateAll(accounts []AccountSpec) *Outcome {
	km.t.Helper()
	ids := km.accountIds(accounts)
	log, err := km.call().RotateAccountKeys("", ids...)
	return km.outcome("rotate the keys of "+strings.Join(aliases(accounts), ", "), log, err, ids...)
}

// Decommission removes Keymaster from an account's target and deletes the
// account, which must succeed.
func (km *Keymaster) Decommission(a AccountSpec) *Outcome {
	km.t.Helper()
	return km.decommission(a, false).must()
}

// ForceDecommission deletes an account even if its target cannot be
// cleaned up.
func (km *Keymaster) ForceDecommission(a AccountSpec) *Outcome {
	km.t.Helper()
	return km.decommission(a, true).must()
}

func (km *Keymaster) decommission(a AccountSpec, force bool) *Outcome {
	km.t.Helper()
	km.seeRules()
	log, err := km.call().DecommissionAccount(km.accountId(a), force)
	what := "decommission " + a.alias
	if force {
		what = "force " + what
	}
	return km.outcome(what, log, err)
}

// Maintain runs the database engine's housekeeping.
func (km *Keymaster) Maintain() {
	km.t.Helper()
	if err := km.call().MaintainDatabase(); err != nil {
		km.fatalf("maintain the database:\n%s", describeError(err))
	}
}

// secretGen is the stub system key generation an account's secret holds.
func secretGen(account client.Account) int {
	for _, field := range account.ConnectorSecret {
		if field.Key == "gen" {
			var gen int
			if _, err := fmt.Sscan(field.Value, &gen); err == nil {
				return gen
			}
		}
	}
	return -1
}

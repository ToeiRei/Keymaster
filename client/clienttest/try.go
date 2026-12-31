// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

// Attempt has the actions of a Keymaster that may fail: each returns its
// outcome, which the scenario has to check.
type Attempt struct{ km *Keymaster }

// Try is for actions expected to fail, or whose outcome is the point.
func (km *Keymaster) Try() Attempt { return Attempt{km} }

// Create makes facts true in one transaction: on failure none of them is.
// With [Deployed] or [Verified] among them there is no transaction.
func (a Attempt) Create(facts ...Fact) *Result {
	a.km.t.Helper()
	create := func(km *Keymaster) error {
		_, err := km.create(facts)
		return err
	}
	var err error
	if slices.ContainsFunc(facts, func(f Fact) bool { return f.phase() == phaseStates }) {
		err = create(a.km)
	} else {
		err = a.km.inTransaction(create)
	}
	return a.km.result(fmt.Sprintf("create %v", facts), err)
}

func (a Attempt) Update(fact Fact) *Result {
	a.km.t.Helper()
	return a.km.result(fmt.Sprintf("update %v", fact), a.km.update(fact))
}

// Delete deletes facts; keys and accounts that were never created have ids
// that do not exist.
func (a Attempt) Delete(facts ...Fact) *Result {
	a.km.t.Helper()
	return a.km.result(fmt.Sprintf("delete %v", facts), a.km.delete(facts))
}

// Activate activates an account; one that was never created has an id
// that does not exist.
func (a Attempt) Activate(account AccountSpec) *Result {
	a.km.t.Helper()
	_, err := a.km.call().SetAccountActive(a.km.accountIdOrMissing(account), true)
	return a.km.result("activate "+account.alias, err)
}

func (a Attempt) ListKeys() *Result {
	a.km.t.Helper()
	_, err := a.km.call().ListPublicKeys()
	return a.km.result("list the keys", err)
}

func (a Attempt) ListAccounts() *Result {
	a.km.t.Helper()
	_, err := a.km.call().ListAccounts()
	return a.km.result("list the accounts", err)
}

// ListRules lists the rules, expired ones included.
func (a Attempt) ListRules() *Result {
	a.km.t.Helper()
	_, err := a.km.call().ListRules(true)
	return a.km.result("list the rules", err)
}

func (a Attempt) ListTags() *Result {
	a.km.t.Helper()
	_, err := a.km.call().ListTags()
	return a.km.result("list the tags", err)
}

// CreateKeyFromLine creates a key from a raw authorized_keys line.
func (a Attempt) CreateKeyFromLine(line string) *Result {
	a.km.t.Helper()
	_, err := a.km.call().createPublicKey(line, "", "", Never)
	return a.km.result(fmt.Sprintf("create a key from %q", line), err)
}

// CreateRule creates a raw rule, for sides no [RuleSpec] can express.
func (a Attempt) CreateRule(rule client.Rule) *Result {
	a.km.t.Helper()
	_, err := a.km.call().CreateRule(rule)
	return a.km.result(fmt.Sprintf("create the rule %+v", rule), err)
}

// ChangeRules creates and deletes rules in one call; deleted ones that were
// never created have ids that do not exist.
func (a Attempt) ChangeRules(create, remove []RuleSpec) *Result {
	a.km.t.Helper()
	a.km.seeRules()
	rules := make([]client.Rule, len(create))
	for i, r := range create {
		rules[i] = r.rule(a.km)
	}
	ids := make([]client.RuleId, len(remove))
	for i, r := range remove {
		ids[i] = a.km.ruleIdOrMissing(r)
	}
	return a.km.result(fmt.Sprintf("create the rules %v and delete %v", create, remove), a.km.call().ChangeRules(rules, ids))
}

// SetTags gives a key or an account tags as written, see
// [Keymaster.SetTags].
func (a Attempt) SetTags(fact Fact, tags ...string) *Result {
	a.km.t.Helper()
	return a.km.result(fmt.Sprintf("tag %v with %q", fact, tags), a.km.setTags(fact, tags))
}

// ChangeTags adds and removes tags on facts, all keys or all accounts, in one
// call; ones that were never created have ids that do not exist.
func (a Attempt) ChangeTags(add, remove []string, facts ...Fact) *Result {
	a.km.t.Helper()
	var keys []client.PublicKeyId
	var accounts []client.AccountId
	for _, fact := range facts {
		switch f := fact.(type) {
		case KeySpec:
			keys = append(keys, a.km.keyIdOrMissing(f))
		case AccountSpec:
			accounts = append(accounts, a.km.accountIdOrMissing(f))
		default:
			a.km.fatalf("cannot tag %T", fact)
		}
	}
	var err error
	if len(keys) > 0 {
		err = a.km.call().ChangeKeyTags(keys, add, remove)
	}
	if len(accounts) > 0 {
		err = errors.Join(err, a.km.call().ChangeAccountTags(accounts, add, remove))
	}
	return a.km.result(fmt.Sprintf("add tags %q and remove %q on %v", add, remove, facts), err)
}

// Add creates a key or an account with its tags in one call.
func (a Attempt) Add(fact Fact) *Result {
	a.km.t.Helper()
	var err error
	switch f := fact.(type) {
	case KeySpec:
		var key client.PublicKey
		algorithm, data, _ := strings.Cut(f.Line(), " ")
		data, _, _ = strings.Cut(data, " ")
		if key, err = a.km.call().AddPublicKey(client.NewPublicKey{algorithm, data, f.commentText(), f.description, f.expires, f.tags, false}); err == nil {
			a.km.reg.addKey(f.alias, key.Id)
		}
	case AccountSpec:
		var account client.Account
		a.km.scene.declare(f)
		if account, err = a.km.call().AddAccount(a.km.accountData(f, 0)); err == nil {
			a.km.reg.addAccount(f.alias, account.Id)
		}
	default:
		a.km.fatalf("cannot add %T", fact)
	}
	return a.km.result(fmt.Sprintf("add %v", fact), err)
}

// SetActive activates or deactivates accounts in one call.
func (a Attempt) SetActive(active bool, accounts ...AccountSpec) *Result {
	a.km.t.Helper()
	ids := make([]client.AccountId, len(accounts))
	for i, account := range accounts {
		ids[i] = a.km.accountIdOrMissing(account)
	}
	return a.km.result(fmt.Sprintf("set %v active: %t", accounts, active), a.km.call().SetAccountsActive(active, ids...))
}

// EditTag renames the tag called name to t's name and gives it t's metadata.
func (a Attempt) EditTag(name string, t TagSpec) *Result {
	a.km.t.Helper()
	a.km.seeRules()
	return a.km.result(fmt.Sprintf("edit tag %s into %v", name, t),
		a.km.call().EditTag(name, client.Tag{Name: t.name, Color: t.color, Description: t.description}))
}

// MergeTags merges the tags others into keep.
func (a Attempt) MergeTags(keep string, others ...string) *Result {
	a.km.t.Helper()
	a.km.seeRules()
	return a.km.result(fmt.Sprintf("merge tags %q into %s", others, keep), a.km.call().MergeTags(others, keep))
}

// DeleteTags deletes the tags with the rules using them.
func (a Attempt) DeleteTags(names ...string) *Result {
	a.km.t.Helper()
	a.km.seeRules()
	return a.km.result(fmt.Sprintf("delete tags %q", names), a.km.call().DeleteTags(names...))
}

func (a Attempt) RenameTag(oldName, newName string) *Result {
	a.km.t.Helper()
	return a.km.result("rename tag "+oldName+" to "+newName, a.km.renameTag(oldName, newName))
}

func (a Attempt) InTransaction(fn func(tx *Keymaster) error) *Result {
	a.km.t.Helper()
	return a.km.result("transaction", a.km.inTransaction(fn))
}

func (a Attempt) Deploy(account AccountSpec) *Outcome {
	a.km.t.Helper()
	return a.km.deploy(account)
}

func (a Attempt) DeployAll(accounts ...AccountSpec) *Outcome {
	a.km.t.Helper()
	return a.km.deployAll(accounts)
}

func (a Attempt) Verify(account AccountSpec) *Outcome {
	a.km.t.Helper()
	return a.km.verify(account)
}

func (a Attempt) VerifyAll(accounts ...AccountSpec) *Outcome {
	a.km.t.Helper()
	return a.km.verifyAll(accounts)
}

func (a Attempt) Rotate(account AccountSpec, keyType string) *Outcome {
	a.km.t.Helper()
	return a.km.rotate(account, keyType)
}

func (a Attempt) RotateAll(accounts ...AccountSpec) *Outcome {
	a.km.t.Helper()
	return a.km.rotateAll(accounts)
}

func (a Attempt) Decommission(account AccountSpec) *Outcome {
	a.km.t.Helper()
	return a.km.decommission(account, false)
}

func (a Attempt) ForceDecommission(account AccountSpec) *Outcome {
	a.km.t.Helper()
	return a.km.decommission(account, true)
}

func (a Attempt) Inspect(account AccountSpec) *Inspection {
	a.km.t.Helper()
	return a.km.inspect(account, a.km.bootstrapCredentials())
}

func (a Attempt) InspectWith(account AccountSpec, credentials *client.BootstrapCredentials) *Inspection {
	a.km.t.Helper()
	return a.km.inspect(account, credentials)
}

func (a Attempt) Onboard(i *Inspection, keys ...KeySpec) *Result {
	a.km.t.Helper()
	return a.km.onboard(i, i.indexes(keys))
}

// OnboardSelecting onboards with raw indexes into the inspected keys.
func (a Attempt) OnboardSelecting(i *Inspection, indexes ...int) *Result {
	a.km.t.Helper()
	return a.km.onboard(i, indexes)
}

func (a Attempt) Transfer(account AccountSpec, ttl time.Duration) *Transfer {
	a.km.t.Helper()
	return a.km.transfer(account, ttl, nil)
}

// TransferInto writes the transfer key to w instead of a buffer.
func (a Attempt) TransferInto(account AccountSpec, ttl time.Duration, w io.Writer) *Transfer {
	a.km.t.Helper()
	return a.km.transfer(account, ttl, w)
}

func (a Attempt) Import(s Snapshot) *Result {
	a.km.t.Helper()
	return a.km.result("import", a.km.importData(s))
}

func (a Attempt) Export(opts ...ExportOption) (Snapshot, *Result) {
	a.km.t.Helper()
	s, err := a.km.export(opts)
	return s, a.km.result("export", err)
}

func (a Attempt) BootstrapKey(connectorKey string) *Result {
	_, err := a.km.call().NewBootstrapKey(connectorKey)
	return a.km.result("bootstrap key for "+connectorKey, err)
}

// Open opens another client on km's database, as a second Keymaster
// instance would.
func (a Attempt) Open() *Result {
	c, err := a.km.factory(a.km.ctx, string(a.km.engine), a.km.dsn, Referer)
	if err == nil {
		second := *a.km
		second.c = c
		err = second.call().Close()
	}
	return a.km.result("open a second client on the database", err)
}

// SecretFields asks for the blank secret of a connector.
func (a Attempt) SecretFields(connectorKey string) *Result {
	_, err := a.km.call().ConnectorSecretFields(connectorKey)
	return a.km.result("secret fields of "+connectorKey, err)
}

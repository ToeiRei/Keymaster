// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"slices"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/clienttest/stub"
)

// Inspection is a host inspected for onboarding an account.
type Inspection struct {
	*Result
	km      *Keymaster
	account AccountSpec
	host    client.HostInspection
	log     *ProgressLog
	// secrets are the credential slices handed to the client, to check they
	// were wiped.
	secrets [][]byte
}

// bootstrapCredentials are credentials that log in to any stub target.
func (km *Keymaster) bootstrapCredentials() *client.BootstrapCredentials {
	return &client.BootstrapCredentials{Password: []byte(km.scene.world.Id() + "-bootstrap-password")}
}

// Inspect inspects the target of account for onboarding, which must
// succeed. The account's description is what Onboard stores.
func (km *Keymaster) Inspect(a AccountSpec) *Inspection {
	km.t.Helper()
	return km.InspectWith(a, km.bootstrapCredentials())
}

// InspectWith is [Keymaster.Inspect] with the given credentials.
func (km *Keymaster) InspectWith(a AccountSpec, credentials *client.BootstrapCredentials) *Inspection {
	km.t.Helper()
	i := km.inspect(a, credentials)
	i.checked = true
	if i.err != nil {
		km.fatalf("%s failed:\n%s", i.what, describeError(i.err))
	}
	return i
}

func (km *Keymaster) inspect(a AccountSpec, credentials *client.BootstrapCredentials) *Inspection {
	km.t.Helper()
	km.scene.declare(a)
	var secrets [][]byte
	if credentials != nil {
		secrets = [][]byte{credentials.PrivateKey, credentials.Passphrase, credentials.Password}
	}
	host, log, err := km.call().InspectHost(a, credentials)
	log.km = km
	return &Inspection{km.result("inspect "+a.alias, err), km, a, host, log, secrets}
}

// Progress is what the inspection reported.
func (i *Inspection) Progress() *ProgressLog { return i.log }

// As is the inspection onboarded as account instead, for a second attempt
// after one that failed, such as with a bad tag. account must be on the same
// target.
func (i *Inspection) As(account AccountSpec) *Inspection {
	as := *i
	as.account = account
	return &as
}

// ShouldFind checks the inspection found exactly keys, as the target holds
// them.
func (i *Inspection) ShouldFind(keys ...KeySpec) {
	i.km.t.Helper()
	var got []string
	for _, key := range i.host.Keys {
		got = append(got, describeKey(key))
	}
	var want []string
	for _, k := range keys {
		want = append(want, describeRecord(k.Record()))
	}
	if diff := setDiff(want, got); diff != "" {
		i.km.errorf("inspecting %s found other keys:\n%s", i.account, diff)
	}
}

// ShouldSkip checks the inspection found lines it cannot import.
func (i *Inspection) ShouldSkip(lines ...string) {
	i.km.t.Helper()
	if diff := setDiff(lines, i.host.Skipped); diff != "" {
		i.km.errorf("inspecting %s skipped other lines:\n%s", i.account, diff)
	}
}

// ShouldHaveWipedCredentials checks the client wiped what it was handed.
func (i *Inspection) ShouldHaveWipedCredentials() {
	i.km.t.Helper()
	for _, secret := range i.secrets {
		if slices.ContainsFunc(secret, func(b byte) bool { return b != 0 }) {
			i.km.errorf("inspecting %s left credentials in memory", i.account)
		}
	}
}

// indexes are the positions of keys among the inspected keys; a key that
// was not found fails the test.
func (i *Inspection) indexes(keys []KeySpec) []int {
	i.km.t.Helper()
	var indexes []int
	for _, k := range keys {
		index := slices.IndexFunc(i.host.Keys, func(key client.PublicKey) bool { return key.Data == k.Data() })
		if index < 0 {
			i.km.fatalf("inspecting %s did not find %s to select", i.account, k)
		}
		indexes = append(indexes, index)
	}
	return indexes
}

// Onboard onboards the inspected account, importing the selected keys,
// which must succeed.
func (km *Keymaster) Onboard(i *Inspection, keys ...KeySpec) {
	km.t.Helper()
	r := km.onboard(i, i.indexes(keys))
	r.checked = true
	if r.err != nil {
		km.fatalf("%s failed:\n%s", r.what, describeError(r.err))
	}
}

func (km *Keymaster) onboard(i *Inspection, indexes []int) *Result {
	km.t.Helper()
	account, _, err := km.call().OnboardAccount(i.host.Id, i.account.description, i.account.tags, indexes)
	if err == nil {
		km.reg.addAccount(i.account.alias, account.Id)
	}
	return km.result("onboard "+i.account.alias, err)
}

// CancelOnboarding drops an inspection.
func (km *Keymaster) CancelOnboarding(i *Inspection) {
	km.call().CancelOnboarding(i.host.Id)
}

// BootstrapKey generates a throwaway key of the stub connector.
func (km *Keymaster) BootstrapKey() client.BootstrapKey {
	km.t.Helper()
	key, err := km.call().NewBootstrapKey(stub.Key)
	if err != nil {
		km.fatalf("generate a bootstrap key:\n%s", describeError(err))
	}
	return key
}

// ShouldHandOutBootstrapKey checks the throwaway key of the stub connector
// is the pair it generates.
func (km *Keymaster) ShouldHandOutBootstrapKey(privateKey, authorizedKey string) {
	km.t.Helper()
	key := km.BootstrapKey()
	if string(key.PrivateKey) != privateKey || key.AuthorizedKey != authorizedKey {
		km.errorf("bootstrap key is %q / %q, want %q / %q", key.PrivateKey, key.AuthorizedKey, privateKey, authorizedKey)
	}
}

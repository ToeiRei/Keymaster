// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"crypto/ed25519"
	"crypto/sha256"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/toeirei/keymaster/v2/client/clienttest/stub"
	"github.com/toeirei/keymaster/v2/connector"
)

// KeySpec is a public key as a scenario declares it. Its alias is its
// identity: the key material is derived from it, so Key("alice") is the same
// key in every database. Modifiers return a changed copy.
type KeySpec struct {
	alias       string
	comment     string
	commented   bool
	description string
	expires     time.Time
	tags        []string
}

// Key declares the key alias, commented with its alias, untagged and never
// expiring.
func Key(alias string) KeySpec { return KeySpec{alias: alias} }

// Tagged gives the key tags, which replace those it had. Declare them as the
// client stores them: normalized and sorted.
func (k KeySpec) Tagged(tags ...string) KeySpec { k.tags = tags; return k }

// Expires makes the key expire at; [Never] takes it back.
func (k KeySpec) Expires(at time.Time) KeySpec { k.expires = at; return k }

// Described gives the key a description.
func (k KeySpec) Described(text string) KeySpec { k.description = text; return k }

// Comment replaces the key's comment, which is its alias by default.
func (k KeySpec) Comment(comment string) KeySpec {
	k.comment, k.commented = comment, true
	return k
}

// Until pairs the key with an expiry where a list of keys is expected.
func (k KeySpec) Until(at time.Time) KeyUntil { return KeyUntil{k, at} }

func (k KeySpec) Alias() string { return k.alias }

func (k KeySpec) String() string { return k.alias }

func (k KeySpec) commentText() string {
	if k.commented {
		return k.comment
	}
	return k.alias
}

// Algorithm and Data are the key material.
func (k KeySpec) Algorithm() string { return material(k.alias).algorithm }
func (k KeySpec) Data() string      { return material(k.alias).data }

// Line is the key as an authorized_keys line.
func (k KeySpec) Line() string { return k.Algorithm() + " " + k.Data() + " " + k.alias }

// Record is the key as a target carries it.
func (k KeySpec) Record() connector.DeployRecord {
	return connector.DeployRecord{k.Algorithm(), k.Data(), k.commentText(), false, k.expires}
}

type keyMaterial struct{ algorithm, data string }

var (
	materials     sync.Map // alias -> keyMaterial
	aliasesByData sync.Map // data -> alias
)

// material derives the key of alias from a seed, so it is stable everywhere.
func material(alias string) keyMaterial {
	if m, ok := materials.Load(alias); ok {
		return m.(keyMaterial)
	}
	seed := sha256.Sum256([]byte("clienttest/" + alias))
	public, err := ssh.NewPublicKey(ed25519.NewKeyFromSeed(seed[:]).Public())
	if err != nil {
		panic(err)
	}
	algorithm, data, _ := strings.Cut(strings.TrimSpace(string(ssh.MarshalAuthorizedKey(public))), " ")
	m := keyMaterial{algorithm, data}
	materials.Store(alias, m)
	aliasesByData.Store(data, alias)
	return m
}

// aliasOfData is the alias of a declared key's material.
func aliasOfData(data string) (string, bool) {
	alias, ok := aliasesByData.Load(data)
	if !ok {
		return "", false
	}
	return alias.(string), true
}

// AccountSpec is an account on a stub target as a scenario declares it: by
// default root@<alias>.example:22, active. Its alias is its identity, its
// user, host and port are its identity in the database. Modifiers return a
// changed copy.
type AccountSpec struct {
	alias       string
	user        string
	host        string
	port        int
	description string
	inactive    bool
	connector   string
	tags        []string
}

// Account declares the account alias.
func Account(alias string) AccountSpec {
	return AccountSpec{alias: alias, user: "root", host: alias + ".example", port: 22, connector: stub.Key}
}

func (a AccountSpec) User(user string) AccountSpec      { a.user = user; return a }
func (a AccountSpec) Host(host string) AccountSpec      { a.host = host; return a }
func (a AccountSpec) Port(port int) AccountSpec         { a.port = port; return a }
func (a AccountSpec) Described(text string) AccountSpec { a.description = text; return a }
func (a AccountSpec) Inactive() AccountSpec             { a.inactive = true; return a }
func (a AccountSpec) Active() AccountSpec               { a.inactive = false; return a }
func (a AccountSpec) OnAnotherConnector() AccountSpec   { a.connector = stub.OtherKey; return a }

// Tagged gives the account tags, see [KeySpec.Tagged].
func (a AccountSpec) Tagged(tags ...string) AccountSpec { a.tags = tags; return a }

func (a AccountSpec) Alias() string      { return a.alias }
func (a AccountSpec) String() string     { return a.alias }
func (a AccountSpec) target() string     { return stub.TargetName(a.user, a.host, a.port) }
func (a AccountSpec) connection() string { return fmt.Sprintf("%s@%s:%d", a.user, a.host, a.port) }

// KeyRef is a key as a target receives it: a [KeySpec] never expires, a
// [KeyUntil] at its time, and [ForAllAccounts] marks one a rule for all
// accounts gives.
type KeyRef interface {
	record() connector.DeployRecord
}

// KeyUntil is a key with an expiry, see [KeySpec.Until].
type KeyUntil struct {
	key KeySpec
	at  time.Time
}

func (k KeySpec) record() connector.DeployRecord {
	r := k.Record()
	r.ExpiresAt = Never
	return r
}

func (k KeyUntil) record() connector.DeployRecord {
	r := k.key.Record()
	r.ExpiresAt = k.at
	return r
}

type forAllAccounts struct{ KeyRef }

// ForAllAccounts marks a key a rule for all accounts gives.
func ForAllAccounts(k KeyRef) KeyRef { return forAllAccounts{k} }

func (k forAllAccounts) record() connector.DeployRecord {
	r := k.KeyRef.record()
	r.IsGlobal = true
	return r
}

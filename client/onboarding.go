// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/toeirei/keymaster/v2/i18n"
)

// OnboardingConnector is the only connector onboarding offers so far.
const OnboardingConnector = "ssh"

// OnboardMethod is how Keymaster logs in once to take a host over.
type OnboardMethod string

const (
	OnboardAgent    OnboardMethod = "agent"
	OnboardPassword OnboardMethod = "password"
	OnboardKey      OnboardMethod = "key"
	// OnboardManual logs in with a bootstrap key the user adds to the host.
	OnboardManual OnboardMethod = "manual"
	// OnboardLater adds the account without logging in; the first deploy
	// takes the host over.
	OnboardLater OnboardMethod = "later"
)

// OnboardMethods are the methods in the order a UI offers them.
var OnboardMethods = []OnboardMethod{OnboardAgent, OnboardPassword, OnboardKey, OnboardManual, OnboardLater}

// Onboarding is what the user tells about a host to take over.
type Onboarding struct {
	Method            OnboardMethod
	Host              string
	Port              int
	User, Description string
	Tags              []string
	// Password, or PrivateKey with its Passphrase, log in once.
	Password, PrivateKey, Passphrase string
	// LoginKey is the key Keymaster keeps with OnboardLater; empty generates one.
	LoginKey, LoginPassphrase string
}

// Trimmed is o without surrounding spaces in host, user and description.
func (o Onboarding) Trimmed() Onboarding {
	o.Host, o.User, o.Description = strings.TrimSpace(o.Host), strings.TrimSpace(o.User), strings.TrimSpace(o.Description)
	return o
}

// Target names the account to be, user@host.
func (o Onboarding) Target() string { return Address(o.User, o.Host, o.Port) }

// Server is the host whose authorized_keys the manual method changes, with
// the port where it is not 22: a second sshd (e.g. Gitea's) has its own.
func (o Onboarding) Server() string {
	if o.Port == 22 {
		return o.Host
	}
	return net.JoinHostPort(o.Host, strconv.Itoa(o.Port))
}

// Credentials are what InspectHost logs in with for the agent, password and
// key methods; it wipes them.
func (o Onboarding) Credentials() *BootstrapCredentials {
	switch o.Method {
	case OnboardPassword:
		return &BootstrapCredentials{Password: []byte(o.Password)}
	case OnboardKey:
		return &BootstrapCredentials{PrivateKey: []byte(o.PrivateKey), Passphrase: []byte(o.Passphrase)}
	}
	return &BootstrapCredentials{UseAgent: true}
}

// AddLater stores the account of o without logging in. Without a login key
// it generates one and returns its authorized_keys line, which the host
// needs before the first deploy; the private key is wiped from memory.
func AddLater(ctx context.Context, cl Client, o Onboarding) (Account, string, error) {
	secret := map[string]string{"private_key": o.LoginKey, "passphrase": o.LoginPassphrase}
	line := ""
	if strings.TrimSpace(o.LoginKey) == "" {
		generated, err := cl.NewBootstrapKey(ctx, OnboardingConnector)
		if err != nil {
			return Account{}, "", err
		}
		secret["private_key"], line = string(generated.PrivateKey), generated.AuthorizedKey
		clear(generated.PrivateKey)
	}
	a, err := cl.AddAccount(ctx, AccountData{o.User, o.Host, o.Port, o.Description, OnboardingConnector, secret, o.Tags, nil})
	return a, line, err
}

// KeyLabel names a key found on a host by the end of its data.
func KeyLabel(k PublicKey) string {
	tail := k.Data
	if len(tail) > 8 {
		tail = tail[len(tail)-8:]
	}
	return strings.TrimSpace(fmt.Sprintf("%s …%s %s", k.Algorithm, tail, k.Comment))
}

// FoundKeyLabel is [KeyLabel] for the i-th key found on a host, with what to
// know before keeping it.
func FoundKeyLabel(in HostInspection, i int) string {
	label := KeyLabel(in.Keys[i])
	if i >= len(in.Checks) {
		return label
	}
	var notes []string
	c := in.Checks[i]
	if !c.Known {
		notes = append(notes, i18n.T("onboarding.key_new"))
	}
	if c.Weak {
		notes = append(notes, i18n.T("onboarding.key_weak"))
	}
	if c.Spreads {
		notes = append(notes, i18n.T("onboarding.key_spreads", c.Reaches))
	}
	if len(notes) == 0 {
		return label
	}
	return label + " (" + strings.Join(notes, "; ") + ")"
}

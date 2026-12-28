// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/remote"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/util/sshagent"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/term"
)

// connectServer logs in to the server of a profile.
func connectServer(ctx context.Context, r config.ConfigRemote) (client.Client, error) {
	device, err := deviceKey(r.Identity)
	if err != nil {
		return nil, fmt.Errorf("the key of this device: %w", err)
	}
	c, err := remote.Dial(ctx, r.URL, remote.Options{Referer: cliAuditReferrer(), Login: &remote.Login{Device: device, Server: r.Fingerprint}})
	if err != nil {
		return nil, err
	}
	// the interactive frontends ask in their own way later
	client.OnPassword(c, func(_ context.Context, wrong error) (string, error) {
		if wrong != nil {
			_, _ = fmt.Fprintln(os.Stderr, wrong)
		}
		password, err := readSecret("Server password: ")
		if errors.Is(err, errNoTerminal) {
			return "", client.ErrPasswordNeeded
		}
		return password, err
	})
	return c, nil
}

var errNoTerminal = errors.New("this needs a terminal")

// readSecret asks on the terminal without showing the answer.
func readSecret(prompt string) (string, error) {
	in := int(os.Stdin.Fd())
	if !term.IsTerminal(in) {
		return "", errNoTerminal
	}
	_, _ = fmt.Fprint(os.Stderr, prompt)
	secret, err := term.ReadPassword(in)
	_, _ = fmt.Fprintln(os.Stderr)
	if errors.Is(err, io.EOF) {
		return "", context.Canceled
	}
	return string(secret), err
}

// agentIdentity as the identity of a profile takes the key from the SSH
// agent; with several, its fingerprint follows after a colon.
const agentIdentity = "agent"

// deviceKey finds the key a profile names: a private key file, whose key the
// SSH agent may hold instead, or one of the agent's.
func deviceKey(identity string) (ssh.Signer, error) {
	if identity == agentIdentity || strings.HasPrefix(identity, agentIdentity+":") {
		keys, err := agentKeys()
		if err != nil {
			return nil, err
		}
		_, fingerprint, chosen := strings.Cut(identity, ":")
		var names []string
		for _, k := range keys {
			f := ssh.FingerprintSHA256(k)
			if chosen && f == fingerprint || !chosen && len(keys) == 1 {
				return agentSigner{k}, nil
			}
			names = append(names, agentIdentity+":"+f)
		}
		if chosen || len(keys) == 0 {
			return nil, errors.New("the SSH agent does not have it")
		}
		return nil, fmt.Errorf("the SSH agent has several keys; name one: %s", strings.Join(names, ", "))
	}

	path := strings.TrimSuffix(identity, ".pub")
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		path = filepath.Join(home, rest)
	}
	raw, readErr := os.ReadFile(path)
	defer clear(raw)
	signer, err := ssh.ParsePrivateKey(raw)
	if err == nil {
		return signer, nil
	}
	missing, encrypted := errors.AsType[*ssh.PassphraseMissingError](err)
	var public ssh.PublicKey
	if encrypted {
		public = missing.PublicKey
	}
	if line, err := os.ReadFile(path + ".pub"); err == nil {
		public, _, _, _, _ = ssh.ParseAuthorizedKey(line)
	}
	if public != nil {
		if keys, err := agentKeys(); err == nil {
			for _, k := range keys {
				if string(k.Marshal()) == string(public.Marshal()) {
					return agentSigner{k}, nil
				}
			}
		}
	}
	if readErr != nil {
		return nil, readErr
	}
	if !encrypted {
		return nil, fmt.Errorf("%w (a key on a security token works through the SSH agent)", err)
	}
	passphrase, err := readSecret("Passphrase for " + path + ": ")
	if errors.Is(err, errNoTerminal) {
		return nil, errors.New("it has a passphrase; add it to the SSH agent with ssh-add")
	}
	if err != nil {
		return nil, err
	}
	return ssh.ParsePrivateKeyWithPassphrase(raw, []byte(passphrase))
}

func withAgent[T any](fn func(agent.Agent) (T, error)) (t T, err error) {
	a := sshagent.Dial()
	if a == nil {
		return t, errors.New("no SSH agent is running")
	}
	return fn(a)
}

// agentKeys are the keys of the SSH agent.
func agentKeys() ([]ssh.PublicKey, error) {
	return withAgent(func(a agent.Agent) ([]ssh.PublicKey, error) {
		found, err := a.List()
		if err != nil {
			return nil, err
		}
		var keys []ssh.PublicKey
		for _, k := range found {
			if public, err := ssh.ParsePublicKey(k.Blob); err == nil {
				if _, certificate := public.(*ssh.Certificate); !certificate {
					keys = append(keys, public)
				}
			}
		}
		return keys, nil
	})
}

// agentSigner signs with a key of the SSH agent, found again each time: a
// frontend may run for days, and the agent may not.
type agentSigner struct{ public ssh.PublicKey }

// agentSigner implements [ssh.AlgorithmSigner]
var _ ssh.AlgorithmSigner = agentSigner{}

func (s agentSigner) PublicKey() ssh.PublicKey { return s.public }

func (s agentSigner) Sign(_ io.Reader, data []byte) (*ssh.Signature, error) {
	return s.SignWithAlgorithm(nil, data, "")
}

func (s agentSigner) SignWithAlgorithm(_ io.Reader, data []byte, algorithm string) (*ssh.Signature, error) {
	return withAgent(func(a agent.Agent) (*ssh.Signature, error) {
		extended, ok := a.(agent.ExtendedAgent)
		if !ok {
			return a.Sign(s.public, data)
		}
		var flags agent.SignatureFlags
		if algorithm == ssh.KeyAlgoRSASHA512 {
			flags = agent.SignatureFlagRsaSha512
		}
		return extended.SignWithFlags(s.public, data, flags)
	})
}

// checkServer completes the server of a profile: the address as it is used,
// and that the fingerprint is the server's. Without one it fails and tells
// what to compare.
func checkServer(ctx context.Context, r config.ConfigRemote) (config.ConfigRemote, error) {
	address, err := remote.CheckURL(r.URL)
	if err != nil {
		return r, err
	}
	r.URL = address
	if r.Fingerprint != "" {
		return r, nil
	}
	found, err := remote.Inspect(ctx, r.URL)
	if err != nil {
		return r, err
	}
	return r, unconfirmed{found}
}

// unconfirmed is a server whose fingerprint the user has to compare.
type unconfirmed struct{ fingerprint string }

func (e unconfirmed) Error() string {
	return i18n.T("profiles.unconfirmed", e.fingerprint)
}

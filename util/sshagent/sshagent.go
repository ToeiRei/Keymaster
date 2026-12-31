// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package sshagent reaches the SSH agent of the user and lends out the two
// things another process may do with it: list the keys and sign.
package sshagent

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/toeirei/keymaster/v2/util/sshsig"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// Lender lets others list the keys of an agent and sign with them; adding,
// removing and locking keys stays out of reach.
type Lender struct{ agent agent.Agent }

// Lend is a Lender for a.
func Lend(a agent.Agent) *Lender { return &Lender{a} }

// Keys are the public keys in SSH wire format.
func (l *Lender) Keys() ([][]byte, error) {
	keys, err := l.agent.List()
	if err != nil {
		return nil, err
	}
	blobs := make([][]byte, len(keys))
	for i, k := range keys {
		blobs[i] = k.Blob
	}
	return blobs, nil
}

// Sign signs data with the key of the public key and returns the signature in
// SSH wire format. algorithm chooses among those of an RSA key. It refuses
// signatures that are not for a login on a host: a server could use them to
// log in elsewhere as this device.
func (l *Lender) Sign(key, data []byte, algorithm string) ([]byte, error) {
	if bytes.HasPrefix(data, []byte(sshsig.Magic)) {
		return nil, errors.New("the SSH agent is lent for logins on hosts only")
	}
	public, err := ssh.ParsePublicKey(key)
	if err != nil {
		return nil, err
	}
	var flags agent.SignatureFlags
	switch algorithm {
	case ssh.KeyAlgoRSASHA256, ssh.CertAlgoRSASHA256v01:
		flags = agent.SignatureFlagRsaSha256
	case ssh.KeyAlgoRSASHA512, ssh.CertAlgoRSASHA512v01:
		flags = agent.SignatureFlagRsaSha512
	}
	var signature *ssh.Signature
	if extended, ok := l.agent.(agent.ExtendedAgent); ok {
		signature, err = extended.SignWithFlags(public, data, flags)
	} else if flags != 0 {
		return nil, fmt.Errorf("the SSH agent cannot sign with %s", algorithm)
	} else {
		signature, err = l.agent.Sign(public, data)
	}
	if err != nil {
		return nil, err
	}
	return ssh.Marshal(signature), nil
}

// Borrowed is what [Signers] needs of an agent that is somewhere else; a
// [Lender] on the other side answers it.
type Borrowed interface {
	Keys() ([][]byte, error)
	Sign(key, data []byte, algorithm string) ([]byte, error)
}

// *[Lender] implements [Borrowed]
var _ Borrowed = (*Lender)(nil)

// Signers are the keys of b for a login; keys of unknown types are left out.
func Signers(b Borrowed) ([]ssh.Signer, error) {
	blobs, err := b.Keys()
	if err != nil {
		return nil, err
	}
	var signers []ssh.Signer
	for _, blob := range blobs {
		if public, err := ssh.ParsePublicKey(blob); err == nil {
			signers = append(signers, signer{b, public})
		}
	}
	return signers, nil
}

type signer struct {
	from   Borrowed
	public ssh.PublicKey
}

// signer implements [ssh.AlgorithmSigner]
var _ ssh.AlgorithmSigner = signer{}

func (s signer) PublicKey() ssh.PublicKey { return s.public }

func (s signer) Sign(_ io.Reader, data []byte) (*ssh.Signature, error) {
	return s.SignWithAlgorithm(nil, data, "")
}

func (s signer) SignWithAlgorithm(_ io.Reader, data []byte, algorithm string) (*ssh.Signature, error) {
	wire, err := s.from.Sign(s.public.Marshal(), data, algorithm)
	if err != nil {
		return nil, err
	}
	signature := new(ssh.Signature)
	if err := ssh.Unmarshal(wire, signature); err != nil {
		return nil, err
	}
	return signature, nil
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package sshsig signs messages with SSH keys as "ssh-keygen -Y sign" does,
// so a signature for one purpose is worth nothing for another, such as the
// login on a host.
package sshsig

import (
	"crypto/rand"
	"crypto/sha512"
	"errors"
	"slices"

	"golang.org/x/crypto/ssh"
)

// Magic starts everything signed in this format, and nothing that SSH signs
// for a login on a host.
const Magic = "SSHSIG"

var errInvalid = errors.New("invalid signature")

// signed is what the key signs for message.
func signed(namespace string, message []byte) []byte {
	hash := sha512.Sum512(message)
	return append([]byte(Magic), ssh.Marshal(struct {
		Namespace, Reserved, HashAlgorithm string
		Hash                               []byte
	}{namespace, "", "sha512", hash[:]})...)
}

// algorithms are those a key may sign with, best first: RSA keys not with
// SHA-1.
func algorithms(key ssh.PublicKey) []string {
	if key.Type() == ssh.KeyAlgoRSA {
		return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
	}
	return []string{key.Type()}
}

// Sign signs message for namespace and returns the signature in SSH wire
// format.
func Sign(signer ssh.Signer, namespace string, message []byte) ([]byte, error) {
	data := signed(namespace, message)
	var signature *ssh.Signature
	var err error
	if s, ok := signer.(ssh.AlgorithmSigner); ok {
		signature, err = s.SignWithAlgorithm(rand.Reader, data, algorithms(signer.PublicKey())[0])
	} else {
		signature, err = signer.Sign(rand.Reader, data)
	}
	if err != nil {
		return nil, err
	}
	return ssh.Marshal(signature), nil
}

// Verify checks that key signed message for namespace.
func Verify(key ssh.PublicKey, namespace string, message, signature []byte) error {
	var s ssh.Signature
	if err := ssh.Unmarshal(signature, &s); err != nil {
		return errInvalid
	}
	if !slices.Contains(algorithms(key), s.Format) {
		return errInvalid
	}
	return key.Verify(signed(namespace, message), &s)
}

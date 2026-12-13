// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file generates the keys Keymaster logs in with.
package ssh

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/pem"
	"strings"

	"github.com/toeirei/keymaster/v2/i18n"
	"golang.org/x/crypto/ssh"
)

// keyType is a type of system key Keymaster can generate.
type keyType struct {
	// name is what the user picks, following ssh-keygen -t where it has one.
	name string
	// algorithm is the type as written in authorized_keys.
	algorithm string
	// since is the first OpenSSH release whose sshd can accept the type.
	since    openSSHRelease
	generate func() (crypto.PrivateKey, error)
}

// keyTypes lists the available types, the default first.
var keyTypes = []keyType{
	{"ed25519", ssh.KeyAlgoED25519, openSSHRelease{6, 5}, func() (crypto.PrivateKey, error) {
		_, key, err := ed25519.GenerateKey(rand.Reader)
		return key, err
	}},
	{"ecdsa-p384", ssh.KeyAlgoECDSA384, openSSHRelease{5, 7}, func() (crypto.PrivateKey, error) {
		return ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	}},
	// Post-quantum hybrid. OpenSSH 10.4 and 10.5 have an experimental variant
	// under another name, ssh-mldsa44-ed25519@openssh.com, and reject this one.
	{"mldsa44-ed25519", ssh.KeyAlgoMLDSA44Ed25519, openSSHRelease{10, 6}, func() (crypto.PrivateKey, error) {
		return ssh.GenerateCompositeKey(ssh.KeyAlgoMLDSA44Ed25519)
	}},
}

// rotatedKeyType returns the type of the key that replaces oldPublicKey: the
// one called name or, if name is empty, the same type again. A type Keymaster
// cannot generate, such as RSA, is replaced by the default.
func rotatedKeyType(name, oldPublicKey string) (keyType, error) {
	algorithm, _, _ := strings.Cut(oldPublicKey, " ")
	names := make([]string, len(keyTypes))
	for i, t := range keyTypes {
		if t.name == name || name == "" && t.algorithm == algorithm {
			return t, nil
		}
		names[i] = t.name
	}
	if name == "" {
		return keyTypes[0], nil
	}
	return keyType{}, i18n.NewError("errors.connector.unknown_key_type", name, strings.Join(names, ", "))
}

// newKeyPair generates an unencrypted key of type t: the PEM private key, the
// public key in authorized_keys format without a trailing newline, and a signer
// for it.
func newKeyPair(t keyType) (privatePEM []byte, publicLine string, signer ssh.Signer, err error) {
	privateKey, err := t.generate()
	if err != nil {
		return nil, "", nil, i18n.WrapError(err, "errors.connector.generate_key")
	}
	block, err := ssh.MarshalPrivateKey(privateKey, "")
	if err != nil {
		return nil, "", nil, i18n.WrapError(err, "errors.connector.generate_key")
	}
	signer, err = ssh.NewSignerFromKey(privateKey)
	if err != nil {
		return nil, "", nil, i18n.WrapError(err, "errors.connector.generate_key")
	}
	return pem.EncodeToMemory(block), strings.TrimSuffix(string(ssh.MarshalAuthorizedKey(signer.PublicKey())), "\n"), signer, nil
}

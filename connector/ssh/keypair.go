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
	"crypto/rsa"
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
	generate  func() (crypto.PrivateKey, error)
}

// rsaKeyBits is the size of generated RSA keys.
const rsaKeyBits = 3072

// keyTypes lists the available types in the order Keymaster prefers them, the
// default first. The post-quantum type is last: older servers that do not name
// it may refuse it.
var keyTypes = []keyType{
	{"ed25519", ssh.KeyAlgoED25519, func() (crypto.PrivateKey, error) {
		_, key, err := ed25519.GenerateKey(rand.Reader)
		return key, err
	}},
	{"ecdsa-p384", ssh.KeyAlgoECDSA384, func() (crypto.PrivateKey, error) {
		return ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	}},
	{"ecdsa-p256", ssh.KeyAlgoECDSA256, func() (crypto.PrivateKey, error) {
		return ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	}},
	// For older and embedded servers. It signs with rsa-sha2-512 or
	// rsa-sha2-256 where the server names them.
	{"rsa", ssh.KeyAlgoRSA, func() (crypto.PrivateKey, error) {
		return rsa.GenerateKey(rand.Reader, rsaKeyBits)
	}},
	// Post-quantum hybrid. OpenSSH 10.4 and 10.5 have an experimental variant
	// under another name, ssh-mldsa44-ed25519@openssh.com, and reject this one.
	{"mldsa44-ed25519", ssh.KeyAlgoMLDSA44Ed25519, func() (crypto.PrivateKey, error) {
		return ssh.GenerateCompositeKey(ssh.KeyAlgoMLDSA44Ed25519)
	}},
}

// chooseKeyType picks the type of a new system key for a target that sent
// algs as its server-sig-algs list; authenticatedWith is the type of the key
// the current login used, or empty. A list that settles the question (see
// [listsKeyType]) gives the first type in [keyTypes] it names, or the default
// if it names none (the login check after writing then decides). Otherwise the
// default is used, never the post-quantum type: a server that does not say
// may be too old for it.
func chooseKeyType(algs []string, authenticatedWith string) keyType {
	for _, t := range keyTypes {
		if settled, accepted := listsKeyType(algs, authenticatedWith, t.algorithm); !settled {
			break
		} else if accepted {
			return t
		}
	}
	return keyTypes[0]
}

// keyTypeOf returns the generated type whose keys are written as algorithm.
func keyTypeOf(algorithm string) (keyType, bool) {
	for _, t := range keyTypes {
		if t.algorithm == algorithm {
			return t, true
		}
	}
	return keyType{}, false
}

// rotatedKeyType returns the type of the key that replaces oldPublicKey: the
// one called name or, if name is empty, the same type again, which the target
// has already accepted. A type Keymaster cannot generate, such as DSA, is
// replaced by the default.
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

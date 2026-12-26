// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package rpc

import (
	"github.com/toeirei/keymaster/v2/util/sshsig"
	"golang.org/x/crypto/ssh"
)

// Login is what both sides sign when a device logs in; see the calls
// StartLogin and Login. The keys are in SSH wire format. As both keys are in
// it, neither side can use the signature elsewhere.
type Login struct{ Challenge, Nonce, ServerKey, DeviceKey []byte }

const (
	loginNamespace   = "login@keymaster"
	welcomeNamespace = "welcome@keymaster"
)

// Prove signs for the device.
func (l Login) Prove(device ssh.Signer) ([]byte, error) {
	return sshsig.Sign(device, loginNamespace, ssh.Marshal(l))
}

// Check verifies what the device signed.
func (l Login) Check(signature []byte) error {
	return check(l.DeviceKey, loginNamespace, ssh.Marshal(l), signature)
}

// Welcome signs for the server, once it knows the device.
func (l Login) Welcome(server ssh.Signer, session string) ([]byte, error) {
	return sshsig.Sign(server, welcomeNamespace, append(ssh.Marshal(l), ssh.Marshal(struct{ Session string }{session})...))
}

// CheckWelcome verifies what the server signed.
func (l Login) CheckWelcome(session string, signature []byte) error {
	return check(l.ServerKey, welcomeNamespace, append(ssh.Marshal(l), ssh.Marshal(struct{ Session string }{session})...), signature)
}

func check(wire []byte, namespace string, message, signature []byte) error {
	key, err := ssh.ParsePublicKey(wire)
	if err != nil {
		return err
	}
	return sshsig.Verify(key, namespace, message, signature)
}

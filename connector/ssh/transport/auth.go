// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package transport

import (
	"github.com/toeirei/keymaster/v2/i18n"
	"golang.org/x/crypto/ssh"
)

// AgentAuthMethod returns an auth method backed by the local SSH agent, or nil
// when no agent is reachable.
func AgentAuthMethod() ssh.AuthMethod {
	agentClient := sshAgentGetter()
	if agentClient == nil {
		return nil
	}
	return ssh.PublicKeysCallback(agentClient.Signers)
}

// NewDeployerWithAuth connects with exactly the given auth methods, tried in
// order on a single connection. Unlike NewDeployerWithConfig it never falls
// back to the agent, and it requires config.HostKeyCallback so a caller cannot
// accidentally connect without verifying the host.
func NewDeployerWithAuth(host, user string, auth []ssh.AuthMethod, config *ConnectionConfig) (*Deployer, error) {
	if len(auth) == 0 {
		return nil, i18n.NewError("errors.ssh.no_auth_method")
	}
	if config == nil || config.HostKeyCallback == nil {
		return nil, i18n.NewError("errors.ssh.no_hostkey_callback")
	}

	addr := CanonicalizeHostPort(host)
	client, err := dialConfigured("tcp", addr, &ssh.ClientConfig{
		User:            user,
		Auth:            auth,
		HostKeyCallback: config.HostKeyCallback,
		Timeout:         config.ConnectionTimeout,
	}, config.Deadline)
	if err != nil {
		return nil, ClassifyConnectionError(host, err)
	}

	sftpClient, err := newSftpClient(client)
	if err != nil {
		_ = closeSSHClient(client)
		return nil, i18n.WrapError(err, "errors.ssh.sftp_client")
	}
	return &Deployer{client: client, sftp: &sftpClientAdapter{client: sftpClient}, config: config}, nil
}

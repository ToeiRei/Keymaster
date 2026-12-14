// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package mock

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
)

// register Connector
func init() {
	connector.Register("mock", &Connector{})
}

// Connector is a network-free stand-in for a real connector, intended for
// exercising client-layer functionality without a real remote host. It
// deterministically succeeds or fails based on DeployData.Secret: a secret
// whose succeed field is set simulates success, anything else simulates a
// connection failure.
type Connector struct{}

// *[Connector] implements [connector.Connector]
var _ connector.Connector = (*Connector)(nil)

var errSimulatedFailure = errors.New("mock connector: simulated failure (secret succeed field not set)")

func (c *Connector) Deploy(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.Cache, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	connectorSecret, err := secretOf(deployData)
	if err != nil {
		return nil, err
	}

	progress <- connector.Progress{Progress: 0.25, Status: i18n.Text("connector.status.connecting")}
	if !connectorSecret.Succeed {
		return nil, i18n.WrapError(errSimulatedFailure, "errors.connector.connect", connectionData.User, connectionData.Host)
	}

	progress <- connector.Progress{Progress: 0.6, Status: i18n.Text("connector.status.uploading_keys")}
	newCache := &cache{c.hash(deployData)}

	progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.done")}
	return newCache, nil
}

func (c *Connector) Verify(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) (bool, connector.Cache, error) {
	if ctx.Err() != nil {
		return false, nil, ctx.Err()
	}

	connectorSecret, err := secretOf(deployData)
	if err != nil {
		return false, nil, err
	}

	progress <- connector.Progress{Progress: 0.3, Status: i18n.Text("connector.status.connecting")}
	if !connectorSecret.Succeed {
		return false, nil, i18n.WrapError(errSimulatedFailure, "errors.connector.connect", connectionData.User, connectionData.Host)
	}

	progress <- connector.Progress{Progress: 0.6, Status: i18n.Text("connector.status.reading_keys")}
	hash := c.hash(deployData)

	progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.verified")}
	return true, &cache{hash}, nil
}

func (c *Connector) VerifyOffline(ctx context.Context, deployData connector.DeployData) (bool, error) {
	connectorCache, err := cacheOf(deployData)
	if err != nil {
		return false, err
	}
	if connectorCache.Hash == "" {
		return false, nil
	}
	return c.hash(deployData) == connectorCache.Hash, nil
}

// Decommission simulates retreating from a host: it succeeds or fails on the
// same secret field as Deploy.
func (c *Connector) Decommission(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	connectorSecret, err := secretOf(deployData)
	if err != nil {
		return err
	}

	progress <- connector.Progress{Progress: 0.3, Status: i18n.Text("connector.status.connecting")}
	if !connectorSecret.Succeed {
		return i18n.WrapError(errSimulatedFailure, "errors.connector.connect", connectionData.User, connectionData.Host)
	}

	progress <- connector.Progress{Progress: 0.6, Status: i18n.Text("connector.status.removing_keys")}

	progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.done")}
	return nil
}

// RotateKey simulates replacing the access key: it succeeds or fails on the
// same secret field as Deploy and returns a secret with a bumped counter and a
// cache that leaves the account dirty.
func (c *Connector) RotateKey(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, keyType string, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.Secret, connector.Cache, error) {
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}

	connectorSecret, err := secretOf(deployData)
	if err != nil {
		return nil, nil, err
	}

	progress <- connector.Progress{Progress: 0.3, Status: i18n.Text("connector.status.connecting")}
	if !connectorSecret.Succeed {
		return nil, nil, i18n.WrapError(errSimulatedFailure, "errors.connector.connect", connectionData.User, connectionData.Host)
	}

	progress <- connector.Progress{Progress: 0.6, Status: i18n.Text("connector.status.generating_key")}
	newSecret := &secret{Succeed: true, Rotations: connectorSecret.Rotations + 1}

	// like the real connectors, the old key stays until the next deploy
	progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.done")}
	return newSecret, &cache{fmt.Sprintf("%x", sha256.Sum256([]byte("rotating")))}, nil
}

// *[Connector] implements [connector.HostProber]
var _ connector.HostProber = (*Connector)(nil)

// ProbeHost simulates a host test: it refuses without someone to ask, asks
// once, succeeds or fails on the same secret field as Deploy and returns the
// cache unchanged.
func (c *Connector) ProbeHost(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.Cache, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if userRequester == nil {
		return nil, i18n.NewError("errors.connector.probe_unattended")
	}
	connectorSecret, err := secretOf(deployData)
	if err != nil {
		return nil, err
	}
	connectorCache, err := cacheOf(deployData)
	if err != nil {
		return nil, err
	}
	if userRequester.RequestChoice(i18n.Text("connector.ssh.probe.question", connectionData.Host, 1), []fmt.Stringer{i18n.Text("connector.ssh.probe.run")}) != 0 {
		return nil, i18n.NewError("errors.connector.probe_cancelled")
	}
	progress <- connector.Progress{Progress: 0.3, Status: i18n.Text("connector.status.connecting")}
	if !connectorSecret.Succeed {
		return nil, i18n.WrapError(errSimulatedFailure, "errors.connector.connect", connectionData.User, connectionData.Host)
	}
	progress <- connector.Progress{Progress: 1, Status: i18n.Text("connector.status.done")}
	return &cache{connectorCache.Hash}, nil
}

// hash returns a deterministic SHA256 hex fingerprint of the deploy data, so
// repeated calls with the same records/serial produce the same cache value.
func (c *Connector) hash(deployData connector.DeployData) string {
	var b strings.Builder
	fmt.Fprintf(&b, "serial:%d\n", deployData.SystemKeySerial)
	for _, r := range deployData.Records {
		fmt.Fprintf(&b, "%s %s %s global=%v expires=%s\n", r.Algorithm, r.Data, r.Comment, r.IsGlobal, r.ExpiresAt.UTC())
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

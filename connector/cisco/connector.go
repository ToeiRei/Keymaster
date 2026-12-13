// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"context"

	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
)

// register Connector
func init() {
	// connector.Register("cisco", &Connector{})
}

type Connector struct{}

// *[Connector] implements [connector.Connector]
var _ connector.Connector = (*Connector)(nil)

// errNotImplemented is returned by every operation until the connector exists.
var errNotImplemented = i18n.NewError("errors.client.not_implemented", "cisco connector")

func (c *Connector) SecretFields() []connector.SecretField {
	return nil
}

func (c *Connector) ParseSecret(raw string) (connector.Secret, error) {
	return nil, errNotImplemented
}

func (c *Connector) ParseSecretFromValues(values map[string]string) (connector.Secret, error) {
	return nil, errNotImplemented
}

func (c *Connector) ParseCache(raw string) (connector.Cache, error) {
	return nil, errNotImplemented
}

func (c *Connector) Deploy(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.Cache, error) {
	return nil, errNotImplemented
}

func (c *Connector) Verify(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) (bool, connector.Cache, error) {
	return false, nil, errNotImplemented
}

func (c *Connector) VerifyOffline(ctx context.Context, deployData connector.DeployData) (bool, error) {
	return false, errNotImplemented
}

func (c *Connector) Decommission(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) error {
	return errNotImplemented
}

func (c *Connector) RotateKey(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, keyType string, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.Secret, connector.Cache, error) {
	return nil, nil, errNotImplemented
}

func (c *Connector) BeginOnboarding(ctx context.Context, connectionData connector.ConnectionData, known []connector.Cache, credentials *connector.BootstrapCredentials, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.OnboardingSession, error) {
	return nil, errNotImplemented
}

func (c *Connector) NewBootstrapKey() ([]byte, string, error) {
	return nil, "", errNotImplemented
}

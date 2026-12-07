// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package ssh

import (
	"context"

	"github.com/toeirei/keymaster/connector"
)

// register Connector
func init() {
	// connector.Register("cisco", &Connector{})
}

type Connector struct{}

// *[Connector] implements [connector.Connector]
var _ connector.Connector = (*Connector)(nil)

func (c *Connector) SecretFields() []connector.SecretField {
	panic("unimplemented")
}

func (c *Connector) ParseSecret(raw string) (connector.Secret, error) {
	panic("unimplemented")
}

func (c *Connector) ParseSecretFromValues(values map[string]string) (connector.Secret, error) {
	panic("unimplemented")
}

func (c *Connector) ParseCache(raw string) (connector.Cache, error) {
	panic("unimplemented")
}

func (c *Connector) Deploy(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.Cache, error) {
	panic("unimplemented")
}

func (c *Connector) Verify(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) (bool, connector.Cache, error) {
	panic("unimplemented")
}

func (c *Connector) VerifyOffline(ctx context.Context, deployData connector.DeployData) (bool, error) {
	panic("unimplemented")
}

func (c *Connector) Decommission(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) error {
	panic("unimplemented")
}

func (c *Connector) RotateKey(ctx context.Context, deployData connector.DeployData, connectionData connector.ConnectionData, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.Secret, connector.Cache, error) {
	panic("unimplemented")
}

func (c *Connector) BeginOnboarding(ctx context.Context, connectionData connector.ConnectionData, known []connector.Cache, credentials *connector.BootstrapCredentials, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.OnboardingSession, error) {
	panic("unimplemented")
}

func (c *Connector) NewBootstrapKey() ([]byte, string, error) {
	panic("unimplemented")
}

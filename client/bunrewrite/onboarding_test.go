// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"context"
	"log"
	"testing"

	"github.com/toeirei/keymaster/client"
	"github.com/toeirei/keymaster/connector"
)

// knownCapturingConnector records the caches BeginOnboarding receives.
type knownCapturingConnector struct {
	connector.Connector
	known []connector.Cache
}

func (c *knownCapturingConnector) BeginOnboarding(ctx context.Context, connectionData connector.ConnectionData, known []connector.Cache, credentials *connector.BootstrapCredentials, userRequester connector.UserRequester, progress chan<- connector.Progress) (connector.OnboardingSession, error) {
	c.known = known
	return c.Connector.BeginOnboarding(ctx, connectionData, known, credentials, userRequester, progress)
}

func TestInspectHost_PassesCachesOfAccountsOnTheTarget(t *testing.T) {
	ctx := context.Background()
	base, err := connector.Resolve("mock")
	if err != nil {
		t.Fatal(err)
	}
	fake := &knownCapturingConnector{Connector: base}
	connector.Register("known-test", fake)

	c, err := NewDefaultBunClient(log.Default(), "test.keymaster.onboarding.known")
	if err != nil {
		t.Fatalf("NewDefaultBunClient: %v", err)
	}
	defer c.Close(ctx)

	for _, target := range []struct {
		user, host, connectorKey string
		port                     int
	}{
		{"root", "host.example", "known-test", 22},
		{"backup", "host.example", "known-test", 22},
		{"web", "host.example", "known-test", 2222},
		{"root", "other.example", "known-test", 22},
		{"admin", "host.example", "mock", 22},
	} {
		if _, err := c.CreateAccount(ctx, target.user, target.host, target.port, "", target.connectorKey, map[string]string{"succeed": "true"}); err != nil {
			t.Fatalf("CreateAccount: %v", err)
		}
	}

	progress := make(chan client.ProgressAccount, 16)
	inspection, err := c.InspectHost(ctx, nil, progress, "known-test", "host.example", 22, "deploy", &client.BootstrapCredentials{Password: []byte("pw")})
	close(progress)
	if err != nil {
		t.Fatalf("InspectHost: %v", err)
	}
	defer c.CancelOnboarding(inspection.Id)

	if len(fake.known) != 2 {
		t.Fatalf("got %d caches, want those of the 2 accounts on host.example:22 with the same connector", len(fake.known))
	}
}

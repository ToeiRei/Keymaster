// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package onboarding

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
)

func TestManualOnboardingConnectsOnlyWhenAsked(t *testing.T) {
	var mu sync.Mutex
	var inspected bool
	c := &mock.Client{Overwrites: mock.ClientOverwrites{
		NewBootstrapKey: func(context.Context, string) (client.BootstrapKey, error) {
			return client.BootstrapKey{PrivateKey: []byte("key"), AuthorizedKey: "ssh-ed25519 AAAA"}, nil
		},
		InspectHost: func(context.Context, client.UserRequester, chan<- client.ProgressAccount, string, string, int, string, *client.BootstrapCredentials) (client.HostInspection, error) {
			mu.Lock()
			defer mu.Unlock()
			inspected = true
			return client.HostInspection{}, errors.New("unexpected")
		},
	}}

	if _, ok := submitHost(c, methodManual, hostForm{}, "host.example", 22, "root", "", nil); !ok {
		t.Fatal("manual onboarding must show the instructions")
	}
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if inspected {
		t.Fatal("the host was inspected before the user added the bootstrap key")
	}
}

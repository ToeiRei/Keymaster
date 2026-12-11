// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
)

func TestDeleteAccountFromHost(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		force, yes   bool
		decommErr    error
		wantCalls    int
		wantForce    bool
		wantErr      bool
		wantContains string
	}{
		{name: "confirmed", input: "yes\n", wantCalls: 1, wantContains: "Account deleted"},
		{name: "declined", input: "no\n", wantCalls: 0, wantContains: "Deletion cancelled"},
		{name: "yes flag skips prompt", yes: true, wantCalls: 1, wantContains: "Account deleted"},
		{name: "force is passed on", yes: true, force: true, wantCalls: 1, wantForce: true, wantContains: "Account deleted"},
		{name: "cleanup failure keeps account", yes: true, decommErr: errors.New("unreachable"), wantCalls: 1, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls, gotForce := 0, false
			c := mock.NewClient(mock.WitchOverwrites(mock.ClientOverwrites{
				GetAccount: func(ctx context.Context, id client.AccountId) (client.Account, error) {
					return client.Account{Id: id, Username: "root", Host: "example.com", Port: 22}, nil
				},
				DecommissionAccount: func(ctx context.Context, _ client.UserRequester, _ chan<- client.DecommissionProgressAccount, _ client.AccountId, force bool) error {
					calls++
					gotForce = force
					return tt.decommErr
				},
			}))

			var out bytes.Buffer
			err := deleteAccountFromHost(context.Background(), c, strings.NewReader(tt.input), &out, 1, tt.force, tt.yes)

			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if calls != tt.wantCalls || gotForce != tt.wantForce {
				t.Fatalf("decommission calls = %d force = %v, want %d / %v", calls, gotForce, tt.wantCalls, tt.wantForce)
			}
			if !strings.Contains(out.String()+errString(err), tt.wantContains) {
				t.Fatalf("output %q does not contain %q", out.String(), tt.wantContains)
			}
		})
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

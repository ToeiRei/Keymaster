// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client

import "testing"

func TestProgressAccountsCloneSharesNothing(t *testing.T) {
	dp := ProgressAccounts{map[AccountId]*ProgressAccountWithError{1: {ProgressAccount{Progress: 0.5}, nil}, 2: nil}}
	c := dp.Clone()
	dp.Accounts[1].Progress = 1
	dp.Accounts[3] = &ProgressAccountWithError{}
	if c.Accounts[1].Progress != 0.5 || len(c.Accounts) != 2 || c.Accounts[2] != nil {
		t.Fatalf("clone changed with the original: %+v", c.Accounts)
	}
}

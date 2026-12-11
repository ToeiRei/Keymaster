// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package account

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/mock"
)

// recordingClient fails every call and records the methods that were called.
func recordingClient() (*mock.Client, func() []string) {
	var mu sync.Mutex
	var calls []string
	c := &mock.Client{Pre: func(method string, _ map[string]any) error {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, method)
		return errors.New("unexpected call")
	}}
	return c, func() []string {
		time.Sleep(50 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), calls...)
	}
}

func TestConfirmDeleteDoesNotStartDecommission(t *testing.T) {
	c, calls := recordingClient()
	confirmDelete(c, client.Account{Id: 1}, nil)
	if got := calls(); len(got) != 0 {
		t.Fatalf("opening the confirmation called %v", got)
	}
}

func TestDecommissionFailedDoesNotStartDelete(t *testing.T) {
	c, calls := recordingClient()
	decommissionFailed(c, client.Account{Id: 1}, errors.New("unreachable"), nil)
	if got := calls(); len(got) != 0 {
		t.Fatalf("offering to delete anyway called %v", got)
	}
}

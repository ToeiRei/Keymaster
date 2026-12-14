// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"reflect"
	"testing"

	"github.com/toeirei/keymaster/v2/client"
)

// TestEveryClientMethodHasACallSite fails when client.Client gains a method
// the harness does not call yet: add it to calls.go, then to the DSL.
func TestEveryClientMethodHasACallSite(t *testing.T) {
	iface := reflect.TypeFor[client.Client]()
	wrapped := reflect.TypeFor[calls]()
	for method := range iface.Methods() {
		if _, ok := wrapped.MethodByName(method.Name); !ok {
			t.Errorf("client.Client.%s has no call site in calls.go", method.Name)
		}
	}
	for method := range wrapped.Methods() {
		if _, ok := iface.MethodByName(method.Name); !ok {
			t.Errorf("calls.%s wraps no method of client.Client", method.Name)
		}
	}
}

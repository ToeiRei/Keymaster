// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package clienttest

import "slices"

// ShouldOfferConnectors checks keys are among the connectors the client
// offers.
func (km *Keymaster) ShouldOfferConnectors(keys ...string) {
	km.t.Helper()
	offered, err := km.call().ListConnectorKeys()
	if err != nil {
		km.fatalf("list connectors:\n%s", describeError(err))
	}
	for _, key := range keys {
		if !slices.Contains(offered, key) {
			km.errorf("connector %q is not offered: %q", key, offered)
		}
	}
}

// ShouldAskForSecretFields checks the blank secret of a connector has
// exactly fields, in order.
func (km *Keymaster) ShouldAskForSecretFields(connectorKey string, fields ...string) {
	km.t.Helper()
	got, err := km.call().ConnectorSecretFields(connectorKey)
	if err != nil {
		km.fatalf("secret fields of %s:\n%s", connectorKey, describeError(err))
	}
	keys := make([]string, len(got))
	for i, field := range got {
		keys[i] = field.Key
	}
	if diff := sequenceDiff(fields, keys); diff != "" {
		km.errorf("the secret of %s asks for other fields:\n%s", connectorKey, diff)
	}
}

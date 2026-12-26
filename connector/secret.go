// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package connector

import "fmt"

// Secret holds a connector's credential material. Implementations serialize to
// JSON for persistence and redact themselves when formatted.
type Secret interface {
	Serialize() (string, error)
	Fields() []SecretField
	fmt.Stringer
}

// SecretField describes one editable component of a secret, with its current
// value, so a UI can render it without knowing the connector's JSON shape.
type SecretField struct {
	Key       string
	Label     fmt.Stringer
	Value     string
	Multiline bool
	Masked    bool
	// Sensitive marks a credential: once stored, editors never show it
	// again, and leaving it empty keeps the stored value.
	Sensitive bool
	// IsSet marks a Sensitive field of a stored secret that has a value; the
	// value itself is left out, see [StoredFields].
	IsSet bool
	// Public is the public half of a stored key as an authorized_keys line, so
	// an editor can tell which key it is. It is no secret.
	Public string
	// Choices, if any, are the only values the field takes; a UI offers them
	// instead of free text.
	Choices []SecretChoice
}

// StoredFields are the fields of a stored secret for anyone but its connector:
// without the values of the sensitive ones. They are nil for a nil secret.
func StoredFields(s Secret) []SecretField {
	if s == nil {
		return nil
	}
	fields := s.Fields()
	for i, f := range fields {
		if f.Sensitive {
			fields[i].Value, fields[i].IsSet = "", f.Value != ""
		}
	}
	return fields
}

// SecretChoice is one value a [SecretField] can take.
type SecretChoice struct {
	Value string
	Label fmt.Stringer
}

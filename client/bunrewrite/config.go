// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite

import (
	"errors"
	"fmt"
	"slices"
)

// DatabaseTypes are the supported values of Config.Type.
var DatabaseTypes = []string{"sqlite", "postgres", "mysql"}

// Config is what the client needs to open its database. The frontend fills
// and stores it; changing it means opening a new client.
type Config struct {
	Type string `yaml:"type,omitempty"`
	Dsn  string `yaml:"dsn,omitempty"`
}

// Validate checks c before a client is opened with it.
func (c Config) Validate() error {
	if !slices.Contains(DatabaseTypes, c.Type) {
		return fmt.Errorf("type must be one of %v, got %q", DatabaseTypes, c.Type)
	}
	if c.Dsn == "" {
		return errors.New("dsn must not be empty")
	}
	return nil
}

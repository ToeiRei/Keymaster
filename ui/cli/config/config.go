// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package config reads the CLI's configuration: a strict YAML loader for
// dotted keys, the typed configuration with its defaults and validation,
// and helpers to write config files.
package config

import (
	"errors"
	"fmt"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite"
)

// ErrInvalid wraps every validation error of a Config.
var ErrInvalid = errors.New("invalid configuration")

// Config holds the CLI's configuration: the client's own config under
// database, and the frontend's settings. The CLI fills it from flag
// defaults, the config file, the environment and the command line.
type Config struct {
	Database             bunrewrite.Config `yaml:"database,omitempty"`
	Language             string            `yaml:"language,omitempty"`
	DashboardAuditFilter string            `yaml:"dashboard_audit_filter,omitempty"`
}

// Default returns the configuration used when nothing else is set.
func Default() Config {
	return Config{bunrewrite.Config{Type: "sqlite", Dsn: "./keymaster.db"}, "en", "notable"}
}

// Validate checks the configuration after all layers are applied.
func (c *Config) Validate() error {
	if err := c.Database.Validate(); err != nil {
		return fmt.Errorf("%w: database.%w", ErrInvalid, err)
	}
	if c.Language == "" {
		return fmt.Errorf("%w: language must not be empty", ErrInvalid)
	}
	if !client.AuditFilter(c.DashboardAuditFilter).Valid() {
		return fmt.Errorf("%w: dashboard_audit_filter must be one of all, notable, attention, got %q", ErrInvalid, c.DashboardAuditFilter)
	}
	return nil
}

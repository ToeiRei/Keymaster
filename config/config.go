// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package config reads Keymaster's configuration: a strict YAML loader for
// dotted keys, the typed configuration with its defaults and validation,
// and helpers to write config files.
package config

import (
	"errors"
	"fmt"
	"slices"
)

// ErrInvalid wraps every validation error of a Config.
var ErrInvalid = errors.New("invalid configuration")

// DatabaseTypes are the supported values of database.type.
var DatabaseTypes = []string{"sqlite", "postgres", "mysql"}

// Config holds the application's configuration. The CLI fills it from flag
// defaults, the config file, the environment and the command line.
type Config struct {
	Database             ConfigDatabase `yaml:"database"`
	Language             string         `yaml:"language"`
	DashboardAuditFilter string         `yaml:"dashboard_audit_filter"`
}

type ConfigDatabase struct {
	Type string `yaml:"type"`
	Dsn  string `yaml:"dsn"`
}

// Default returns the configuration used when nothing else is set.
func Default() Config {
	return Config{ConfigDatabase{"sqlite", "./keymaster.db"}, "en", "notable"}
}

// Validate checks the configuration after all layers are applied.
func (c *Config) Validate() error {
	if !slices.Contains(DatabaseTypes, c.Database.Type) {
		return fmt.Errorf("%w: database.type must be one of %v, got %q", ErrInvalid, DatabaseTypes, c.Database.Type)
	}
	if c.Database.Dsn == "" {
		return fmt.Errorf("%w: database.dsn must not be empty", ErrInvalid)
	}
	if c.Language == "" {
		return fmt.Errorf("%w: language must not be empty", ErrInvalid)
	}
	return nil
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package config

import (
	"os"
	"path/filepath"
	"runtime"
)

// FileName is the file name written by Write and used for UserPath and
// SystemPath. Discovery also accepts keymaster.yml.
const FileName = "keymaster.yaml"

// LegacyFile is merged over the main config file when it exists in the
// current directory.
const LegacyFile = ".keymaster.yaml"

// UserDir returns the user's Keymaster config directory. XDG_CONFIG_HOME wins
// over the OS default.
func UserDir() (string, error) {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "keymaster"), nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "keymaster"), nil
}

// SystemDir returns the system-wide Keymaster config directory.
func SystemDir() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("ProgramData"), "Keymaster")
	}
	return "/etc/keymaster"
}

// UserPath returns the user's config file.
func UserPath() (string, error) {
	dir, err := UserDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, FileName), nil
}

// SystemPath returns the system-wide config file.
func SystemPath() string {
	return filepath.Join(SystemDir(), FileName)
}

// SearchDirs returns the discovery directories in order: the user's config
// directory, the system directory, then the current directory.
func SearchDirs() []string {
	var dirs []string
	if dir, err := UserDir(); err == nil {
		dirs = append(dirs, dir)
	}
	return append(dirs, SystemDir(), ".")
}

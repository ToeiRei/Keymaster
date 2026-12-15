// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package config

// SetSystemConfigPath makes path the shared configuration of earlier
// versions, "" for none, and returns a function that undoes it.
func SetSystemConfigPath(path string) (restore func()) {
	prev := systemConfigPath
	systemConfigPath = func() string { return path }
	return func() { systemConfigPath = prev }
}

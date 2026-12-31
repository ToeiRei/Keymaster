// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !windows

package cli

// releaseConsole has nothing to release outside Windows.
func releaseConsole() {}

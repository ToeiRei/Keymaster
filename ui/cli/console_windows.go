// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import "golang.org/x/sys/windows"

// releaseConsole detaches from the console, which closes the window Windows
// opened for a double-click.
func releaseConsole() {
	_, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("FreeConsole").Call()
}

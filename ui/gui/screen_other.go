// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !windows && !(darwin && arm64)

package gui

// screenRoom is not known here; window managers keep a window on the screen.
func screenRoom() (width, height int) { return 0, 0 }

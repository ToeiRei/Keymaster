// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !(darwin && arm64)

package gui

// showButtons has nothing to do: the buttons are part of the content, which
// the opening covers.
func showButtons(float32) {}

// nameApp has nothing to do: the window has the name.
func nameApp(string) {}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !(darwin && arm64)

// This file stands in for the macOS window button and app name functions on
// other systems.

package gui

// showButtons has nothing to do: the buttons are part of the content, which
// the opening covers.
func showButtons(float32) {}

// placeButtons has nothing to do either.
func placeButtons(float32) float32 { return 0 }

// nameApp has nothing to do: the window has the name.
func nameApp(string) {}

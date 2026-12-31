// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !darwin

// This file embeds the app icon used on systems other than macOS.

package gui

import _ "embed"

// appIcon is contrib/keymaster.svg.
//
//go:embed icon/keymaster.png
var appIcon []byte

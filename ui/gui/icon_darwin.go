// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file embeds the app icon used on macOS, with the margin the Dock
// expects.

package gui

import _ "embed"

// appIcon is for the Dock, with the room Apple wants around it. Icon Composer
// made it from contrib/macos/Keymaster.icon.
//
//go:embed icon/macos.png
var appIcon []byte

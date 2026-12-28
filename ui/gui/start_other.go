// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !linux && !windows && !(darwin && arm64) && !js

package gui

import gg "github.com/go-gui-org/go-gui/gui"

// available: go-gui has no desktop backend here (Intel Macs, BSDs).
func available() error { return ErrUnsupported }

func start(*gg.Window) error { return ErrUnsupported }

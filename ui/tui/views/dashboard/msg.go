// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package dashboard

type msgReloadResult struct {
	data Data
	err  error
	gen  int
}

// MsgActivityFilterChanged requests a refresh after a settings change.
type MsgActivityFilterChanged struct{}

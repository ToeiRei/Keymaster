// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build nocli && notui && nogui

package cli

// A build needs at least one frontend; this reference fails to compile on purpose.
var _ = keymaster_needs_at_least_one_frontend_drop_one_of_nocli_notui_nogui

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !unix

package logging

// openFlagsNoFollow is empty where the OS has no such flags; openRegular's
// checks before and after the open cover these platforms.
const openFlagsNoFollow = 0

// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build noadmin

// Package web has the user interfaces for browsers, as built by "make web".
package web

import "io/fs"

// Admin is the server's admin UI, nil if the build has none.
func Admin() fs.FS { return nil }

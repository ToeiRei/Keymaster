// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package server

import (
	"context"
	"maps"
	"slices"
	"time"
)

// Decided are the calls listed as critical or free.
func Decided() []string { return slices.Collect(maps.Keys(critical)) }

// CheckNow makes f look at its files at the next connection.
func CheckNow(f *Files) { f.checked = time.Time{} }

// LockAll is what a new password does.
func (s *Server) LockAll(ctx context.Context) { s.lockAll(ctx) }

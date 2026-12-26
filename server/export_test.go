// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package server

import (
	"maps"
	"slices"
)

// Decided are the calls listed as critical or free.
func Decided() []string { return slices.Collect(maps.Keys(critical)) }

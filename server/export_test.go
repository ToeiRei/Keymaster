// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package server

import (
	"maps"
	"slices"
	"time"
)

// Decided are the calls listed as critical or free.
func Decided() []string { return slices.Collect(maps.Keys(critical)) }

// CheckNow makes f look at its files at the next connection.
func CheckNow(f *Files) { f.checked = time.Time{} }

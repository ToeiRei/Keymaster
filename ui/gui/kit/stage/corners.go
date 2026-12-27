// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file defines the corner radii, rounder for larger things.

package stage

// The radius of the corners: the larger a thing, the rounder. What lies in a
// rounded thing and close to its edge has the radius of that less the room
// between them, so that both run in parallel. Rows of a table have none.
const (
	// ItemRadius is that of an entry of a menu and of other small areas.
	ItemRadius = 6
	// ButtonRadius is that of buttons and of the entries of the navigation.
	ButtonRadius = 8
	// FieldRadius is that of what one types or chooses in.
	FieldRadius = 10
	// MenuRadius is that of a menu, whose entries are 4 from its edge.
	MenuRadius = 10
	// CardRadius is that of cards, tables and notes as wide as them.
	CardRadius = 14
	// DialogRadius is that of a dialog.
	DialogRadius = 16
)

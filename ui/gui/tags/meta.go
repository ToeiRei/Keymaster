// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tags

import (
	"slices"
	"sync"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
)

// Meta holds the tags as a list last loaded them, for their names and
// colors; lists set it while loading and read it while drawing.
type Meta struct {
	mu   sync.Mutex
	tags map[string]client.Tag
}

// Set replaces the tags with those ListTags returned.
func (m *Meta) Set(tags []client.Tag) {
	byName := make(map[string]client.Tag, len(tags))
	for _, t := range tags {
		byName[t.Name] = t
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tags = byName
}

// Names are the known tags, sorted.
func (m *Meta) Names() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	names := make([]string, 0, len(m.tags))
	for name := range m.tags {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Color is the color a tag is shown in: its chosen one, else the one
// calculated from its name, also for a tag not known yet.
func (m *Meta) Color(name string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return client.TagColor(name, m.tags[name].Color)
}

// Look shows a cell in the color of tag; none for "".
func (m *Meta) Look(tag string) table.Look {
	if tag == "" {
		return table.Look{}
	}
	return table.Look{Color: m.Color(tag)}
}

// Chips are the tags as chips in their colors.
func (m *Meta) Chips(tags []string) []table.Chip {
	chips := make([]table.Chip, len(tags))
	for i, t := range tags {
		chips[i] = table.Chip{Text: t, Color: m.Color(t)}
	}
	return chips
}

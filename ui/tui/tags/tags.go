// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package tags shows tags in the TUI: colored chips, the tags field of the
// key and account forms, grouping by tag, and the pages for tags and rules.
package tags

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"charm.land/lipgloss/v2"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/theme"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/crud"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget/form"
)

// Meta holds the colors and descriptions of the tags as a list last loaded
// them; lists load it with their records and read it while drawing.
type Meta struct {
	mu   sync.Mutex
	tags map[string]client.Tag
}

// Set replaces the metadata with tags, as ListTags returns them.
func (m *Meta) Set(tags []client.Tag) {
	byName := make(map[string]client.Tag, len(tags))
	for _, t := range tags {
		byName[t.Name] = t
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tags = byName
}

// Get returns the tag called name, which may be unknown.
func (m *Meta) Get(name string) client.Tag {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t, ok := m.tags[name]; ok {
		return t
	}
	return client.Tag{Name: name}
}

// Names are the names of all tags, sorted.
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

// Style is the chip style of a tag: its chosen color, else the calculated one.
func (m *Meta) Style(st *theme.Styles, tag string) lipgloss.Style {
	return st.ColorChip(client.TagColor(tag, m.Get(tag).Color))
}

// Field is the tags field of a form, normalizing what is entered and showing
// each tag in its color.
func Field(id string, meta *Meta) *form.Tags {
	return form.NewTags(id, i18n.Text("tags.form.label")).
		Placeholder(i18n.Text("tags.form.placeholder")).
		Normalize(client.NormalizeTag).
		ChipStyle(meta.Style)
}

// Text renders tags in a table cell.
func Text(tags []string) string { return strings.Join(tags, ", ") }

// title is a group title: the text and the tag's description, if any.
func (m *Meta) title(text, tag string) fmt.Stringer {
	if d := strings.Join(strings.Fields(m.Get(tag).Description), " "); d != "" {
		return i18n.RawText(text + " · " + d)
	}
	return i18n.RawText(text)
}

// untagged is the group of records without tags.
var untagged = widget.GroupKey{Key: "\x00untagged", Title: i18n.Text("tags.untagged")}

// prefix splits "os:debian" into "os" and "debian"; a tag without ":" has
// no prefix.
func prefix(tag string) (string, string) {
	if p, rest, ok := strings.Cut(tag, ":"); ok {
		return p, rest
	}
	return "", tag
}

// Groupings group records by their tags: one group per tag, or by the part
// before ":" (os → debian, ubuntu), each with a group for untagged records.
// A record with several tags shows in each of their groups.
func Groupings[R any](meta *Meta, tags func(R) []string) []crud.Grouping[R] {
	return []crud.Grouping[R]{
		crud.GroupBy(i18n.Text("tags.group_tag"), byTag(meta, tags)),
		crud.GroupBy(i18n.Text("tags.group_prefix"), byPrefix(tags), byValue(meta, tags)),
	}
}

// byTag is one group per tag.
func byTag[R any](meta *Meta, tags func(R) []string) widget.Group[R] {
	return func(r R) []widget.GroupKey {
		ts := tags(r)
		if len(ts) == 0 {
			return []widget.GroupKey{untagged}
		}
		gks := make([]widget.GroupKey, len(ts))
		for i, t := range ts {
			gks[i] = widget.GroupKey{Key: t, Title: meta.title(t, t)}
		}
		return gks
	}
}

// byPrefix is one group per part before ":"; tags without one share a group.
func byPrefix[R any](tags func(R) []string) widget.Group[R] {
	return func(r R) []widget.GroupKey {
		ts := tags(r)
		if len(ts) == 0 {
			return []widget.GroupKey{untagged}
		}
		gks := make([]widget.GroupKey, len(ts))
		for i, t := range ts {
			p, _ := prefix(t)
			gks[i] = widget.GroupKey{Key: "p:" + p, Title: i18n.RawText(p)}
			if p == "" {
				gks[i].Title = i18n.Text("tags.no_prefix")
			}
		}
		return gks
	}
}

// byValue is the level below byPrefix: the rest of each tag, under its
// prefix only.
func byValue[R any](meta *Meta, tags func(R) []string) widget.Group[R] {
	return func(r R) []widget.GroupKey {
		ts := tags(r)
		if len(ts) == 0 {
			return []widget.GroupKey{{Key: untagged.Key, Title: untagged.Title, Under: untagged.Key}}
		}
		gks := make([]widget.GroupKey, len(ts))
		for i, t := range ts {
			p, rest := prefix(t)
			gks[i] = widget.GroupKey{Key: t, Title: meta.title(rest, t), Under: "p:" + p}
		}
		return gks
	}
}
// Copyright (c) 2027 Keymaster Team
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

// Style is the chip style of a tag: its chosen color, else the calculated one.
func (m *Meta) Style(st *theme.Styles, tag string) lipgloss.Style {
	return st.ColorChip(client.TagColor(tag, m.Get(tag).Color))
}

// Names returns the names of the known tags, sorted.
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

// Field is the tags field of a form, normalizing what is entered, showing
// each tag in its color and suggesting the known tags. A tag that is new
// is marked as such, with the known tags it looks like.
func Field(id string, meta *Meta) *form.Tags {
	return LabeledField(id, i18n.Text("tags.form.label"), meta)
}

// LabeledField is [Field] with another label.
func LabeledField(id string, label fmt.Stringer, meta *Meta) *form.Tags {
	return form.NewTags(id, label).
		Placeholder(i18n.Text("tags.form.placeholder")).
		Normalize(client.NormalizeTag).
		ChipStyle(meta.Style).
		Suggestions(meta.Names).
		Unmatched(func(typed string) string {
			if like := client.SimilarTags(typed, meta.Names()); len(like) > 0 {
				return i18n.T("tags.form.new_like", strings.Join(like, ", "))
			}
			return i18n.T("tags.form.new")
		})
}

// Text renders tags as plain text, e.g. for search.
func Text(tags []string) string { return strings.Join(tags, ", ") }

// Chip draws text in the color of tag, without padding, so it lines up in
// tables.
func (m *Meta) Chip(st *theme.Styles, tag, text string) string { return m.Style(st, tag).Render(text) }

// Chips draws tags as chips in their colors.
func (m *Meta) Chips(st *theme.Styles, tags []string) string {
	chips := make([]string, len(tags))
	for i, t := range tags {
		chips[i] = m.Chip(st, t, t)
	}
	return strings.Join(chips, " ")
}

// Column is a table column of tags as chips, searched and sorted by their
// text.
func Column[R any](meta *Meta, tags func(R) []string) widget.Column[R] {
	return cellColumn(widget.TextColumn(i18n.Text("tags.col"), widget.AutoWidth(), func(r R) string { return Text(tags(r)) }),
		func(st *theme.Styles, r R) string { return meta.Chips(st, tags(r)) })
}

// title is a group title: text as a chip in the color of tag, and the tag's
// description, if any.
type title struct {
	meta      *Meta
	text, tag string
}

// [title] implements [widget.Styled]
var _ widget.Styled = title{}

func (t title) description() string {
	return strings.Join(strings.Fields(t.meta.Get(t.tag).Description), " ")
}

func (t title) String() string {
	if d := t.description(); d != "" {
		return t.text + " · " + d
	}
	return t.text
}

func (t title) Styled(st *theme.Styles) string {
	chip := t.meta.Chip(st, t.tag, t.text)
	if d := t.description(); d != "" {
		return chip + " · " + d
	}
	return chip
}

func (m *Meta) title(text, tag string) fmt.Stringer { return title{m, text, tag} }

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

// Filter shows the records with a tag of names, or those without tags; more
// than one shows the records that have them all.
func Filter[R any](names []string, tags func(R) []string) crud.Filter[R] {
	options := make([]crud.FilterOption[R], 0, len(names)+1)
	for _, name := range names {
		options = append(options, crud.FilterOption[R]{i18n.RawText(name), func(r R) bool { return slices.Contains(tags(r), name) }})
	}
	options = append(options, crud.FilterOption[R]{untagged.Title, func(r R) bool { return len(tags(r)) == 0 }})
	return crud.OptionFilter(i18n.Text("tags.group_tag"), options...).Repeatable()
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
			return []widget.GroupKey{{untagged.Key, untagged.Title, untagged.Key}}
		}
		gks := make([]widget.GroupKey, len(ts))
		for i, t := range ts {
			p, rest := prefix(t)
			gks[i] = widget.GroupKey{Key: t, Title: meta.title(rest, t), Under: "p:" + p}
		}
		return gks
	}
}

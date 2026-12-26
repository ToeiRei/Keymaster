// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package tags

import (
	"strings"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/table"
)

// prefix splits "os:debian" into "os" and "debian"; a tag without ":" has
// no prefix.
func prefix(tag string) (string, string) {
	if p, rest, ok := strings.Cut(tag, ":"); ok {
		return p, rest
	}
	return "", tag
}

// prefixKey is the group of a tag's prefix; tags without one share a group.
func prefixKey(tag string) table.GroupKey {
	if p, _ := prefix(tag); p != "" {
		return table.GroupKey{Text: p}
	}
	return table.GroupKey{Text: i18n.T("tags.no_prefix"), Last: true}
}

// Groupings group records by their tags: one group per tag, or by the part
// before ":" (os → debian, ubuntu). Records without tags get a group of their
// own; a record with several tags shows in each of their groups, in the
// tag's color from meta.
func Groupings[R any](meta *Meta, tags func(R) []string) []table.Grouping[R] {
	untagged := func() []table.GroupKey { return []table.GroupKey{{Text: i18n.T("tags.untagged"), Last: true}} }
	byTag := func(r R) [][]table.GroupKey {
		ts := tags(r)
		if len(ts) == 0 {
			return [][]table.GroupKey{untagged()}
		}
		paths := make([][]table.GroupKey, len(ts))
		for i, t := range ts {
			paths[i] = []table.GroupKey{{Text: t, Color: meta.Color(t)}}
		}
		return paths
	}
	byPrefix := func(r R) [][]table.GroupKey {
		ts := tags(r)
		if len(ts) == 0 {
			return [][]table.GroupKey{append(untagged(), untagged()...)}
		}
		paths := make([][]table.GroupKey, len(ts))
		for i, t := range ts {
			_, rest := prefix(t)
			paths[i] = []table.GroupKey{prefixKey(t), {Text: rest, Color: meta.Color(t)}}
		}
		return paths
	}
	tag, pre := i18n.T("tags.group_tag"), i18n.T("tags.group_prefix")
	return []table.Grouping[R]{
		{Label: tag, Levels: []string{tag}, Paths: byTag},
		{Label: pre, Levels: []string{pre, tag}, Paths: byPrefix},
	}
}

// byPrefix groups tags by the part before ":".
func byPrefix() table.Grouping[client.Tag] {
	title := i18n.T("tags.group_prefix")
	return table.Grouping[client.Tag]{Label: title, Levels: []string{title}, Paths: func(t client.Tag) [][]table.GroupKey {
		return [][]table.GroupKey{{prefixKey(t.Name)}}
	}}
}

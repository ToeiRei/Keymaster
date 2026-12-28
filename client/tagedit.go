// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package client

import (
	"context"

	"github.com/toeirei/keymaster/v2/api"
)

// FindTag returns the tag called name; an unknown one has no metadata.
func FindTag(ctx context.Context, cl Client, name string) (Tag, error) {
	all, err := cl.ListTags(ctx)
	if err != nil {
		return Tag{}, err
	}
	return api.FindTag(all, name), nil
}

// LookAlikes are the look-alikes of each tag that has any, see
// [SimilarTags].
func LookAlikes(tags []Tag) map[string][]string {
	names := make([]string, len(tags))
	for i, t := range tags {
		names[i] = t.Name
	}
	similar := make(map[string][]string, len(tags))
	for _, n := range names {
		if like := SimilarTags(n, names); len(like) > 0 {
			similar[n] = like
		}
	}
	return similar
}

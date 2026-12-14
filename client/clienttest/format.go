// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"fmt"
	"slices"
	"strings"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/connector"
)

// setDiff compares two lists as multisets and renders what is missing and
// unexpected; "" if they agree.
func setDiff(want, got []string) string {
	missing, unexpected := slices.Clone(want), []string{}
	for _, g := range got {
		if i := slices.Index(missing, g); i >= 0 {
			missing = slices.Delete(missing, i, i+1)
		} else {
			unexpected = append(unexpected, g)
		}
	}
	if len(missing) == 0 && len(unexpected) == 0 {
		return ""
	}
	var b strings.Builder
	if len(missing) > 0 {
		fmt.Fprintf(&b, "  missing:    %s\n", strings.Join(missing, "; "))
	}
	if len(unexpected) > 0 {
		fmt.Fprintf(&b, "  unexpected: %s\n", strings.Join(unexpected, "; "))
	}
	fmt.Fprintf(&b, "  got:        %s\n", listText(got))
	return b.String()
}

// sequenceDiff compares two lists in order; "" if they agree.
func sequenceDiff(want, got []string) string {
	if slices.Equal(want, got) {
		return ""
	}
	var b strings.Builder
	for i := range max(len(want), len(got)) {
		switch {
		case i >= len(got):
			fmt.Fprintf(&b, "  - %s\n", want[i])
		case i >= len(want):
			fmt.Fprintf(&b, "  + %s\n", got[i])
		case want[i] == got[i]:
			fmt.Fprintf(&b, "  = %s\n", got[i])
		default:
			fmt.Fprintf(&b, "  - %s\n  + %s\n", want[i], got[i])
		}
	}
	return b.String()
}

func listText(items []string) string {
	if len(items) == 0 {
		return "(none)"
	}
	return strings.Join(items, "; ")
}

// describeRecord renders a key as a target holds it.
func describeRecord(r connector.DeployRecord) string {
	name, ok := aliasOfData(r.Data)
	if !ok {
		name = fmt.Sprintf("undeclared %s %.12s…", r.Algorithm, r.Data)
	}
	text := fmt.Sprintf("%s %q %s", name, r.Comment, untilText(r.ExpiresAt))
	if r.IsGlobal {
		text += " for all accounts"
	}
	return text
}

// describeKey renders a key the client returned like a record.
func describeKey(k client.PublicKey) string {
	return describeRecord(connector.DeployRecord{k.Algorithm, k.Data, k.Comment, false, k.ExpiresAt})
}

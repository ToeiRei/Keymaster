// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package auditdisplay

import (
	"strings"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
)

// rollbackLines is how many entries [Rollback] shows of each kind.
const rollbackLines = 5

// Rollback describes a preview: what is undone, what stays, and what
// happened on hosts.
func Rollback(r client.Rollback) string {
	var b strings.Builder
	section := func(heading string, n int, line func(int) string) {
		if n == 0 {
			return
		}
		b.WriteString(i18n.T(heading) + "\n")
		for i := range min(n, rollbackLines) {
			b.WriteString("  " + line(i) + "\n")
		}
		if n > rollbackLines {
			b.WriteString("  " + i18n.T("devices.rollback_more", n-rollbackLines) + "\n")
		}
	}
	section("devices.rollback_undone", len(r.Undone), func(i int) string { return Change(r.Undone[i]) })
	section("devices.rollback_kept", len(r.Kept), func(i int) string { return Change(r.Kept[i]) })
	section("devices.rollback_hosts", len(r.OnHosts), func(i int) string {
		l := r.OnHosts[i]
		return l.Timestamp.Local().Format("2006-01-02 15:04") + "  " + i18n.T("audit.action."+l.Action)
	})
	if len(r.Undone) == 0 {
		b.WriteString(i18n.T("devices.rollback_nothing"))
	}
	return strings.TrimSpace(b.String())
}

// RolledBack describes what a rollback did.
func RolledBack(r client.Rollback) string {
	s := i18n.T("devices.rollback_done", len(r.Undone))
	if n := len(r.Accounts); n > 0 {
		s += "\n" + i18n.T("devices.rollback_deploy", n)
	}
	return s
}

// DeviceState is "active", "locked" or "removed", translated.
func DeviceState(d client.Device) string {
	switch {
	case d.Removed:
		return i18n.T("devices.state_removed")
	case d.Locked:
		return i18n.T("devices.state_locked")
	}
	return i18n.T("devices.state_active")
}

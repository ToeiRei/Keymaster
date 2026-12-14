// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"bytes"
	"encoding/json"
	"time"

	"github.com/toeirei/keymaster/v2/client"
)

// Snapshot is what an export wrote.
type Snapshot []byte

// ExportOption chooses what an export writes besides the records.
type ExportOption func(*client.ExportOptions)

// WithAudit includes the audit log.
func WithAudit() ExportOption { return func(o *client.ExportOptions) { o.Audit = true } }

// AuditMax keeps only the newest n audit entries.
func AuditMax(n int) ExportOption {
	return func(o *client.ExportOptions) { o.Audit, o.AuditMax = true, n }
}

// AuditSince leaves out audit entries older than t.
func AuditSince(t time.Time) ExportOption {
	return func(o *client.ExportOptions) { o.Audit, o.AuditSince = true, t }
}

// ImportMode is how an import treats what exists.
type ImportMode bool

const (
	// Merge adds what does not exist yet.
	Merge ImportMode = false
	// Full replaces everything with the snapshot.
	Full ImportMode = true
)

func (m ImportMode) String() string {
	if m == Full {
		return "full"
	}
	return "merge"
}

// Export exports km's data, which must succeed.
func (km *Keymaster) Export(opts ...ExportOption) Snapshot {
	km.t.Helper()
	s, err := km.export(opts)
	if err != nil {
		km.fatalf("export:\n%s", describeError(err))
	}
	return s
}

func (km *Keymaster) export(opts []ExportOption) (Snapshot, error) {
	var options client.ExportOptions
	for _, opt := range opts {
		opt(&options)
	}
	var buf bytes.Buffer
	err := km.call().ExportData(&buf, options)
	return Snapshot(buf.Bytes()), err
}

// Import imports a snapshot, which must succeed.
func (km *Keymaster) Import(s Snapshot, mode ImportMode) {
	km.t.Helper()
	if err := km.importData(s, mode); err != nil {
		km.fatalf("%s import:\n%s", mode, describeError(err))
	}
}

func (km *Keymaster) importData(s Snapshot, mode ImportMode) error {
	err := km.call().ImportData(bytes.NewReader(s), bool(mode))
	if err != nil {
		return err
	}
	km.reg.forget()
	if mode == Full && s.Field("audit") == true {
		// the restored log may renumber below the mark (postgres resets its
		// sequence): the scenario's log starts at the import
		logs, err := km.call().ListAuditLogs(0, 1)
		if err != nil {
			return err
		}
		if len(logs) > 0 {
			km.mark.audit = logs[0].Id - 1
		}
	}
	return nil
}

// Edited is the snapshot changed by edit, for imports of other formats.
func (s Snapshot) Edited(edit func(document map[string]any)) Snapshot {
	var document map[string]any
	if err := json.Unmarshal(s, &document); err != nil {
		panic(err)
	}
	edit(document)
	raw, err := json.Marshal(document)
	if err != nil {
		panic(err)
	}
	return raw
}

// Field is a top-level field of the snapshot, as JSON decodes it.
func (s Snapshot) Field(name string) any {
	var document map[string]any
	if err := json.Unmarshal(s, &document); err != nil {
		panic(err)
	}
	return document[name]
}

// WithVersion is the snapshot claiming format version.
func (s Snapshot) WithVersion(version int) Snapshot {
	return s.Edited(func(document map[string]any) { document["version"] = version })
}

// WithMigration is the snapshot claiming the schema of migration; "" drops
// the claim.
func (s Snapshot) WithMigration(migration string) Snapshot {
	return s.Edited(func(document map[string]any) {
		if migration == "" {
			delete(document, "migration")
			return
		}
		document["migration"] = migration
	})
}

// WithoutKeyField is the snapshot as an older version wrote it, without
// field in its keys.
func (s Snapshot) WithoutKeyField(field string) Snapshot {
	return s.Edited(func(document map[string]any) {
		keys, _ := document["public_keys"].([]any)
		for _, key := range keys {
			if fields, ok := key.(map[string]any); ok {
				delete(fields, field)
			}
		}
	})
}

// SnapshotView checks what a snapshot holds.
type SnapshotView struct {
	km *Keymaster
	s  Snapshot
}

// Snapshot is a view of s for checking its format.
func (km *Keymaster) Snapshot(s Snapshot) *SnapshotView { return &SnapshotView{km, s} }

// ShouldHaveVersion checks the snapshot's format version.
func (v *SnapshotView) ShouldHaveVersion(version int) {
	v.km.t.Helper()
	if got, ok := v.s.Field("version").(float64); !ok || int(got) != version {
		v.km.errorf("the snapshot has version %v, want %d", v.s.Field("version"), version)
	}
}

// ShouldCarryNoAuditLog checks the snapshot leaves the audit log out.
func (v *SnapshotView) ShouldCarryNoAuditLog() {
	v.km.t.Helper()
	if audit, logs := v.s.Field("audit"), v.s.Field("audit_logs"); audit != nil || logs != nil {
		v.km.errorf("the snapshot carries an audit log: audit=%v, %v", audit, logs)
	}
}

// ShouldCarryAuditEntries checks the snapshot includes the audit log with
// n entries.
func (v *SnapshotView) ShouldCarryAuditEntries(n int) {
	v.km.t.Helper()
	logs, _ := v.s.Field("audit_logs").([]any)
	if v.s.Field("audit") != true || len(logs) != n {
		v.km.errorf("the snapshot carries %d audit entries (audit=%v), want %d", len(logs), v.s.Field("audit"), n)
	}
}

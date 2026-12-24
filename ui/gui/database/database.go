// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package database is the database page: back up to a file, restore from
// one, and migrate into another database, with or without the audit log.
package database

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/backup"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/form"
)

// Migrate copies the current database into the database dbType/dsn.
type Migrate func(ctx context.Context, dbType, dsn string, opts client.ExportOptions) error

// The actions of the page.
const (
	ActionBackup  = "backup"
	ActionRestore = "restore"
	ActionMigrate = "migrate"
)

// IDs of the page's controls.
const (
	ActionID    = "database_action"
	PathID      = "database_path"
	BrowseID    = "database_browse"
	TypeID      = "database_type"
	DSNID       = "database_dsn"
	AuditID     = "database_audit"
	AuditDaysID = "database_audit_days"
	AuditMaxID  = "database_audit_max"
	StartID     = "database_start"
)

var dbTypes = []string{"sqlite", "postgres", "mysql"}

// Page backs up, restores and migrates the database.
type Page struct {
	cl      client.Client
	migrate Migrate
	form    *form.Form

	action, path, dbType, dsn string
	audit                     bool
	auditDays, auditMax       int
}

// New is the database page; without migrate it offers backup and restore only.
func New(cl client.Client, migrate Migrate) *Page {
	p := &Page{cl: cl, migrate: migrate, action: ActionBackup, dbType: "postgres"}
	actions := []string{ActionBackup, ActionRestore}
	if migrate != nil {
		actions = append(actions, ActionMigrate)
	}
	options := make([]form.Option, len(actions))
	for i, a := range actions {
		options[i] = form.Option{Value: a, Label: i18n.T("database.action_" + a)}
	}
	types := make([]form.Option, len(dbTypes))
	for i, t := range dbTypes {
		types[i] = form.Option{Value: t, Label: t}
	}
	p.form = form.New(
		form.NewSelect(ActionID, i18n.T("database.action"), &p.action, func() []form.Option { return options }).OnChange(p.changed),
		form.Group(func() []form.Field {
			if p.action == ActionMigrate {
				return []form.Field{
					form.NewSelect(TypeID, i18n.T("database.type"), &p.dbType, func() []form.Option { return types }),
					form.NewText(DSNID, i18n.T("database.dsn"), &p.dsn).Masked(),
					form.Note(func() string { return i18n.T("database.dsn_hint") }),
				}
			}
			path := form.NewText(PathID, i18n.T("database.path"), &p.path)
			if p.action == ActionBackup {
				path.Placeholder(inHome(backup.FileName("", time.Now())))
				return []form.Field{path, form.Note(func() string { return i18n.T("gui.path_backup_hint") })}
			}
			return []form.Field{path, form.Note(func() string { return i18n.T("gui.path_hint") })}
		}),
		form.Group(func() []form.Field {
			if p.action == ActionRestore {
				return nil
			}
			fields := []form.Field{form.NewCheck(AuditID, i18n.T("database.audit"), &p.audit)}
			if p.audit {
				fields = append(fields,
					form.Number(AuditDaysID, i18n.T("database.audit_days"), &p.auditDays, 0, 100000),
					form.Number(AuditMaxID, i18n.T("database.audit_max"), &p.auditMax, 0, 100000000),
					form.Note(func() string { return i18n.T("database.zero_all") }),
				)
			}
			return fields
		}),
	)
	return p
}

// changed sets what an action starts with: like the CLI, backups leave the
// audit log out and migrations copy it.
func (p *Page) changed(action string) { p.audit = action == ActionMigrate }

// View is the form with its buttons.
func (p *Page) View(w *gg.Window) gg.View {
	buttons := []gg.View{}
	if p.action != ActionMigrate {
		buttons = append(buttons, kit.Button(BrowseID, i18n.T("gui.browse"), p.browse))
	}
	buttons = append(buttons, kit.PrimaryButton(StartID, i18n.T("database.btn_start"), p.start))
	return gg.Column(gg.ContainerCfg{
		Sizing:   gg.FillFit,
		MaxWidth: 640,
		Padding:  gg.NoPadding,
		Spacing:  gg.SpacingMedium,
		Content:  []gg.View{p.form.View(w), kit.Buttons(buttons...)},
	})
}

// browse picks the file in the system's file dialog.
func (p *Page) browse(w *gg.Window) {
	done := func(r gg.NativeDialogResult, w *gg.Window) {
		if paths := r.PathStrings(); r.Status == gg.DialogOK && len(paths) == 1 {
			p.path = paths[0]
		}
	}
	filters := []gg.NativeFileFilter{{Name: i18n.T("database.path"), Extensions: []string{"zst"}}}
	if p.action == ActionBackup {
		w.NativeSaveDialog(gg.NativeSaveDialogCfg{OnDone: done, Title: i18n.T("database.action_backup"),
			DefaultName: backup.FileName("", time.Now()), DefaultExtension: "zst", Filters: filters, ConfirmOverwrite: true})
		return
	}
	w.NativeOpenDialog(gg.NativeOpenDialogCfg{OnDone: done, Title: i18n.T("database.action_restore"), Filters: filters})
}

func (p *Page) start(w *gg.Window) {
	if !p.form.Validate() {
		return
	}
	opts := backup.Audit(p.audit, p.auditDays, p.auditMax, time.Now())
	path := strings.TrimSpace(p.path)
	switch p.action {
	case ActionBackup:
		p.backup(w, inHome(backup.FileName(path, time.Now())), opts)
	case ActionRestore:
		if path != "" {
			path = inHome(path)
		}
		p.restore(w, path)
	case ActionMigrate:
		p.migrateTo(w, p.dbType, strings.TrimSpace(p.dsn), opts)
	}
}

// inHome makes a relative path start in the home folder: the working
// directory of a program started from a file manager means nothing to its
// user.
func inHome(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, path)
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

// done reports a finished run.
func done(w *gg.Window, err error, failed, succeeded string, args ...any) {
	title := i18n.T("database.title")
	switch {
	case errors.Is(err, context.Canceled):
		kit.Message(w, title, i18n.T("deploy.op_cancelled"))
	case err != nil:
		kit.Error(w, title, errors.New(i18n.T(failed, err)))
	default:
		kit.Message(w, title, i18n.T(succeeded, args...))
	}
}

func (p *Page) backup(w *gg.Window, path string, opts client.ExportOptions) {
	write := func(w *gg.Window) {
		kit.Busy(w, i18n.T("database.backing_up"), func(ctx context.Context) error { return backup.Save(ctx, p.cl, path, opts) },
			func(w *gg.Window, err error) { done(w, err, "database.backup_failed", "database.backed_up", path) })
	}
	if _, err := os.Stat(path); err == nil {
		kit.Choose(w, i18n.T("database.title"), i18n.T("database.overwrite", path), []string{i18n.T("database.btn_overwrite")},
			func(w *gg.Window, _ int) { write(w) })
		return
	}
	write(w)
}

func (p *Page) restore(w *gg.Window, path string) {
	if path == "" {
		kit.Message(w, i18n.T("database.title"), i18n.T("database.path_required"))
		return
	}
	kit.Choose(w, i18n.T("database.title"), i18n.T("database.confirm_restore", path), []string{i18n.T("database.btn_restore")},
		func(w *gg.Window, _ int) {
			kit.Busy(w, i18n.T("database.restoring"), func(ctx context.Context) error { return backup.Load(ctx, p.cl, path) },
				func(w *gg.Window, err error) { done(w, err, "database.restore_failed", "database.restored") })
		})
}

func (p *Page) migrateTo(w *gg.Window, dbType, dsn string, opts client.ExportOptions) {
	if dsn == "" {
		kit.Message(w, i18n.T("database.title"), i18n.T("database.dsn_required"))
		return
	}
	confirm := "database.confirm_migrate"
	if opts.Audit {
		confirm = "database.confirm_migrate_audit"
	}
	kit.Choose(w, i18n.T("database.title"), i18n.T(confirm, dbType), []string{i18n.T("database.btn_migrate")},
		func(w *gg.Window, _ int) {
			kit.Busy(w, i18n.T("database.migrating"), func(ctx context.Context) error { return p.migrate(ctx, dbType, dsn, opts) },
				func(w *gg.Window, err error) { done(w, err, "database.migrate_failed", "database.migrated") })
		})
}

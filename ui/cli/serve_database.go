// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build !nocli && !noserver

package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/core"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/internal/logging"
	"github.com/toeirei/keymaster/v2/server"
)

// errMoved ends 'keymaster serve' as a failure, so that systemd and Docker
// start it again.
var errMoved = errors.New("the server moved to another database; start it again, unless systemd or Docker does")

// inContainer tells whether this process runs in a container.
func inContainer() bool {
	for _, mark := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(mark); err == nil {
			return true
		}
	}
	return os.Getenv("KUBERNETES_SERVICE_HOST") != ""
}

// adminDatabase is how the admin UI moves the database of c.
func (f *front) adminDatabase(c *core.Core, end func()) server.Database {
	return server.Database{Types: config.DatabaseTypes, FixedBy: f.databaseSetBy, Container: inContainer(), Check: core.CheckDatabase,
		Move:    func(ctx context.Context, dbType, dsn string) error { return moveDatabase(ctx, c, dbType, dsn) },
		Restart: func() { f.moved.Store(true); end() }}
}

// moveDatabase copies c into an unused database and puts that into the active
// profile. The old one becomes a profile of its own, the way back.
func moveDatabase(ctx context.Context, c *core.Core, dbType, dsn string) error {
	if file, _, _ := strings.Cut(strings.TrimPrefix(dsn, "file:"), "?"); dbType == "sqlite" && file != "" {
		// the next start may be from another folder
		if e, err := endpointOf(config.ConfigDatabase{Type: dbType, Dsn: dsn}); err == nil {
			dsn = e.database.Dsn
		}
	}
	configMu.Lock()
	defer configMu.Unlock()
	next, err := movedProfiles(appConfig, activeProfile, config.ConfigDatabase{Type: dbType, Dsn: dsn})
	if err != nil {
		return err
	}
	// before anything is in the new database
	if err := config.CanSave(); err != nil {
		return i18n.WrapError(err, "errors.client.database_config_readonly")
	}
	if err := c.CopyDatabase(ctx, dbType, dsn); err != nil {
		return err
	}
	if err := config.SaveProfiles(next); err != nil {
		return i18n.WrapError(err, "errors.client.database_not_saved")
	}
	appConfig.Profiles, appConfig.DefaultProfile = next.Profiles, next.DefaultProfile
	return nil
}

// movedProfiles is c with the profile called active on another database.
func movedProfiles(c config.Config, active string, to config.ConfigDatabase) (config.Config, error) {
	old, ok := c.Profiles[active]
	if !ok {
		return c, fmt.Errorf("unknown profile %q", active)
	}
	name := active[:min(len(active), 56)] + "-old"
	for i := 2; ; i++ {
		if _, taken := c.Profiles[name]; !taken {
			break
		}
		name = fmt.Sprintf("%s-old-%d", active[:min(len(active), 56)], i)
	}
	if len(c.Profiles) == 1 {
		// the only one needs no default, one of two does
		c.DefaultProfile = cmp.Or(c.DefaultProfile, active)
	}
	c, err := c.PutProfile(active, active, config.ConfigProfile{Label: old.Label, Database: to})
	if err != nil {
		return c, err
	}
	old.Label = "" // two of the same name could not be told apart
	return c.PutProfile("", name, old)
}

// adminLogs reads the log file at path for the admin UI; nil without one.
func adminLogs(path string) func(server.LogQuery) (server.LogPage, error) {
	if path == "" {
		return nil
	}
	return func(q server.LogQuery) (server.LogPage, error) {
		page := server.LogPage{Day: q.Day}
		var err error
		if page.Days, err = logging.Days(path); err != nil {
			return page, err
		}
		if page.Day == "" {
			if len(page.Days) == 0 {
				return page, nil
			}
			page.Day = page.Days[0]
		}
		entries, next, err := logging.Read(path, logging.Query{Day: page.Day, Level: q.Level, Text: q.Text, Before: q.Before, Limit: q.Limit})
		page.Next = next
		for _, e := range entries {
			entry := server.LogEntry{Time: e.Time, Level: e.Level, Message: e.Message}
			for _, f := range e.Fields {
				entry.Fields = append(entry.Fields, [2]string{f.Name, f.Value})
			}
			page.Entries = append(page.Entries, entry)
		}
		return page, err
	}
}

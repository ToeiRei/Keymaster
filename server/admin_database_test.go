// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package server_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"github.com/toeirei/keymaster/v2/server"
)

func TestMovingTheDatabase(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var moved []string
		var failing error
		var restarted atomic.Bool
		d := server.Database{
			Types: []string{"sqlite", "postgres"},
			Check: func(_ context.Context, dbType, _ string) (api.DatabaseCheck, error) {
				return api.DatabaseCheck{Place: "db/" + dbType, Unused: true}, nil
			},
			Move: func(_ context.Context, dbType, dsn string) error {
				moved = append(moved, dbType+" "+dsn)
				return failing
			},
			Restart: func() { restarted.Store(true) },
		}
		_, open := serveAdminWith(t, server.Backups{}, func(a *server.Admin) { a.Database = d })
		b := loggedIn(t, open)
		check := func() error {
			r, err := b.calls().CheckDatabase(t.Context(), &pb.CheckDatabaseRequest{Type: "postgres", Dsn: "x"})
			if err == nil && (r.GetPlace() != "db/postgres" || !r.GetUnused()) {
				t.Errorf("found %v", r)
			}
			return sent(err)
		}
		move := func() error {
			_, err := b.calls().MoveDatabase(t.Context(), &pb.MoveDatabaseRequest{Type: "postgres", Dsn: "secret"})
			return sent(err)
		}
		for what, call := range map[string]func() error{"check": check, "move": move} {
			if err := call(); !errors.Is(err, api.ErrPasswordNeeded) {
				t.Errorf("%s without the password: %v", what, err)
			}
		}
		b.unlock(strong)
		if err := check(); err != nil {
			t.Error(err)
		}
		if s, err := b.calls().GetDatabase(t.Context(), &pb.GetDatabaseRequest{}); err != nil || s.GetPlace() != "/data/km.db" || len(s.GetTypes()) != 2 {
			t.Errorf("status %v, %v", s, err)
		}

		busy := func() bool {
			r, err := b.calls().ListLocks(t.Context(), &pb.ListLocksRequest{})
			if err != nil {
				t.Fatal(err)
			}
			return len(r.GetLocks()) > 0
		}
		failing = errors.New("no")
		if err := move(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		if j := b.job(); j.GetError() == nil || restarted.Load() || busy() {
			t.Errorf("after a failure: %v, restarted %t", j, restarted.Load())
		}
		failing = nil
		if err := move(); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if j := b.job(); j.GetEnded() == nil || j.GetError() != nil || strings.Contains(j.String(), "secret") {
			t.Errorf("job %v", j)
		}
		if restarted.Load() || !busy() {
			t.Errorf("nobody may change what stays behind; restarted %t", restarted.Load())
		}
		time.Sleep(time.Minute)
		if !restarted.Load() || !slices.Equal(moved, []string{"postgres secret", "postgres secret"}) {
			t.Errorf("moved %v, restarted %t", moved, restarted.Load())
		}
	})
}

func TestADatabaseFixedElsewhereStays(t *testing.T) {
	_, open := serveAdminWith(t, server.Backups{}, func(a *server.Admin) {
		a.Database = server.Database{FixedBy: "KEYMASTER_DATABASE_DSN", Move: func(context.Context, string, string) error {
			t.Error("it moved")
			return nil
		}}
	})
	b := loggedIn(t, open)
	b.unlock(strong)
	if _, err := b.calls().MoveDatabase(t.Context(), &pb.MoveDatabaseRequest{}); err == nil || !strings.Contains(sent(err).Error(), "KEYMASTER_DATABASE_DSN") {
		t.Errorf("answer %v", err)
	}
	if b.job() != nil {
		t.Error("a job was started")
	}
}

func TestLogsInTheAdminUI(t *testing.T) {
	var asked server.LogQuery
	_, open := serveAdminWith(t, server.Backups{}, func(a *server.Admin) {
		a.Logs = func(q server.LogQuery) (server.LogPage, error) {
			asked = q
			return server.LogPage{Day: "2026-01-09", Days: []string{"2026-01-09"}, Next: 7,
				Entries: []server.LogEntry{{Level: slog.LevelWarn, Message: "hm", Fields: [][2]string{{"n", "1"}}}}}, nil
		}
	})
	b := open("127.0.0.1:1")
	list := func(r *pb.ListLogsRequest) (*pb.ListLogsResponse, error) {
		res, err := b.calls().ListLogs(t.Context(), r)
		return res, sent(err)
	}
	if _, err := list(&pb.ListLogsRequest{}); !errors.Is(err, api.ErrAdminLogin) {
		t.Errorf("without a login: %v", err)
	}
	b = loggedIn(t, open)
	res, err := list(&pb.ListLogsRequest{Level: "WARN", Text: "x", Before: 9, Limit: 1e6})
	if err != nil || !res.GetFile() || res.GetNext() != 7 || res.GetEntries()[0].GetLevel() != "WARN" || res.GetEntries()[0].GetFields()[0].GetValue() != "1" {
		t.Errorf("got %v, %v", res, err)
	}
	if want := (server.LogQuery{Level: slog.LevelWarn, Text: "x", Before: 9, Limit: 200}); asked != want {
		t.Errorf("asked for %+v", asked)
	}
	if _, err := list(&pb.ListLogsRequest{Level: "loud"}); err == nil {
		t.Error("an unknown level is taken")
	}

	_, open = serveAdmin(t)
	b = loggedIn(t, open)
	if res, err := list(&pb.ListLogsRequest{}); err != nil || res.GetFile() {
		t.Errorf("without a file: %v, %v", res, err)
	}
}

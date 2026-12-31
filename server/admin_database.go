// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package server

import (
	"context"
	"log/slog"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/api/rpc"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"github.com/toeirei/keymaster/v2/i18n"
)

const (
	// checkTimeout is how long the test of a database may take.
	checkTimeout = 15 * time.Second
	// restartAfter lets the browser see the end of a move before the server
	// goes.
	restartAfter = 3 * time.Second
	// maxLogs bounds one answer of ListLogs.
	maxLogs = 200
)

// Database is how the server moves to another database.
type Database struct {
	Types []string
	// FixedBy is the flag or variable that names the database, "" if the
	// config file does: only that can be changed here.
	FixedBy string
	// Container tells that files outside of volumes do not last.
	Container bool
	// Check tests a database without changing it. Its errors, and those of
	// Move, hold no secrets.
	Check func(ctx context.Context, dbType, dsn string) (api.DatabaseCheck, error)
	// Move copies everything into an unused database, which the next start
	// uses.
	Move func(ctx context.Context, dbType, dsn string) error
	// Restart ends the server so that whatever runs it starts it again.
	Restart func()
}

func (h *adminHandler) GetDatabase(ctx context.Context, _ *pb.GetDatabaseRequest) (*pb.DatabaseStatus, error) {
	info, err := h.a.Gate.DatabaseInfo(ctx)
	if err != nil {
		return nil, err
	}
	d := h.a.Database
	return &pb.DatabaseStatus{Type: info.Type, Place: info.Place, Size: info.Size, Migration: info.Migration, ResponseMicros: info.Response.Microseconds(),
		Maintained: rpc.FromTime(info.Maintained), Types: d.Types, FixedBy: d.FixedBy, Container: d.Container}, nil
}

// CheckDatabase needs the password: it reaches into the server's network.
func (h *adminHandler) CheckDatabase(ctx context.Context, r *pb.CheckDatabaseRequest) (*pb.CheckDatabaseResponse, error) {
	if err := h.a.sensitive(ctx); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	found, err := h.a.Database.Check(ctx, r.GetType(), r.GetDsn())
	if err != nil {
		return nil, err
	}
	return &pb.CheckDatabaseResponse{Place: found.Place, Unused: found.Unused}, nil
}

func (h *adminHandler) MoveDatabase(ctx context.Context, r *pb.MoveDatabaseRequest) (*pb.Job, error) {
	if err := h.a.sensitive(ctx); err != nil {
		return nil, err
	}
	d := h.a.Database
	if d.FixedBy != "" {
		return nil, i18n.NewError("errors.client.database_fixed", d.FixedBy)
	}
	return h.a.startJob(ctx, pb.JobKind_JOB_KIND_MOVE, func(ctx context.Context, _ *job) error {
		done := func() {}
		if keeper, ok := h.s.service.(api.LockKeeper); ok {
			var err error
			if done, err = keeper.Operate(ctx, jobNames[pb.JobKind_JOB_KIND_MOVE]); err != nil {
				return err
			}
		}
		if err := d.Move(ctx, r.GetType(), r.GetDsn()); err != nil {
			done()
			return err
		}
		// it stays read-only: a change now would be lost
		slog.InfoContext(ctx, "moved to another database, ending for a restart")
		time.AfterFunc(restartAfter, d.Restart)
		return nil
	})
}

// LogQuery says which entries of the server's log to show, newest first.
type LogQuery struct {
	// Day is one of [LogPage.Days], "" for the newest.
	Day string
	// Level is the least serious one.
	Level slog.Level
	Text  string
	// Before is the Next of the page before, 0 for the first.
	Before, Limit int
}

// LogPage is an answer to a [LogQuery].
type LogPage struct {
	Day  string
	Days []string
	// Next is 0 if there is no rest.
	Next    int
	Entries []LogEntry
}

// LogEntry is a record of the log.
type LogEntry struct {
	Time    time.Time
	Level   slog.Level
	Message string
	// Fields are names and values.
	Fields [][2]string
}

func (h *adminHandler) ListLogs(_ context.Context, r *pb.ListLogsRequest) (*pb.ListLogsResponse, error) {
	if h.a.Logs == nil {
		return &pb.ListLogsResponse{}, nil
	}
	q := LogQuery{Day: r.GetDay(), Level: slog.LevelDebug, Text: r.GetText(), Before: int(r.GetBefore()), Limit: int(r.GetLimit())}
	if q.Limit <= 0 || q.Limit > maxLogs {
		q.Limit = maxLogs
	}
	if r.GetLevel() != "" {
		if err := q.Level.UnmarshalText([]byte(r.GetLevel())); err != nil {
			return nil, err
		}
	}
	page, err := h.a.Logs(q)
	if err != nil {
		return nil, err
	}
	return &pb.ListLogsResponse{File: true, Day: page.Day, Days: page.Days, Next: int64(page.Next), Entries: rpc.Each(page.Entries, func(e LogEntry) *pb.LogEntry {
		return &pb.LogEntry{Time: rpc.FromTime(e.Time), Level: e.Level.String(), Message: e.Message, Fields: rpc.Each(e.Fields, func(f [2]string) *pb.LogField {
			return &pb.LogField{Name: f[0], Value: f[1]}
		})}
	})}, nil
}

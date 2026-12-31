// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"connectrpc.com/connect"
	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/api/rpc"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// maxBackup bounds an uploaded backup, which is compressed.
const maxBackup = 256 << 20

// Backups are how the server writes and reads backup files.
type Backups struct {
	Write func(ctx context.Context, s api.Service, w io.Writer, opts api.ExportOptions) error
	Read  func(ctx context.Context, s api.Service, r io.Reader) error
	// Inspect fails if Read would not take the file.
	Inspect func(r io.Reader) (api.BackupInfo, error)
	// Save puts a backup into the server's folder, with the audit log if asked
	// to, and returns its name; nil without a folder.
	Save func(ctx context.Context, s api.Service, audit bool) (name string, err error)
	// Schedule tells about the backups the server makes by itself, nil if it
	// does not.
	Schedule func() BackupSchedule
}

// BackupSchedule tells about scheduled backups.
type BackupSchedule struct {
	Folder string
	// Last is zero before the first.
	Last, Next time.Time
	// Failed tells that the newest attempt did not work.
	Failed bool
}

// handleBackups offers backups as plain requests: they may be large, and
// nothing of one is read before the browser may send it.
func (a *admin) handleBackups(mux *http.ServeMux) {
	if a.Backups.Write == nil {
		return
	}
	handle := func(path string, do func(w http.ResponseWriter, r *http.Request) error) {
		mux.Handle("POST "+path, http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			err := a.opened(r.Context())
			if err == nil {
				var call context.Context
				var leave func()
				if call, leave, err = a.enter(r.Context(), r.Header); err == nil {
					defer leave()
					r = r.WithContext(call)
					if err = a.sensitive(call); err == nil {
						err = do(w, r)
					}
				}
			}
			if err != nil {
				a.refuse(w, err)
			}
		})))
	}
	handle("/backup", a.download)
	handle("/restore/check", a.inspect)
	handle("/restore", a.restore)
}

// refuse sends an error like the calls do, as JSON of the message Error.
func (a *admin) refuse(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		status = http.StatusRequestEntityTooLarge
	} else if failed, ok := errors.AsType[*connect.Error](failure(err)); ok {
		switch failed.Code() {
		case connect.CodeUnauthenticated:
			status = http.StatusUnauthorized
		case connect.CodePermissionDenied:
			status = http.StatusForbidden
		}
	}
	send(w, status, rpc.FromError(err))
}

func send(w http.ResponseWriter, status int, m proto.Message) {
	raw, err := protojson.Marshal(m)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

func (a *admin) download(w http.ResponseWriter, r *http.Request) error {
	var file bytes.Buffer
	if err := a.Backups.Write(r.Context(), a.s.service, &file, api.ExportOptions{Audit: r.URL.Query().Get("audit") != ""}); err != nil {
		return err
	}
	if err := a.Gate.BackupTaken(r.Context()); err != nil {
		return err
	}
	slog.InfoContext(r.Context(), "backup taken in the admin UI")
	w.Header().Set("Content-Type", "application/zstd")
	w.Header().Set("Content-Length", strconv.Itoa(file.Len()))
	_, _ = file.WriteTo(w)
	return nil
}

func (a *admin) inspect(w http.ResponseWriter, r *http.Request) error {
	info, err := a.Backups.Inspect(http.MaxBytesReader(w, r.Body, maxBackup))
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(map[string]any{
		"created": info.Created.UTC().Format(time.RFC3339), "keys": info.PublicKeys, "accounts": info.Accounts, "rules": info.Rules, "tags": info.Tags,
		"audit": info.Audit, "auditEntries": info.AuditEntries, "saves": a.Backups.Save != nil,
	})
}

// restore replaces everything with an uploaded backup, once the server has
// one of what is there, if it has a folder for it.
func (a *admin) restore(w http.ResponseWriter, r *http.Request) error {
	file, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBackup))
	if err != nil {
		return err
	}
	info, err := a.Backups.Inspect(bytes.NewReader(file))
	if err != nil {
		return err
	}
	started, err := a.startJob(r.Context(), pb.JobKind_JOB_KIND_RESTORE, func(ctx context.Context, j *job) error {
		if a.Backups.Save != nil {
			saved, err := a.Backups.Save(ctx, a.s.service, info.Audit)
			if err != nil {
				return err
			}
			a.mu.Lock()
			j.saved = saved
			a.mu.Unlock()
		}
		return a.Backups.Read(ctx, a.s.service, bytes.NewReader(file))
	})
	if err != nil {
		return err
	}
	send(w, http.StatusOK, started)
	return nil
}

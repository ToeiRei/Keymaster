// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package logging

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestReadingTheLog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keymaster.log")
	writeArchive(t, filepath.Join(dir, "keymaster-2026-01-08.log.gz"), `{"time":"2026-01-08T10:00:00Z","level":"INFO","msg":"old"}`+"\n", archiveMarker)
	// the log of a profile is another one
	writeArchive(t, filepath.Join(dir, "keymaster.home-2026-01-07.log.gz"), "", archiveMarker)
	var text string
	for i := range 5 {
		text += fmt.Sprintf(`{"time":"2026-01-09T10:0%d:00Z","level":"INFO","msg":"step","n":%d}`+"\n", i, i)
	}
	text += `{"time":"2026-01-09T11:00:00Z","level":"ERROR","msg":"Backup failed","error_category":"disk","more":{"a":1}}` + "\nnot JSON\n" + `{"time":"2026-01-09T11`
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 1, 9, 12, 0, 0, 0, time.Local)
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}

	days, err := Days(path)
	if want := []string{"2026-01-09", "2026-01-08"}; err != nil || !slices.Equal(days, want) {
		t.Errorf("days %v, %v", days, err)
	}
	read := func(q Query) (messages []string, next int) {
		t.Helper()
		if q.Limit == 0 {
			q.Limit = 100
		}
		entries, next, err := Read(path, q)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			m := e.Message
			for _, f := range e.Fields {
				m += " " + f.Name + "=" + f.Value
			}
			messages = append(messages, m)
		}
		return messages, next
	}
	failed := `Backup failed error_category=disk more={"a":1}`
	for _, tc := range []struct {
		name string
		q    Query
		want []string
	}{
		{"all, newest first", Query{Day: "2026-01-09"}, []string{failed, "step n=4", "step n=3", "step n=2", "step n=1", "step n=0"}},
		{"by level", Query{Day: "2026-01-09", Level: slog.LevelWarn}, []string{failed}},
		{"by message", Query{Day: "2026-01-09", Text: "backup"}, []string{failed}},
		{"by field", Query{Day: "2026-01-09", Text: "N=3"}, []string{"step n=3"}},
		{"an archive", Query{Day: "2026-01-08"}, []string{"old"}},
		{"a day without a log", Query{Day: "2026-01-01"}, nil},
	} {
		if got, next := read(tc.q); !slices.Equal(got, tc.want) || next != 0 {
			t.Errorf("%s: %q, rest %d", tc.name, got, next)
		}
	}

	var all []string
	for q := (Query{Day: "2026-01-09", Text: "step", Limit: 2}); ; {
		page, next := read(q)
		all = append(all, page...)
		if q.Before = next; next == 0 {
			break
		}
	}
	if want := []string{"step n=4", "step n=3", "step n=2", "step n=1", "step n=0"}; !slices.Equal(all, want) {
		t.Errorf("in pages: %q", all)
	}
	for _, day := range []string{"", "../../x", "2026-1-9"} {
		if _, _, err := Read(path, Query{Day: day, Limit: 1}); err == nil {
			t.Errorf("day %q is taken", day)
		}
	}
}

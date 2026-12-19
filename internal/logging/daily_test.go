// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package logging

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeArchive(t *testing.T, path, text, marker string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	gz.Comment = marker
	if _, err := io.WriteString(gz, text); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func readArchive(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gz.Close() }()
	data, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestDailyRotationAndRetention(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keymaster.log")
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.Local)
	old := now.AddDate(0, 0, -1)
	if err := os.WriteFile(path, []byte("previous day\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	purged := filepath.Join(dir, "keymaster-2026-01-02.log.gz")
	kept := filepath.Join(dir, "keymaster-2026-01-03.log.gz")
	foreign := filepath.Join(dir, "keymaster-2026-01-01.log.gz")
	writeArchive(t, purged, "old", archiveMarker)
	writeArchive(t, kept, "on cutoff", archiveMarker)
	writeArchive(t, foreign, "not managed", "other application")

	var reports []error
	w, err := newDailyWriter(path, 7, func() time.Time { return now }, func(_ string, err error) {
		if err != nil {
			reports = append(reports, err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	if len(reports) != 0 {
		t.Fatalf("unexpected maintenance errors: %v", reports)
	}
	if got := readArchive(t, filepath.Join(dir, "keymaster-2026-01-09.log.gz")); got != "previous day\n" {
		t.Fatalf("archive = %q", got)
	}
	if _, err := os.Stat(purged); !os.IsNotExist(err) {
		t.Fatalf("old managed archive not purged: %v", err)
	}
	for _, file := range []string{kept, foreign} {
		if _, err := os.Stat(file); err != nil {
			t.Fatalf("expected archive to remain: %v", err)
		}
	}
	if _, err := w.Write([]byte("current day\n")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, now, now); err != nil {
		t.Fatal(err)
	}
	now = now.AddDate(0, 0, 1)
	if _, err := w.Write([]byte("next day\n")); err != nil {
		t.Fatal(err)
	}
	if got := readArchive(t, filepath.Join(dir, "keymaster-2026-01-10.log.gz")); got != "current day\n" {
		t.Fatalf("second archive = %q", got)
	}
	active, err := os.ReadFile(path)
	if err != nil || string(active) != "next day\n" {
		t.Fatalf("active log = %q, err = %v", active, err)
	}
}

func TestRotationWithoutHardLinks(t *testing.T) {
	previous := linkFile
	linkFile = func(string, string) error { return &os.LinkError{Op: "link", Err: errors.ErrUnsupported} }
	t.Cleanup(func() { linkFile = previous })

	dir := t.TempDir()
	path := filepath.Join(dir, "keymaster.log")
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.Local)
	old := now.AddDate(0, 0, -1)
	if err := os.WriteFile(path, []byte("previous day\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	var reports []error
	w, err := newDailyWriter(path, 7, func() time.Time { return now }, func(_ string, err error) {
		if err != nil {
			reports = append(reports, err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	if len(reports) != 0 {
		t.Fatalf("rotation failed: %v", reports)
	}
	if got := readArchive(t, filepath.Join(dir, "keymaster-2026-01-09.log.gz")); got != "previous day\n" {
		t.Fatalf("archive = %q", got)
	}
	if active, err := os.ReadFile(path); err != nil || len(active) != 0 {
		t.Fatalf("active log = %q, err = %v; want a fresh file", active, err)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(dir, ".keymaster-log-*.tmp")); len(leftovers) != 0 {
		t.Fatalf("temporary files left: %v", leftovers)
	}
}

func TestRotationConflictContinuesWithoutOverwriting(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "custom.jsonl")
	archive := filepath.Join(dir, "custom-2026-01-09.jsonl.gz")
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.Local)
	if err := os.WriteFile(path, []byte("old\n"), 0600); err != nil {
		t.Fatal(err)
	}
	old := now.AddDate(0, 0, -1)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	writeArchive(t, archive, "unrelated", "other application")
	var reports []error
	w, err := newDailyWriter(path, 0, func() time.Time { return now }, func(_ string, err error) {
		if err != nil {
			reports = append(reports, err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	if _, err := w.Write([]byte("new\n")); err != nil {
		t.Fatal(err)
	}
	if len(reports) == 0 {
		t.Fatal("expected rotation failure to be reported")
	}
	if got := readArchive(t, archive); got != "unrelated" {
		t.Fatalf("existing archive changed: %q", got)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "old\nnew\n" {
		t.Fatalf("active log = %q, err = %v", data, err)
	}
}

func TestRotationRecoversPublishedArchive(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keymaster.log")
	archive := filepath.Join(dir, "keymaster-2026-01-09.log.gz")
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.Local)
	if err := os.WriteFile(path, []byte("same"), 0600); err != nil {
		t.Fatal(err)
	}
	old := now.AddDate(0, 0, -1)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	writeArchive(t, archive, "same", archiveMarker)
	var reports []error
	w, err := newDailyWriter(path, 0, func() time.Time { return now }, func(_ string, err error) {
		if err != nil {
			reports = append(reports, err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	if len(reports) != 0 {
		t.Fatalf("unexpected recovery errors: %v", reports)
	}
	active, err := os.ReadFile(path)
	if err != nil || len(active) != 0 {
		t.Fatalf("active log = %q, err = %v", active, err)
	}
	if got := readArchive(t, archive); got != "same" {
		t.Fatalf("archive = %q", got)
	}
}

func TestRetentionKeepsOtherProfilesArchives(t *testing.T) {
	dir := t.TempDir()
	own := filepath.Join(dir, "keymaster.event-2020-01-01.log.gz")
	others := []string{
		filepath.Join(dir, "keymaster-2020-01-01.log.gz"),
		filepath.Join(dir, "keymaster.event-2027-2020-01-01.log.gz"),
	}
	for _, path := range append(others, own) {
		writeArchive(t, path, "old", archiveMarker)
	}
	w, err := newDailyWriter(filepath.Join(dir, "keymaster.event.log"), 1, time.Now, func(_ string, err error) {
		if err != nil {
			t.Error(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	if _, err := os.Stat(own); !os.IsNotExist(err) {
		t.Fatalf("own archive not purged: %v", err)
	}
	for _, path := range others {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("another log's archive purged: %v", err)
		}
	}
}

func TestDisabledRetentionKeepsOldArchives(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keymaster.log")
	archive := filepath.Join(dir, "keymaster-2020-01-01.log.gz")
	writeArchive(t, archive, "kept", archiveMarker)
	w, err := newDailyWriter(path, 0, time.Now, func(_ string, err error) {
		if err != nil {
			t.Error(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	if got := readArchive(t, archive); got != "kept" {
		t.Fatalf("archive = %q", got)
	}
}

func TestDailyWriterProcess(t *testing.T) {
	path := os.Getenv("KEYMASTER_LOG_WRITER_TEST_PATH")
	if path == "" {
		return
	}
	id := os.Getenv("KEYMASTER_LOG_WRITER_TEST_ID")
	w, err := newDailyWriter(path, 0, time.Now, func(_ string, err error) {
		if err != nil {
			t.Error(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	for i := range 100 {
		if _, err := fmt.Fprintf(w, "%s:%d\n", id, i); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDailyWriterCoordinatesProcesses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keymaster.log")
	now := time.Now()
	yesterday := now.AddDate(0, 0, -1)
	if err := os.WriteFile(path, []byte("previous day\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, yesterday, yesterday); err != nil {
		t.Fatal(err)
	}
	var commands []*exec.Cmd
	var outputs []*bytes.Buffer
	for i := range 2 {
		cmd := exec.Command(os.Args[0], "-test.run=^TestDailyWriterProcess$")
		cmd.Env = append(os.Environ(), "KEYMASTER_LOG_WRITER_TEST_PATH="+path, fmt.Sprintf("KEYMASTER_LOG_WRITER_TEST_ID=%d", i))
		output := &bytes.Buffer{}
		cmd.Stdout, cmd.Stderr = output, output
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		commands = append(commands, cmd)
		outputs = append(outputs, output)
	}
	for i, cmd := range commands {
		if err := cmd.Wait(); err != nil {
			t.Fatalf("writer failed: %v: %s", err, outputs[i])
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	seen := make(map[string]bool)
	for _, line := range lines {
		seen[line] = true
	}
	if len(lines) != 200 || len(seen) != 200 {
		t.Fatalf("got %d lines, %d unique; want 200", len(lines), len(seen))
	}
	archive := filepath.Join(filepath.Dir(path), "keymaster-"+yesterday.Format(time.DateOnly)+".log.gz")
	if got := readArchive(t, archive); got != "previous day\n" {
		t.Fatalf("archive = %q", got)
	}
}

func TestPersistentRotationFailureIsReportedOnce(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "custom.jsonl")
	yesterday := time.Now().AddDate(0, 0, -1)
	archive := filepath.Join(dir, "custom-"+yesterday.Format(time.DateOnly)+".jsonl.gz")
	if err := os.WriteFile(path, []byte("old\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, yesterday, yesterday); err != nil {
		t.Fatal(err)
	}
	writeArchive(t, archive, "unrelated", "other application")

	var console bytes.Buffer
	logger, _, closer, err := New(&console, 0, path, "info", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = closer.Close() }()
	for range 5 {
		logger.Info("record")
	}
	if got := strings.Count(console.String(), "rotate log"); got != 1 {
		t.Fatalf("rotation failure reported %d times, want once:\n%s", got, console.String())
	}
}

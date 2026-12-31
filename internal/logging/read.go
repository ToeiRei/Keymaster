// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package logging

import (
	"bufio"
	"bytes"
	"cmp"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Field is a further value of an [Entry].
type Field struct{ Name, Value string }

// Entry is a record of the log file.
type Entry struct {
	Time    time.Time
	Level   slog.Level
	Message string
	Fields  []Field
}

// Query says which entries [Read] returns.
type Query struct {
	// Day is one of [Days], as 2006-01-02.
	Day string
	// Level is the least serious one.
	Level slog.Level
	// Text has to be in the entry, in any case.
	Text string
	// Before continues a list, 0 starts with the newest.
	Before int
	Limit  int
}

// activeDay is the day of the active log, "" without one.
func activeDay(path string) string {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return ""
	}
	return info.ModTime().Format(time.DateOnly)
}

// Days are the days the log at path has entries of, newest first.
func Days(path string) ([]string, error) {
	files, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	var days []string
	if day := activeDay(path); day != "" {
		days = append(days, day)
	}
	ext := filepath.Ext(path)
	for _, f := range files {
		date, ok := strings.CutPrefix(f.Name(), strings.TrimSuffix(filepath.Base(path), ext)+"-")
		if !ok || !f.Type().IsRegular() {
			continue
		}
		if date, ok = strings.CutSuffix(date, ext+".gz"); !ok {
			continue
		}
		if _, err := time.Parse(time.DateOnly, date); err == nil {
			days = append(days, date)
		}
	}
	slices.SortFunc(days, func(a, b string) int { return cmp.Compare(b, a) })
	return slices.Compact(days), nil
}

// openDay opens the log of day, wherever it is by now.
func openDay(path, day string) (io.ReadCloser, error) {
	if activeDay(path) == day {
		return openRegular(path, os.O_RDONLY)
	}
	f, err := openRegular((&dailyWriter{path: path}).archivePath(day), os.O_RDONLY)
	if err != nil {
		return nil, err
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return struct {
		io.Reader
		io.Closer
	}{gz, f}, nil
}

// Read returns the entries of the log at path that q asks for, newest first,
// and the Before of the rest, 0 if there is none.
func Read(path string, q Query) (entries []Entry, next int, err error) {
	// the day becomes part of a file name
	if _, err := time.Parse(time.DateOnly, q.Day); err != nil {
		return nil, 0, err
	}
	f, err := openDay(path, q.Day)
	if errors.Is(err, os.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()

	type numbered struct {
		line int
		Entry
	}
	var found []numbered
	text := strings.ToLower(q.Text)
	lines := bufio.NewReader(f)
	for n := 1; q.Before == 0 || n < q.Before; n++ {
		line, err := lines.ReadBytes('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, 0, err
		}
		if e, ok := parseEntry(line); ok && e.Level >= q.Level && e.has(text) {
			// one more tells whether there is a rest
			if found = append(found, numbered{n, e}); len(found) > q.Limit+1 {
				found = found[1:]
			}
		}
		if err != nil {
			break
		}
	}
	if len(found) > q.Limit {
		found = found[1:]
		if len(found) > 0 {
			next = found[0].line
		}
	}
	for _, e := range slices.Backward(found) {
		entries = append(entries, e.Entry)
	}
	return entries, next, nil
}

// has tells whether the lower case text is in e.
func (e Entry) has(text string) bool {
	return text == "" || strings.Contains(strings.ToLower(e.Message), text) || slices.ContainsFunc(e.Fields, func(f Field) bool {
		return strings.Contains(strings.ToLower(f.Name+"="+f.Value), text)
	})
}

// parseEntry reads a line of the log; false for what is none, such as the
// half line of a crash.
func parseEntry(line []byte) (e Entry, ok bool) {
	d := json.NewDecoder(bytes.NewReader(line))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return e, false
	}
	for d.More() {
		name, err := d.Token()
		if err != nil {
			return e, false
		}
		var raw json.RawMessage
		if err := d.Decode(&raw); err != nil {
			return e, false
		}
		value := string(raw)
		if raw[0] == '"' && json.Unmarshal(raw, &value) != nil {
			return e, false
		}
		switch name {
		case slog.TimeKey:
			e.Time, err = time.Parse(time.RFC3339Nano, value)
		case slog.LevelKey:
			err = e.Level.UnmarshalText([]byte(value))
		case slog.MessageKey:
			e.Message = value
		default:
			e.Fields = append(e.Fields, Field{name.(string), value})
		}
		if err != nil {
			return e, false
		}
	}
	_, err := d.Token()
	return e, err == nil
}

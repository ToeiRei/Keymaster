// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package logging configures Keymaster's operational logs.
package logging

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	charmlog "github.com/charmbracelet/log"
)

// maxPendingReports bounds the problems held back while the console is off.
const maxPendingReports = 20

// Console controls whether log records are displayed on the terminal. It also
// shows problems of the logging itself, such as a failing log file, once per
// problem instead of once per record, and holds them back while the console
// is off (e.g. while the TUI owns the screen).
type Console struct {
	enabled  atomic.Bool
	mu       sync.Mutex
	out      io.Writer
	reported map[string]string
	pending  []string
}

// SetEnabled enables or suppresses terminal log output. Enabling it shows
// the problems that were held back meanwhile.
func (c *Console) SetEnabled(enabled bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.enabled.Store(enabled)
	if !enabled {
		return
	}
	for _, msg := range c.pending {
		_, _ = io.WriteString(c.out, msg)
	}
	c.pending = nil
}

// report shows a logging problem of the given kind unless the same problem
// was already shown. A nil err marks the kind as working again, so the next
// failure of that kind is shown once more.
func (c *Console) report(kind string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err == nil {
		delete(c.reported, kind)
		return
	}
	msg := fmt.Sprintf("keymaster: %s: %v\n", kind, err)
	if c.reported[kind] == msg {
		return
	}
	c.reported[kind] = msg
	if c.enabled.Load() {
		_, _ = io.WriteString(c.out, msg)
	} else if len(c.pending) < maxPendingReports {
		c.pending = append(c.pending, msg)
	}
}

// fileOnlyKey marks a context of [FileOnly].
type fileOnlyKey struct{}

// FileOnly marks ctx so records logged with it skip the terminal and go to
// the log file only: for what the terminal already shows in another form.
func FileOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, fileOnlyKey{}, true)
}

// toScreen reports whether records logged with ctx may reach the terminal.
func (h *handler) toScreen(ctx context.Context, level slog.Level) bool {
	fileOnly, _ := ctx.Value(fileOnlyKey{}).(bool)
	return !fileOnly && h.console.enabled.Load() && h.screen.Enabled(ctx, level)
}

// handler sends records to the terminal and, if one is open, the log file.
type handler struct {
	console *Console
	screen  slog.Handler
	file    slog.Handler
}

// *[handler] implements [slog.Handler]
var _ slog.Handler = (*handler)(nil)

// Enabled reports whether the terminal or the file takes level.
func (h *handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.toScreen(ctx, level) || (h.file != nil && h.file.Enabled(ctx, level))
}

// Handle writes record to the terminal and the file as their levels allow;
// a failing file is reported once on the console.
func (h *handler) Handle(ctx context.Context, record slog.Record) error {
	var screenErr, fileErr error
	if h.toScreen(ctx, record.Level) {
		screenErr = h.screen.Handle(ctx, record.Clone())
	}
	if h.file != nil && h.file.Enabled(ctx, record.Level) {
		fileErr = h.file.Handle(ctx, record.Clone())
		h.console.report("writing log file", fileErr)
	}
	return errors.Join(screenErr, fileErr)
}

// WithAttrs returns a handler adding attrs on both outputs.
func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := &handler{console: h.console, screen: h.screen.WithAttrs(attrs)}
	if h.file != nil {
		next.file = h.file.WithAttrs(attrs)
	}
	return next
}

// WithGroup returns a handler grouping under name on both outputs.
func (h *handler) WithGroup(name string) slog.Handler {
	next := &handler{console: h.console, screen: h.screen.WithGroup(name)}
	if h.file != nil {
		next.file = h.file.WithGroup(name)
	}
	return next
}

// ParseLevel parses a file log level: debug, info, warn or error, in any case.
func ParseLevel(level string) (slog.Level, error) {
	var parsed slog.Level
	if err := parsed.UnmarshalText([]byte(strings.ToUpper(level))); err != nil {
		return 0, fmt.Errorf("invalid log level %q: %w", level, err)
	}
	return parsed, nil
}

// New creates a logger with independent console and JSON output levels.
// The caller must close the returned file once logging is finished.
func New(output io.Writer, verbosity int, path, level string, retentionDays int) (*slog.Logger, *Console, io.WriteCloser, error) {
	if retentionDays < 0 {
		return nil, nil, nil, fmt.Errorf("invalid log retention %d: must be non-negative", retentionDays)
	}
	fileLevel, err := ParseLevel(level)
	if err != nil {
		return nil, nil, nil, err
	}
	console, screen := newConsole(output, verbosity)
	h := &handler{console: console, screen: screen}
	var closer io.WriteCloser
	if path != "" {
		f, err := newDailyWriter(path, retentionDays, time.Now, console.report)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("open log file: %w", err)
		}
		closer = f
		h.file = slog.NewJSONHandler(f, &slog.HandlerOptions{Level: fileLevel})
	}
	return slog.New(h), console, closer, nil
}

// newConsole is the terminal output: errors, plus one level more per -v.
func newConsole(output io.Writer, verbosity int) (*Console, slog.Handler) {
	console := &Console{out: output, reported: map[string]string{}}
	console.SetEnabled(true)
	screen := charmlog.New(output)
	switch {
	case verbosity <= 0:
		screen.SetLevel(charmlog.ErrorLevel)
	case verbosity == 1:
		screen.SetLevel(charmlog.WarnLevel)
	case verbosity == 2:
		screen.SetLevel(charmlog.InfoLevel)
	default:
		screen.SetLevel(charmlog.DebugLevel)
	}
	return console, screen
}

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
	"os"
	"strings"
	"sync/atomic"
	"time"

	charmlog "github.com/charmbracelet/log"
)

// Console controls whether log records are displayed on the terminal.
type Console struct {
	enabled atomic.Bool
}

// SetEnabled enables or suppresses terminal log output.
func (c *Console) SetEnabled(enabled bool) {
	c.enabled.Store(enabled)
}

type handler struct {
	console *Console
	screen  slog.Handler
	file    slog.Handler
}

func (h *handler) Enabled(ctx context.Context, level slog.Level) bool {
	return (h.console.enabled.Load() && h.screen.Enabled(ctx, level)) ||
		(h.file != nil && h.file.Enabled(ctx, level))
}

func (h *handler) Handle(ctx context.Context, record slog.Record) error {
	var screenErr, fileErr error
	if h.console.enabled.Load() && h.screen.Enabled(ctx, record.Level) {
		screenErr = h.screen.Handle(ctx, record.Clone())
	}
	if h.file != nil && h.file.Enabled(ctx, record.Level) {
		fileErr = h.file.Handle(ctx, record.Clone())
		if fileErr != nil {
			_, _ = fmt.Fprintf(os.Stderr, "keymaster: writing log file: %v\n", fileErr)
		}
	}
	return errors.Join(screenErr, fileErr)
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := &handler{console: h.console, screen: h.screen.WithAttrs(attrs)}
	if h.file != nil {
		next.file = h.file.WithAttrs(attrs)
	}
	return next
}

func (h *handler) WithGroup(name string) slog.Handler {
	next := &handler{console: h.console, screen: h.screen.WithGroup(name)}
	if h.file != nil {
		next.file = h.file.WithGroup(name)
	}
	return next
}

// New creates a logger with independent console and JSON output levels.
// The caller must close the returned file once logging is finished.
func New(output io.Writer, verbosity int, path, level string, retentionDays int) (*slog.Logger, *Console, io.WriteCloser, error) {
	if retentionDays < 0 {
		return nil, nil, nil, fmt.Errorf("invalid log retention %d: must be non-negative", retentionDays)
	}
	var fileLevel slog.Level
	if err := fileLevel.UnmarshalText([]byte(strings.ToUpper(level))); err != nil {
		return nil, nil, nil, fmt.Errorf("invalid log level %q: %w", level, err)
	}
	console, screen := newConsole(output, verbosity)
	h := &handler{console: console, screen: screen}
	var closer io.WriteCloser
	if path != "" {
		f, err := newDailyWriter(path, retentionDays, time.Now, func(err error) {
			_, _ = fmt.Fprintf(os.Stderr, "keymaster: log maintenance: %v\n", err)
		})
		if err != nil {
			return nil, nil, nil, fmt.Errorf("open log file: %w", err)
		}
		closer = f
		h.file = slog.NewJSONHandler(f, &slog.HandlerOptions{Level: fileLevel})
	}
	return slog.New(h), console, closer, nil
}

func newConsole(output io.Writer, verbosity int) (*Console, slog.Handler) {
	console := &Console{}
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

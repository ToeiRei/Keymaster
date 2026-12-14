// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync"
)

const maxBootstrapBytes = 1 << 20

// bootstrapRecord is a buffered startup record and its level.
type bootstrapRecord struct {
	level slog.Level
	data  []byte
}

// Bootstrap stores startup records until the file destination is configured.
type Bootstrap struct {
	mu       sync.Mutex
	records  []bootstrapRecord
	size     int
	level    slog.Level
	current  slog.Level
	output   io.Writer
	report   io.Writer
	ready    bool
	overflow bool
}

// Write stores or forwards a serialized startup record.
func (b *Bootstrap) Write(p []byte) (int, error) {
	if b.ready {
		if b.output == nil || b.current < b.level {
			return len(p), nil
		}
		return b.output.Write(p)
	}
	if b.size+len(p) > maxBootstrapBytes {
		if !b.overflow {
			_, _ = fmt.Fprintln(b.report, "keymaster: startup log buffer full; some records were dropped")
			b.overflow = true
		}
		return len(p), nil
	}
	b.records = append(b.records, bootstrapRecord{level: b.current, data: append([]byte(nil), p...)})
	b.size += len(p)
	return len(p), nil
}

// bootstrapHandler encodes startup records as JSON into the [Bootstrap]
// buffer, noting each record's level for [Bootstrap.Replay].
type bootstrapHandler struct {
	state *Bootstrap
	json  slog.Handler
}

// *[bootstrapHandler] implements [slog.Handler]
var _ slog.Handler = (*bootstrapHandler)(nil)

// Enabled takes every level; Replay applies the configured one.
func (h *bootstrapHandler) Enabled(context.Context, slog.Level) bool { return true }

// Handle buffers record.
func (h *bootstrapHandler) Handle(ctx context.Context, record slog.Record) error {
	h.state.mu.Lock()
	defer h.state.mu.Unlock()
	h.state.current = record.Level
	return h.json.Handle(ctx, record)
}

// WithAttrs returns a handler adding attrs, buffering into the same state.
func (h *bootstrapHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &bootstrapHandler{state: h.state, json: h.json.WithAttrs(attrs)}
}

// WithGroup returns a handler grouping under name, buffering into the same state.
func (h *bootstrapHandler) WithGroup(name string) slog.Handler {
	return &bootstrapHandler{state: h.state, json: h.json.WithGroup(name)}
}

// NewBootstrap creates a console logger that also buffers startup records.
func NewBootstrap(output io.Writer, verbosity int) (*slog.Logger, *Bootstrap) {
	console, screen := newConsole(output, verbosity)
	buffer := &Bootstrap{report: output}
	file := &bootstrapHandler{state: buffer, json: slog.NewJSONHandler(buffer, nil)}
	return slog.New(&handler{console: console, screen: screen, file: file}), buffer
}

// Replay writes buffered records to the file, respecting its configured level.
func (b *Bootstrap) Replay(output io.Writer, level string) error {
	minimum, err := ParseLevel(level)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, record := range b.records {
		if output != nil && record.level >= minimum {
			n, err := output.Write(record.data)
			if err == nil && n != len(record.data) {
				err = io.ErrShortWrite
			}
			if err != nil {
				return fmt.Errorf("replay startup log: %w", err)
			}
		}
	}
	b.records = nil
	b.size = 0
	b.output = output
	b.level = minimum
	b.ready = true
	return nil
}

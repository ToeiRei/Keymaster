// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package logging

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"strings"
	"sync"
)

const maxBootstrapBytes = 1 << 20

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

type bootstrapHandler struct {
	state *Bootstrap
	json  slog.Handler
}

func (h *bootstrapHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *bootstrapHandler) Handle(ctx context.Context, record slog.Record) error {
	h.state.mu.Lock()
	defer h.state.mu.Unlock()
	h.state.current = record.Level
	return h.json.Handle(ctx, record)
}

func (h *bootstrapHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &bootstrapHandler{state: h.state, json: h.json.WithAttrs(attrs)}
}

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
	var minimum slog.Level
	if err := minimum.UnmarshalText([]byte(strings.ToUpper(level))); err != nil {
		return fmt.Errorf("invalid log level: %w", err)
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

// ErrorCategory classifies errors without exposing their messages or arguments.
func ErrorCategory(err error) string {
	var networkError net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, os.ErrPermission):
		return "permission_denied"
	case errors.Is(err, os.ErrNotExist):
		return "not_found"
	case errors.Is(err, os.ErrExist):
		return "already_exists"
	case errors.As(err, &networkError) && networkError.Timeout():
		return "timeout"
	case errors.As(err, &networkError):
		return "network"
	default:
		return "other"
	}
}

// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/toeirei/keymaster/v2/internal/logging"
)

type loggingContextKey struct{}

type loggingSession struct {
	console   *logging.Console
	file      io.WriteCloser
	bootstrap *logging.Bootstrap
}

func (s *loggingSession) start(verbosity int) {
	logger, bootstrap := logging.NewBootstrap(os.Stderr, verbosity)
	s.bootstrap = bootstrap
	slog.SetDefault(logger)
}

func (s *loggingSession) configure(verbosity int, path, level string, retentionDays int) error {
	logger, console, file, err := logging.New(os.Stderr, verbosity, path, level, retentionDays)
	if err != nil {
		return err
	}
	if s.bootstrap != nil {
		if err := s.bootstrap.Replay(file, level); err != nil {
			if file != nil {
				err = errors.Join(err, file.Close())
			}
			return err
		}
		s.bootstrap = nil
	}
	slog.SetDefault(logger)
	s.console = console
	s.file = file
	return nil
}

func (s *loggingSession) close() error {
	if s.file == nil {
		return nil
	}
	if err := s.file.Close(); err != nil {
		return fmt.Errorf("close log file: %w", err)
	}
	return nil
}

func sessionFromContext(ctx context.Context) *loggingSession {
	if ctx == nil {
		return nil
	}
	session, _ := ctx.Value(loggingContextKey{}).(*loggingSession)
	return session
}

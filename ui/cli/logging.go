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
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/internal/errcat"
	"github.com/toeirei/keymaster/v2/internal/logging"
)

// Logging defaults, used when the configuration leaves a setting out or sets
// it to something invalid.
const (
	defaultLogLevel         = "info"
	defaultLogRetentionDays = 7
)

// defaultLogPath is where the log goes unless keymaster.yaml says otherwise.
func defaultLogPath() string {
	return defaultLogPathFor(runtime.GOOS, os.Getenv)
}

// logPath is the configured log file: the default location unless the
// configuration names one; "" for none.
func logPath(cfg config.ConfigLogging) string {
	if cfg.Path == nil {
		return defaultLogPath()
	}
	return *cfg.Path
}

// profileLogPath is the log file of profile: keymaster.event.log for
// keymaster.log. The dot keeps one log's archives (keymaster-<date>.log.gz)
// apart from another's when the daily writer purges them.
func profileLogPath(path, profile string) string {
	if path == "" || profile == "" {
		return path
	}
	ext := filepath.Ext(path)
	return strings.TrimSuffix(path, ext) + "." + profile + ext
}

// defaultLogPathFor places the log in %LocalAppData%\keymaster on Windows, so
// it does not travel with a roaming profile, and next to the user
// configuration file elsewhere (e.g. ~/.config/keymaster). XDG_CONFIG_HOME,
// when set, wins everywhere, as it does for the configuration. Without either
// directory it falls back to the working directory.
func defaultLogPathFor(goos string, getenv func(string) string) string {
	if local := getenv("LOCALAPPDATA"); goos == "windows" && local != "" && getenv("XDG_CONFIG_HOME") == "" {
		return filepath.Join(local, "keymaster", "keymaster.log")
	}
	configPath, err := config.GetConfigPath(false)
	if err != nil {
		return "keymaster.log"
	}
	return filepath.Join(filepath.Dir(configPath), "keymaster.log")
}

// logRedacted replaces secrets in error text written to the log file.
const logRedacted = "[REDACTED]"

// errorText is err's message for the log file with the database DSN and its
// password replaced: error messages can quote them, and log files end up in
// bug reports. The terminal shows the message unchanged.
func errorText(err error, dsn string) string {
	text := err.Error()
	for _, secret := range dsnSecrets(dsn) {
		text = strings.ReplaceAll(text, secret, logRedacted)
	}
	return text
}

// dsnSecrets is dsn itself, if it holds a password, followed by the password
// as URL (postgres://u:p@h), key=value (password=p) or MySQL (u:p@tcp(h)) DSNs
// spell it.
func dsnSecrets(dsn string) []string {
	var passwords []string
	if u, err := url.Parse(dsn); err == nil && u.User != nil {
		if p, ok := u.User.Password(); ok {
			passwords = append(passwords, p, url.QueryEscape(p))
		}
	}
	for _, field := range strings.Fields(dsn) {
		if k, v, ok := strings.Cut(field, "="); ok && strings.EqualFold(k, "password") {
			passwords = append(passwords, strings.Trim(v, `'"`))
		}
	}
	if at := strings.LastIndex(dsn, "@"); at > 0 && !strings.Contains(dsn, "://") {
		if _, p, ok := strings.Cut(dsn[:at], ":"); ok {
			passwords = append(passwords, p)
		}
	}
	passwords = slices.DeleteFunc(passwords, func(p string) bool { return p == "" })
	if len(passwords) == 0 {
		return nil
	}
	return append([]string{dsn}, passwords...)
}

// loggingContextKey carries the [loggingSession] in the command context.
type loggingContextKey struct{}

// loggingSession is the logging of one CLI run: the startup buffer until the
// configuration is read, then the configured console and file.
type loggingSession struct {
	console   *logging.Console
	file      io.WriteCloser
	bootstrap *logging.Bootstrap
	// path is the absolute path of the open log file, "" for none
	path string
}

// logFile is the log file the session of ctx writes, "" for none.
func logFile(ctx context.Context) string {
	if s := sessionFromContext(ctx); s != nil {
		return s.path
	}
	return ""
}

// start logs to the terminal and buffers the records for the file.
func (s *loggingSession) start(verbosity int) {
	logger, bootstrap := logging.NewBootstrap(os.Stderr, verbosity)
	s.bootstrap = bootstrap
	slog.SetDefault(logger)
}

// configure switches from the startup logger to the configured one. Invalid
// settings fall back to their defaults and a log file that cannot be opened
// leaves file logging off, so a broken logging section never keeps a command
// (in particular `keymaster debug`) from running. Each fallback is reported
// as an error, which the console shows at every verbosity.
func (s *loggingSession) configure(verbosity int, path, level string, retentionDays int) error {
	if _, err := logging.ParseLevel(level); err != nil {
		slog.Error("invalid logging.level, using the default", "value", level, "default", defaultLogLevel)
		level = defaultLogLevel
	}
	if retentionDays < 0 {
		slog.Error("invalid logging.retention_days, using the default", "value", retentionDays, "default", defaultLogRetentionDays)
		retentionDays = defaultLogRetentionDays
	}
	if path != "" {
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
	}
	logger, console, file, err := logging.New(os.Stderr, verbosity, path, level, retentionDays)
	if err != nil && path != "" {
		slog.Error("cannot open the log file, logging to the console only", "path", path, "error", err.Error(), "error_category", errcat.Of(err))
		logger, console, file, err = logging.New(os.Stderr, verbosity, "", level, retentionDays)
	}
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
	if file != nil {
		s.path = path
	}
	return nil
}

// close closes the log file, if one is open.
func (s *loggingSession) close() error {
	if s.file == nil {
		return nil
	}
	if err := s.file.Close(); err != nil {
		return fmt.Errorf("close log file: %w", err)
	}
	return nil
}

// sessionFromContext is the session of ctx, or nil.
func sessionFromContext(ctx context.Context) *loggingSession {
	if ctx == nil {
		return nil
	}
	session, _ := ctx.Value(loggingContextKey{}).(*loggingSession)
	return session
}

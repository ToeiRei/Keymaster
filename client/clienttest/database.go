// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package clienttest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/mysql"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	// sql drivers for the admin connections
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Engine is a database a scenario runs on.
type Engine string

const (
	SQLite   Engine = "sqlite"
	Postgres Engine = "postgres"
	MySQL    Engine = "mysql"
)

var allEngines = []Engine{SQLite, Postgres, MySQL}

// EnvDatabases overrides which engines scenarios run on, e.g. "sqlite" or
// "sqlite,postgres". Without it scenarios run on every engine, and on SQLite
// only on GitHub Actions.
const EnvDatabases = "KEYMASTER_TEST_DATABASES"

// selectedEngines is the set of engines scenarios run on.
func selectedEngines() ([]Engine, error) {
	raw, set := os.LookupEnv(EnvDatabases)
	if !set {
		if os.Getenv("GITHUB_ACTIONS") == "true" {
			return []Engine{SQLite}, nil
		}
		return allEngines, nil
	}
	var engines []Engine
	for name := range strings.SplitSeq(raw, ",") {
		engine := Engine(strings.TrimSpace(name))
		if !slices.Contains(allEngines, engine) {
			return nil, fmt.Errorf("%s: unknown database %q, want some of %v", EnvDatabases, engine, allEngines)
		}
		if !slices.Contains(engines, engine) {
			engines = append(engines, engine)
		}
	}
	if len(engines) == 0 {
		return nil, fmt.Errorf("%s is empty", EnvDatabases)
	}
	return engines, nil
}

// server is a database container shared by all scenarios of a test binary.
type server struct {
	once sync.Once
	err  error
	// admin creates and drops the scenarios' databases.
	admin *sql.DB
	// dsn is the DSN of database name.
	dsn       func(name string) string
	container testcontainers.Container
	// slots bounds the scenarios using the server at once; a scenario takes
	// one however many databases it opens, so they cannot starve each other.
	slots chan struct{}
}

var servers = map[Engine]*server{
	Postgres: {slots: make(chan struct{}, 8)},
	MySQL:    {slots: make(chan struct{}, 8)},
}

// databaseCount names the scenarios' databases.
var databaseCount atomic.Int64

// slotOf is a test's use of an engine.
type slotOf struct {
	t      testing.TB
	engine Engine
}

// slotted holds the slotOf of the tests that have a slot.
var slotted sync.Map

// takeSlot waits until a scenario may use engine and frees the slot when t
// ends. A test that has one already keeps it.
func takeSlot(t testing.TB, engine Engine) {
	s, ok := servers[engine]
	if !ok {
		return
	}
	if _, has := slotted.LoadOrStore(slotOf{t, engine}, true); has {
		return
	}
	s.slots <- struct{}{}
	t.Cleanup(func() {
		slotted.Delete(slotOf{t, engine})
		<-s.slots
	})
}

// Database returns the DSN of a fresh, empty database of engine for t,
// removed when t ends, for tests that open it themselves.
func Database(t testing.TB, engine Engine) string {
	t.Helper()
	takeSlot(t, engine)
	return newDatabase(t, engine)
}

// newDatabase returns the DSN of a fresh, empty database for t, removed when
// t ends.
func newDatabase(t testing.TB, engine Engine) string {
	t.Helper()
	if engine == SQLite {
		return filepath.Join(t.TempDir(), "keymaster.db")
	}

	s := servers[engine]
	s.once.Do(func() { s.err = s.start(engine) })
	if s.err != nil {
		t.Fatalf("%s is not available: %v\nScenarios need Docker for %s; set %s=sqlite to run without it.", engine, s.err, engine, EnvDatabases)
	}

	name := fmt.Sprintf("km_%d", databaseCount.Add(1))
	ctx := context.Background()
	if _, err := s.admin.ExecContext(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create %s database %s: %v", engine, name, err)
	}
	t.Cleanup(func() {
		drop := "DROP DATABASE IF EXISTS " + name
		if engine == Postgres {
			drop += " WITH (FORCE)"
		}
		if _, err := s.admin.ExecContext(ctx, drop); err != nil {
			t.Errorf("drop %s database %s: %v", engine, name, err)
		}
	})
	return s.dsn(name)
}

func (s *server) start(engine Engine) error {
	// Docker Desktop on Windows serves a named pipe, which the reaper
	// container cannot mount; inside its VM the socket is at the usual path
	if runtime.GOOS == "windows" && os.Getenv("TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE") == "" {
		if err := os.Setenv("TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE", "/var/run/docker.sock"); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	switch engine {
	case Postgres:
		c, err := postgres.Run(ctx, "postgres:17-alpine",
			postgres.WithUsername("keymaster"),
			postgres.WithPassword("keymaster"),
			postgres.WithDatabase("keymaster"),
			testcontainers.WithCmdArgs("-c", "max_connections=400"),
			testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(2*time.Minute)),
		)
		s.container = c
		if err != nil {
			return err
		}
		endpoint, err := c.PortEndpoint(ctx, "5432/tcp", "")
		if err != nil {
			return err
		}
		s.dsn = func(name string) string {
			return fmt.Sprintf("postgres://keymaster:keymaster@%s/%s?sslmode=disable", endpoint, name)
		}
		s.admin, err = sql.Open("pgx", s.dsn("keymaster"))
		if err != nil {
			return err
		}
	case MySQL:
		c, err := mysql.Run(ctx, "mysql:8.4",
			mysql.WithUsername("root"),
			mysql.WithPassword("keymaster"),
			mysql.WithDatabase("keymaster"),
			testcontainers.WithCmdArgs("--max-connections=400"),
			// in memory: a scenario creates every table, and MySQL syncs each one to disk
			testcontainers.WithTmpfs(map[string]string{"/var/lib/mysql": "rw"}),
			// the module waits a minute, too short while other binaries start containers
			testcontainers.WithWaitStrategy(wait.ForLog("port: 3306  MySQL Community Server").WithStartupTimeout(4*time.Minute)),
		)
		s.container = c
		if err != nil {
			return err
		}
		endpoint, err := c.PortEndpoint(ctx, "3306/tcp", "")
		if err != nil {
			return err
		}
		s.dsn = func(name string) string {
			return fmt.Sprintf("root:keymaster@tcp(%s)/%s?parseTime=true", endpoint, name)
		}
		s.admin, err = sql.Open("mysql", s.dsn("keymaster"))
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("no server for %s", engine)
	}
	return s.admin.PingContext(ctx)
}

// stopServers terminates the containers that were started.
func stopServers() error {
	var errs []error
	for engine, s := range servers {
		if s.admin != nil {
			errs = append(errs, s.admin.Close())
		}
		if s.container != nil {
			if err := testcontainers.TerminateContainer(s.container); err != nil {
				errs = append(errs, fmt.Errorf("stop %s: %w", engine, err))
			}
		}
	}
	return errors.Join(errs...)
}

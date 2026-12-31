// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build e2e

package e2e_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/mysql"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
)

// lastRelease is what people upgrade from.
const lastRelease = "v2.1.0"

func TestAnUpgradeKeepsTheHosts(t *testing.T) {
	t.Parallel()
	bin := t.TempDir()
	install := exec.CommandContext(t.Context(), "go", "install", "github.com/toeirei/keymaster/v2@"+lastRelease)
	install.Env = append(os.Environ(), "GOBIN="+bin, "GOFLAGS=")
	if out, err := install.CombinedOutput(); err != nil {
		t.Fatalf("install %s: %v\n%s", lastRelease, err, out)
	}
	alice, bob := newKey(t, "alice"), newKey(t, "bob")
	h, km := newHost(t, openSSH, nil), newKeymaster(t, "", "")
	current, dsn := km.config, filepath.Join(km.dir, "keymaster.db")
	km.program, km.config = filepath.Join(bin, executable("keymaster")), filepath.Join(km.dir, "old.yaml")
	if err := os.WriteFile(km.config, fmt.Appendf(nil, "database:\n  type: sqlite\n  dsn: '%s'\nlanguage: en\n", dsn), 0o600); err != nil {
		t.Fatal(err)
	}
	web := km.addHost(t, h, h.name, h.port)
	km.allow(t, alice, web)
	km.run(t, trust, "deploy", web)

	km.program, km.config = program, current

	km.run(t, "", "audit", web)
	km.allow(t, bob, web)
	km.run(t, "", "deploy")
	km.run(t, "", "rotate-key", web)
	h.shouldAdmit(t, alice, bob)
}

func TestMovingToAnotherDatabaseKeepsTheHosts(t *testing.T) {
	databases := map[string]func(t *testing.T) string{
		"postgres": func(t *testing.T) string {
			c, err := postgres.Run(t.Context(), "postgres:17-alpine", postgres.WithDatabase("keymaster"), postgres.BasicWaitStrategies())
			testcontainers.CleanupContainer(t, c)
			if err != nil {
				t.Fatal(err)
			}
			return c.MustConnectionString(t.Context(), "sslmode=disable")
		},
		"mysql": func(t *testing.T) string {
			c, err := mysql.Run(t.Context(), "mysql:8.4", mysql.WithDatabase("keymaster"),
				testcontainers.WithWaitStrategy(wait.ForLog("port: 3306  MySQL Community Server").WithStartupTimeout(4*time.Minute)))
			testcontainers.CleanupContainer(t, c)
			if err != nil {
				t.Fatal(err)
			}
			return c.MustConnectionString(t.Context(), "parseTime=true")
		},
	}
	for name, start := range databases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dsn := start(t)
			alice, bob := newKey(t, "alice"), newKey(t, "bob")
			h, old := newHost(t, openSSH, nil), newKeymaster(t, "", "")
			web := old.addHost(t, h, h.name, h.port)
			old.allow(t, alice, web)
			old.run(t, trust, "deploy", web)

			old.run(t, "", "migrate", "--type", name, "--dsn", dsn)

			moved := newKeymaster(t, name, dsn)
			moved.run(t, "", "audit", web)
			moved.allow(t, bob, web)
			moved.run(t, "", "deploy")
			moved.run(t, "", "rotate-key", web)
			h.shouldAdmit(t, alice, bob)
		})
	}
}

// server is the container image running `keymaster serve`.
type server struct {
	container testcontainers.Container
	url       string
}

func newServer(t *testing.T, options ...testcontainers.ContainerCustomizer) *server {
	t.Helper()
	c, err := testcontainers.Run(t.Context(), image(t, "../../Dockerfile", "../..", ""), append([]testcontainers.ContainerCustomizer{
		testcontainers.WithExposedPorts("8443/tcp"),
		testcontainers.WithWaitStrategy(wait.ForLog("fingerprint: ").WithStartupTimeout(time.Minute)),
	}, options...)...)
	testcontainers.CleanupContainer(t, c)
	if err != nil {
		t.Fatal(err)
	}
	url, err := c.PortEndpoint(t.Context(), "8443/tcp", "https")
	if err != nil {
		t.Fatal(err)
	}
	return &server{c, url}
}

// run runs a command on the server itself.
func (s *server) run(t *testing.T, args ...string) string {
	t.Helper()
	out, err := docker(t, "", append([]string{"exec", s.container.GetContainerID(), "keymaster"}, args...)...)
	if err != nil {
		t.Fatalf("on the server: keymaster %v: %v\n%s", args, err, out)
	}
	return out
}

var fingerprintPattern = regexp.MustCompile(`Server fingerprint: (SHA256:\S+)`)

// pair returns the installation of a new device of the server.
func (s *server) pair(t *testing.T, name string) *keymaster {
	t.Helper()
	device, km := newKey(t, name), newKeymaster(t, "", "")
	m := fingerprintPattern.FindStringSubmatch(s.run(t, "device", "add", name, device.line()))
	if m == nil {
		t.Fatal("the server does not tell its fingerprint")
	}
	km.run(t, "", "profile", "add", "home", "--server", s.url, "--identity", device.file(t), "--fingerprint", m[1])
	km.global = []string{"--profile", "home"}
	return km
}

func TestWhatALostDeviceDidIsUndoneOnTheHost(t *testing.T) {
	t.Parallel()
	lan, err := network.New(t.Context())
	testcontainers.CleanupNetwork(t, lan)
	if err != nil {
		t.Fatal(err)
	}
	alice, mallory := newKey(t, "alice"), newKey(t, "mallory")
	h := newHost(t, openSSH, nil, network.WithNetwork([]string{"web"}, lan))
	s := newServer(t, network.WithNetwork(nil, lan), testcontainers.WithEnv(map[string]string{"KEYMASTER_SERVER_SECOND_FACTOR": "off"}))
	desk, laptop := s.pair(t, "desk"), s.pair(t, "laptop")
	// only the server reaches the host by this name; the device answers its question
	web := desk.addHost(t, h, "web", "22")
	desk.allow(t, alice, web)
	desk.run(t, trust, "deploy", web)
	h.shouldAdmit(t, alice)

	laptop.allow(t, mallory, web)
	laptop.run(t, "", "deploy")
	h.shouldAdmit(t, mallory)

	s.run(t, "device", "remove", "laptop", "--rollback", "1h", "--yes")
	desk.run(t, "", "deploy")

	h.shouldAdmit(t, alice)
	h.shouldRefuse(t, mallory)
	if out, err := laptop.try(t, "", "account", "list"); err == nil {
		t.Errorf("the removed device still gets in:\n%s", out)
	}
}

func TestADeviceCannotGiveAccessWithoutThePassword(t *testing.T) {
	t.Parallel()
	device := newServer(t).pair(t, "laptop")

	device.run(t, "", "key", "list")
	k := newKey(t, "mallory")
	if out, err := device.try(t, "", "key", "add", "--algorithm", "ssh-ed25519", "--key-data", k.data(), "--comment", k.name); err == nil {
		t.Errorf("the device added a key without a password:\n%s", out)
	}
}

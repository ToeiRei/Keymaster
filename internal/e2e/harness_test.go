// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build e2e

// Package e2e_test runs the real program against real SSH servers in Docker.
// See README.md.
package e2e_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/pem"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"golang.org/x/crypto/ssh"
)

const (
	login       = "deploy"
	defaultFile = "/home/deploy/.ssh/authorized_keys"
	// trust answers the question about an unknown host key.
	trust = "2\n"
)

// program is the keymaster built from this checkout.
var program string

func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	// as in client/clienttest: the reaper cannot mount Docker Desktop's pipe
	if runtime.GOOS == "windows" && os.Getenv("TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE") == "" {
		_ = os.Setenv("TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE", "/var/run/docker.sock")
	}
	// the reaper removes the images 10 seconds after the last container ended,
	// while the next one may still be building
	_ = os.Setenv("RYUK_RECONNECTION_TIMEOUT", "5m")
	dir, err := os.MkdirTemp("", "keymaster-e2e")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()
	program = filepath.Join(dir, executable("keymaster"))
	if out, err := exec.Command("go", "build", "-o", program, "../..").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build keymaster: %v\n%s", err, out)
		return 1
	}
	defer removeImages()
	return m.Run()
}

func executable(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// key is a key pair of a person, a device or Keymaster.
type key struct {
	name   string
	signer ssh.Signer
	pem    []byte
}

func newKey(t *testing.T, name string) key {
	t.Helper()
	_, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(private, name)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return key{name, signer, pem.EncodeToMemory(block)}
}

// data is the base64 part of the public key.
func (k key) data() string {
	return strings.Fields(string(ssh.MarshalAuthorizedKey(k.signer.PublicKey())))[1]
}

func (k key) line() string { return "ssh-ed25519 " + k.data() + " " + k.name }

// file writes the private key to a file.
func (k key) file(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), k.name)
	if err := os.WriteFile(path, k.pem, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// kind is a sort of SSH server.
type kind struct {
	dockerfile, base string
	args             []string
	// path is the authorized_keys file, defaultFile if empty.
	path string
	// user is who logs in, login if empty.
	user string
	// secret holds the account settings this server needs.
	secret []string
}

// noPenalties keeps newer OpenSSH from blocking us for the logins that have to fail.
var noPenalties = []string{"-o", "PerSourcePenalties=no"}

var (
	openSSH    = kind{dockerfile: "openssh.Dockerfile", base: "debian:13-slim", args: noPenalties}
	oldOpenSSH = kind{dockerfile: "openssh.Dockerfile", base: "ubuntu:18.04"}
	dropbear   = kind{dockerfile: "dropbear.Dockerfile", base: "debian:13-slim",
		secret: []string{"key_line=sftp-server", "sftp_server_path=/usr/lib/sftp-server"}}
	openWrt = kind{dockerfile: "openwrt.Dockerfile", base: "openwrt/rootfs:x86-64", user: "root", path: "/etc/dropbear/authorized_keys",
		secret: []string{"key_line=sftp-server", "sftp_server_path=/usr/libexec/sftp-server", "authorized_keys_path=/etc/dropbear/authorized_keys"}}
	tinySSH   = kind{dockerfile: "tinyssh.Dockerfile", base: "debian:13-slim", secret: []string{"key_line=plain"}}
	otherPath = kind{dockerfile: "openssh.Dockerfile", base: "debian:13-slim",
		args: append([]string{"-o", "AuthorizedKeysFile=/etc/ssh/keys/%u"}, noPenalties...),
		path: "/etc/ssh/keys/deploy", secret: []string{"authorized_keys_path=/etc/ssh/keys/deploy"}}
	// readsACopy ignores what Keymaster writes, so a new key never works.
	readsACopy = kind{dockerfile: "openssh.Dockerfile", base: "debian:13-slim", args: otherPath.args}
	lockedDown = kind{dockerfile: "openssh.Dockerfile", base: "debian:13-slim", args: append([]string{
		"-o", "AllowUsers=deploy", "-o", "AuthenticationMethods=publickey", "-o", "MaxAuthTries=2", "-o", "MaxSessions=1",
		"-o", "DisableForwarding=yes", "-o", "PermitUserRC=no"}, noPenalties...)}
)

// farm are the servers every host test runs on.
var farm = map[string]kind{
	"debian 13":      openSSH,
	"ubuntu 18.04":   oldOpenSSH,
	"ubuntu 24.04":   {dockerfile: "openssh.Dockerfile", base: "ubuntu:24.04"},
	"alpine":         {dockerfile: "openssh.Dockerfile", base: "alpine:3.22", args: noPenalties},
	"almalinux 8":    {dockerfile: "openssh.Dockerfile", base: "almalinux:8"},
	"almalinux 9":    {dockerfile: "openssh.Dockerfile", base: "almalinux:9", args: noPenalties},
	"fedora":         {dockerfile: "openssh.Dockerfile", base: "fedora:latest", args: noPenalties},
	"opensuse":       {dockerfile: "openssh.Dockerfile", base: "opensuse/tumbleweed:latest", args: noPenalties},
	"arch":           {dockerfile: "openssh.Dockerfile", base: "archlinux:latest", args: noPenalties},
	"locked down":    lockedDown,
	"other key path": otherPath,
	"dropbear":       dropbear,
	"openwrt":        openWrt,
	"tinyssh":        tinySSH,
}

// images are what this run built, by tag. They carry the labels of
// testcontainers, whose reaper removes them if the run is cut off.
var images = struct {
	sync.Mutex
	built map[string]func() error
}{built: map[string]func() error{}}

// image builds an image once per run and returns its tag.
func image(t *testing.T, dockerfile, context, base string) string {
	t.Helper()
	tag := "keymaster-e2e:" + strings.ToLower(nonTag.ReplaceAllString(filepath.Base(dockerfile)+"-"+base, "-")) + "-" + testcontainers.SessionID()[:12]
	images.Lock()
	build, ok := images.built[tag]
	if !ok {
		build = sync.OnceValue(func() error {
			args := []string{"build", "-q", "-t", tag, "-f", dockerfile, "--build-arg", "BASE=" + base}
			for k, v := range testcontainers.GenericLabels() {
				args = append(args, "--label", k+"="+v)
			}
			if out, err := exec.Command("docker", append(args, context)...).CombinedOutput(); err != nil {
				return fmt.Errorf("build %s on %s: %w\n%s", dockerfile, base, err, out)
			}
			return nil
		})
		images.built[tag] = build
	}
	images.Unlock()
	if err := build(); err != nil {
		t.Fatal(err)
	}
	return tag
}

var nonTag = regexp.MustCompile(`[^A-Za-z0-9.]+`)

func removeImages() {
	for tag := range images.built {
		if out, err := exec.Command("docker", "image", "rm", "-f", tag).CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "remove %s: %v\n%s", tag, err, out)
		}
	}
}

// host is a running SSH server that lets first in.
type host struct {
	kind
	container testcontainers.Container
	name      string
	port      string
	first     key
	// login is who logs in with the keys.
	login string
}

// newHost starts a server; others may log in as well, as on a host someone set
// up by hand.
func newHost(t *testing.T, k kind, others []key, options ...testcontainers.ContainerCustomizer) *host {
	t.Helper()
	request := testcontainers.GenericContainerRequest{Started: true, ContainerRequest: testcontainers.ContainerRequest{
		Image: image(t, "hosts/"+k.dockerfile, "hosts", k.base),
		Cmd:   k.args, ExposedPorts: []string{"22/tcp"},
		WaitingFor: wait.ForListeningPort("22/tcp").WithStartupTimeout(time.Minute),
	}}
	for _, o := range options {
		if err := o.Customize(&request); err != nil {
			t.Fatal(err)
		}
	}
	c, err := testcontainers.GenericContainer(t.Context(), request)
	testcontainers.CleanupContainer(t, c)
	if err != nil {
		t.Fatalf("start %s on %s: %v", k.dockerfile, k.base, err)
	}
	if k.user == "" {
		k.user = login
	}
	if k.path == "" {
		k.path = defaultFile
	}
	h := &host{kind: k, container: c, first: newKey(t, "first"), login: k.user}
	endpoint, err := c.PortEndpoint(t.Context(), "22/tcp", "")
	if err != nil {
		t.Fatal(err)
	}
	if h.name, h.port, err = net.SplitHostPort(endpoint); err != nil {
		t.Fatal(err)
	}
	lines := h.first.line() + "\n"
	for _, o := range others {
		lines += o.line() + "\n"
	}
	h.write(t, lines)
	return h
}

// docker runs a docker command with input and returns its output.
func docker(t *testing.T, input string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "docker", args...)
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (h *host) sh(t *testing.T, input, script string) string {
	t.Helper()
	out, err := docker(t, input, "exec", "-i", h.container.GetContainerID(), "sh", "-c", script)
	if err != nil {
		t.Fatalf("on the host: %s: %v\n%s", script, err, out)
	}
	return out
}

// write puts lines into authorized_keys as the user would.
func (h *host) write(t *testing.T, lines string) {
	t.Helper()
	h.sh(t, lines, fmt.Sprintf(`f=%s; d=$(dirname $f); mkdir -p $d; cat > $f; chown -R %s $d; chmod 700 $d; chmod 600 $f`, h.path, h.login))
}

func (h *host) read(t *testing.T) string {
	t.Helper()
	return h.sh(t, "", "cat "+h.path)
}

// admits tells whether k gets a shell.
func (h *host) admits(t *testing.T, k key) bool {
	t.Helper()
	in, err := h.logsIn(t, k)
	if err != nil {
		t.Fatalf("login of %s broke off, which says nothing about its key: %v", k.name, err)
	}
	return in
}

// logsIn is admits with an error if the host hangs up.
func (h *host) logsIn(t *testing.T, k key) (bool, error) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(h.name, h.port), 10*time.Second)
	if err != nil {
		t.Fatalf("the host does not answer: %v", err)
	}
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	c, channels, requests, err := ssh.NewClientConn(conn, h.name, &ssh.ClientConfig{
		User: h.login, Auth: []ssh.AuthMethod{ssh.PublicKeys(k.signer)}, HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	if err != nil {
		_ = conn.Close()
		if !strings.Contains(err.Error(), "unable to authenticate") {
			return false, err
		}
		return false, nil
	}
	client := ssh.NewClient(c, channels, requests)
	defer func() { _ = client.Close() }()
	session, err := client.NewSession()
	if err != nil {
		return false, nil
	}
	out, err := session.Output("id -un")
	return err == nil && strings.TrimSuffix(string(out), "\n") == h.login, nil
}

func (h *host) shouldAdmit(t *testing.T, keys ...key) {
	t.Helper()
	for _, k := range keys {
		if !h.admits(t, k) {
			t.Errorf("%s cannot log in; authorized_keys:\n%s", k.name, h.read(t))
		}
	}
}

func (h *host) shouldRefuse(t *testing.T, keys ...key) {
	t.Helper()
	for _, k := range keys {
		if h.admits(t, k) {
			t.Errorf("%s can still log in; authorized_keys:\n%s", k.name, h.read(t))
		}
	}
}

// keymaster is an installation of its own: configuration, database, log.
type keymaster struct {
	program, dir, config string
	// global goes before every command.
	global []string
}

// newKeymaster sets one up on a database, SQLite if dbType is empty.
func newKeymaster(t *testing.T, dbType, dsn string) *keymaster {
	t.Helper()
	dir := t.TempDir()
	if dbType == "" {
		dbType, dsn = "sqlite", filepath.Join(dir, "keymaster.db")
	}
	km := &keymaster{program: program, dir: dir, config: filepath.Join(dir, "keymaster.yaml")}
	yaml := fmt.Sprintf("profiles:\n  default:\n    database:\n      type: %s\n      dsn: '%s'\ndefault_profile: default\nlanguage: en\n", dbType, dsn)
	if err := os.WriteFile(km.config, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { km.stop(t) })
	return km
}

// stop ends the background process, which holds the database open.
func (km *keymaster) stop(t *testing.T) {
	t.Helper()
	km.global = nil
	// t's context may have ended by now
	if out, err := km.command(context.Background(), "", "server", "stop", "--force").CombinedOutput(); err != nil {
		t.Logf("stop the background process: %v\n%s", err, out)
	}
}

func (km *keymaster) command(ctx context.Context, input string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, km.program, append(append([]string{"--config", km.config}, km.global...), args...)...)
	cmd.Dir, cmd.Stdin = km.dir, strings.NewReader(input)
	for _, v := range os.Environ() {
		// neither the settings nor the agent of whoever runs the tests
		if !strings.HasPrefix(v, "KEYMASTER_") && !strings.HasPrefix(v, "SSH_AUTH_SOCK=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "XDG_CONFIG_HOME="+km.dir)
	return cmd
}

// try runs a command that may fail.
func (km *keymaster) try(t *testing.T, input string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	var out bytes.Buffer
	cmd := km.command(ctx, input, args...)
	cmd.Stdout, cmd.Stderr = &out, &out
	// the background process may inherit the pipes
	cmd.WaitDelay = 5 * time.Second
	err := cmd.Run()
	return out.String(), err
}

func (km *keymaster) run(t *testing.T, input string, args ...string) string {
	t.Helper()
	out, err := km.try(t, input, args...)
	if err != nil {
		t.Fatalf("keymaster %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

// shouldFail runs a command that has to fail and say why.
func (km *keymaster) shouldFail(t *testing.T, input, why string, args ...string) {
	t.Helper()
	out, err := km.try(t, input, args...)
	if err == nil {
		t.Errorf("keymaster %s should have failed:\n%s", strings.Join(args, " "), out)
	} else if !strings.Contains(out, why) {
		t.Errorf("keymaster %s failed without saying %q:\n%s", strings.Join(args, " "), why, out)
	}
}

var idPattern = regexp.MustCompile(`ID: (\d+)`)

func id(t *testing.T, out string) string {
	t.Helper()
	m := idPattern.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no id in: %s", out)
	}
	return m[1]
}

// addHost adds h, reached at address and port, and returns the account's name.
func (km *keymaster) addHost(t *testing.T, h *host, address, port string) string {
	t.Helper()
	args := []string{"account", "create", "--username", h.login, "--hostname", address, "--port", port, "--secret-file", "private_key=" + h.first.file(t)}
	for _, s := range h.secret {
		args = append(args, "--secret", s)
	}
	km.run(t, "", args...)
	return h.login + "@" + net.JoinHostPort(address, port)
}

func (km *keymaster) addKey(t *testing.T, k key) string {
	t.Helper()
	return id(t, km.run(t, "", "key", "add", "--algorithm", "ssh-ed25519", "--key-data", k.data(), "--comment", k.name))
}

// allow gives k access to account and returns the id of the rule.
func (km *keymaster) allow(t *testing.T, k key, account string) string {
	t.Helper()
	return id(t, km.run(t, "", "rule", "add", "--key", km.addKey(t, k), "--account", account))
}

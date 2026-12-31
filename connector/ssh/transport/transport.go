// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package transport connects to remote hosts via SSH and reads and writes their
// authorized_keys files over SFTP.
package transport

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/util/security"
	"github.com/toeirei/keymaster/v2/util/sshagent"
	"golang.org/x/crypto/ssh"
)

// ErrPassphraseRequired is a sentinel error returned when an encrypted key is
// encountered but no passphrase was provided, signaling that the caller should prompt for one.
var ErrPassphraseRequired error = i18n.NewError("errors.ssh.passphrase_required")

// StripIPv6Brackets removes surrounding '[' and ']' from an IPv6 literal
// if present. For non-bracketed hosts the input is returned unchanged.
func StripIPv6Brackets(host string) string {
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		return strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	}
	return host
}

// ParseHostPort splits an address into host and port. It accepts input in
// several forms: "host", "host:port", "[ipv6]", "[ipv6]:port", and
// unbracketed IPv6. If no port is specified, the returned port is an empty
// string. IPv6 bracket characters are removed from the returned host.
func ParseHostPort(addr string) (host string, port string, err error) {
	s := strings.TrimSpace(addr)
	if s == "" {
		return "", "", fmt.Errorf("empty address")
	}
	// Strip user@ part if present
	if at := strings.LastIndex(s, "@"); at != -1 {
		s = s[at+1:]
	}

	// If bracketed IPv6
	if strings.HasPrefix(s, "[") {
		// regex: ^\[([^\]]+)\](?::(\d+))?$ -> capture host and optional port
		re := regexp.MustCompile(`^\[([^\]]+)\](?::(\d+))?$`)
		m := re.FindStringSubmatch(s)
		if m == nil {
			return "", "", fmt.Errorf("invalid bracketed IPv6: %s", s)
		}
		return m[1], m[2], nil
	}

	// Try net.SplitHostPort for host:port or ipv6:port (unbracketed)
	if h, p, e := net.SplitHostPort(s); e == nil {
		return h, p, nil
	}

	// No port specified, whole string is host (could be ipv4, name, or unbracketed ipv6)
	return s, "", nil
}

// JoinHostPort joins host and port into a canonical "host:port" string.
// If `port` is empty the provided `defaultPort` is used. IPv6 hosts will be
// bracketed as necessary.
func JoinHostPort(host, port, defaultPort string) string {
	h := StripIPv6Brackets(strings.TrimSpace(host))
	p := strings.TrimSpace(port)
	if p == "" {
		p = defaultPort
	}
	return net.JoinHostPort(h, p)
}

// CanonicalizeHostPort returns host:port form using default 22 if missing. An
// input without a host is an error: dialing it would reach this machine.
func CanonicalizeHostPort(input string) (string, error) {
	host, port, err := ParseHostPort(input)
	if err != nil || strings.TrimSpace(StripIPv6Brackets(strings.TrimSpace(host))) == "" {
		return "", i18n.NewError("errors.ssh.no_host", input)
	}
	return JoinHostPort(host, port, "22"), nil
}

// Default timeout values for SSH operations
const (
	// DefaultConnectionTimeout is the default timeout for establishing SSH connections
	DefaultConnectionTimeout = 10 * time.Second
	// DefaultLoginTimeout is how long connecting and logging in may take together
	DefaultLoginTimeout = 30 * time.Second
	// AgentLoginTimeout is the same with an SSH agent, which may ask its user
	AgentLoginTimeout = 2 * time.Minute
	// DefaultCommandTimeout is the default timeout for executing commands
	DefaultCommandTimeout = 30 * time.Second
	// DefaultSFTPTimeout is how long one step of an SFTP operation may take
	DefaultSFTPTimeout = 60 * time.Second
	// cancelGrace is how long a step may take that has to end properly
	// although the user cancelled
	cancelGrace = 10 * time.Second
)

// ConnectionConfig holds timeout configuration for SSH connections
type ConnectionConfig struct {
	AuthorizedKeysPath string
	// Context cancels connecting, and closes the connection when it ends; nil
	// is never.
	Context           context.Context
	ConnectionTimeout time.Duration
	LoginTimeout      time.Duration
	CommandTimeout    time.Duration
	SFTPTimeout       time.Duration
	// HostKeyCallback verifies the target's host key. It is required: this
	// package keeps no record of trusted host keys.
	HostKeyCallback ssh.HostKeyCallback
	// Agent is the SSH agent to fall back to; nil is the one of this process.
	Agent sshagent.Borrowed
}

func (c *ConnectionConfig) context() context.Context {
	if c.Context == nil {
		return context.Background()
	}
	return c.Context
}

// DefaultConnectionConfig returns a ConnectionConfig with default timeout values
func DefaultConnectionConfig() *ConnectionConfig {
	return &ConnectionConfig{
		ConnectionTimeout: DefaultConnectionTimeout,
		LoginTimeout:      DefaultLoginTimeout,
		CommandTimeout:    DefaultCommandTimeout,
		SFTPTimeout:       DefaultSFTPTimeout,
	}
}

// sftpClient defines an interface for SFTP operations, allowing for mocking in tests.
// It is satisfied by the *sftp.Client type.
type sftpClient interface {
	// Create and Open return an io.ReadWriteCloser to allow easier mocking
	// in tests while still allowing production code to use *sftp.File which
	// implements io.ReadWriteCloser.
	Create(path string) (io.ReadWriteCloser, error)
	Stat(p string) (os.FileInfo, error)
	Lstat(p string) (os.FileInfo, error)
	Mkdir(path string) error
	Chmod(path string, mode os.FileMode) error
	Remove(path string) error
	Rename(oldpath, newpath string) error
	Open(path string) (io.ReadWriteCloser, error)
	Close() error
}

// sftpClientAdapter adapts a *sftp.Client to the sftpClient interface by
// delegating calls and returning *sftp.File values as io.ReadWriteCloser.
// sftpRaw is an internal abstraction over the concrete *sftp.Client methods we
// use. Using this interface allows tests to inject a mock implementation while
// production code wraps the real *sftp.Client behind a small adapter.
type sftpRaw interface {
	Create(path string) (io.ReadWriteCloser, error)
	Stat(p string) (os.FileInfo, error)
	Mkdir(path string) error
	Chmod(path string, mode os.FileMode) error
	Remove(path string) error
	Rename(oldpath, newpath string) error
	Open(path string) (io.ReadWriteCloser, error)
	Close() error
	Lstat(string) (os.FileInfo, error)
}

// replacer is an SFTP client that can put a file in the place of another in
// one step. Replace fails with [errors.ErrUnsupported] if the server cannot.
type replacer interface {
	Replace(oldpath, newpath string) error
}

// replaceFile moves a file to where there may be one, without a moment in
// which there is none.
func replaceFile(fs sftpClient, oldpath, newpath string) error {
	if r, ok := fs.(replacer); ok {
		return r.Replace(oldpath, newpath)
	}
	return errors.ErrUnsupported
}

// lister is an SFTP client that lists directories.
type lister interface {
	ReadDir(name string) ([]os.FileInfo, error)
}

// Uploads get names of their own: the same login may be in Keymaster twice,
// and deployed twice at the same time.
func uploadName(prefix string) string { return prefix + rand.Text() }

// uploadAge is how old an upload has to be to count as left behind.
const uploadAge = time.Hour

// removeUploads deletes what a lost connection left next to finalPath, which
// was just written: its time tells what is old by the clock of the host.
func removeUploads(fs sftpClient, finalPath string, prefixes ...string) {
	l, ok := fs.(lister)
	if !ok {
		return
	}
	written, err := fs.Stat(finalPath)
	if err != nil {
		return
	}
	dir := path.Dir(finalPath)
	entries, err := l.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.Mode().IsRegular() && written.ModTime().Sub(e.ModTime()) > uploadAge &&
			slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(e.Name(), p) }) {
			_ = fs.Remove(path.Join(dir, e.Name()))
		}
	}
}

type sftpClientAdapter struct {
	client sftpRaw
	// link watches each call; nil watches none.
	link *lifeline
}

func (a *sftpClientAdapter) Create(path string) (io.ReadWriteCloser, error) {
	return a.file(func() (io.ReadWriteCloser, error) { return a.client.Create(path) })
}

func (a *sftpClientAdapter) Stat(p string) (os.FileInfo, error) {
	return watch(a.link, func() (os.FileInfo, error) { return a.client.Stat(p) })
}

func (a *sftpClientAdapter) Lstat(p string) (os.FileInfo, error) {
	return watch(a.link, func() (os.FileInfo, error) { return a.client.Lstat(p) })
}

func (a *sftpClientAdapter) Mkdir(path string) error {
	return a.link.do(func() error { return a.client.Mkdir(path) })
}

func (a *sftpClientAdapter) Chmod(path string, mode os.FileMode) error {
	return a.link.do(func() error { return a.client.Chmod(path, mode) })
}

func (a *sftpClientAdapter) Remove(path string) error {
	return a.link.do(func() error { return a.client.Remove(path) })
}

// Rename is only used to put key files in place, see lifeline.committed.
func (a *sftpClientAdapter) Rename(oldpath, newpath string) error {
	a.link.commit()
	return a.link.do(func() error { return a.client.Rename(oldpath, newpath) })
}

// *[sftpClientAdapter] implements [replacer]
var _ replacer = (*sftpClientAdapter)(nil)

// Replace implements [replacer].
func (a *sftpClientAdapter) Replace(oldpath, newpath string) error {
	if r, ok := a.client.(replacer); ok {
		a.link.commit()
		return a.link.do(func() error { return r.Replace(oldpath, newpath) })
	}
	return errors.ErrUnsupported
}

// *[sftpClientAdapter] implements [lister]
var _ lister = (*sftpClientAdapter)(nil)

// ReadDir implements [lister].
func (a *sftpClientAdapter) ReadDir(name string) ([]os.FileInfo, error) {
	if l, ok := a.client.(lister); ok {
		return watch(a.link, func() ([]os.FileInfo, error) { return l.ReadDir(name) })
	}
	return nil, errors.ErrUnsupported
}

func (a *sftpClientAdapter) Open(path string) (io.ReadWriteCloser, error) {
	return a.file(func() (io.ReadWriteCloser, error) { return a.client.Open(path) })
}

func (a *sftpClientAdapter) file(open func() (io.ReadWriteCloser, error)) (io.ReadWriteCloser, error) {
	f, err := watch(a.link, open)
	if err != nil {
		return nil, err
	}
	return &watchedFile{f, a.link}, nil
}

func (a *sftpClientAdapter) Close() error {
	if a == nil || a.client == nil {
		return nil
	}
	a.link.hurry() // the work is done, only the host's goodbye is missing
	return a.link.do(a.client.Close)
}

// sftpRealAdapter wraps a *sftp.Client and implements sftpRaw by delegating
// calls and converting the concrete *sftp.File return values to
// io.ReadWriteCloser where necessary.
type sftpRealAdapter struct {
	client *sftp.Client
}

func (r *sftpRealAdapter) Create(path string) (io.ReadWriteCloser, error) {
	return r.client.Create(path)
}

func (r *sftpRealAdapter) Lstat(p string) (os.FileInfo, error) { return r.client.Lstat(p) }
func (r *sftpRealAdapter) Stat(p string) (os.FileInfo, error)  { return r.client.Stat(p) }
func (r *sftpRealAdapter) Mkdir(path string) error             { return r.client.Mkdir(path) }
func (r *sftpRealAdapter) Chmod(path string, mode os.FileMode) error {
	return r.client.Chmod(path, mode)
}
func (r *sftpRealAdapter) Remove(path string) error { return r.client.Remove(path) }
func (r *sftpRealAdapter) Rename(oldpath, newpath string) error {
	return r.client.Rename(oldpath, newpath)
}

// *[sftpRealAdapter] implements [replacer]
var _ replacer = (*sftpRealAdapter)(nil)

// Replace implements [replacer] with an extension of OpenSSH.
func (r *sftpRealAdapter) Replace(oldpath, newpath string) error {
	if _, ok := r.client.HasExtension("posix-rename@openssh.com"); !ok {
		return errors.ErrUnsupported
	}
	return r.client.PosixRename(oldpath, newpath)
}

// listTimeout limits listing a directory, which a host could go on with.
const listTimeout = 5 * time.Second

// *[sftpRealAdapter] implements [lister]
var _ lister = (*sftpRealAdapter)(nil)

// ReadDir implements [lister].
func (r *sftpRealAdapter) ReadDir(name string) ([]os.FileInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	return r.client.ReadDirContext(ctx, name)
}

func (r *sftpRealAdapter) Open(path string) (io.ReadWriteCloser, error) { return r.client.Open(path) }
func (r *sftpRealAdapter) Close() error {
	if r == nil || r.client == nil {
		return nil
	}
	return r.client.Close()
}

// sshClientIface is a minimal interface used by this package to represent an
// SSH client. Using an interface allows tests to provide fake implementations
// without constructing a concrete *ssh.Client.
type sshClientIface interface {
	Close() error
}

// Deployer handles the connection and deployment to a remote host.
type Deployer struct {
	client sshClientIface
	sftp   sftpClient
	config *ConnectionConfig
	link   *lifeline
	// authKeyType is the type of the private key the connection authenticated
	// with; empty when the agent or caller-supplied auth methods were used.
	authKeyType string
}

// Follow makes the end of ctx the end of the connection, in place of the
// context it was opened with. While keys are being replaced, and after that,
// the connection stays open: the caller may have to put the old ones back.
func (d *Deployer) Follow(ctx context.Context) {
	if d.link != nil {
		d.link.follow(ctx, false)
	}
}

// Outlast is Follow for a connection that is needed after ctx: when ctx ends,
// it is only closed if the host does not answer.
func (d *Deployer) Outlast(ctx context.Context) {
	if d.link != nil {
		d.link.follow(ctx, true)
	}
}

// ServerVersion returns the identification string the server sent during the
// handshake, such as "SSH-2.0-OpenSSH_9.6". It is empty if the connection
// cannot tell. The string comes from the remote host and is not sanitized.
func (d *Deployer) ServerVersion() string {
	if conn, ok := d.client.(interface{ ServerVersion() []byte }); ok {
		return string(conn.ServerVersion())
	}
	return ""
}

// AuthKeyType returns the type of the private key the connection logged in
// with, as written in authorized_keys. It is empty if the login went through
// the SSH agent or through auth methods the caller supplied, because then the
// key that was accepted is not known.
func (d *Deployer) AuthKeyType() string {
	return d.authKeyType
}

// sshDial connects and logs in, both before ctx ends. It is a variable so that
// tests can return a fake client or a controlled error without a network.
var sshDial = func(ctx context.Context, network, addr string, cfg *ssh.ClientConfig) (sshClientIface, error) {
	conn, err := (&net.Dialer{Timeout: cfg.Timeout}).DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	client, err := await(ctx, func() (*ssh.Client, error) {
		c, channels, requests, err := ssh.NewClientConn(conn, addr, cfg)
		if err != nil {
			return nil, err
		}
		return ssh.NewClient(c, channels, requests), nil
	})
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return client, nil
}

// awaitGrace is how long [await] still waits after ctx ended.
const awaitGrace = time.Second

// await runs op, but not for longer than ctx: an SSH agent may wait for its
// user, and nothing can interrupt that. op then goes on without anyone waiting.
func await[T any](ctx context.Context, op func() (T, error)) (T, error) {
	type outcome struct {
		result T
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := op()
		done <- outcome{result, err}
	}()
	var o outcome
	select {
	case o = <-done:
	case <-ctx.Done():
		select {
		case o = <-done:
		case <-time.After(awaitGrace):
			o.err = errors.New("the login did not end")
		}
	}
	if ctx.Err() != nil {
		var none T
		if o.err == nil {
			return none, ctx.Err()
		}
		return none, fmt.Errorf("%w (%v)", ctx.Err(), o.err)
	}
	return o.result, o.err
}

// login connects to addr and logs in within timeout.
func login(addr string, sshConfig *ssh.ClientConfig, timeout time.Duration, config *ConnectionConfig) (sshClientIface, error) {
	done, err := loginSlot(config.context(), addr)
	if err != nil {
		return nil, err
	}
	defer done()
	ctx, cancel := context.WithTimeout(config.context(), timeout)
	defer cancel()
	return sshDial(ctx, "tcp", addr, sshConfig)
}

// deployerOver starts SFTP over client, which it closes if that fails.
func deployerOver(client sshClientIface, config *ConnectionConfig) (*Deployer, error) {
	link := &lifeline{close: func() { _ = closeSSHClient(client) }, step: cmp.Or(config.SFTPTimeout, DefaultSFTPTimeout), grace: cancelGrace}
	link.follow(config.context(), false)
	sftpClient, err := watch(link, func() (sftpRaw, error) { return newSftpClient(client) })
	if err != nil {
		link.follow(context.Background(), false)
		_ = closeSSHClient(client)
		return nil, i18n.WrapError(err, "errors.ssh.sftp_client")
	}
	return &Deployer{client: client, sftp: &sftpClientAdapter{sftpClient, link}, config: config, link: link}, nil
}

// maxLogins is how many logins to one target may be under way at once. OpenSSH
// starts to drop connections at 10 (MaxStartups), counting those of others.
const maxLogins = 5

// loginSlots holds a chan struct{} per address.
var loginSlots sync.Map

// loginSlot waits until another login to addr may start and returns how to
// end it.
func loginSlot(ctx context.Context, addr string) (done func(), err error) {
	v, _ := loginSlots.LoadOrStore(addr, make(chan struct{}, maxLogins))
	slots := v.(chan struct{})
	select {
	case slots <- struct{}{}:
		return func() { <-slots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// newSftpClient is a package-level wrapper used to create an sftpRaw from an
// existing *ssh.Client. By default it wraps the real *sftp.Client with
// sftpRealAdapter. Tests may override this to return a mock sftpRaw.
var newSftpClient = func(c sshClientIface) (sftpRaw, error) {
	// The real sftp.NewClient requires a concrete *ssh.Client. In production
	// we expect the provided client to be a *ssh.Client; tests may override
	// this variable to accept alternative types.
	if c == nil {
		return nil, fmt.Errorf("nil ssh client")
	}
	if realClient, ok := c.(*ssh.Client); ok {
		real, err := sftp.NewClient(realClient)
		if err != nil {
			return nil, err
		}
		return &sftpRealAdapter{client: real}, nil
	}
	return nil, fmt.Errorf("unsupported ssh client type for sftp client creation")
}

// closeSSHClient is a safe wrapper around (*ssh.Client).Close that protects
// against nil pointers and panics that can occur when tests provide a
// zero-valued *ssh.Client. Tests may override this to provide a noop or
// controlled behavior.
var closeSSHClient = func(c sshClientIface) error {
	if c == nil {
		return nil
	}
	defer func() {
		if r := recover(); r != nil {
			_ = r
		}
	}()
	return c.Close()
}

// sshAgentGetter is an overrideable hook used to retrieve an SSH agent for
// authentication. Tests may replace this to return a fake agent.Agent.
var sshAgentGetter = sshagent.Dial

// signersOf is what logs in with the agent borrowed, or with the one of this
// process.
func signersOf(borrowed sshagent.Borrowed) (func() ([]ssh.Signer, error), error) {
	if borrowed == nil {
		if a := sshAgentGetter(); a != nil {
			return a.Signers, nil
		}
		return nil, i18n.NewError("errors.ssh.no_auth_method")
	}
	signers, err := sshagent.Signers(borrowed)
	if err != nil {
		return nil, err
	}
	if len(signers) == 0 {
		return nil, i18n.NewError("errors.ssh.no_auth_method")
	}
	return func() ([]ssh.Signer, error) { return signers, nil }, nil
}

// NewDeployerWithConfig connects with privateKey, falling back to the SSH agent
// when the key is missing or rejected. config.HostKeyCallback is required.
func NewDeployerWithConfig(host, user string, privateKey security.Secret, passphrase []byte, config *ConnectionConfig) (*Deployer, error) {
	return newDeployerInternal(host, user, privateKey, passphrase, config)
}

// newDeployerInternal is the internal implementation for creating deployers.
func newDeployerInternal(host, user string, privateKey security.Secret, passphrase []byte, config *ConnectionConfig) (*Deployer, error) {
	if config == nil || config.HostKeyCallback == nil {
		return nil, i18n.NewError("errors.ssh.no_hostkey_callback")
	}
	hostKeyCallback := config.HostKeyCallback

	// Add port 22 if not specified.
	addr, err := CanonicalizeHostPort(host)
	if err != nil {
		return nil, err
	}

	// keyErr keeps why the provided key could not be used, so it is not lost
	// when there is no agent to fall back to.
	var keyErr error

	// If a private key is provided, use it exclusively. This is the standard path
	// for deployment and auditing with a Keymaster system key.
	if len(privateKey) != 0 {
		var signer ssh.Signer
		var err error

		// Parse private key without making an extra copy where possible.
		err = privateKey.Use(func(b []byte) error {
			signer, err = ssh.ParsePrivateKey(b)
			return err
		})
		if err != nil {
			// Check if the error is because the key is encrypted.
			if _, ok := errors.AsType[*ssh.PassphraseMissingError](err); ok {
				// If it's encrypted and we have a passphrase, try to parse it again.
				if len(passphrase) > 0 {
					err = privateKey.Use(func(b []byte) error {
						signer, err = ssh.ParsePrivateKeyWithPassphrase(b, passphrase)
						return err
					})
				} else {
					// Key is encrypted, but we have no passphrase. Signal to the caller.
					return nil, ErrPassphraseRequired
				}
			}
		}

		if err != nil {
			keyErr = i18n.WrapError(err, "errors.ssh.parse_private_key")
		}

		// If we have a valid signer at this point (either unencrypted or successfully decrypted).
		if err == nil && signer != nil {
			sshConfig := &ssh.ClientConfig{
				User:            user,
				Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
				HostKeyCallback: hostKeyCallback,
				Timeout:         config.ConnectionTimeout,
			}
			client, err := login(addr, sshConfig, cmp.Or(config.LoginTimeout, DefaultLoginTimeout), config)
			if err == nil {
				// Success! We connected with the system key.
				d, err := deployerOver(client, config)
				if err != nil {
					return nil, err
				}
				d.authKeyType = signer.PublicKey().Type()
				return d, nil
			}
			keyErr = ClassifyConnectionError(host, err)
			if config.context().Err() != nil || IsConnectionTimeoutError(err) {
				return nil, keyErr // another key does not make the host answer
			}
			// If we provided a key and it failed, we will fall through to try the agent.
		}
	}

	// If no private key was provided, attempt to use the SSH agent.
	// This is used for bootstrapping/importing keys.
	ctx, cancel := context.WithTimeout(config.context(), AgentLoginTimeout)
	defer cancel()
	agentSigners, err := await(ctx, func() (func() ([]ssh.Signer, error), error) { return signersOf(config.Agent) })
	if err != nil {
		return nil, errors.Join(keyErr, err)
	}

	sshConfig := &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.PublicKeysCallback(agentSigners)},
		HostKeyCallback: hostKeyCallback,
		Timeout:         config.ConnectionTimeout,
	}

	client, err := login(addr, sshConfig, AgentLoginTimeout, config)
	if err != nil {
		err = ClassifyConnectionError(host, err)
		return nil, i18n.WrapError(err, "errors.ssh.agent_connect_failed")
	}

	// Success with agent.
	return deployerOver(client, config)
}

// DeployAuthorizedKeys uploads the new authorized_keys content and moves it into place.
// This function uses a pure-SFTP method to be compatible with restricted keys
// (e.g., command="internal-sftp"). The new file replaces the old one in one step,
// so an outage never leaves the host without one. Only for SFTP servers that
// cannot do that it takes a backup and two renames.
func (d *Deployer) DeployAuthorizedKeys(content string) error {
	if d.config != nil && d.config.AuthorizedKeysPath != "" {
		return deployKeyFile(d.sftp, d.keyPath(), content)
	}
	// 1. Ensure .ssh directory exists with correct permissions.
	const sshDir = ".ssh"
	if _, err := d.sftp.Stat(sshDir); err != nil {
		// If the directory doesn't exist, create it.
		if err := d.sftp.Mkdir(sshDir); err != nil {
			return fmt.Errorf("failed to create .ssh directory: %w", err)
		}
	}
	if err := d.sftp.Chmod(sshDir, 0700); err != nil {
		return fmt.Errorf("failed to chmod .ssh directory: %w", err)
	}

	// 2. Upload to a temporary file within the .ssh directory for atomic rename.
	tmpPath := path.Join(sshDir, uploadName("authorized_keys_keymaster."))
	f, err := d.sftp.Create(tmpPath)
	if err != nil {
		return fmt.Errorf("failed to create temporary file on remote: %w", err)
	}
	_, writeErr := f.Write([]byte(content))
	// a full disk may only show when closing
	if err := errors.Join(writeErr, f.Close()); err != nil {
		// Best effort to clean up the failed upload
		_ = d.sftp.Remove(tmpPath)
		return fmt.Errorf("failed to write to temporary file on remote: %w", err)
	}

	// 3. Set permissions on the temporary file before moving.
	if err := d.sftp.Chmod(tmpPath, 0600); err != nil {
		_ = d.sftp.Remove(tmpPath)
		return fmt.Errorf("failed to chmod temporary file: %w", err)
	}

	// the second prefix is from 2.1.0
	removeOld := func(finalPath string) {
		removeUploads(d.sftp, finalPath, "authorized_keys_keymaster", "authorized_keys.keymaster.")
	}

	// 4. Move the file into place, in one step if the server can.
	finalPath := path.Join(sshDir, "authorized_keys")
	backupPath := finalPath + ".keymaster-bak"
	if err := replaceFile(d.sftp, tmpPath, finalPath); err == nil {
		// one may be left from a server or version that needed it
		_ = d.sftp.Remove(backupPath)
		removeOld(finalPath)
		return nil
	} else if !errors.Is(err, errors.ErrUnsupported) {
		_ = d.sftp.Remove(tmpPath)
		return fmt.Errorf("failed to move authorized_keys file into place: %w", err)
	}

	// Step A: Remove any old backup file from a previous failed run.
	_ = d.sftp.Remove(backupPath)

	// Step B: Rename the current file to a backup. We ignore the error, as
	// the file may not exist on the first deployment.
	_ = d.sftp.Rename(finalPath, backupPath)

	// Step C: Rename the new file to the final destination.
	if err := d.sftp.Rename(tmpPath, finalPath); err != nil {
		// If the rename fails, try to restore the backup to leave the system in a stable state.
		_ = d.sftp.Rename(backupPath, finalPath)
		// Clean up the temp file regardless.
		_ = d.sftp.Remove(tmpPath)
		return fmt.Errorf("failed to rename authorized_keys file into place: %w", err)
	}

	// Step D: Success. Clean up the backup file.
	_ = d.sftp.Remove(backupPath)
	removeOld(finalPath)

	return nil
}

func (d *Deployer) keyPath() string {
	if d.config != nil && d.config.AuthorizedKeysPath != "" {
		return d.config.AuthorizedKeysPath
	}
	return ".ssh/authorized_keys"
}

func deployKeyFile(fs sftpClient, finalPath, content string) error {
	dir := path.Dir(finalPath)
	info, err := fs.Stat(dir)
	if err != nil {
		if !os.IsNotExist(err) || path.Base(dir) != ".ssh" {
			return fmt.Errorf("key directory unavailable: %w", err)
		}
		if err = fs.Mkdir(dir); err != nil {
			return fmt.Errorf("create key directory: %w", err)
		}
	} else if !info.IsDir() {
		return fmt.Errorf("key parent is not a directory")
	}
	err = inspectKeyFile(fs, finalPath)
	exists := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	backup := finalPath + ".keymaster-bak"
	if _, err = fs.Lstat(backup); err == nil {
		return fmt.Errorf("existing recovery backup must be reconciled: %s", backup)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect recovery backup: %w", err)
	}
	// After validation, restrict .ssh without changing general directories.
	if path.Base(dir) == ".ssh" {
		if err = fs.Chmod(dir, 0700); err != nil {
			return fmt.Errorf("chmod key directory: %w", err)
		}
	}
	// Not "_keymaster": files here can be named after users.
	tmp := uploadName(finalPath + ".keymaster-new.")
	f, err := fs.Create(tmp)
	if err != nil {
		return fmt.Errorf("create temporary key file: %w", err)
	}
	defer func() {
		// A successful rename already removed tmp. If deployment failed,
		// best-effort cleanup must not replace the original error.
		_ = fs.Remove(tmp)
	}()
	_, writeErr := io.WriteString(f, content)
	closeErr := f.Close()
	if writeErr != nil {
		return fmt.Errorf("write temporary key file: %w", writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close temporary key file: %w", closeErr)
	}
	if err = fs.Chmod(tmp, 0600); err != nil {
		return fmt.Errorf("chmod temporary key file: %w", err)
	}
	if err = replaceFile(fs, tmp, finalPath); err == nil {
		removeUploads(fs, finalPath, path.Base(finalPath)+".keymaster-new")
		return nil
	} else if !errors.Is(err, errors.ErrUnsupported) {
		return fmt.Errorf("install key file: %w", err)
	}
	if exists {
		if err = fs.Rename(finalPath, backup); err != nil {
			return fmt.Errorf("back up existing key file: %w", err)
		}
	}
	if err = fs.Rename(tmp, finalPath); err != nil {
		if exists {
			if restoreErr := fs.Rename(backup, finalPath); restoreErr != nil {
				return fmt.Errorf("install failed: %v; restore failed: %w; retained backup %s", err, restoreErr, backup)
			}
		}
		return fmt.Errorf("install key file: %w", err)
	}
	if exists {
		if err = fs.Remove(backup); err != nil {
			return fmt.Errorf("new key file installed but backup cleanup failed: %w", err)
		}
	}
	removeUploads(fs, finalPath, path.Base(finalPath)+".keymaster-new")
	return nil
}

// inspectKeyFile avoids treating a link, directory, or special file as a
// managed key file. In particular, a successful read must be evidence for
// the same kind of destination that a later deploy will accept.
func inspectKeyFile(fs sftpClient, name string) error {
	info, err := fs.Lstat(name)
	if err != nil {
		return fmt.Errorf("inspect authorized key file %s: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("refusing symlink or nonregular authorized key file %s", name)
	}
	return nil
}

// Close closes the underlying SSH and SFTP clients.
func (d *Deployer) Close() {
	if d.sftp != nil {
		_ = d.sftp.Close()
	}
	if d.link != nil {
		d.link.follow(context.Background(), false)
	}
	_ = closeSSHClient(d.client)
}

// maxKeyFileSize is the largest authorized_keys read, enough for tens of
// thousands of keys.
const maxKeyFileSize = 4 << 20

// GetAuthorizedKeys reads and returns the content of the remote authorized_keys file.
func (d *Deployer) GetAuthorizedKeys() ([]byte, error) {
	finalPath := d.keyPath()
	if d.config != nil && d.config.AuthorizedKeysPath != "" {
		if err := inspectKeyFile(d.sftp, finalPath); err != nil {
			return nil, err
		}
	}
	f, err := d.sftp.Open(finalPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open remote file %s: %w", finalPath, err)
	}
	defer func() { _ = f.Close() }()

	content, err := io.ReadAll(io.LimitReader(f, maxKeyFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read from remote file %s: %w", finalPath, err)
	}
	if len(content) > maxKeyFileSize {
		return nil, i18n.NewError("errors.ssh.key_file_too_large", finalPath, maxKeyFileSize>>20)
	}
	return content, nil
}

// Error classification functions for better error handling

// IsConnectionTimeoutError checks if the error is due to a connection timeout
func IsConnectionTimeoutError(err error) bool {
	if err == nil {
		return false
	}

	errStr := err.Error()
	// Check for various timeout-related error messages
	return strings.Contains(errStr, "timeout") ||
		strings.Contains(errStr, "deadline exceeded") ||
		strings.Contains(errStr, "i/o timeout")
}

// IsConnectionRefusedError checks if the error is due to connection being refused
func IsConnectionRefusedError(err error) bool {
	if err == nil {
		return false
	}

	errStr := err.Error()
	return strings.Contains(errStr, "connection refused") ||
		strings.Contains(errStr, "no route to host")
}

// IsAuthenticationError checks if the error, or one it wraps, is an
// authentication failure; wrappers may be translated.
func IsAuthenticationError(err error) bool {
	if err == nil {
		return false
	}

	errStr := err.Error()
	if strings.Contains(errStr, "authentication failed") ||
		strings.Contains(errStr, "permission denied") ||
		strings.Contains(errStr, "public key") ||
		strings.Contains(errStr, "unable to authenticate") {
		return true
	}
	switch wrapped := err.(type) {
	case interface{ Unwrap() error }:
		return IsAuthenticationError(wrapped.Unwrap())
	case interface{ Unwrap() []error }:
		return slices.ContainsFunc(wrapped.Unwrap(), IsAuthenticationError)
	}
	return false
}

// IsHostKeyError checks if the error is due to host key verification failure
func IsHostKeyError(err error) bool {
	if err == nil {
		return false
	}

	errStr := strings.ToLower(err.Error())
	return strings.Contains(errStr, "host key mismatch") ||
		strings.Contains(errStr, "unknown host key") ||
		strings.Contains(errStr, "host key verification failed")
}

// ClassifyConnectionError provides a more descriptive error message based on the error type
func ClassifyConnectionError(host string, err error) error {
	if err == nil {
		return nil
	}

	switch {
	case IsConnectionTimeoutError(err):
		return i18n.WrapError(err, "errors.ssh.connect_timeout", host)
	case IsConnectionRefusedError(err):
		return i18n.WrapError(err, "errors.ssh.connect_refused", host)
	case IsAuthenticationError(err):
		return i18n.WrapError(err, "errors.ssh.auth_failed", host)
	case IsHostKeyError(err):
		return i18n.WrapError(err, "errors.ssh.hostkey_verification_failed", host, host)
	default:
		return i18n.WrapError(err, "errors.ssh.connect_failed", host)
	}
}

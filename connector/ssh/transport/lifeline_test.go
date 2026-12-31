// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package transport

import (
	"context"
	"crypto/ed25519"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pkg/sftp"
	"github.com/toeirei/keymaster/v2/util/security"
	"golang.org/x/crypto/ssh"
)

func testLifeline() (l *lifeline, closed *atomic.Bool, silence func() error) {
	closed = new(atomic.Bool)
	gone := make(chan struct{})
	l = &lifeline{close: func() { closed.Store(true); close(gone) }, step: time.Minute, grace: 10 * time.Second}
	return l, closed, func() error { <-gone; return io.EOF }
}

func TestLifelineEndsSilence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, closed, silence := testLifeline()
		l.follow(t.Context(), false)
		for range 5 { // together longer than one step may take
			if err := l.do(func() error { time.Sleep(50 * time.Second); return nil }); err != nil {
				t.Fatal(err)
			}
		}
		time.Sleep(time.Hour) // nothing under way
		if closed.Load() {
			t.Fatal("closed without need")
		}
		start := time.Now()
		if err := l.do(silence); !errors.Is(err, os.ErrDeadlineExceeded) || time.Since(start) != time.Minute {
			t.Errorf("%v after %v", err, time.Since(start))
		}
		if err := l.do(func() error { t.Error("a step on a closed connection"); return nil }); err == nil {
			t.Error("no error on a closed connection")
		}
	})
}

func TestCancellingClosesUnlessKeysAreBeingReplaced(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, committed := range []bool{false, true} {
			l, closed, silence := testLifeline()
			ctx, cancel := context.WithCancel(t.Context())
			l.follow(ctx, false)
			if committed {
				l.commit()
			}
			cancel()
			synctest.Wait()
			if closed.Load() == committed {
				t.Errorf("committed %v: closed %v", committed, closed.Load())
			}
			if !committed {
				if err := l.do(func() error { return nil }); !errors.Is(err, context.Canceled) {
					t.Error(err)
				}
				continue
			}
			if err := l.do(func() error { return nil }); err != nil {
				t.Errorf("the old keys cannot be put back: %v", err)
			}
			start := time.Now()
			if err := l.do(silence); err == nil || time.Since(start) != l.grace {
				t.Errorf("%v after %v", err, time.Since(start))
			}
		}

		// a step under way gets the grace, too
		l, _, silence := testLifeline()
		ctx, cancel := context.WithCancel(t.Context())
		l.follow(ctx, false)
		l.commit()
		time.AfterFunc(5*time.Second, cancel)
		start := time.Now()
		if err := l.do(silence); err == nil || time.Since(start) != 15*time.Second {
			t.Errorf("%v after %v", err, time.Since(start))
		}

		// a connection needed later only ends with a stuck step
		l, closed, silence := testLifeline()
		ctx, cancel = context.WithCancel(t.Context())
		l.follow(ctx, true)
		cancel()
		synctest.Wait()
		if err := l.do(func() error { return nil }); err != nil || closed.Load() {
			t.Errorf("a cancel ended a connection needed later: %v", err)
		}
		start = time.Now()
		if err := l.do(silence); err == nil || time.Since(start) != l.grace {
			t.Errorf("%v after %v", err, time.Since(start))
		}

		// a context no longer followed does nothing, even if it just ended
		l, closed, _ = testLifeline()
		ctx, cancel = context.WithCancel(t.Context())
		l.follow(ctx, false)
		turn := l.turn
		l.follow(context.Background(), false)
		cancel()
		l.cancel(ctx, turn)
		synctest.Wait()
		if closed.Load() {
			t.Error("closed by a context it no longer follows")
		}
	})
}

// silentHost is an SSH server that stops answering at one point: "banner",
// "handshake", "sftp" or a method of the SFTP library.
type silentHost struct {
	addr    string
	key     []byte
	at      string
	reached chan struct{}
	quiet   chan struct{}
	files   sftp.Handlers
}

func (h *silentHost) pass(point string) {
	if point == h.at {
		close(h.reached)
		<-h.quiet
	}
}

func (h *silentHost) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	h.pass(r.Method)
	return h.files.FileGet.Fileread(r)
}

func (h *silentHost) Filewrite(r *sftp.Request) (io.WriterAt, error) {
	h.pass(r.Method)
	return h.files.FilePut.Filewrite(r)
}

func (h *silentHost) Filecmd(r *sftp.Request) error {
	h.pass(r.Method)
	if r.Method == "Setstat" { // not known to the files in memory
		return nil
	}
	return h.files.FileCmd.Filecmd(r)
}

func (h *silentHost) PosixRename(r *sftp.Request) error {
	h.pass("PosixRename")
	return h.files.FileCmd.(sftp.PosixRenameFileCmder).PosixRename(r)
}

func newSilentHost(t *testing.T, at string) *silentHost {
	t.Helper()
	h := &silentHost{at: at, reached: make(chan struct{}), quiet: make(chan struct{}), files: sftp.InMemHandler()}
	_, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(private, "")
	if err != nil {
		t.Fatal(err)
	}
	h.key = pem.EncodeToMemory(block)
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{PublicKeyCallback: func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) {
		h.pass("handshake")
		return nil, nil
	}}
	config.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	h.addr = listener.Addr().String()
	t.Cleanup(func() { close(h.quiet); _ = listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		h.pass("banner")
		_, channels, requests, err := ssh.NewServerConn(conn, config)
		if err != nil {
			return
		}
		go ssh.DiscardRequests(requests)
		for c := range channels {
			channel, requests, err := c.Accept()
			if err != nil {
				return
			}
			for r := range requests {
				_ = r.Reply(true, nil)
				h.pass("sftp")
				go func() {
					_ = sftp.NewRequestServer(channel, sftp.Handlers{FileGet: h, FilePut: h, FileCmd: h, FileList: h.files.FileList}).Serve()
					_ = channel.Close()
				}()
			}
		}
	}()
	return h
}

func (h *silentHost) deploy(ctx context.Context, limit time.Duration) error {
	config := testConfig()
	config.HostKeyCallback = ssh.InsecureIgnoreHostKey() //nolint:gosec // a server of this test
	config.Context, config.LoginTimeout, config.SFTPTimeout = ctx, limit, limit
	d, err := NewDeployerWithConfig(h.addr, "root", security.FromBytes(h.key), nil, config)
	if err != nil {
		return err
	}
	defer d.Close()
	if err := d.DeployAuthorizedKeys("new\n"); err != nil {
		return err
	}
	got, err := d.GetAuthorizedKeys()
	if err == nil && string(got) != "new\n" {
		err = errors.New("read " + string(got))
	}
	return err
}

func TestSilentHostsDoNotBlock(t *testing.T) {
	if err := newSilentHost(t, "").deploy(t.Context(), time.Minute); err != nil {
		t.Fatalf("a host that answers: %v", err)
	}
	for _, at := range []string{"banner", "handshake", "sftp", "Mkdir", "Setstat", "Put", "PosixRename", "Get"} {
		t.Run(at, func(t *testing.T) {
			t.Parallel()
			start := time.Now()
			err := newSilentHost(t, at).deploy(t.Context(), time.Second)
			if !IsConnectionTimeoutError(err) || time.Since(start) > 8*time.Second {
				t.Errorf("silent: %v after %v", err, time.Since(start))
			}

			h := newSilentHost(t, at)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var cancelled time.Time
			go func() {
				<-h.reached
				cancelled = time.Now()
				cancel()
			}()
			err = h.deploy(ctx, time.Minute)
			limit := 2 * time.Second
			if at == "PosixRename" || at == "Get" { // the keys were being replaced
				limit += cancelGrace
			} else if !errors.Is(err, context.Canceled) {
				t.Errorf("cancelled: %v", err)
			}
			if err == nil || time.Since(cancelled) > limit {
				t.Errorf("cancelled: %v after %v", err, time.Since(cancelled))
			}
		})
	}
}

func TestHugeKeyFilesAreRefused(t *testing.T) {
	for size, ok := range map[int]bool{maxKeyFileSize: true, maxKeyFileSize + 1: false} {
		d := &Deployer{sftp: &hugeFile{size: size}}
		if got, err := d.GetAuthorizedKeys(); (err == nil) != ok || ok && len(got) != size {
			t.Errorf("%d bytes: read %d, %v", size, len(got), err)
		}
	}
}

type hugeFile struct {
	sftpClient
	size int
}

func (f *hugeFile) Open(string) (io.ReadWriteCloser, error) {
	return struct {
		io.Reader
		io.WriteCloser
	}{strings.NewReader(strings.Repeat("#", f.size)), nopWriteCloser{io.Discard}}, nil
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

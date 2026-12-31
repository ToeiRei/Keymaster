// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build e2e

package e2e_test

import (
	"fmt"
	"io"
	"net"
	"sync"
	"testing"
)

// line is the network to a host. It can go down after a number of packets
// from Keymaster and stays down until it is repaired.
type line struct {
	listener net.Listener
	target   string

	mu    sync.Mutex
	conns map[net.Conn]bool
	// left is how many packets still get through, negative for all.
	left int
	down bool
}

func newLine(t *testing.T, h *host) *line {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := &line{listener: listener, target: net.JoinHostPort(h.name, h.port), conns: map[net.Conn]bool{}, left: -1}
	t.Cleanup(func() { _ = listener.Close(); l.cutAfter(0); l.pass() })
	go func() {
		for {
			c, err := listener.Accept()
			if err != nil {
				return
			}
			go l.carry(c)
		}
	}()
	return l
}

func (l *line) port() string {
	_, port, _ := net.SplitHostPort(l.listener.Addr().String())
	return port
}

func (l *line) carry(client net.Conn) {
	defer func() { _ = client.Close() }()
	server, err := net.Dial("tcp", l.target)
	if err != nil {
		return
	}
	defer func() { _ = server.Close() }()
	l.mu.Lock()
	if l.down {
		l.mu.Unlock()
		return
	}
	l.conns[client], l.conns[server] = true, true
	l.mu.Unlock()
	go func() {
		_, _ = io.Copy(client, server)
		_ = client.Close()
	}()
	buf := make([]byte, 64<<10)
	for {
		n, err := client.Read(buf)
		if err != nil || !l.pass() {
			return
		}
		if _, err := server.Write(buf[:n]); err != nil {
			return
		}
	}
}

// pass tells whether one more packet gets through; the first that does not
// takes the line down.
func (l *line) pass() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.left == 0 {
		l.down = true
		for c := range l.conns {
			_ = c.Close()
		}
		clear(l.conns)
		return false
	}
	if l.left > 0 {
		l.left--
	}
	return !l.down
}

func (l *line) cutAfter(packets int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.left, l.down = packets, false
}

func (l *line) repair() { l.cutAfter(-1) }

func (l *line) wentDown() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.down
}

// An outage can come at any moment, so each run gets one packet further than
// the last, until the command gets through.
func TestAnOutageLocksNobodyOut(t *testing.T) {
	for _, tc := range []struct {
		name    string
		kind    kind
		command string
	}{
		{"deploy", openSSH, "deploy"},
		{"rotation", openSSH, "rotate-key"},
		{"deploy to another path", otherPath, "deploy"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			alice, bob := newKey(t, "alice"), newKey(t, "bob")
			h, km := newHost(t, tc.kind, nil), newKeymaster(t, "", "")
			l := newLine(t, h)
			web := km.addHost(t, h, "127.0.0.1", l.port())
			km.allow(t, alice, web)
			km.run(t, trust, "deploy", web)
			km.allow(t, bob, web)

			for packets := 0; ; packets++ {
				if packets > 200 {
					t.Fatal("the command never gets through")
				}
				l.cutAfter(packets)
				out, err := km.try(t, "", tc.command, web)
				if !l.wentDown() {
					if err != nil {
						t.Fatalf("no outage, but: %v\n%s", err, out)
					}
					t.Logf("tried an outage after each of %d packets", packets)
					break
				}
				l.repair()

				if !h.admits(t, alice) {
					t.Errorf("outage after %d packets: alice is locked out; on the host:\n%s", packets, h.sh(t, "", "ls -la $(dirname "+h.path+")"))
				}
				if out, err := km.try(t, "", "deploy", web); err != nil {
					t.Errorf("outage after %d packets: Keymaster cannot repair the host:\n%s", packets, out)
					// by hand, so that the next run says something as well
					h.sh(t, "", fmt.Sprintf("if [ -f %[1]s.keymaster-bak ]; then mv %[1]s.keymaster-bak %[1]s; fi", h.path))
				}
			}
			h.shouldAdmit(t, alice)
			// uploads left by the outages go away once they are old
			l.repair()
			h.sh(t, "", fmt.Sprintf("touch -d '2 hours ago' %s?* 2>/dev/null || true", h.path))
			km.run(t, "", "deploy", web)
			if left := h.sh(t, "", fmt.Sprintf("ls -d %s?* 2>/dev/null || true", h.path)); left != "" {
				t.Errorf("files left on the host:\n%s", left)
			}
		})
	}
}

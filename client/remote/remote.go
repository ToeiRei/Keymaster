// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package remote is a [client.Client] that calls a server, the other end of
// package server.
package remote

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect"
	"github.com/toeirei/keymaster/v2/api/rpc"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1/keymasterv1connect"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/util/sshagent"
)

// ErrUnreachable reports that no server answered, or one that is closing.
var ErrUnreachable = errors.New("server unreachable")

// unreachable is an [ErrUnreachable] with its reason.
type unreachable struct{ *i18n.LocalizedError }

func (e unreachable) Is(target error) bool { return target == ErrUnreachable }
func (e unreachable) Unwrap() error        { return e.LocalizedError }

// Options are how a frontend uses a server.
type Options struct {
	// Referer names the frontend for the audit log.
	Referer string
	// HTTP makes the connections; nil is a client of its own.
	HTTP connect.HTTPClient
	// Agent finds the user's SSH agent for logins on hosts, nil if there is none.
	// The zero value looks for it the usual way.
	Agent func() connector.Agent
	// Login is for a server elsewhere; nil for the backend of this user.
	Login *Login
}

// Client calls a server. Its session lives until Close; if the server drops
// it, e.g. by a restart, the next call starts another.
type Client struct {
	rpc     keymasterv1connect.KeymasterServiceClient
	options Options
	// stop ends keeping the session alive.
	stop context.CancelFunc

	mu      sync.Mutex
	session string
	timeout time.Duration
	closed  bool
	ask     client.AskPassword
	// unlocked counts the passwords the server took; asking lets one call at a
	// time ask for it.
	unlocked int
	asking   chan struct{}
}

// *[Client] implements [client.Client]
var _ client.Client = (*Client)(nil)

// Dial starts a session with the server at baseURL, which may have a path.
func Dial(ctx context.Context, baseURL string, options Options) (*Client, error) {
	if options.Login != nil {
		var err error
		if baseURL, err = CheckURL(baseURL); err != nil {
			return nil, err
		}
		if options.HTTP == nil {
			if options.HTTP, err = connection(baseURL, func(fingerprint string) error {
				if fingerprint != options.Login.Server {
					return errServerChanged(fingerprint, options.Login.Server)
				}
				return nil
			}); err != nil {
				return nil, err
			}
		}
	}
	if options.HTTP == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.DialContext = (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext
		options.HTTP = &http.Client{Transport: transport}
	}
	if options.Agent == nil {
		options.Agent = func() connector.Agent {
			if a := sshagent.Dial(); a != nil {
				return sshagent.Lend(a)
			}
			return nil
		}
	}
	c := &Client{options: options, asking: make(chan struct{}, 1)}
	c.rpc = keymasterv1connect.NewKeymasterServiceClient(options.HTTP, strings.TrimSuffix(baseURL, "/"), connect.WithInterceptors(header{c}))
	if err := c.open(ctx, ""); err != nil {
		return nil, err
	}
	alive, stop := context.WithCancel(context.Background())
	c.stop = stop
	go c.keepAlive(alive)
	return c, nil
}

// header names the session in every call.
type header struct{ c *Client }

// header implements [connect.Interceptor]
var _ connect.Interceptor = header{}

func (h header) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, r connect.AnyRequest) (connect.AnyResponse, error) {
		r.Header().Set(rpc.SessionHeader, sessionIn(ctx))
		return next(ctx, r)
	}
}

func (h header) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return func(ctx context.Context, spec connect.Spec) connect.StreamingClientConn {
		conn := next(ctx, spec)
		conn.RequestHeader().Set(rpc.SessionHeader, sessionIn(ctx))
		return conn
	}
}

func (header) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return next
}

type sessionKey struct{}

func sessionIn(ctx context.Context) string {
	session, _ := ctx.Value(sessionKey{}).(string)
	return session
}

func (c *Client) current() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.session
}

// open starts a session in place of ended, unless another call did already.
func (c *Client) open(ctx context.Context, ended string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return rpc.ErrSessionUnknown
	}
	if c.session != ended {
		return nil
	}
	session, timeout, err := c.start(ctx)
	if err != nil {
		if errors.Is(err, rpc.ErrSessionUnknown) {
			// it takes no sessions anymore
			err = unreachable{i18n.WrapError(err, "errors.client.server_unreachable")}
		}
		return err
	}
	c.session, c.timeout = session, timeout
	return nil
}

func (c *Client) start(ctx context.Context) (session string, timeout time.Duration, err error) {
	if c.options.Login != nil {
		return c.login(ctx)
	}
	r, err := c.rpc.OpenSession(ctx, &pb.OpenSessionRequest{Referer: c.options.Referer})
	return r.GetSession(), r.GetTimeout().AsDuration(), failure(ctx, err)
}

// inSession runs fn in the session. If the server does not know the session
// anymore, or wants the password first, it did nothing, so fn runs again once
// that is settled.
func (c *Client) inSession(ctx context.Context, fn func(ctx context.Context) error) error {
	for tries := 0; ; tries++ {
		c.mu.Lock()
		session, unlocked := c.session, c.unlocked
		c.mu.Unlock()
		err := fn(context.WithValue(ctx, sessionKey{}, session))
		if tries >= 3 {
			return err
		}
		switch {
		case errors.Is(err, rpc.ErrSessionUnknown):
			err = c.open(ctx, session)
		case errors.Is(err, client.ErrPasswordNeeded):
			err = c.unlock(ctx, unlocked)
		default:
			return err
		}
		if err != nil {
			return err
		}
	}
}

func (c *Client) keepAlive(ctx context.Context) {
	for {
		c.mu.Lock()
		pause := max(c.timeout/3, time.Second)
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
		ctx, cancel := context.WithTimeout(ctx, pause)
		// if it fails, the next call tells the user
		_, _ = call(ctx, c, c.rpc.KeepAlive, &pb.KeepAliveRequest{})
		cancel()
	}
}

// Close ends the session with all it left on the server, which stays open.
func (c *Client) Close(ctx context.Context) error {
	c.stop()
	c.mu.Lock()
	session, closed := c.session, c.closed
	c.closed = true
	c.mu.Unlock()
	if closed {
		return nil
	}
	_, err := c.rpc.CloseSession(context.WithValue(ctx, sessionKey{}, session), &pb.CloseSessionRequest{})
	if err = failure(ctx, err); errors.Is(err, rpc.ErrSessionUnknown) {
		return nil
	}
	return err
}

// call makes a call that answers at once.
func call[Req, Res any](ctx context.Context, c *Client, method func(context.Context, *Req) (*Res, error), r *Req) (*Res, error) {
	var res *Res
	err := c.inSession(ctx, func(ctx context.Context) (err error) {
		res, err = method(ctx, r)
		return failure(ctx, err)
	})
	return res, err
}

// failure is the error the server sent, or why there was no answer.
func failure(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	failed, ok := errors.AsType[*connect.Error](err)
	if ok {
		for _, detail := range failed.Details() {
			if value, err := detail.Value(); err == nil {
				if e, ok := value.(*pb.Error); ok {
					return rpc.ToError(e)
				}
			}
		}
	}
	if changed, ok := errors.AsType[serverChanged](err); ok {
		return changed
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if ok {
		err = failed.Unwrap()
	}
	// the address is the caller's, and may hold more than it should
	if u, ok := errors.AsType[*url.Error](err); ok {
		err = u.Err
	}
	return unreachable{i18n.WrapError(err, "errors.client.server_unreachable")}
}

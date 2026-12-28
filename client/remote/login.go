// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/api/rpc"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1/keymasterv1connect"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/i18n"
	"golang.org/x/crypto/ssh"
)

// ErrServerChanged reports a server with another identity than the pinned
// one: it was set up anew, or it is not the server at all.
var ErrServerChanged = errors.New("another server")

type serverChanged struct{ *i18n.LocalizedError }

func (e serverChanged) Is(target error) bool { return target == ErrServerChanged }
func (e serverChanged) Unwrap() error        { return e.LocalizedError }

func errServerChanged(found, pinned string) error {
	return serverChanged{i18n.NewError("errors.client.server_changed", found, pinned)}
}

// Login is how a paired device logs in.
type Login struct {
	// Device signs with the key the server knows the device by.
	Device ssh.Signer
	// Server is the fingerprint of the server's identity, SHA256:...
	Server string
}

// CheckURL returns the address of a server as it is dialled. Only this
// machine may be spoken to in the clear.
func CheckURL(address string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Host == "" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		// the error would repeat what may be a password
		return "", i18n.NewError("errors.client.server_url")
	}
	switch u.Scheme {
	case "https":
	case "http":
		ip, err := netip.ParseAddr(u.Hostname())
		if u.Hostname() != "localhost" && (err != nil || !ip.Unmap().IsLoopback()) {
			return "", i18n.NewError("errors.client.server_url_plain")
		}
	default:
		return "", i18n.NewError("errors.client.server_url")
	}
	return strings.TrimSuffix(u.String(), "/"), nil
}

// connection makes the HTTP client for the server at address. verify decides
// about a certificate whose key is an Ed25519 one, the kind that servers make
// of their identity; all others need a CA this system trusts, as does this
// one if verify refuses it.
func connection(address string, verify func(fingerprint string) error) (*http.Client, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	transport.TLSClientConfig = &tls.Config{
		MinVersion: tls.VersionTLS12,
		// VerifyConnection does it, and knows pinned keys too
		InsecureSkipVerify: true, //nolint:gosec
		VerifyConnection: func(state tls.ConnectionState) error {
			leaf := state.PeerCertificates[0]
			var refused error
			if key, ok := leaf.PublicKey.(ed25519.PublicKey); ok {
				public, err := ssh.NewPublicKey(key)
				if err != nil {
					return err
				}
				if refused = verify(ssh.FingerprintSHA256(public)); refused == nil {
					return nil
				}
			}
			options := x509.VerifyOptions{DNSName: u.Hostname(), Intermediates: x509.NewCertPool()}
			for _, c := range state.PeerCertificates[1:] {
				options.Intermediates.AddCert(c)
			}
			_, err := leaf.Verify(options)
			if err != nil && refused != nil {
				return refused
			}
			return err
		},
	}
	return &http.Client{
		Transport: transport,
		// it would take the login elsewhere
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}, nil
}

// Inspect asks the server at address for its fingerprint, to show it to the
// user before it is pinned. Nothing proves it until then.
func Inspect(ctx context.Context, address string) (string, error) {
	address, err := CheckURL(address)
	if err != nil {
		return "", err
	}
	presented := ""
	web, err := connection(address, func(fingerprint string) error { presented = fingerprint; return nil })
	if err != nil {
		return "", err
	}
	defer web.CloseIdleConnections()
	r, err := keymasterv1connect.NewKeymasterServiceClient(web, address).StartLogin(ctx, &pb.StartLoginRequest{})
	if err != nil {
		return "", failure(ctx, err)
	}
	key, err := ssh.ParsePublicKey(r.GetServerKey())
	if err != nil {
		return "", err
	}
	if fingerprint := ssh.FingerprintSHA256(key); presented == "" || presented == fingerprint {
		return fingerprint, nil
	}
	return "", errServerChanged(presented, ssh.FingerprintSHA256(key))
}

// login starts a session as a paired device.
func (c *Client) login(ctx context.Context) (session string, timeout time.Duration, err error) {
	start, err := c.rpc.StartLogin(ctx, &pb.StartLoginRequest{})
	if err != nil {
		return "", 0, failure(ctx, err)
	}
	server, err := ssh.ParsePublicKey(start.GetServerKey())
	if err != nil {
		return "", 0, err
	}
	if found := ssh.FingerprintSHA256(server); found != c.options.Login.Server {
		return "", 0, errServerChanged(found, c.options.Login.Server)
	}
	nonce := make([]byte, 32)
	_, _ = rand.Read(nonce) // never fails
	login := rpc.Login{Challenge: start.GetChallenge(), Nonce: nonce, ServerKey: start.GetServerKey(), DeviceKey: c.options.Login.Device.PublicKey().Marshal()}
	signature, err := login.Prove(c.options.Login.Device)
	if err != nil {
		return "", 0, i18n.WrapError(err, "errors.client.login_sign")
	}
	r, err := c.rpc.Login(ctx, &pb.LoginRequest{Challenge: login.Challenge, Nonce: nonce, DeviceKey: login.DeviceKey, Signature: signature, Referer: c.options.Referer})
	if err != nil {
		return "", 0, failure(ctx, err)
	}
	if err := login.CheckWelcome(r.GetSession(), r.GetSignature()); err != nil {
		return "", 0, errServerChanged("?", c.options.Login.Server)
	}
	return r.GetSession(), r.GetTimeout().AsDuration(), nil
}

// SetAskPassword implements [client.PasswordAsker].
func (c *Client) SetAskPassword(ask client.AskPassword) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ask = ask
}

// *[Client] implements [client.PasswordAsker]
var _ client.PasswordAsker = (*Client)(nil)

// unlock asks for the password until the server takes it. Calls that need it
// at the same time ask once: seen is how often the session was unlocked
// before the call.
func (c *Client) unlock(ctx context.Context, seen int) error {
	select {
	case c.asking <- struct{}{}:
		defer func() { <-c.asking }()
	case <-ctx.Done():
		return ctx.Err()
	}
	c.mu.Lock()
	ask, session, unlocked := c.ask, c.session, c.unlocked
	c.mu.Unlock()
	if unlocked != seen {
		return nil
	}
	if ask == nil {
		return client.ErrPasswordNeeded
	}
	var wrong error
	for {
		password, err := ask(ctx, wrong)
		if err != nil {
			return err
		}
		_, err = c.rpc.Unlock(context.WithValue(ctx, sessionKey{}, session), &pb.UnlockRequest{Password: password})
		if err = failure(ctx, err); errors.Is(err, rpc.ErrSessionUnknown) {
			// it took the user too long; the new session may have it
			if err := c.open(ctx, session); err != nil {
				return err
			}
			session = c.current()
			_, err = c.rpc.Unlock(context.WithValue(ctx, sessionKey{}, session), &pb.UnlockRequest{Password: password})
			err = failure(ctx, err)
		}
		if errors.Is(err, client.ErrPasswordWrong) {
			wrong = err
			continue
		}
		if err == nil {
			c.mu.Lock()
			c.unlocked++
			c.mu.Unlock()
		}
		return err
	}
}

// refusedAtOnce tells whether the server did nothing for a call because it
// wants something else first.
func refusedAtOnce(err error) bool {
	return errors.Is(err, rpc.ErrSessionUnknown) || errors.Is(err, client.ErrPasswordNeeded)
}

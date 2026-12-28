//go:build linux || darwin

package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/browserview"
	"github.com/toeirei/keymaster/v2/client/bunrewrite"
	"github.com/toeirei/keymaster/v2/config"
	_ "modernc.org/sqlite"
)

type service struct {
	database, lock string
	allowed        inventory
	timers         []string
}

func main() {
	site := flag.String("site", "/usr/local/share/keymaster-web", "web assets")
	listen := flag.String("listen", "127.0.0.1:8443", "IPv4 HTTPS listen address")
	publicOrigin := flag.String("origin", "", "browser HTTPS origin, including any non-default port")
	allowedNetwork := flag.String("allow-cidr", "127.0.0.0/8", "allowed IPv4 client CIDR")
	inventoryPath := flag.String("inventory", "/etc/keymaster/guard.json", "approved SSH accounts and paths JSON file")
	database := flag.String("database", "/var/lib/keymaster/keymaster.db", "Keymaster SQLite database")
	lock := flag.String("lock", "/var/lib/keymaster/operation.lock", "operation lock shared with the Keymaster jobs")
	cert := flag.String("cert", "", "TLS certificate chain")
	key := flag.String("key", "", "TLS private key")
	verifier := flag.String("verifier", "", "operator password verifier file")
	timerUnits := flag.String("timers", "keymaster-sync.timer,keymaster-audit.timer,keymaster-backup.timer", "comma-separated systemd timers that share the operation lock")
	flag.Parse()
	timers := strings.Split(*timerUnits, ",")
	for i, timer := range timers {
		timers[i] = strings.TrimSpace(timer)
		if !strings.HasSuffix(timers[i], ".timer") || strings.ContainsAny(timers[i], "*?[]") {
			log.Fatal("--timers requires explicit systemd timer unit names")
		}
	}
	webOrigin, err := parseWebOrigin(*publicOrigin)
	if err != nil {
		log.Fatal(err)
	}
	lan, err := netip.ParsePrefix(*allowedNetwork)
	if err != nil || !lan.Addr().Is4() {
		log.Fatal("--allow-cidr must be an IPv4 CIDR")
	}
	passwords, err := openPasswordStore(*verifier)
	if err != nil {
		log.Fatalf("operator verifier unavailable: %v", err)
	}
	allowed, err := loadInventory(*inventoryPath)
	if err != nil {
		log.Fatal(err)
	}
	s := &service{database: *database, lock: *lock, allowed: allowed, timers: timers}
	passkeys, err := openPasskeyStore(passwords, webOrigin)
	if err != nil {
		log.Printf("operator passkeys unavailable: %v", err)
	}
	mux := http.NewServeMux()
	passkeys.routes(mux)
	mux.HandleFunc("GET /signin", passwords.showSignIn)
	mux.HandleFunc("POST /signin", passwords.signIn)
	mux.HandleFunc("POST /signout", passwords.signOut)
	mux.HandleFunc("GET /api/v1/snapshot", s.snapshot)
	mux.HandleFunc("POST /api/v1/operations", s.operation)
	mux.HandleFunc("POST /api/v1/operator/password", passwords.changePassword)
	mux.HandleFunc("POST /api/v1/session/activity", passwords.browserActivity)
	mux.HandleFunc("GET /api/v1/settings/session-timeout", passwords.getSessionTimeout)
	mux.HandleFunc("POST /api/v1/settings/session-timeout", passwords.changeSessionTimeout)
	mux.Handle("GET /", http.FileServer(http.Dir(*site)))
	server := http.Server{Addr: *listen, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 35 * time.Second,
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			clientIP, _, err := net.SplitHostPort(r.RemoteAddr)
			ip, parseErr := netip.ParseAddr(clientIP)
			if err != nil || parseErr != nil || !lan.Contains(ip.Unmap()) || !strings.EqualFold(r.Host, webOrigin.Host) {
				http.Error(w, "Request host or client address is not allowed", http.StatusForbidden)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Referrer-Policy", "same-origin")
			w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
			if r.Method == http.MethodPost {
				if !sameOriginPost(r, webOrigin.String()) {
					http.Error(w, "Same-origin request required", http.StatusForbidden)
					return
				}
				if strings.HasPrefix(r.URL.Path, "/api/") && r.Header.Get("Content-Type") != "application/json" {
					http.Error(w, "JSON required", http.StatusUnsupportedMediaType)
					return
				}
			}
			if !publicWebRoute(r) && !passwords.requireOperator(w, r) {
				return
			}
			mux.ServeHTTP(w, r)
		}),
	}
	listener, err := net.Listen("tcp4", *listen)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Keymaster HTTPS bound to %s", *listen)
	log.Fatal(server.ServeTLS(lanListener{Listener: listener, lan: lan}, *cert, *key))
}

// Accept the same canonical origin a browser sends in its Origin header.
func parseWebOrigin(value string) (*url.URL, error) {
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" ||
		u.Host != strings.ToLower(u.Host) || value != "https://"+u.Host ||
		protocol.ValidateRPID(u.Hostname()) != nil {
		return nil, errors.New("--origin must be an HTTPS origin with a lowercase DNS hostname, such as https://keymaster.example.org:8443")
	}
	if u.Host != u.Hostname() {
		port, err := strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 || port == 443 || strconv.Itoa(port) != u.Port() {
			return nil, errors.New("--origin must omit the default HTTPS port and use canonical notation for other ports")
		}
	}
	return u, nil
}

func publicWebRoute(r *http.Request) bool {
	switch r.URL.Path {
	case "/signin", "/signout":
		return true
	case "/passkeys.js":
		return r.Method == http.MethodGet
	case passkeyLoginBegin, passkeyLoginFinish:
		return r.Method == http.MethodPost
	default:
		return false
	}
}

// Native form navigation may send a null origin when a browser strips
// referrer information. Fetch metadata still distinguishes same-origin
// navigation from requests from another site or sibling hostname.
func sameOriginPost(r *http.Request, origin string) bool {
	requestOrigin := r.Header.Get("Origin")
	if requestOrigin == origin {
		return true
	}
	return (requestOrigin == "" || requestOrigin == "null") &&
		(r.URL.Path == "/signin" || r.URL.Path == "/signout") &&
		r.Header.Get("Sec-Fetch-Site") == "same-origin" &&
		r.Header.Get("Sec-Fetch-Mode") == "navigate" &&
		r.Header.Get("Sec-Fetch-Dest") == "document"
}

type lanListener struct {
	net.Listener
	lan netip.Prefix
}

func (l lanListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		addr, ok := conn.RemoteAddr().(*net.TCPAddr)
		if ok && l.lan.Contains(addr.AddrPort().Addr().Unmap()) {
			return conn, nil
		}
		conn.Close()
	}
}

func (s *service) snapshot(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	view, err := bunrewrite.ReadWebSnapshot(ctx, s.database)
	if err != nil {
		log.Printf("snapshot unavailable: %v", err)
		http.Error(w, "Keymaster snapshot unavailable. Try again shortly.", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(view)
}

func (s *service) operation(w http.ResponseWriter, r *http.Request) {
	var op browserview.Operation
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&op); err != nil || dec.Decode(new(any)) != io.EOF || !validOperation(op) {
		http.Error(w, "Invalid Keymaster operation", http.StatusBadRequest)
		return
	}
	// Refuse to queue behind a service holding the lock, or start close to
	// any timer. A rejected request does not touch the Keymaster database.
	lock, err := takeLock(s.lock)
	if err != nil {
		http.Error(w, "Keymaster is busy with a scheduled job. Try again shortly.", http.StatusConflict)
		return
	}
	defer lock.Close()
	check, cancel := context.WithTimeout(r.Context(), time.Second)
	window, err := timerWindow(check, s.timers)
	cancel()
	if err != nil || window < 18*time.Second {
		http.Error(w, "A scheduled Keymaster job is due soon. Try again after it runs.", http.StatusConflict)
		return
	}
	ctx, stop := context.WithTimeout(r.Context(), 9*time.Second)
	defer stop()
	if err := s.checkInventory(ctx, op.AccountID); err != nil {
		log.Printf("inventory rejected request: %v", err)
		http.Error(w, "Production account guard rejected this request", http.StatusConflict)
		return
	}
	c, err := bunrewrite.NewBunClient(config.Config{Database: config.ConfigDatabase{Type: "sqlite", Dsn: s.database}}, "web:operator")
	if err != nil {
		log.Printf("operation client unavailable: %v", err)
		http.Error(w, "Could not start Keymaster operation", http.StatusServiceUnavailable)
		return
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := c.Close(closeCtx); err != nil {
			log.Printf("database close: %v", err)
		}
	}()
	if op.AccountID != 0 {
		if err := s.verifyTargetKeys(ctx, c, op.AccountID); err != nil {
			log.Printf("resolved key guard rejected request: %v", err)
			http.Error(w, "Effective key guard rejected this account", http.StatusConflict)
			return
		}
	}
	result, err := perform(ctx, c, op)
	if err != nil {
		log.Printf("operator operation %s failed: %v", op.Action, err)
		http.Error(w, "Keymaster could not complete the operation. Review the audit log.", http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func validOperation(op browserview.Operation) bool {
	switch op.Action {
	case "key.add":
		return op.AccountID == 0 && !op.Key.AllAccounts
	case "key.edit":
		return op.AccountID == 0 && op.KeyID > 0
	case "key.delete":
		return op.AccountID == 0 && len(op.KeyIDs) > 0
	case "rule.add":
		return op.AccountID == 0
	case "rule.edit":
		return op.AccountID == 0 && op.RuleID > 0
	case "rule.delete":
		return op.AccountID == 0 && len(op.RuleIDs) > 0
	case "deploy", "audit":
		return op.AccountID > 0
	}
	return false
}

func perform(ctx context.Context, c client.Client, op browserview.Operation) (result browserview.Result, err error) {
	switch op.Action {
	case "key.add":
		result.Key, err = client.AddPublicKey(ctx, c, op.Key)
	case "key.edit":
		result.Key, err = client.EditPublicKey(ctx, c, op.KeyID, op.Key.Comment, op.Key.Description, op.Key.ExpiresAt, op.Key.Tags)
	case "key.delete":
		err = c.DeletePublicKeys(ctx, op.KeyIDs...)
	case "rule.add":
		result.Rule, err = c.CreateRule(ctx, op.Rule)
	case "rule.edit":
		result.Rule, err = c.UpdateRule(ctx, op.RuleID, op.ExpiresAt)
	case "rule.delete":
		err = c.WithTransaction(ctx, func(ctx context.Context, tx client.Client) error {
			for _, id := range op.RuleIDs {
				if err := tx.DeleteRule(ctx, id); err != nil {
					return err
				}
			}
			return nil
		})
	case "deploy", "audit":
		progress := make(chan client.ProgressAccount)
		finished := make(chan struct{})
		go func() {
			defer close(finished)
			for range progress {
			}
		}()
		if op.Action == "deploy" {
			err = c.DeployAccount(ctx, unattended{}, progress, op.AccountID)
		} else {
			err = c.VerifyAccount(ctx, unattended{}, progress, op.AccountID)
		}
		close(progress)
		<-finished
	default:
		err = errors.New("unsupported operation")
	}
	return
}

// Decline unexpected interactive requests. Production uses pinned host keys.
type unattended struct{}

func (unattended) RequestText(fmt.Stringer) string                { return "" }
func (unattended) RequestChoice(fmt.Stringer, []fmt.Stringer) int { return -1 }

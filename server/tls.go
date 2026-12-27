// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package server

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"log/slog"
	"math/big"
	"os"
	"sync"
	"time"

	"github.com/toeirei/keymaster/v2/internal/errcat"
)

// Certificate is a certificate for the identity of a server. Clients know
// the key from pairing, so nobody else has to sign it.
func Certificate(identity ed25519.PrivateKey) (tls.Certificate, error) {
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(now.UnixNano()), Subject: pkix.Name{CommonName: "Keymaster"}, DNSNames: []string{"keymaster"},
		NotBefore: now.Add(-24 * time.Hour), NotAfter: now.AddDate(10, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, identity.Public(), identity)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: identity}, err
}

// BrowserCertificate makes a certificate for the admin UI: browsers do not
// take the Ed25519 one of the identity. They warn about this one, and again
// after each start.
func BrowserCertificate() (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(now.UnixNano()), Subject: pkix.Name{CommonName: "Keymaster admin"}, DNSNames: []string{"localhost"},
		NotBefore: now.Add(-24 * time.Hour), NotAfter: now.AddDate(1, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, err
}

// certificateCheck is how often files are looked at for a renewed certificate.
const certificateCheck = 10 * time.Second

// Files is a certificate of its own in files, read again when they change.
type Files struct {
	cert, key string

	mu      sync.Mutex
	current *tls.Certificate
	stamp   [2]stamp
	checked time.Time
}

type stamp struct {
	size    int64
	changed time.Time
}

// CertificateFiles reads the certificate chain and its key.
func CertificateFiles(cert, key string) (*Files, error) {
	f := &Files{cert: cert, key: key}
	return f, f.load(f.stamps())
}

func (f *Files) stamps() (s [2]stamp) {
	for i, name := range []string{f.cert, f.key} {
		if info, err := os.Stat(name); err == nil {
			s[i] = stamp{info.Size(), info.ModTime()}
		}
	}
	return s
}

func (f *Files) load(s [2]stamp) error {
	c, err := tls.LoadX509KeyPair(f.cert, f.key)
	if err != nil {
		return err
	}
	f.current, f.stamp = &c, s
	return nil
}

// Get is for [tls.Config]. While the files do not fit together, as in the
// middle of a renewal, it stays with the certificate it has.
func (f *Files) Get(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if now := time.Now(); now.Sub(f.checked) >= certificateCheck {
		f.checked = now
		if s := f.stamps(); s != f.stamp {
			if err := f.load(s); err != nil {
				slog.Warn("cannot read the renewed certificate", "error_category", errcat.Of(err))
			} else {
				slog.Info("certificate renewed")
			}
		}
	}
	return f.current, nil
}

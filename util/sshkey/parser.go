// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package sshkey provides utilities for parsing and validating SSH key data.
// It includes functions to parse authorized_keys lines, extract Keymaster-specific
// metadata, and check for weak cryptographic algorithms.
package sshkey

import (
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"
)

// Warnings Parse returns for keys that parse but will not work well.
var (
	ErrCertificate = errors.New("certificates do not work as plain authorized_keys entries")
	ErrWeakRSA     = errors.New("RSA key is shorter than 2048 bits")
)

// Parse splits a raw public key string (like one from an authorized_keys file)
// into its three core components: algorithm, key data, and comment.
// It correctly handles leading options in the line (e.g., from="...",command="...").
// The key itself is decoded, so any type golang.org/x/crypto/ssh knows is accepted;
// warning names a flaw of a usable key (ErrCertificate, ErrWeakRSA).
func Parse(rawKey string) (algorithm, keyData, comment string, warning, err error) {
	line := strings.TrimSpace(rawKey)
	if line == "" {
		err = fmt.Errorf("empty line")
		return
	}
	if strings.ContainsAny(line, "\r\n") {
		err = fmt.Errorf("expected a single key line")
		return
	}

	pub, comment, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
	if err != nil {
		err = fmt.Errorf("invalid public key: %w", err)
		return
	}

	return pub.Type(), base64.StdEncoding.EncodeToString(pub.Marshal()), comment, keyWarning(pub), nil
}

// keyWarning is the first flaw of pub, or nil.
func keyWarning(pub ssh.PublicKey) error {
	if _, ok := pub.(*ssh.Certificate); ok {
		return ErrCertificate
	}
	if c, ok := pub.(ssh.CryptoPublicKey); ok {
		if k, ok := c.CryptoPublicKey().(*rsa.PublicKey); ok && k.N.BitLen() < 2048 {
			return fmt.Errorf("%w: %d bits", ErrWeakRSA, k.N.BitLen())
		}
	}
	return nil
}

// Weak tells whether a key should be replaced: DSA, or RSA below 2048 bits.
// keyData is base64 as Parse returns it; data that does not decode is not judged.
func Weak(algorithm, keyData string) bool {
	if algorithm == "ssh-dss" {
		return true
	}
	if algorithm != ssh.KeyAlgoRSA {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(keyData)
	if err != nil {
		return false
	}
	pub, err := ssh.ParsePublicKey(raw)
	if err != nil {
		return false
	}
	return errors.Is(keyWarning(pub), ErrWeakRSA)
}

// ParseSerial extracts the Keymaster serial number from the header comment line
// of a Keymaster-managed authorized_keys file.
func ParseSerial(line string) (int, error) {
	// Expected format: # Keymaster Managed Keys (Serial: 123)
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "# Keymaster Managed Keys") {
		return 0, fmt.Errorf("not a keymaster managed keys header line")
	}

	re := regexp.MustCompile(`Serial: (\d+)`)
	matches := re.FindStringSubmatch(line)
	if len(matches) < 2 {
		return 0, fmt.Errorf("serial number not found in comment")
	}

	serial, err := strconv.Atoi(matches[1])
	if err != nil {
		return 0, fmt.Errorf("failed to parse serial number '%s': %w", matches[1], err)
	}
	return serial, nil
}

// CheckHostKeyAlgorithm inspects the public key's algorithm and returns a warning
// message if the algorithm is considered weak or deprecated.
func CheckHostKeyAlgorithm(key ssh.PublicKey) string {
	keyType := key.Type()
	switch keyType {
	case "ssh-dss":
		return "SECURITY WARNING: Host key uses deprecated and insecure ssh-dss (DSA) algorithm."
	case ssh.KeyAlgoRSA:
		return "SECURITY WARNING: Host key uses ssh-rsa, which is disabled by default in modern OpenSSH. Consider upgrading the host's keys."
	default:
		return ""
	}
}

// Fingerprint is that of a key as ssh-keygen writes it, "" if keyData, base64
// as [Parse] returns it, cannot be read.
func Fingerprint(keyData string) string {
	raw, err := base64.StdEncoding.DecodeString(keyData)
	if err != nil || len(raw) == 0 {
		return ""
	}
	sum := sha256.Sum256(raw)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

// PublicHalf is the public half of a private key as an authorized_keys line. ok
// tells whether it is a private key at all; of an encrypted one the line is
// empty where the format hides the public half too.
func PublicHalf(privateKey string) (line string, ok bool) {
	signer, err := ssh.ParsePrivateKey([]byte(privateKey))
	if err == nil {
		return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))), true
	}
	missing, encrypted := errors.AsType[*ssh.PassphraseMissingError](err)
	if !encrypted {
		return "", false
	}
	if missing.PublicKey == nil {
		return "", true
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(missing.PublicKey))), true
}

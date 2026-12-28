package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	passwordFormat        = "argon2id-v1"
	minPasswordCharacters = 6
	operatorSessionName   = "__Host-keymaster-operator"
)

var (
	errCurrentPassword = errors.New("current password is incorrect")
	errNewPassword     = errors.New("use a different password of at least six characters")
)

type passwordRecord struct {
	salt   []byte
	digest []byte
}

type passwordStore struct {
	mu     sync.Mutex
	path   string
	record passwordRecord
	// Cache successful verification in memory so page asset requests do not
	// repeat the password KDF. The cache is replaced on each rotation.
	cache          [sha256.Size]byte
	cached         bool
	sessions       map[[sha256.Size]byte]operatorSession
	sessionMinutes int
}

func openPasswordStore(path string) (*passwordStore, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	record, err := parsePasswordRecord(strings.TrimSpace(string(data)))
	if err != nil {
		return nil, err
	}
	minutes, err := loadSessionTimeout(path)
	if err != nil {
		return nil, err
	}
	return &passwordStore{path: path, record: record, sessionMinutes: minutes}, nil
}

func parsePasswordRecord(text string) (passwordRecord, error) {
	var record passwordRecord
	parts := strings.Split(text, ":")
	switch {
	case len(parts) == 1:
		// Compatibility with the original randomly generated operator password.
	case len(parts) == 3 && parts[0] == passwordFormat:
		salt, err := hex.DecodeString(parts[1])
		if err != nil || len(salt) != 16 {
			return record, errors.New("invalid operator salt")
		}
		record.salt = salt
		text = parts[2]
	default:
		return record, errors.New("invalid operator verifier format")
	}
	digest, err := hex.DecodeString(text)
	if err != nil || len(digest) != sha256.Size {
		return passwordRecord{}, errors.New("invalid operator verifier")
	}
	record.digest = digest
	return record, nil
}

func (s *passwordStore) authenticate(password string) bool {
	if len(password) > 256 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.matchLocked(password)
}

func (s *passwordStore) matchLocked(password string) bool {
	digest := sha256.Sum256([]byte(password))
	if s.cached {
		return subtle.ConstantTimeCompare(s.cache[:], digest[:]) == 1
	}
	test := digest[:]
	if len(s.record.salt) != 0 {
		test = derivePassword(password, s.record.salt)
		defer clear(test)
	}
	if subtle.ConstantTimeCompare(s.record.digest, test) != 1 {
		return false
	}
	s.cache, s.cached = digest, true
	return true
}

func derivePassword(password string, salt []byte) []byte {
	input := []byte(password)
	defer clear(input)
	return argon2.IDKey(input, salt, 2, 32*1024, 1, sha256.Size)
}

func (s *passwordStore) rotate(current, next string) (string, error) {
	if !utf8.ValidString(next) || utf8.RuneCountInString(next) < minPasswordCharacters || len(next) > 256 ||
		strings.ContainsFunc(next, unicode.IsControl) || next == current {
		return "", errNewPassword
	}
	if len(current) > 256 {
		return "", errCurrentPassword
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.matchLocked(current) {
		return "", errCurrentPassword
	}
	token, err := newOperatorToken()
	if err != nil {
		return "", err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	record := passwordRecord{salt: salt, digest: derivePassword(next, salt)}
	line := passwordFormat + ":" + hex.EncodeToString(record.salt) + ":" + hex.EncodeToString(record.digest) + "\n"
	if err := replacePrivateFile(s.path, line); err != nil {
		return "", err
	}
	s.record, s.cache, s.cached = record, sha256.Sum256([]byte(next)), true
	clear(s.sessions)
	s.rememberSessionLocked(token, time.Now())
	return token, nil
}

func replacePrivateFile(path, value string) error {
	directory := filepath.Dir(path)
	file, err := os.CreateTemp(directory, ".operator-verifier-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.WriteString(value); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return err
	}
	// Rename is the commit point. Keep the in-memory verifier in agreement
	// with the file even when a directory sync cannot be completed.
	dir, err := os.Open(directory)
	if err == nil {
		err = dir.Sync()
		_ = dir.Close()
	}
	if err != nil {
		log.Printf("private settings directory sync: %v", err)
	}
	return nil
}

func (s *passwordStore) changePassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Current string `json:"current"`
		Next    string `json:"next"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF {
		http.Error(w, "Invalid password change request", http.StatusBadRequest)
		return
	}
	token, err := s.rotate(input.Current, input.Next)
	switch {
	case errors.Is(err, errCurrentPassword):
		http.Error(w, "Current password is incorrect", http.StatusForbidden)
	case errors.Is(err, errNewPassword):
		http.Error(w, "Use a different password of at least six characters.", http.StatusBadRequest)
	case err != nil:
		log.Printf("operator password update failed: %v", err)
		http.Error(w, "Could not save the new password. Your current password is still active.", http.StatusInternalServerError)
	default:
		writeSessionCookie(w, token)
		log.Printf("operator password changed over HTTPS")
		w.WriteHeader(http.StatusNoContent)
	}
}

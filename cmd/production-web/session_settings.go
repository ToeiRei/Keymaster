package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	defaultSessionMinutes = 480
	minSessionMinutes     = 1
	maxSessionMinutes     = 1440
)

func sessionTimeoutPath(verifier string) string {
	return filepath.Join(filepath.Dir(verifier), "session-timeout-minutes")
}

func validSessionMinutes(minutes int) bool {
	return minutes >= minSessionMinutes && minutes <= maxSessionMinutes
}

func loadSessionTimeout(verifier string) (int, error) {
	raw, err := os.ReadFile(sessionTimeoutPath(verifier))
	if errors.Is(err, os.ErrNotExist) {
		return defaultSessionMinutes, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read session timeout: %w", err)
	}
	minutes, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || !validSessionMinutes(minutes) {
		return 0, errors.New("invalid stored session timeout")
	}
	return minutes, nil
}

func (s *passwordStore) currentSessionTimeout() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sessionMinutes
}

func (s *passwordStore) setSessionTimeout(minutes int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if minutes == s.sessionMinutes {
		return nil
	}
	if err := replacePrivateFile(sessionTimeoutPath(s.path), strconv.Itoa(minutes)+"\n"); err != nil {
		return err
	}
	s.sessionMinutes = minutes
	return nil
}

type sessionTimeout struct {
	Minutes int `json:"minutes"`
}

func (s *passwordStore) getSessionTimeout(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(sessionTimeout{Minutes: s.currentSessionTimeout()})
}

func (s *passwordStore) changeSessionTimeout(w http.ResponseWriter, r *http.Request) {
	var value sessionTimeout
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil || decoder.Decode(new(any)) != io.EOF || !validSessionMinutes(value.Minutes) {
		http.Error(w, "Enter a session timeout from 1 to 1,440 minutes.", http.StatusBadRequest)
		return
	}
	if err := s.setSessionTimeout(value.Minutes); err != nil {
		log.Printf("session timeout update failed: %v", err)
		http.Error(w, "Could not save the session timeout.", http.StatusInternalServerError)
		return
	}
	log.Printf("operator set browser session timeout to %d minutes", value.Minutes)
	w.WriteHeader(http.StatusNoContent)
}

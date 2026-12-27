// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file opens the selected database and lets a running frontend change to
// another profile.

package cli

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/spf13/cobra"
	kmclient "github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/config"
)

// opened is a database a frontend has changed to.
type opened struct {
	Client kmclient.Client
	// Database is the type, as in [frontendRun].
	Database, Profile string
}

// clients are the clients of one run of a frontend. One it has changed away
// from stays open until the end: work may still be under way on it.
type clients struct {
	cmd *cobra.Command
	mu  sync.Mutex
	now kmclient.Client
	all []openedProfile
}

type openedProfile struct {
	at     config.ConfigProfile
	client kmclient.Client
}

// openClients opens the database that is selected.
func openClients(cmd *cobra.Command) (*clients, error) {
	c, err := newClient(cmd.Context(), appConfig)
	if err != nil {
		return nil, err
	}
	at := config.ConfigProfile{Database: appConfig.Database, Server: appConfig.Remote}
	return &clients{cmd: cmd, now: c, all: []openedProfile{{at, c}}}, nil
}

func (cs *clients) current() kmclient.Client {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.now
}

// open makes the profile called name the active one. On an error all stays as
// it is. The log goes on in the file of the profile the run began with.
func (cs *clients) open(name string) (opened, error) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	configMu.Lock()
	cfg := appConfig
	configMu.Unlock()
	at, ok := cfg.Profiles[name]
	if !ok {
		return opened{}, fmt.Errorf("unknown profile %q", name)
	}
	at.Label = "" // another label is no other database
	cfg.Database, cfg.Remote = at.Database, at.Server
	var next kmclient.Client
	for _, o := range cs.all {
		// by what it is, as a profile can get another name
		if o.at == at {
			next = o.client
		}
	}
	if next == nil {
		c, err := newClient(cs.cmd.Context(), cfg)
		if err != nil {
			return opened{}, err
		}
		next = c
		cs.all = append(cs.all, openedProfile{at, c})
	}
	cs.now = next
	configMu.Lock()
	defer configMu.Unlock()
	useProfile(name)
	slog.Info("changed the profile", "profile", name, "db_type", databaseType())
	return opened{next, databaseType(), name}, nil
}

func (cs *clients) close() error {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	var errs []error
	for _, o := range cs.all {
		errs = append(errs, closeClient(cs.cmd, o.client))
	}
	cs.all = nil
	return errors.Join(errs...)
}

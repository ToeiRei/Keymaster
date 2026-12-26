// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package core_test

import (
	"testing"

	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/client/clienttest"
	"github.com/toeirei/keymaster/v2/config"
	"github.com/toeirei/keymaster/v2/core"
)

func TestMain(m *testing.M) {
	clienttest.Main(m, func(dbType, dsn, referer string) (api.Service, error) {
		return core.Open(config.Config{Database: config.ConfigDatabase{Type: dbType, Dsn: dsn}, Language: "en"}, referer)
	})
}

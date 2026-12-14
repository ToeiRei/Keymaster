// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package bunrewrite_test

import (
	"testing"

	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/client/bunrewrite"
	"github.com/toeirei/keymaster/v2/client/clienttest"
	"github.com/toeirei/keymaster/v2/config"
)

func TestMain(m *testing.M) {
	clienttest.Main(m, func(dbType, dsn, referer string) (client.Client, error) {
		return bunrewrite.NewBunClient(config.Config{Database: config.ConfigDatabase{Type: dbType, Dsn: dsn}, Language: "en"}, referer)
	})
}

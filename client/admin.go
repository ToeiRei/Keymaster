// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package client

import (
	"context"

	"github.com/toeirei/keymaster/v2/api"
)

// AdminLinker is implemented by a [Client] of a server.
type AdminLinker interface {
	// CreateAdminLink fails with [api.ErrAdminOff] if the server has no admin
	// UI.
	CreateAdminLink(ctx context.Context) (AdminLink, error)
}

// CreateAdminLink makes a link that lets a browser in to the admin UI of the
// server behind c. It works once and for a minute.
func CreateAdminLink(ctx context.Context, c Client) (AdminLink, error) {
	if l, ok := c.(AdminLinker); ok {
		return l.CreateAdminLink(ctx)
	}
	return AdminLink{}, api.ErrAdminOff
}

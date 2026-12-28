//go:build js && wasm

package gui

import (
	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/web"
)

func available() error { return nil }

func start(w *gg.Window) error { return web.RunE(w) }

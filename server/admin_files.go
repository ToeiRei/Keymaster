// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/locales"
	"gopkg.in/yaml.v3"
)

// document is a file made at start. Browsers ask each time whether it is
// still the same.
type document struct {
	kind, tag string
	content   []byte
}

func newDocument(kind string, content []byte) document {
	sum := sha256.Sum256(content)
	return document{kind, `"` + hex.EncodeToString(sum[:16]) + `"`, content}
}

// *[document] implements [http.Handler]
var _ http.Handler = document{}

// ServeHTTP implements [http.Handler].
func (d document) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", d.kind)
	w.Header().Set("ETag", d.tag)
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(d.content))
}

// assetKinds are named here, as Windows lets any program change its own list.
var assetKinds = map[string]string{
	".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".svg": "image/svg+xml", ".woff2": "font/woff2",
}

// adminFiles serves the UI and the texts of all languages.
func adminFiles(files fs.FS) (http.Handler, error) {
	index, err := fs.ReadFile(files, "index.html")
	if err != nil {
		return nil, fmt.Errorf("the admin UI: %w", err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", newDocument("text/html; charset=utf-8", index))
	assets := http.FileServerFS(files)
	mux.HandleFunc("GET /assets/{name}", func(w http.ResponseWriter, r *http.Request) {
		if info, err := fs.Stat(files, "assets/"+r.PathValue("name")); err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		if kind := assetKinds[path.Ext(r.PathValue("name"))]; kind != "" {
			w.Header().Set("Content-Type", kind)
		}
		// another content has another name
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		assets.ServeHTTP(w, r)
	})
	texts, err := localeFiles()
	if err != nil {
		return nil, err
	}
	for name, d := range texts {
		mux.Handle("GET /locales/"+name, d)
	}
	return mux, nil
}

// localeFiles are the texts of each language as JSON, with the English ones
// where it lacks some, and index.json with the names of the languages.
func localeFiles() (map[string]document, error) {
	read := func(language string, into map[string]string) error {
		raw, err := locales.LocaleFS.ReadFile("active." + language + ".yaml")
		if err != nil {
			return err
		}
		return yaml.Unmarshal(raw, &into)
	}
	names := i18n.GetAvailableLocales()
	out := map[string]document{}
	add := func(name string, value any) error {
		raw, err := json.Marshal(value)
		out[name] = newDocument("application/json", raw)
		return err
	}
	for language := range names {
		texts := map[string]string{}
		if err := read("en", texts); err != nil {
			return nil, err
		}
		if err := read(language, texts); err != nil {
			return nil, err
		}
		if err := add(strings.ToLower(language)+".json", texts); err != nil {
			return nil, err
		}
	}
	return out, add("index.json", names)
}

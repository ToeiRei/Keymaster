// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package help

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/kittest"
	"github.com/toeirei/keymaster/v2/util/issuereport"
)

// browser records the links opened; fail makes opening fail.
type browser struct {
	mu     sync.Mutex
	opened []string
	fail   bool
}

func (b *browser) open(url string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.opened = append(b.opened, url)
	if b.fail {
		return errors.New("no browser")
	}
	return nil
}

func stub(t *testing.T, b *browser) {
	t.Helper()
	old := openURL
	openURL = b.open
	t.Cleanup(func() { openURL = old })
}

func TestOpensTheDocumentation(t *testing.T) {
	b := &browser{}
	stub(t, b)
	p := New("2.2.0", "sqlite")
	w := kittest.Window(t, nil, p.View)
	w.TestRender(nil)
	kittest.Click(t, w, DocsID)
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), "The page was opened in your browser.") })
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.opened) != 1 || b.opened[0] != issuereport.DocumentationURL {
		t.Fatalf("opened %v", b.opened)
	}
	kittest.Click(t, w, CloseID)
	w.TestRender(nil)
	if w.DialogIsVisible() {
		t.Fatal("still open")
	}
}

func TestReportShowsTheLinkWhenNoBrowserOpens(t *testing.T) {
	b := &browser{fail: true}
	stub(t, b)
	p := New("2.2.0", "sqlite")
	w := kittest.Window(t, nil, p.View)
	w.TestRender(nil)
	kittest.Click(t, w, BugID)
	// "no browser" alone is also in the hint shown while opening
	failed := i18n.T("link.browser_failed", "no browser")
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), failed) })
	s := kittest.Texts(w)
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.opened) != 1 || !strings.Contains(s, b.opened[0]) || !strings.Contains(b.opened[0], "2.2.0") {
		t.Fatalf("draft %v not shown:\n%s", b.opened, s)
	}
	kittest.Click(t, w, CopyID)
	kittest.Pump(t, w, func() bool { return strings.Contains(kittest.Texts(w), "Link copied") })
}

func TestAnswersOpenAndTheDocsLinkIsCopied(t *testing.T) {
	p := New("1.2.3", "sqlite")
	w := kittest.Window(t, nil, p.View)
	w.TestRender(nil)
	texts := func() string {
		w.TestRender(nil)
		return strings.Join(strings.Fields(kittest.Texts(w)), " ")
	}
	if s := texts(); !strings.Contains(s, "authorized_keys") || strings.Contains(s, "It changes nothing.") || !strings.Contains(s, "Keymaster 1.2.3") {
		t.Fatalf("page:\n%s", s)
	}
	kittest.Click(t, w, QuestionPrefix+"verify")
	if s := texts(); !strings.Contains(s, "It changes nothing.") {
		t.Fatalf("answer not shown:\n%s", s)
	}
	kittest.Click(t, w, QuestionPrefix+"verify")
	if s := texts(); strings.Contains(s, "It changes nothing.") {
		t.Fatalf("answer not hidden:\n%s", s)
	}
	kittest.Click(t, w, CopyDocsID)
	if s := texts(); !p.copied || !strings.Contains(s, "Link copied") {
		t.Fatalf("link not copied:\n%s", s)
	}
}

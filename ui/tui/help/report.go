// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package help

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/tui/kit"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/keys"
	"github.com/toeirei/keymaster/v2/ui/tui/kit/widget"
	"github.com/toeirei/keymaster/v2/util/qr"
)

// button positions
const (
	copyButton = iota
	qrButton
	okButton
)

const (
	textWidth    = 72
	minTextWidth = 30
	qrQuiet      = 2
)

type (
	opened struct{ err error }
	copied struct{ err error }
)

// linkTexts are the message ids a [Report] words its link with.
type linkTexts struct{ title, opening, opened, manual string }

var issueTexts = linkTexts{"report.title", "report.opening", "report.opened", "report.manual"}

// pageTexts words a link to a page, titled by the message id title.
func pageTexts(title string) linkTexts {
	return linkTexts{title, "help.page_opening", "help.page_opened", "help.page_manual"}
}

// Report shows a link, such as an issue draft, after trying to open it in the
// browser. The QR code button shows the full link as QR code; it is enabled
// while the window has room for it.
type Report struct {
	url     string
	texts   linkTexts
	env     Env
	code    qr.Code
	hasCode bool
	showQR  bool
	status  fmt.Stringer
	buttons *widget.Buttons
	// self addresses async results to the report, also from button presses.
	self *kit.Ctx
}

// [Report] implements [kit.Component]
var _ kit.Component = (*Report)(nil)

// [Report] implements [kit.Container]
var _ kit.Container = (*Report)(nil)

// [Report] implements [kit.Handler]
var _ kit.Handler = (*Report)(nil)

// [Report] implements [kit.Mounter]
var _ kit.Mounter = (*Report)(nil)

// [Report] implements [kit.Titled]
var _ kit.Titled = (*Report)(nil)

// [Report] implements [kit.Fullscreener]
var _ kit.Fullscreener = (*Report)(nil)

func OpenReport(c *kit.Ctx, url string, env Env) kit.LayerID { return c.Open(NewReport(url, env)) }

// Fullscreen fills the window when only then the QR code fits; it follows
// resizes.
func (r *Report) Fullscreen(c *kit.Ctx) bool {
	return r.showQR && !r.fits(c.App().PopupSize(false)) && r.fits(c.App().PopupSize(true))
}

// room reports whether the QR code fits, at least fullscreen.
func (r *Report) room(c *kit.Ctx) bool { return r.fits(c.App().PopupSize(true)) }

// syncQRButton enables the QR code button while there is room.
func (r *Report) syncQRButton(c *kit.Ctx) { r.buttons.Items[qrButton].Disabled = !r.room(c) }

// NewReport shows the issue draft at url.
func NewReport(url string, env Env) *Report { return newLink(url, issueTexts, env) }

// newLink shows url, worded by texts.
func newLink(url string, texts linkTexts, env Env) *Report {
	r := &Report{url: url, texts: texts, env: env, status: i18n.Text(texts.opening)}
	r.code, r.hasCode = encode(url)
	r.buttons = widget.NewButtons(
		widget.Button{
			Label: i18n.Text("report.btn_copy"),
			Keys:  []key.Binding{key.NewBinding(key.WithKeys("c"), key.WithHelp("c", i18n.T("report.copy")))},
			Press: r.copy,
		},
		widget.Button{
			Label:    i18n.Text("report.btn_qr"),
			Keys:     []key.Binding{key.NewBinding(key.WithKeys("q"), key.WithHelp("q", i18n.T("report.btn_qr")))},
			Disabled: true,
			Press:    func(*kit.Ctx) tea.Cmd { r.showQR = !r.showQR; return nil },
		},
		widget.Button{
			Label:        i18n.Text("popup.ok"),
			Keys:         []key.Binding{keys.Close()},
			ClickOutside: true,
			Press:        func(c *kit.Ctx) tea.Cmd { c.Close(); return nil },
		},
	)
	r.buttons.Focus = okButton
	return r
}

func encode(url string) (qr.Code, bool) {
	code, err := qr.Encode(url)
	return code, err == nil
}

func (r *Report) Title() string { return i18n.T(r.texts.title) }

func (r *Report) Mount(c *kit.Ctx) tea.Cmd {
	r.self = c
	r.syncQRButton(c)
	if r.env.OpenURL == nil {
		return nil
	}
	return c.Go(func(context.Context) tea.Msg { return opened{r.env.OpenURL(r.url)} })
}

func (r *Report) copy(*kit.Ctx) tea.Cmd {
	if r.env.Copy == nil || r.self == nil {
		return nil
	}
	return r.self.Go(func(context.Context) tea.Msg { return copied{r.env.Copy(r.url)} })
}

func (r *Report) Handle(c *kit.Ctx, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case opened:
		r.status = i18n.Text(r.texts.opened)
		if msg.err != nil {
			r.status = i18n.Text("report.browser_failed", msg.err)
		}
	case copied:
		r.status = i18n.Text("report.copied")
		if msg.err != nil {
			r.status = i18n.Text("report.copy_failed", msg.err)
		}
	}
	return nil
}

func (r *Report) Children() []kit.Component   { return []kit.Component{r.buttons} }
func (r *Report) FocusedChild() kit.Component { return r.buttons }

// text is the status, the manual hint and the wrapped link for width w.
func (r *Report) text(c *kit.Ctx, w int) string {
	st := c.Theme()
	para := lipgloss.NewStyle().Width(w)
	return lipgloss.JoinVertical(lipgloss.Left,
		para.Inherit(st.Text).Render(r.status.String()),
		"",
		para.Inherit(st.Muted).Render(i18n.T(r.texts.manual)),
		"",
		st.Info.Render(ansi.Hardwrap(r.url, w, false)),
	)
}

type arrangement int

const (
	noCode arrangement = iota
	beside
	below
)

// arrange picks where the QR code would go in w x h, and the text width:
// beside the text if wide enough, else below it, else not at all.
func (r *Report) arrange(w, h int) (arrangement, int) {
	if r.hasCode {
		qw, qh := r.code.Cells(qrQuiet)
		if tw := min(textWidth, w-qw-2); tw >= minTextWidth && max(r.textHeight(tw), qh)+2 <= h {
			return beside, tw
		}
		if tw := min(w, max(textWidth, qw)); qw <= w && r.textHeight(tw)+1+qh+2 <= h {
			return below, tw
		}
	}
	return noCode, min(w, textWidth)
}

func (r *Report) fits(w, h int) bool {
	arr, _ := r.arrange(w, h)
	return arr != noCode
}

// textHeight is the height of [Report.text] at width w.
func (r *Report) textHeight(w int) int {
	if w <= 0 {
		return 0
	}
	wrap := func(s string) int { return lipgloss.Height(lipgloss.NewStyle().Width(w).Render(s)) }
	return wrap(r.status.String()) + 1 + wrap(i18n.T(r.texts.manual)) + 1 + (ansi.StringWidth(r.url)+w-1)/w
}

func (r *Report) Render(c *kit.Ctx, w, h int) string {
	// layout cache: the window size decides whether the button can show the code
	r.syncQRButton(c)
	arr, tw := r.arrange(w, h)
	if !r.showQR {
		arr, tw = noCode, min(w, textWidth)
	}
	text := r.text(c, tw)
	var body string
	switch arr {
	case beside:
		body = lipgloss.JoinHorizontal(lipgloss.Top, text, "  ", r.renderCode(c))
	case below:
		body = lipgloss.JoinVertical(lipgloss.Left, text, "", lipgloss.PlaceHorizontal(tw, lipgloss.Center, r.renderCode(c)))
	default:
		body = text
		if !r.room(c) {
			body = lipgloss.JoinVertical(lipgloss.Left, text, "", c.Theme().Muted.Width(tw).Render(i18n.T("report.qr_too_small")))
		}
	}
	top := body + "\n"
	width := lipgloss.Width(body)
	x, y := 0, 0
	fullscreen := r.Fullscreen(c)
	if fullscreen {
		// centered in the window; the buttons are placed there for mouse hits
		x, y = max(0, (w-width)/2), max(0, (h-lipgloss.Height(top)-1)/2)
	}
	out := lipgloss.JoinVertical(lipgloss.Left, top, c.RenderAt(r.buttons, x, y+lipgloss.Height(top), width, 1))
	if fullscreen {
		out = lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, out)
	}
	return out
}

// renderCode draws the code dark on light: in a dark terminal the light
// modules are drawn in the light text color.
func (r *Report) renderCode(c *kit.Ctx) string {
	dark := c.App().Dark()
	style := lipgloss.NewStyle().Foreground(c.Theme().Palette.Text)
	return style.Render(strings.Join(r.code.Text(qrQuiet, dark), "\n"))
}

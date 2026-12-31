// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file shows a question from a connector in the host dialog, such as
// trusting a host fingerprint.

package run

import (
	"cmp"
	"fmt"
	"regexp"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/ui/gui/kit"
	"github.com/toeirei/keymaster/v2/ui/gui/kit/stage"
)

// FingerprintID is the ID of the fingerprint in a question.
const FingerprintID = "run_fingerprint"

// printed is a line of a question that ends with a fingerprint.
var printed = regexp.MustCompile(`^(.*?):?\s*(SHA256:[A-Za-z0-9+/]{43}=?)$`)

// alarming are the questions that warn, whose last choice is the risky one.
var alarming = map[string]bool{
	"connector.ssh.hostkey.mismatch.question": true,
	"account.transfer.close_unsaved":          true,
}

func alarms(q fmt.Stringer) bool {
	m, ok := q.(i18n.Localized)
	return ok && alarming[m.MessageID()]
}

// questionView asks the connector's question in place of the buttons.
func (r *run) questionView(w *gg.Window) []gg.View {
	q, s, room := r.asking, stage.New(w), kit.Room(w)
	if q.choices == nil {
		field := s.Input(stage.Input{ID: AnswerID, Value: r.answer, Label: q.prompt.String(), Width: room,
			Change: func(_ *gg.Window, v string) { r.answer = v }, Enter: func(w *gg.Window) { r.reply(w, r.answer) }})
		return []gg.View{
			s.Paragraph(q.prompt.String(), s.Muted, stage.SizeText, false, room), field,
			kit.Buttons(
				r.button(CancelID, "crud.btn_cancel", false, func(w *gg.Window) { r.reply(w, "") }),
				r.button(SubmitID, "deploy.op_submit", true, func(w *gg.Window) { r.reply(w, r.answer) }),
			),
		}
	}
	prompt := cmp.Or[fmt.Stringer](q.prompt, i18n.Text("deploy.op_connector_choice"))
	return append(promptView(s, prompt, room), r.choicesView(s, alarms(prompt), room)...)
}

// promptView is what is asked: a fingerprint is drawn as one can compare it,
// and a warning as such.
func promptView(s *stage.Stage, prompt fmt.Stringer, room float32) []gg.View {
	var lines, prints []gg.View
	var texts []string
	for line := range strings.Lines(prompt.String()) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if m := printed.FindStringSubmatch(line); m != nil {
			inner := room - 2*stage.Pad
			p := s.Fingerprint(stage.Fingerprint{ID: FingerprintID, Value: m[2], Label: m[1], Copy: i18n.T("gui.copy_fingerprint"), Copied: i18n.T("gui.flow.copied")}, inner)
			p = gg.Column(s.Sheet(room, "", nil, stage.Inset(room, 14, p)))
			prints, lines = append(prints, p), append(lines, p)
			continue
		}
		texts = append(texts, line)
		lines = append(lines, s.Paragraph(line, s.Muted, stage.SizeText, false, room))
	}
	if alarms(prompt) && len(texts) > 0 {
		return append([]gg.View{s.Banner(room, stage.ToneBad, stage.IconWarn, texts[0], strings.Join(texts[1:], "\n"))}, prints...)
	}
	return []gg.View{stage.Column(room, 12, lines...)}
}

// choicesView has the choices beside Cancel, or as a list where they do not
// fit. The last one is what goes on.
func (r *run) choicesView(s *stage.Stage, alarm bool, room float32) []gg.View {
	q := r.asking
	need, last := s.ButtonWidth(i18n.T("crud.btn_cancel")), len(q.choices)-1
	for _, c := range q.choices {
		need += 8 + s.ButtonWidth(c.String())
	}
	pick := func(i int) func(*gg.Window) { return func(w *gg.Window) { r.reply(w, i) } }
	buttons := []gg.View{r.button(CancelID, "crud.btn_cancel", false, func(w *gg.Window) { r.reply(w, -1) })}
	if need > room {
		rows := make([]gg.View, len(q.choices))
		for i, c := range q.choices {
			fg := s.Colors.Text
			if alarm && i == last {
				fg = s.Bad
			}
			rows[i] = s.ListRow(ChoiceID(i), c.String(), room, 44, pick(i), s.Text(s.Short(c.String(), stage.SizeText, true, room-60), fg, stage.SizeText, true), stage.Gap(), s.Icon(stage.IconRight, 16, s.Muted))
		}
		return []gg.View{gg.Column(s.Sheet(room, "", nil, rows...)), kit.Buttons(buttons...)}
	}
	for i, c := range q.choices {
		switch {
		case i == last && alarm:
			buttons = append(buttons, kit.PrimaryButton(ChoiceID(i), c.String(), pick(i), kit.Danger()))
		case i == last:
			buttons = append(buttons, kit.PrimaryButton(ChoiceID(i), c.String(), pick(i)))
		default:
			buttons = append(buttons, kit.Button(ChoiceID(i), c.String(), pick(i)))
		}
	}
	return []gg.View{kit.Buttons(buttons...)}
}

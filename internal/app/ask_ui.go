package app

import (
	"cmp"
	"peek/internal/review"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// askTemplate is a request to Codex the fields starting a conversation
// offer, to send as it is or edit: review ones have Codex review the
// changes, its findings deciding whether they pass, and the others answer
// in Markdown.
type askTemplate struct {
	name, request string
	review        bool
}

var askTemplates = []askTemplate{
	{name: "Explain", request: "Explain what these changes do and why, and how their parts fit together."},
	{name: "Review", request: "Review these changes for defects: correctness, regressions and security.", review: true},
	{name: "Summarize", request: "Summarize these changes in a few bullet points, for a pull request's description."},
	{name: "Suggest Tests", request: "Suggest the tests these changes need, and where in the repository they belong."},
}

// askState is a field's starting a conversation: the template its
// request came from, -1 for none, and that it is to take the keys. The
// popover's, under the toolbar's button, as Xcode's, to ask at once, has
// its request, and is open or not; a new conversation's field writes in
// app.reply.
type askState struct {
	template int
	focus    bool
	open     bool
	text     string
	button   ui.Element // the toolbar's button, under which the popover shows
}

// codexResult tells which of Codex's results came last.
type codexResult int

const (
	codexNone codexResult = iota
	codexAnswer
	codexReview
)

// codexRunning reports whether Codex works on a request, of which there
// is one at a time.
func (a *app) codexRunning() bool { return a.answer.running || a.review.running }

// templateOf is the template of a field's request, nil for none.
func templateOf(s *askState) *askTemplate {
	if i := s.template; i >= 0 && i < len(askTemplates) {
		return &askTemplates[i]
	}
	return nil
}

// askScope is what a request starting a conversation would be of: the
// changes a review is of, as the history's selection has them, or the
// entry shown.
func (a *app) askScope(s *askState) (id, scope string) {
	if tp := templateOf(s); tp != nil && tp.review {
		target, err := a.reviewTarget()
		if err != "" {
			return "", err
		}
		return target.ID, target.Scope
	}
	_, id, scope = a.answerable()
	return id, scope
}

// canStart reports whether the request can start a conversation now.
func (a *app) canStart(s *askState, text string) bool {
	id, _ := a.askScope(s)
	return strings.TrimSpace(text) != "" && id != "" && !a.codexRunning() && !a.changing()
}

// start starts a conversation of the request, as a review where its
// template is one, else a question about the changes.
func (a *app) start(s *askState, text string) {
	text = strings.TrimSpace(text)
	switch tp := templateOf(s); {
	case tp != nil && tp.review:
		request := text
		if request == tp.request {
			request = "" // the review as it is
		}
		a.startReview(request)
	case tp != nil:
		a.startAnswer(tp.name, text)
	default:
		a.startAnswer("", text)
	}
}

// templatesButton is the button of the shortcuts to a request, its
// templates: a capsule of a bolt and its name, as a menu's button, the
// request of the one chosen going in the field, to send or edit.
func (a *app) templatesButton(s *askState, text *string) {
	b := ui.ButtonBase().Style(style.NoShrink(true), style.Height(26), style.Padding(0, sp(2.5)), style.Radius(13), style.Align(style.Center), style.Gap(sp(1)), style.TextColor(style.Palette.TextMuted), style.Background(style.Palette.Text.Alpha(0.06))).Label("Shortcuts").Tooltip("Shortcuts: requests to start from")
	b.Children(func() {
		shortcutsIcon.show(13)
		ui.Text("Shortcuts").Style(style.FontSize(smallSize), style.SingleLine(true))
		chevronIcon.show(9)
	})
	b.Menu(func(m *ui.Menu) {
		for i, tp := range askTemplates {
			m.Item(tp.name).Checked(s.template == i).OnClick(a.do(func() {
				s.template, *text, s.focus = i, tp.request, true
			}))
		}
	})
}

// requestField is a field of a request to Codex, which Return sends and
// Shift-Return breaks: text is its request, and s what it would start,
// whose template goes as the request is cleared.
func (a *app) requestField(s *askState, text *string, send func()) *ui.TextAreaElement {
	field := ui.TextAreaBase(boundTo(a, text))
	field.OnTextKey(func(k ui.TextKey) bool {
		if k.Key != ui.KeyEnter || k.Mods != 0 {
			return false
		}
		send()
		a.changed()
		return true
	})
	field.OnChange(a.do(func() {
		if strings.TrimSpace(*text) == "" {
			s.template = -1
		}
	}))
	a.each(func() {
		if s.focus {
			s.focus = false
			field.Focus()
		}
	})
	return field
}

// openAsk shows the popover, its field taking the keys.
func (a *app) openAsk() {
	if a.codexRunning() {
		return
	}
	a.ask.open, a.ask.focus = true, true
	if a.ask.text == "" {
		a.ask.template = -1
	}
}

// sendAsk starts the conversation the popover asks, and closes it, the
// request cleared for the next.
func (a *app) sendAsk() {
	if !a.canStart(&a.ask, a.ask.text) {
		return
	}
	s, text := a.ask, a.ask.text
	a.ask = askState{template: -1, button: a.ask.button}
	a.start(&s, text)
}

// newDraft shows a new conversation, as Xcode's New Conversation does:
// empty, in the list of conversations, its field taking the keys. A new
// one not started yet shows again rather than another.
func (a *app) newDraft() {
	conv := a.draft()
	if conv == nil {
		conv = &conversation{ID: newConversationID(), Title: "New Conversation", Created: time.Now()}
		a.conversations = append([]*conversation{conv}, a.conversations...)
		a.reply, a.compose.template = "", -1
	}
	a.showConversation(conv)
	a.compose.focus = true
}

// draft is the new conversation not started yet, nil for none.
func (a *app) draft() *conversation {
	for _, conv := range a.conversations {
		if len(conv.Turns) == 0 {
			return conv
		}
	}
	return nil
}

// canSend reports whether the field's request can go to Codex now, in
// the conversation.
func (a *app) canSend(conv *conversation) bool {
	if len(conv.Turns) == 0 {
		return a.canStart(&a.compose, a.reply)
	}
	return strings.TrimSpace(a.reply) != "" && !a.codexRunning() && !a.changing()
}

// send sends the field's request to Codex: one starting the conversation,
// or following up in it. The field empties for the next.
func (a *app) send(conv *conversation) {
	if !a.canSend(conv) {
		return
	}
	s, text := a.compose, a.reply
	a.reply, a.compose.template = "", -1
	if len(conv.Turns) > 0 {
		a.followUp(conv, strings.TrimSpace(text))
		return
	}
	a.start(&s, text)
}

// codexTool is the toolbar's button of Codex: the request under way,
// which it stops, or the button opening the popover, titled with the
// verdict of the review where it came last.
func (a *app) codexTool() toolButton {
	if a.review.running {
		return a.review.activity(a.now(), "Reviewing…", "Codex is reviewing the changes", "Stop Review")
	}
	if a.answer.running {
		return a.answer.activity(a.now(), "Thinking…", "Codex is answering", "Stop Codex")
	}
	b := toolButton{tooltip: "New conversation with Codex", click: func() {
		if a.ask.open {
			a.ask.open = false
			return
		}
		a.openAsk()
	}}
	// A review of other changes than those selected waits for them, as
	// the branch's while the work tree shows.
	target, _ := a.reviewTarget()
	other := (a.review.scope == review.BranchScope) != (target.Scope == review.BranchScope)
	if a.lastCodex == codexReview && !a.review.stale && !other && (a.review.result != nil || a.review.err != "") {
		b.label = map[string]string{"Review passed": "Passed", "Review not passed": "Not Passed", "Review error": "Review Error"}[a.review.title()]
		b.tooltip = a.review.title() + " — " + a.review.scope + "\n" + b.tooltip
	}
	return b
}

// codexButton is the toolbar's button of Codex in the view, where
// AppKit's toolbar does not show.
func (a *app) codexButton() {
	a.when(a.codexRunning, func() { a.drawTool(a.codexTool) }, func() {
		a.ask.button = ui.Button(on(a, func() string { return cmp.Or(a.codexTool().label, "Ask Codex") })).Style(style.NoShrink(true)).Label("Ask Codex").
			Tooltip(on(a, func() string { return a.codexTool().tooltip })).OnClick(a.do(func() { a.codexTool().click() }))
		if !a.native() {
			ui.Popover(a.ask.button, boundTo(a, &a.ask.open), func(ui.Element) { a.askPanel() })
		}
	})
}

// askWidth is the width of the popover's content.
const askWidth = 400

// askPopover shows the popover under the toolbar's button in an
// NSPopover, where there are windows, as the branch switcher.
func (a *app) askPopover() {
	if !a.native() {
		return // in a popover of the view's (codexButton)
	}
	a.popover(&a.askPopoverWin, boundTo(a, &a.ask.open), func() mygo.Rectangle {
		if a.nativeBar {
			r, _ := a.win.ToolbarItemBounds("codex")
			return r
		}
		b := a.ask.button.Bounds()
		return mygo.Rectangle{X: int(b.X), Y: int(b.Y), Width: int(b.W), Height: int(b.H)}
	}, askWidth+2*popoverPadding, a.askPanel)
}

// askPanel is the popover's content, as Xcode's: the request, which
// Return sends and Shift-Return breaks, and under it the templates, what
// it is of, and Send, which starts the conversation and shows it.
func (a *app) askPanel() {
	s := &a.ask
	ui.Column().Style(style.Width(askWidth), style.Gap(sp(2)), style.Padding(sp(1))).Children(func() {
		a.requestField(s, &s.text, a.sendAsk).Placeholder("New conversation with Codex").
			Style(style.Width(style.Fill), style.MinHeight(64), style.MaxHeight(200), style.FontSize(fontSize+2)).Label("Request").AutoFocus()
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(sp(2))).Children(func() {
			a.templatesButton(s, &s.text)
			ui.Text(on(a, func() string { return scopeDetail(s, a) })).Style(style.FontSize(smallSize), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
			sendButton("Send", on(a, func() bool { return a.canStart(s, s.text) }), a.do(a.sendAsk))
		})
	})
}

// scopeDetail is what a request starting a conversation is of, after its
// template.
func scopeDetail(s *askState, a *app) string {
	_, scope := a.askScope(s)
	if tp := templateOf(s); tp != nil {
		return tp.name + " · " + scope
	}
	return scope
}

package app

import (
	"cmp"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"peek/internal/review"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// conversation is one with Codex about the repository's changes, as
// Xcode's coding assistant keeps them: the requests and what Codex
// answered, Codex keeping the conversation itself, by session, for the
// requests that follow up.
type conversation struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Created time.Time `json:"created"`
	Scope   string    `json:"scope"`
	Session string    `json:"session,omitempty"`
	Turns   []*turn   `json:"turns"`
}

// turn is a request of a conversation and Codex's answer to it: in
// Markdown, a review, or the error that came instead, none while Codex
// works on it.
type turn struct {
	Request string         `json:"request"`
	Answer  string         `json:"answer,omitempty"`
	Review  *review.Result `json:"review,omitempty"`
	Err     string         `json:"error,omitempty"`
	// partial is the answer as it streams, until it is done.
	partial string
}

func (t *turn) done() bool { return t.Answer != "" || t.Review != nil || t.Err != "" }

// written is the answer as far as Codex wrote it.
func (t *turn) written() string { return cmp.Or(t.Answer, t.partial) }

// The sidebar's navigators, as Xcode's: the files, and the conversations
// with Codex.
const (
	navFiles = iota
	navConversations
)

// newConversation starts a conversation of the request about the scope,
// titled title, and shows it: the new one shown where it is not started
// yet, else another, first in the list.
func (a *app) newConversation(title, scope, request string) *conversation {
	conv := a.shownConversation()
	if conv == nil || len(conv.Turns) > 0 {
		conv = &conversation{ID: newConversationID()}
		a.conversations = append([]*conversation{conv}, a.conversations...)
	}
	conv.Title, conv.Created, conv.Scope, conv.Turns = title, time.Now(), scope, []*turn{{Request: request}}
	a.showConversation(conv)
	a.saveConversations()
	return conv
}

// newConversationID is the ID of a conversation made now.
func newConversationID() string { return fmt.Sprintf("%d", time.Now().UnixNano()) }

// conversationTitle is the title of a conversation of the request: its
// first line, cut short.
func conversationTitle(request string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(request), "\n")
	if r := []rune(line); len(r) > 60 {
		line = string(r[:60]) + "…"
	}
	return line
}

// showConversation shows the conversation in place of the diffs, chosen
// in the sidebar's list of conversations.
func (a *app) showConversation(conv *conversation) {
	for i, c := range a.conversations {
		if c == conv {
			a.convRow = i
		}
	}
	a.navigator = navConversations
}

// shownConversation is the conversation shown in place of the diffs, nil
// for none.
func (a *app) shownConversation() *conversation {
	if a.navigator != navConversations || a.convRow < 0 || a.convRow >= len(a.conversations) {
		return nil
	}
	return a.conversations[a.convRow]
}

// running reports whether Codex works on the conversation.
func (a *app) running(conv *conversation) bool {
	return a.answer.running && a.answer.conv == conv || a.review.running && a.review.conv == conv
}

// deleteConversation forgets the conversation, stopping Codex's work on
// it.
func (a *app) deleteConversation(conv *conversation) {
	if a.answer.conv == conv {
		a.answer.stop()
	}
	if a.review.conv == conv {
		a.review.stop()
	}
	for i, c := range a.conversations {
		if c == conv {
			a.conversations = append(a.conversations[:i], a.conversations[i+1:]...)
			if a.convRow >= len(a.conversations) {
				a.convRow = len(a.conversations) - 1
			}
			break
		}
	}
	a.saveConversations()
}

// conversationsFile is the file keeping the repository's conversations,
// in the app's folder, by repository: "" in tests, which keep none.
func conversationsFile(dir, repo string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "conversations", fmt.Sprintf("%x.json", sha1.Sum([]byte(repo))))
}

// loadConversations reads the repository's conversations, a request Codex
// worked on as the app quit stopped.
func (a *app) loadConversations() {
	if a.convFile == "" {
		return
	}
	data, err := os.ReadFile(a.convFile)
	if err != nil {
		return
	}
	var convs []*conversation
	if json.Unmarshal(data, &convs) != nil {
		return
	}
	for _, conv := range convs {
		for _, t := range conv.Turns {
			if !t.done() {
				t.Err = "Stopped"
			}
		}
	}
	a.conversations = convs
}

// saveConversations keeps the repository's conversations for the next
// launches.
func (a *app) saveConversations() {
	if a.convFile == "" {
		return
	}
	var started []*conversation // not those not started yet
	for _, conv := range a.conversations {
		if len(conv.Turns) > 0 {
			started = append(started, conv)
		}
	}
	data, err := json.MarshalIndent(started, "", "\t")
	if err != nil {
		return
	}
	os.MkdirAll(filepath.Dir(a.convFile), 0o755)
	os.WriteFile(a.convFile, data, 0o600)
}

// chooseNavigator shows the navigator in the sidebar, or hides the
// sidebar where it shows it already, as Xcode's navigators do.
func (a *app) chooseNavigator(n int) {
	if n == a.navigator && a.showTree {
		a.toggle(&a.showTree, &a.collapsedTree)
		return
	}
	a.showNavigator(n)
	if !a.showTree {
		a.toggle(&a.showTree, &a.collapsedTree)
	}
}

// showNavigator shows the navigator in the sidebar: the conversations
// with the newest chosen where none is, to show in place of the diffs.
func (a *app) showNavigator(n int) {
	a.navigator = n
	if n == navConversations && a.convRow < 0 && len(a.conversations) > 0 {
		a.convRow = 0
	}
}

// navigatorBar is the row of the sidebar's navigators where AppKit's
// toolbar does not show them (chooseNavigator): the files and the
// conversations with Codex, as Xcode's navigator bar, a capsule of
// symbols, the one shown raised.
func (a *app) navigatorBar() {
	if a.nativeBar {
		return
	}
	ui.Row().Style(s.NoShrink(true), s.Width(s.Fill), s.Padding(sp(1), sp(2))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceAround), s.Padding(2), s.Radius(999), s.Background(s.Palette.Text.Alpha(0.06))).Children(func() {
			for _, nav := range []struct {
				n     int
				label string
				icon  glyph
			}{{navFiles, "File Navigator", folderIcon}, {navConversations, "Conversation Navigator", commentIcon}} {
				shown := on(a, func() bool { return a.navigator == nav.n })
				b := ui.ButtonBase().Style(s.Grow(1), s.Height(24), s.Radius(999), s.Align(s.Center), s.Justify(s.Center), s.Dynamic(func() s.Attr {
					if shown() {
						return s.Of(s.Background(s.Palette.Text.Alpha(0.1)), s.TextColor(s.Palette.Text))
					}
					return s.TextColor(s.Palette.TextMuted)
				})).Label(nav.label).Tooltip(nav.label).Selected(shown)
				b.Children(func() { nav.icon.show(15) })
				b.OnClick(a.do(func() { a.showNavigator(nav.n) }))
			}
		})
	})
}

// capsuleButton is a button as Xcode's navigators head their lists with,
// New Conversation's: a capsule of the control's fill.
func capsuleButton(label string) ui.Element {
	b := ui.ButtonBase().Style(s.NoShrink(true), s.Height(26), s.Padding(0, sp(3)), s.Radius(999), s.Align(s.Center), s.Background(s.Palette.Text.Alpha(0.08))).Label(label)
	b.Children(func() { ui.Text(label).Style(s.FontSize(fontSize), s.SingleLine(true)) })
	return b
}

// conversationsPane is the sidebar's list of conversations, newest first,
// under New Conversation, which shows a new one, empty, to write in.
func (a *app) conversationsPane() {
	ui.Row().Style(s.NoShrink(true), s.Width(s.Fill), s.Padding(sp(1), sp(3))).Children(func() {
		capsuleButton("New Conversation").OnClick(a.do(a.newDraft))
	})
	a.when(func() bool { return len(a.conversations) > 0 }, func() {
		chosen := bound(a, func() string {
			if a.convRow < 0 || a.convRow >= len(a.conversations) {
				return ""
			}
			return a.conversations[a.convRow].ID
		}, func(id string) {
			a.convRow = slices.IndexFunc(a.conversations, func(c *conversation) bool { return c.ID == id })
		})
		ui.SourceList(on(a, func() []*conversation { return slices.Clone(a.conversations) }), func(c *conversation) string { return c.ID },
			func(*conversation) []*conversation { return nil }, a.conversationItem).Select(chosen).
			RowHeight(40). // of two lines
			Label("Conversations").Style(s.Grow(1), s.Width(s.Fill))
	}, func() { emptyNote("No Conversations") })
}

// conversationItem describes the row of a conversation, as a source
// list's: its title, over when and what of, and Codex working on it.
func (a *app) conversationItem(conv *conversation) ui.SourceListItem {
	a.rev.Get()
	detail := shortDate(conv.Created, time.Now())
	if conv.Scope != "" {
		detail += " · " + conv.Scope
	}
	return ui.SourceListItem{Title: conv.Title, Subtitle: detail, Busy: a.running(conv), Menu: func(m *ui.Menu) {
		m.Item("Copy Conversation").Icon(menuIcon("doc.on.doc")).OnClick(func() {
			ui.Current().WriteClipboard(conv.text())
		})
		m.Separator()
		m.Item("Delete Conversation").Icon(menuIcon("trash")).OnClick(a.do(func() { a.deleteConversation(conv) }))
	}}
}

// text is the conversation as copied: its requests and answers.
func (conv *conversation) text() string {
	var parts []string
	for _, t := range conv.Turns {
		parts = append(parts, "> "+strings.ReplaceAll(t.Request, "\n", "\n> "), t.text(conv.Scope))
	}
	return strings.TrimSpace(strings.Join(parts, "\n\n"))
}

// text is what Codex answered, as copied.
func (t *turn) text(scope string) string {
	switch {
	case t.Review != nil:
		return reviewHeading(t.Review) + "\n" + scope + "\n\n" + t.Review.Text()
	case t.Err != "":
		return t.Err
	}
	return t.Answer
}

// reviewHeading is a review's verdict, as its turn and the notification
// say it.
func reviewHeading(r *review.Result) string {
	if r.Verdict == "failed" {
		return "Review not passed"
	}
	return "Review passed"
}

// transcriptWidth is the widest the transcript reads, centered in the
// room, as Xcode's conversations.
const transcriptWidth = 720

// conversationPane is the conversation in place of the diffs, as Xcode
// shows one in its editor: the requests and Codex's answers in a column
// to read, and under them, floating, the field to follow up with. It
// shows its end, and keeps it in view as the answer grows until the user
// scrolls up to read, and again once they scroll back or ask more.
func (a *app) conversationPane(conv *conversation) {
	scope := on(a, func() string { return conv.Scope })
	scroll := ui.NewScrollState()
	ui.Watch(on(a, func() int { return len(conv.Turns) }), func(n, was int) {
		if was > 0 && n > was {
			scroll.ScrollTo(0, math.MaxFloat32, ui.Smooth)
		}
	})
	jumpBar(on(a, func() string { return conv.Title }), noPage, func() { mutedDetail(scope) }, func() {
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).FollowEnd().TrackScroll(scroll).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(sp(6), sp(6), sp(4), sp(6))).Children(func() {
				ui.Column().Style(s.Grow(1), s.MaxWidth(transcriptWidth), s.Gap(sp(6))).Children(func() {
					ui.For(on(a, func() []*turn { return slices.Clone(conv.Turns) }), func(tn *turn) *turn { return tn }, func(tn *turn) {
						ui.Column().Style(s.Width(s.Fill), s.Gap(sp(3))).Children(func() { a.turnView(conv, tn) })
					})
				})
			})
		})
		a.composer(conv)
	})
}

// turnView is a request, in a bubble at the end as the user's, and
// Codex's answer under it, plain on the page, or its stage as it works.
func (a *app) turnView(conv *conversation, tn *turn) {
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.PaddingStart(sp(16))).Children(func() {
		ui.Box().Style(s.Shrink(1), s.MinWidth(0), s.Padding(sp(2), sp(3.5)), s.Radius(18), s.Background(s.Palette.Text.Alpha(0.08))).Children(func() {
			ui.Text(tn.Request).Selectable()
		})
	})
	// One view of the answer, as it streams and once it is done, for its
	// last words to come in as the others did.
	ui.Show(on(a, func() bool { return tn.written() != "" }), func() { a.answerView(tn) })
	a.when(tn.done, func() { a.answered(conv, tn) }, func() {
		// What Codex does now, under what it wrote so far.
		ui.Row().Style(s.Gap(sp(2)), s.Align(s.Center)).Children(func() {
			ui.Spinner().Style(s.Width(12), s.Height(12))
			ui.Text(on(a, func() string {
				phase := a.answer.phase
				if a.review.conv == conv {
					phase = a.review.phase
				}
				return cmp.Or(phase, "Thinking…")
			})).Style(s.TextColor(s.Palette.TextMuted))
		})
	})
}

// answered is what follows an answer once it is done: the review it came
// as, what went wrong, and what it offers to do with it.
func (a *app) answered(conv *conversation, tn *turn) {
	if tn.Review != nil {
		reviewView(tn.Review)
	}
	// An error after what Codex wrote before it, if anything.
	if tn.Err != "" {
		ui.Row().Style(s.Gap(sp(2)), s.Align(s.Start)).Children(func() {
			warningIcon.show(16).Style(s.NoShrink(true), textColor(systemOrange))
			ui.Text(tn.Err).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0)).Selectable()
		})
	}
	// Under the answer, its actions, as symbols, muted until pointed at.
	ui.Row().Style(s.Gap(sp(1))).Children(func() {
		b := ui.ButtonBase().Style(s.Width(26), s.Height(26), s.Radius(radius), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted)).Label("Copy").Tooltip("Copy")
		flat(b, nil)
		b.Children(func() { copyIcon.show(15) })
		b.OnClick(func() {
			c := ui.Current()
			c.WriteClipboard(tn.text(conv.Scope))
			c.Toast("Copied")
		})
	})
}

// answerView is an answer of Codex's in its conversation, as its
// Markdown reads: code naming a file of the repository, as
// `internal/app/diffs.go:480`, links to it, at its line. While Codex
// writes it, its words come in at an even pace.
func (a *app) answerView(tn *turn) {
	if a.answerMarkdown == nil {
		a.answerMarkdown = &markdown.Options{Theme: &markdown.Theme{CodeFont: monoFamily}, WrapCode: true,
			CodeLink: a.codeLink, OnLink: func(url string) {
				a.hoverLink(url)
				a.changed()
			}}
	}
	markdown.Stream(on(a, tn.written), on(a, tn.done), a.answerMarkdown)
}

// codeLink is where code in an answer goes: a file of the repository it
// names, by its path from the repository's root or its own, with the line
// a colon may follow it with, as a file URL hoverLink opens. Code that
// names none stays text. It is asked as the answer builds, so it reads
// what it found before (codeLinks).
func (a *app) codeLink(code string) (string, bool) {
	code = strings.TrimSpace(code)
	if len(code) > 300 || !strings.ContainsAny(code, "./") || strings.ContainsAny(code, " \t\n\"'`()[]{}<>|*?$") {
		return "", false
	}
	key := a.repo + "\x00" + code
	dest, seen := a.codeLinks[key]
	if !seen {
		dest = fileLink(a.repo, code)
		if a.codeLinks == nil {
			a.codeLinks = map[string]string{}
		}
		a.codeLinks[key] = dest
	}
	return dest, dest != ""
}

// fileLink returns the file URL of the file of repo that code names, at
// its line, or "" where repo has no such file.
func fileLink(repo, code string) string {
	place := parsePlace(code)
	p := place.path
	if !filepath.IsAbs(p) {
		p = filepath.Join(repo, filepath.FromSlash(p))
	}
	if _, inside := repoPath(repo, p); !inside {
		return ""
	}
	if info, err := os.Stat(p); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	u := (&url.URL{Scheme: "file", Path: p}).String()
	if place.line > 0 {
		u += "#L" + strconv.Itoa(place.line)
	}
	return u
}

// reviewView is a review in its conversation: the verdict beside its
// symbol, the summary, and the findings, each a card.
func reviewView(r *review.Result) {
	glyph, tint := checkCircleIcon, systemGreen
	if r.Verdict == "failed" {
		glyph, tint = warningIcon, systemOrange
	}
	ui.Row().Style(s.Gap(sp(2)), s.Align(s.Center)).Children(func() {
		glyph.show(18).Style(textColor(tint))
		ui.Text(reviewHeading(r)).Style(s.FontWeight(600), s.FontSize(fontSize+1))
	})
	ui.Text(r.Summary).Selectable()
	for _, f := range r.Findings {
		ui.Column().Style(s.Width(s.Fill), s.Gap(sp(1)), s.Padding(sp(3)), s.Radius(10), s.Background(s.Palette.Text.Alpha(0.04)), s.BorderWidth(1), s.BorderColor(s.Palette.Text.Alpha(0.06))).Children(func() {
			ui.Text(findingTitle(f)).Style(s.FontWeight(600)).Selectable()
			ui.Textf("%s:%d", f.Path, f.Line).Style(s.Font(monoFamily), s.FontSize(smallSize), s.TextColor(s.Palette.TextMuted)).Selectable()
			ui.Text(f.Body).Selectable()
		})
	}
}

// composer is the field under a conversation, as Xcode's: a rounded box
// floating over the bottom of the transcript, the request over a row of
// the templates, where the conversation is new, what it is of, and the
// round button sending it, or stopping Codex where it works. Return
// sends and Shift-Return breaks the line.
func (a *app) composer(conv *conversation) {
	draft := on(a, func() bool { return len(conv.Turns) == 0 })
	send := func() { a.send(conv) }
	ui.Row().Style(s.NoShrink(true), s.Width(s.Fill), s.Justify(s.Center), s.Padding(0, sp(6), sp(4), sp(6))).Children(func() {
		box := ui.Column().Style(s.Grow(1), s.MaxWidth(transcriptWidth), s.Gap(sp(2)), s.Padding(sp(3), sp(3), sp(2.5), sp(4)), s.Radius(18), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 16, Spread: 0, Color: s.RGBA(0, 0, 0, 0.12)}))
		box.Children(func() {
			a.requestField(&a.compose, &a.reply, send).Placeholder(func() string {
				if draft() {
					return "New conversation with Codex"
				}
				return "Reply to Codex"
			}).Style(s.Width(s.Fill), s.MinHeight(22), s.MaxHeight(200)).Label("Message")
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(sp(2))).Children(func() {
				ui.Show(draft, func() { a.templatesButton(&a.compose, &a.reply) })
				ui.Text(on(a, func() string {
					if draft() {
						return scopeDetail(&a.compose, a)
					}
					return conv.Scope
				})).Style(s.FontSize(smallSize), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
				a.when(func() bool { return a.running(conv) }, func() {
					stopButton(a.do(func() {
						a.answer.stop()
						a.review.stop()
					}))
				}, func() {
					sendButton("Send Message", on(a, func() bool { return a.canSend(conv) }), a.do(send))
				})
			})
		})
	})
}

// stopButton is the round button stopping Codex, in place of Send while
// it works.
func stopButton(stop func()) {
	b := ui.ButtonBase().Style(s.NoShrink(true), s.Width(28), s.Height(28), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Text), s.TextColor(s.Palette.Background)).Label("Stop").Tooltip("Stop").
		OnClick(stop)
	b.Children(func() { stopIcon.show(12) })
}

// sendButton is the round button sending a request, the accent's while
// it can.
func sendButton(label string, can func() bool, send func()) {
	b := ui.ButtonBase().Style(s.NoShrink(true), s.Width(28), s.Height(28), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.Dynamic(func() s.Attr {
		if can() {
			return s.Of(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
		}
		return s.Of(s.Background(s.Palette.Text.Alpha(0.08)), s.TextColor(s.Palette.TextMuted))
	})).Label(label).Tooltip(label).Disabled(func() bool { return !can() }).OnClick(send)
	b.Children(func() { sendIcon.show(14) })
}

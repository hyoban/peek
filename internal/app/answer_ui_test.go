package app

import (
	"os"
	"path/filepath"
	"peek/internal/testutil"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// askCodex sends the template's request to Codex in a new conversation,
// as the user does.
func askCodex(t *testing.T, tt *ui.Tester, template string) {
	t.Helper()
	if err := tt.Click("Ask Codex"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Shortcuts"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(template); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

func TestAnswerUI(t *testing.T) {
	repo := testutil.Repo(t)
	testutil.FakeReviewCodex(t, `{"answer":"It **adds** the docs."}`)
	prompt := filepath.Join(t.TempDir(), "prompt")
	t.Setenv("PEEK_TEST_REVIEW_PROMPT", prompt)
	t.Setenv("PEEK_TEST_CODEX_THREAD", "thread-1")
	args := filepath.Join(t.TempDir(), "args")
	t.Setenv("PEEK_TEST_CODEX_ARGS", args)
	a, tt := testApp(t, repo, nil)
	askCodex(t, tt, "Explain")
	conv := a.shownConversation()
	if a.answer.running || a.reply != "" || conv == nil || conv.Title != "Explain" || conv.Scope != "Uncommitted changes" || conv.Session != "thread-1" {
		t.Fatalf("conversation %+v, texts %q", conv, tt.Texts())
	}
	if got, _ := os.ReadFile(prompt); !strings.HasPrefix(string(got), askTemplates[0].request+"\n") {
		t.Fatalf("prompt %q, want the template's request", got)
	}
	// It shows in place of the diffs, listed in the sidebar.
	if !tt.HasText("adds") || !tt.HasText(askTemplates[0].request) || !tt.HasText("Conversations") {
		t.Fatalf("the conversation does not show, texts %q", tt.Texts())
	}
	// A reply follows up in Codex's conversation.
	os.WriteFile(os.Getenv("PEEK_TEST_REVIEW_RESPONSE"), []byte(`{"answer":"Only docs."}`), 0o600)
	if err := tt.Click("Message"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Anything else?")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(conv.Turns) != 2 || conv.Turns[1].Answer != "Only docs." || !tt.HasText("Only docs.") || a.reply != "" {
		t.Fatalf("follow-up %+v, texts %q", conv.Turns, tt.Texts())
	}
	runs, _ := os.ReadFile(args)
	// Two app servers, the second resuming Codex's conversation.
	if lines := strings.Split(strings.TrimSpace(string(runs)), "\n"); len(lines) != 3 || lines[1] != "app-server" || lines[2] != "app-server resume thread-1" {
		t.Fatalf("codex ran with %q", lines)
	}
	if got, _ := os.ReadFile(prompt); !strings.HasPrefix(string(got), "Anything else?\n") || strings.Contains(string(got), "Scope:") {
		t.Fatalf("follow-up prompt %q", got)
	}
	// The files show again in their navigator.
	if err := tt.Click("Navigator: Files"); err != nil {
		t.Fatal(err)
	}
	if a.shownConversation() != nil || tt.HasText("Only docs.") {
		t.Fatalf("the conversation still shows, texts %q", tt.Texts())
	}
}

// A request of the user's own goes as it is, Return sending it, titled
// after it.
func TestAskOwnRequest(t *testing.T) {
	repo := testutil.Repo(t)
	testutil.FakeReviewCodex(t, `{"answer":"Two files."}`)
	prompt := filepath.Join(t.TempDir(), "prompt")
	t.Setenv("PEEK_TEST_REVIEW_PROMPT", prompt)
	a, tt := testApp(t, repo, nil)
	if err := tt.Click("Ask Codex"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("Request"); !ok || !tt.Focused("Request") {
		t.Fatalf("no request to write, texts %q", tt.Texts())
	}
	tt.Type("Which files change?")
	tt.Key(ui.Shift, ui.KeyEnter) // breaks the line
	tt.Type("Briefly.")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	conv := a.shownConversation()
	if conv == nil || conv.Title != "Which files change?" || conv.Turns[0].Answer != "Two files." || a.ask.open || a.ask.text != "" {
		t.Fatalf("conversation %+v, popover %+v", conv, a.ask)
	}
	if got, _ := os.ReadFile(prompt); !strings.HasPrefix(string(got), "Which files change?\nBriefly.\n") {
		t.Fatalf("prompt %q, want the user's request", got)
	}
}

// Conversations are kept for the next launch, a request under way as the
// app quit stopped.
func TestConversationsKept(t *testing.T) {
	file := filepath.Join(t.TempDir(), "conversations.json")
	a := newApp("/tmp/repo")
	a.convFile = file
	conv := a.newConversation("Explain", "Uncommitted changes", "Explain it.")
	conv.Session = "thread-1"
	conv.Turns = append(conv.Turns, &turn{Request: "More?"})
	conv.Turns[0].Answer = "It does."
	a.saveConversations()
	b := newApp("/tmp/repo")
	b.convFile = file
	b.loadConversations()
	if len(b.conversations) != 1 || b.conversations[0].Session != "thread-1" || b.conversations[0].Turns[0].Answer != "It does." ||
		b.conversations[0].Turns[1].Err != "Stopped" {
		t.Fatalf("kept %+v", b.conversations)
	}
	b.deleteConversation(b.conversations[0])
	c := newApp("/tmp/repo")
	c.convFile = file
	c.loadConversations()
	if len(c.conversations) != 0 {
		t.Fatalf("deleted conversation kept: %+v", c.conversations)
	}
}

// New Conversation shows an empty one, the same until it starts, which is
// not kept.
func TestNewConversation(t *testing.T) {
	file := filepath.Join(t.TempDir(), "conversations.json")
	a := newApp("/tmp/repo")
	a.convFile = file
	a.newDraft()
	draft := a.shownConversation()
	a.newDraft()
	if draft == nil || a.shownConversation() != draft || len(a.conversations) != 1 || !a.compose.focus {
		t.Fatalf("conversations %+v", a.conversations)
	}
	a.saveConversations()
	b := newApp("/tmp/repo")
	b.convFile = file
	b.loadConversations()
	if len(b.conversations) != 0 {
		t.Fatalf("an empty conversation was kept: %+v", b.conversations)
	}
	// Started, it is the one New Conversation showed.
	if conv := a.newConversation("Explain", "Uncommitted changes", "Explain it."); conv != draft || len(a.conversations) != 1 {
		t.Fatalf("started %+v, conversations %+v", conv, a.conversations)
	}
}

// The sidebar's New Conversation shows a new one to write in, its
// templates in its own field.
func TestStartInConversation(t *testing.T) {
	repo := testutil.Repo(t)
	testutil.FakeReviewCodex(t, `{"answer":"A summary."}`)
	a, tt := testApp(t, repo, nil)
	if err := tt.Click("Navigator: Conversations"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("New Conversation"); err != nil {
		t.Fatal(err)
	}
	draft := a.shownConversation()
	if draft == nil || len(draft.Turns) != 0 || a.ask.open || !tt.Focused("Message") {
		t.Fatalf("no new conversation to write in: %+v, texts %q", draft, tt.Texts())
	}
	if err := tt.Click("Shortcuts"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Summarize"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Send Message"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.shownConversation() != draft || draft.Title != "Summarize" || draft.Turns[0].Answer != "A summary." || a.reply != "" {
		t.Fatalf("conversation %+v", draft)
	}
}

// Delete Conversation, in a conversation's context menu, forgets it, the
// list drawn again without it.
func TestDeleteConversationUI(t *testing.T) {
	repo := testutil.Repo(t)
	a, tt := testApp(t, repo, nil)
	for _, title := range []string{"Second", "First"} {
		a.conversations = append(a.conversations, &conversation{ID: title, Title: title, Turns: []*turn{{Request: title, Answer: "Done."}}})
	}
	if err := tt.Click("Navigator: Conversations"); err != nil {
		t.Fatal(err)
	}
	if err := tt.RightClick("Second"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Delete Conversation"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.conversations) != 1 || a.conversations[0].Title != "First" || tt.HasText("Second") {
		t.Fatalf("conversations %+v, texts %q", a.conversations, tt.Texts())
	}
}

// An answer streaming in keeps the transcript's end in view, unless the
// user scrolled up to read, until they scroll back or ask more.
func TestAnswerStreams(t *testing.T) {
	a, tt := testApp(t, testutil.Repo(t), nil)
	conv := a.newConversation("Explain", "Uncommitted changes", "What changed?")
	a.answer.running, a.answer.conv = true, conv
	settled := func() {
		a.changed()
		for range 80 { // the words coming in, and the scroll to them
			tt.Frame()
		}
	}
	// at is where the request shows, over the answer.
	at := func() float64 {
		t.Helper()
		for _, n := range tt.Access().Nodes {
			if n.Label == "What changed?" || n.Value == "What changed?" {
				return n.Bounds.Y
			}
		}
		t.Fatal("the request does not show")
		return 0
	}
	scroll := func(by float32) {
		for range 10 {
			tt.Scroll(ui.Point{X: 700, Y: 400}, 0, by)
			tt.Frame()
		}
	}
	more := strings.Repeat("A paragraph of the answer.\n\n", 40)

	tn := conv.Turns[0]
	tn.partial = more
	settled()
	first := at()
	tn.partial += more
	settled()
	if at() >= first-100 {
		t.Errorf("the request at %v after more of the answer, and %v before: the end is not followed", at(), first)
	}

	scroll(-400)
	read := at()
	tn.partial += more
	settled()
	if got := at(); got != read {
		t.Errorf("scrolled up to read, the request moved from %v to %v as more came", read, got)
	}

	scroll(1000)
	end := at()
	tn.partial += more
	settled()
	if at() >= end-100 {
		t.Errorf("the request at %v after more, and %v before: scrolled back, the end is not followed", at(), end)
	}

	// Syntax half written shows as what it becomes, and the answer stays
	// as it is done.
	tn.partial += "It is **almost"
	settled()
	if !tt.HasText("almost") || tt.HasText("**") {
		t.Error("half-written bold shows its asterisks")
	}
	tn.Answer, tn.partial, a.answer.running = tn.partial+" done**.", "", false
	a.changed()
	tt.Frame()
	if !tt.HasText("almost") {
		t.Error("the answer went as it was done")
	}
	settled()
	if !tt.HasText("almost done") {
		t.Error("the answer's last words do not show")
	}

	// Asking more shows the end again.
	scroll(-400)
	read = at()
	conv.Turns = append(conv.Turns, &turn{Request: "And then?"})
	a.answer.running, a.answer.turn = true, 1
	settled()
	if at() >= read-100 || !tt.HasText("And then?") {
		t.Errorf("the request at %v after asking more, and %v before: the end does not show", at(), read)
	}
}

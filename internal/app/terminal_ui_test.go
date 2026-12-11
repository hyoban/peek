package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"peek/internal/testutil"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestParsePlace(t *testing.T) {
	for link, want := range map[string]terminalPlace{
		"main.go":                 {path: "main.go"},
		"src/app.go:12":           {path: "src/app.go", line: 12},
		"src/app.go:12:3":         {path: "src/app.go", line: 12, col: 3},
		"src/app.go:12:3:":        {path: "src/app.go", line: 12, col: 3},
		"/abs/a b.txt:7":          {path: "/abs/a b.txt", line: 7},
		"internal/app/app.go:abc": {path: "internal/app/app.go:abc"},
	} {
		if got := parsePlace(link); got != want {
			t.Errorf("parsePlace(%q) = %+v, want %+v", link, got, want)
		}
	}
}

// The terminal runs the user's shell in the repository, under the text,
// once it shows.
func TestTerminalShell(t *testing.T) {
	repo := testutil.Repo(t)
	a, tt := testApp(t, repo, nil)
	defer a.closeTerminal()
	settle(tt)
	if a.terminal.term != nil {
		t.Fatal("terminal started before it shows")
	}
	// The toolbar's button shows it, as ⌘J does.
	if err := tt.Click("Show Terminal"); err != nil {
		t.Fatal(err)
	}
	settle(tt) // as it slides in
	term := a.terminal.term
	if term == nil {
		t.Fatalf("terminal not started: %s", a.terminal.err)
	}
	tt.Type("pwd; echo peek-$((40+2))")
	tt.Key(0, ui.KeyEnter)
	for deadline := time.Now().Add(10 * time.Second); !strings.Contains(term.Text(), "peek-42"); {
		if time.Now().After(deadline) {
			t.Fatalf("no output, terminal shows %q", term.Text())
		}
		time.Sleep(20 * time.Millisecond)
		tt.Frame()
	}
	real, _ := filepath.EvalSymlinks(repo)
	if text := term.Text(); !strings.Contains(text, repo) && !strings.Contains(text, real) {
		t.Errorf("shell not in the repository %s, terminal shows %q", repo, text)
	}
	if err := tt.Click("Hide Terminal"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.terminal.term != term {
		t.Error("hiding the terminal ended its shell")
	}
}

// A file the terminal printed opens in the work tree's files, at its line.
func TestTerminalLinkOpensFile(t *testing.T) {
	repo := testutil.Repo(t)
	a, tt := testApp(t, repo, nil)
	settle(tt)
	if !a.openTerminalLink(nil, filepath.Join(repo, "main.go")+":3:6") {
		t.Fatal("link to main.go not opened")
	}
	a.changed()
	settle(tt)
	if a.mode != modeFiles || a.openFile != "main.go" || a.code == nil {
		t.Fatalf("mode %d, open file %q, code %v; want main.go in the files", a.mode, a.openFile, a.code != nil)
	}
	if pos := a.code.CursorPos(); pos.Line != 2 || pos.Col != 5 {
		t.Errorf("caret at %+v, want line 2, column 5", pos)
	}
	if a.openTerminalLink(nil, filepath.Join(repo, "missing.go")) {
		t.Error("a missing file opened")
	}
}

// Find looks through the terminal while it has the focus, the newest match
// first, and through the text otherwise.
func TestTerminalFind(t *testing.T) {
	a, tt := testApp(t, testutil.Repo(t), nil)
	defer a.closeTerminal()
	settle(tt)
	if err := tt.Click("Show Terminal"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.terminal.finding() {
		t.Fatal("the terminal shows without the focus")
	}
	a.terminal.term.Feed([]byte(strings.Repeat("a needle\r\nhay\r\n", 60)))
	status := func(selected, total int) {
		t.Helper()
		settle(tt)
		if st := a.terminal.find.status.Peek(); st.Selected != selected || st.Total != total {
			t.Errorf("found %+v, want %d of %d", st, selected, total)
		}
	}
	a.find(editor.Find)
	a.changed()
	settle(tt)
	if !tt.HasText("Done") || !a.terminal.finding() {
		t.Fatalf("no find bar with the focus, texts %q", tt.Texts())
	}
	tt.Type("needle")
	status(1, 60)
	if !tt.HasText("1 of 60") {
		t.Errorf("texts %q, want 1 of 60", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	status(2, 60)
	tt.Key(ui.Shift, ui.KeyEnter)
	status(1, 60)
	if err := tt.Click("Next Match"); err != nil {
		t.Fatal(err)
	}
	status(2, 60)
	if a.find(editor.Find); !a.terminal.find.open {
		t.Error("Find closed the bar")
	}
	a.changed()
	settle(tt)
	// The field's text is chosen, to type over.
	tt.Type("absent")
	status(0, 0)
	if !tt.HasText("No matches") {
		t.Errorf("texts %q, want No matches", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.terminal.find.open || tt.HasText("No matches") || a.terminal.term.SearchStatus().Text != "" {
		t.Error("Escape did not end finding")
	}
	if !a.terminal.finding() {
		t.Error("Escape did not give the terminal the focus back")
	}
	// Hidden, it leaves Find to the text.
	a.do(a.toggleTerminal)()
	settle(tt)
	if a.terminal.finding() {
		t.Error("Find looks through a hidden terminal")
	}
}

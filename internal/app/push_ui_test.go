package app

import (
	"os"
	"path/filepath"
	"peek/internal/testutil"
	"testing"
	"time"
)

func TestPushUI(t *testing.T) {
	repo, _ := testutil.RemoteRepo(t)
	testutil.FakeCodex(t)
	a, tt := testApp(t, repo, nil)
	if err := tt.Click("Ship"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.push.running || !tt.HasText("Shipped") {
		t.Fatalf("push state %+v; texts %q", a.push, tt.Texts())
	}
	if a.commits[0].Summary != "No changes" || a.commits[1].Subject != "Update the files" {
		t.Fatalf("stale history: %+v", a.commits)
	}
	tt.Advance(2 * time.Second)
	if !tt.HasText("Shipped") {
		t.Fatal("success label disappeared too soon")
	}
	tt.Advance(time.Second)
	if !tt.HasText("Ship") || tt.HasText("Shipped") {
		t.Fatal("success label did not expire", tt.Texts())
	}
	if a.canPush {
		t.Fatal("Ship still enabled after syncing")
	}
	_ = tt.Click("Ship")
	a.startPush()
	a.changed()
	tt.Frame()
	if a.push.status != "" {
		t.Fatal("Ship ran with nothing to push")
	}
	cancelled := false
	a.push = pushState{running: true, status: "Generating commit message with Codex…", cancel: func() { cancelled = true }}
	a.changed()
	tt.Frame()
	if !tt.HasText("Shipping…") || tt.HasText("Generating…") {
		t.Fatal("no activity", tt.Texts())
	}
	if err := tt.Click("Stop Shipping"); err != nil {
		t.Fatal(err)
	}
	if !cancelled {
		t.Fatal("not cancelled")
	}
	if err := os.WriteFile(filepath.Join(repo, "retry.txt"), []byte("retry\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	tt.Frame()
	if !a.canPush {
		t.Fatal("Ship did not enable for new changes")
	}
	a.push = pushState{}
	a.showAlert("Couldn’t Ship", "Test failure")
	a.changed()
	tt.Frame()
	if !tt.HasText("Couldn’t Ship") || !tt.HasText("Test failure") {
		t.Fatal("no alert", tt.Texts())
	}
	if err := tt.Click("OK"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.alert.open {
		t.Fatal("alert stayed open")
	}
	if err := tt.Click("Ship"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Shipped") {
		t.Fatal("retry did not finish", tt.Texts())
	}
}

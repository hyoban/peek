package app

import (
	"context"
	"peek/internal/codex"
	"peek/internal/git"
	"time"

	"github.com/egoist/mygo/ui"
)

type pushState struct {
	running bool
	status  string
	cancel  context.CancelFunc
}

func (a *app) pushButton() { a.drawTool(a.pushTool) }

// shippedFor is how long the button tells that the push went through.
const shippedFor = 3 * time.Second

// followShipped returns the button to Ship a while after a push.
func (a *app) followShipped() {
	c := ui.Current()
	ui.Watch(on(a, func() string {
		if a.push.running {
			return ""
		}
		return a.push.status
	}), func(shipped, _ string) {
		if shipped == "" {
			return
		}
		ui.OnCleanup(c.After(shippedFor, a.do(func() {
			if !a.push.running {
				a.push.status = ""
			}
		})))
	})
}

// pushTool is the Ship button as the push's state has it: Shipping… for
// as long as it runs, its stage in the tooltip, for the button to keep
// its width as the stages, most of them a moment's, pass.
func (a *app) pushTool() toolButton {
	if a.push.running {
		return toolButton{label: "Shipping…", tooltip: a.push.status, busy: true, stop: "Stop Shipping", cancel: func() { a.push.cancel() }}
	}
	label, tooltip := "Ship", "Commit all changes with Codex and push"
	if a.push.status != "" {
		label, tooltip = "Shipped", a.push.status
	}
	checkingOut := a.switcher.running != ""
	disabled := a.review.running || checkingOut || a.pull.running || !a.canPush
	switch {
	case checkingOut:
		tooltip = "Checking out " + a.switcher.running + "…"
	case a.pull.running:
		tooltip = "Pulling " + a.upstream + "…"
	case disabled && a.push.status == "":
		tooltip = "Nothing to ship"
	}
	return toolButton{label: label, tooltip: tooltip, disabled: disabled, click: a.startPush}
}

func (a *app) startPush() {
	if a.push.running || a.review.running || a.switcher.running != "" || a.pull.running || !a.canPush {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	a.push = pushState{running: true, status: "Preparing to ship…", cancel: cancel}
	repo, inline, model := a.repo, a.inline, a.prefs().CommitModel
	progress := func(status string) {
		if !inline {
			a.update(func() { a.push.status = status })
		}
	}
	a.background(func() func() {
		defer cancel()
		message := func(ctx context.Context, repo string, s git.Snapshot) (string, error) {
			return codex.CommitMessage(ctx, repo, s, model)
		}
		status, err := git.Push(ctx, repo, message, progress)
		stopped := ctx.Err() == context.Canceled // before the deferred cancel
		return func() {
			a.push.running, a.push.cancel = false, nil
			switch {
			case stopped:
				a.push.status = "" // stopped, as asked
			case err != nil:
				a.push.status = ""
				a.showAlert("Couldn’t Ship", err.Error())
				a.notify("Couldn’t Ship", err.Error(), nil)
			default:
				a.push.status, a.canPush = status, false
				a.notify("Shipped", status, nil)
			}
			a.refresh()
		}
	})
}

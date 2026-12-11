package app

import (
	"context"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// codexTask is Codex's work for a button of the toolbar, Review's or
// Explain's: whether it is under way, what stops it, its stage as Codex's
// events tell it, and since when.
type codexTask struct {
	running       bool
	cancel        context.CancelFunc
	phase, detail string
	started       time.Time
}

func (k *codexTask) stop() {
	if k.cancel != nil {
		k.cancel()
	}
}

// finish marks the task done, as its result comes.
func (k *codexTask) finish() { k.running, k.cancel = false, nil }

// activity is the button of the toolbar of the task under way: its stage
// and how long it has taken so far (followSeconds),
// else text and tooltip, and stop, which stops it.
func (k *codexTask) activity(now time.Time, text, tooltip, stop string) toolButton {
	b := toolButton{label: text, tooltip: tooltip, busy: true, stop: stop, cancel: k.stop}
	if k.phase != "" {
		if k.started.IsZero() {
			k.started = now
		}
		b.label, b.tooltip = k.phase, k.detail
		b.elapsed = now.Sub(k.started).Truncate(time.Second).String()
	}
	return b
}

// followSeconds shows the time Codex's work has taken anew each second
// while it works.
func (a *app) followSeconds() {
	c := ui.Current()
	ui.Watch(on(a, a.codexRunning), func(running, _ bool) {
		if !running {
			return
		}
		var cancel func()
		var tick func()
		tick = func() {
			cancel = c.After(time.Second, func() {
				a.changed()
				tick()
			})
		}
		tick()
		ui.OnCleanup(func() { cancel() })
	})
}

// keepRunning keeps macOS from napping the app while Codex works for it,
// out of sight or not, until the returned function is called: App Nap
// would slow its output's reading within a minute of the window being
// covered, while the Mac still sleeps when idle. Loads run inline, as in
// tests, leave the system alone.
func (a *app) keepRunning(reason string) (release func()) {
	if a.inline {
		return func() {}
	}
	return mygo.Power.KeepRunning(reason)
}

// codexProgress reports the task's stages from off the UI thread, while
// it runs and current tells that it is still the one they are of.
func (a *app) codexProgress(ctx context.Context, k *codexTask, current func() bool) func(phase, detail string) {
	inline := a.inline
	return func(phase, detail string) {
		if inline {
			return
		}
		a.update(func() {
			if ctx.Err() == nil && k.running && current() {
				k.phase, k.detail = phase, detail
			}
		})
	}
}

// codexDelta adds the answer's text as it streams to the turn, from off
// the UI thread, while the task runs and current tells that it is still
// the one it is of.
func (a *app) codexDelta(ctx context.Context, k *codexTask, current func() bool, tn *turn) func(string) {
	inline := a.inline
	return func(delta string) {
		if inline {
			return
		}
		a.update(func() {
			if ctx.Err() == nil && k.running && current() {
				tn.partial += delta
			}
		})
	}
}

// changing reports whether the repository is being changed: shipped,
// pulled or checked out, which Codex waits for, to read it as it is.
func (a *app) changing() bool {
	return a.push.running || a.pull.running || a.switcher.running != ""
}

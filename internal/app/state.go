package app

import "github.com/egoist/mygo/ui"

// The state the window shows is kept in plain fields, which the UI thread
// alone changes: what changes them calls changed once done, and the parts
// of the view that read them through on, part, when and bound follow.

// changed shows the state as it is now, after it changed: it loads what
// the choices ask for, and has the view follow. That of a project the
// window does not show may be the project's shown, as the sidebar lists
// those of its group too.
func (a *app) changed() {
	if p := a.projects; p != nil && p.cur != nil && p.cur != a && p.cur.shown {
		p.cur.changed()
		return
	}
	if a.syncing {
		a.syncAgain = true
		return
	}
	a.syncing = true
	// What loading changes may ask for more, as a commit's changes do for
	// the first file's diff.
	for range 16 {
		a.syncAgain = false
		if a.shown {
			a.sync()
		}
		if !a.syncAgain {
			break
		}
	}
	a.syncing = false
	a.rev.Set(a.rev.Peek() + 1)
	if p := a.projects; p != nil {
		p.showNext()
	}
}

// do returns a handler that runs fn, then shows what it changed.
func (a *app) do(fn func()) func() {
	if fn == nil {
		return func() {}
	}
	return func() {
		fn()
		a.changed()
	}
}

// update runs fn on the UI thread, from any other, then shows what it
// changed.
func (a *app) update(fn func()) { a.win.Update(a.do(fn)) }

// on returns fn as a binding that follows the state.
func on[T any](a *app, fn func() T) func() T {
	return func() T {
		a.rev.Get()
		return fn()
	}
}

// each runs fn now and after each change of the state.
func (a *app) each(fn func()) {
	ui.Watch(a.rev.Get, func(_, _ int) { fn() })
}

// part builds a part of the view with build, and builds it anew when key,
// which tells what of the state decides what it shows, changes.
func part[K comparable](a *app, key func() K, build func(K)) {
	ui.DynamicOn(on(a, key), build)
}

// when shows a part of the view while the state says so, and otherwise
// the other, if given.
func (a *app) when(cond func() bool, then func(), otherwise ...func()) {
	ui.Show(on(a, cond), then, otherwise...)
}

// bound returns a signal for a control over a field of the state: it
// follows get, and what the user sets it to goes to set.
func bound[T comparable](a *app, get func() T, set func(T)) *ui.Signal[T] {
	return following(on(a, get), func(v T) {
		set(v)
		a.changed()
	})
}

// following returns a signal for a control, which follows get, what the
// user sets it to going to set.
func following[T comparable](get func() T, set func(T)) *ui.Signal[T] {
	sig := ui.NewSignal(get())
	ui.Watch(get, func(v, _ T) { sig.Set(v) })
	ui.Watch(sig.Get, func(v, _ T) {
		if v != get() {
			set(v)
		}
	})
	return sig
}

// boundTo is bound for a field set as it is.
func boundTo[T comparable](a *app, field *T) *ui.Signal[T] {
	return bound(a, func() T { return *field }, func(v T) { *field = v })
}

// sp is n steps of room, 4 DIPs each, as the theme's Space.
func sp(n float32) float32 { return 4 * n }

// radius rounds the corners of buttons, as the theme's Radius.
const radius = 6

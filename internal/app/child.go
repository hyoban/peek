package app

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// child is a popover of AppKit's, a window of its own over the project's,
// which shows while what it was opened for is open. It shows the same
// state as the window, and follows it as the window does.
type child struct {
	win *mygo.Window
	// height is its content's as last laid out, for it to open at.
	height int
}

// native reports whether the project's popovers and sheets are AppKit's,
// in windows of their own: not in tests, which have no windows and see
// them in the window's view.
func (a *app) native() bool { return a.win != nil && !a.inline }

// popover shows build in an NSPopover under anchor while open is true,
// width wide and as tall as its content: the system's material, arrow and
// animation, closing as the user clicks elsewhere or presses Escape.
func (a *app) popover(ch *child, open *ui.Signal[bool], anchor func() mygo.Rectangle, width int, build func()) {
	if !a.native() {
		at := ui.Box().Style(s.Position(s.Absolute), s.Top(titleBarHeight), s.Left(sp(4)))
		ui.Popover(at, open, func(ui.Element) { build() })
		return
	}
	ui.Watch(open.Get, func(on, _ bool) {
		switch {
		case on && ch.win == nil:
			win := mygo.NewFlyout(mygo.FlyoutOptions{
				Parent:    a.win,
				Anchor:    anchor(),
				Width:     width,
				Height:    max(ch.height, 120), // until its content is laid out
				Focusable: true,
				Popover:   true,
				Content:   ui.View(func() { popoverContent(ch, width, build) }),
			})
			ch.win = win
			win.OnClosed(func() {
				if ch.win == win {
					ch.win = nil
				}
				open.Set(false)
			})
		case !on && ch.win != nil:
			ch.win.Close()
		}
	})
	ui.OnCleanup(func() {
		if ch.win != nil {
			ch.win.Close()
		}
	})
}

// popoverContent is the view of a popover's window, over its material,
// which the window follows the height of.
func popoverContent(ch *child, width int, build func()) {
	c := ui.Current()
	c.Root().Style(s.Background(s.Transparent))
	var box ui.Element
	ui.Themed(windowTheme()).Style(s.Width(s.Fill), s.Background(s.Transparent)).Children(func() {
		box = ui.Column().Style(s.Width(s.Fill), s.Padding(popoverPadding)).Children(build)
	})
	ui.Watch(func() int { return int(box.Size().Get().Height + 0.5) }, func(h, _ int) {
		if h > 0 && h != ch.height && ch.win != nil {
			ch.height = h
			ch.win.SetContentSize(width, h)
		}
	})
}

// popoverPadding is the room between a popover's edge and its content.
const popoverPadding = 8

package app

import (
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The system colors of macOS, light and dark, and with Increase Contrast,
// as NSColor's systemGreen and the others resolve in each appearance.
var (
	systemGreen  = colors{"#28cd41", "#32d74b", "#007d1b", "#5fe07a"}
	systemRed    = colors{"#ff3b30", "#ff453a", "#d70015", "#ff6961"}
	systemOrange = colors{"#ff9500", "#ff9f0a", "#c93400", "#ffb340"}
	systemPurple = colors{"#af52de", "#bf5af2", "#8944ab", "#da8fff"}
	systemBlue   = colors{"#007aff", "#0a84ff", "#0040dd", "#409cff"}
)

// colors is a system color in light, dark, and the two with Increase
// Contrast.
type colors [4]string

// systemColors are the colors made of those, plain and with Increase
// Contrast, each once.
var systemColors sync.Map

// system is the color, which follows the window's appearance; a binding
// reading it follows Increase Contrast too.
func system(sc colors) style.Color {
	pair, ok := systemColors.Load(sc)
	if !ok {
		pair, _ = systemColors.LoadOrStore(sc, [2]style.Color{
			style.LightDark(style.Hex(sc[0]), style.Hex(sc[1])),
			style.LightDark(style.Hex(sc[2]), style.Hex(sc[3])),
		})
	}
	if highContrast() {
		return pair.([2]style.Color)[1]
	}
	return pair.([2]style.Color)[0]
}

// moreContrast is the desktop's Increase Contrast, which bindings read: the
// context of the window, which knows it, is not theirs to ask for. The
// theme of each window (windowTheme) keeps it.
var moreContrast = ui.NewSignal(false)

// highContrast reports whether the desktop asks for more contrast.
func highContrast() bool { return moreContrast.Get() }

// textColor colors text in the system color, with Increase Contrast too.
func textColor(sc colors) style.Attr {
	return style.TextColor(func() style.Color { return system(sc) })
}

// statusColor colors a change as Xcode's source control does.
func statusColor(s string) style.Color {
	switch s {
	case "A":
		return system(systemGreen)
	case "D":
		return system(systemRed)
	case "R", "C":
		return system(systemPurple)
	}
	return system(systemOrange)
}

// flat gives a borderless button the face of its state, as toolbars'
// items have: pressed, or down where it holds a popover open, and nothing
// under the pointer.
func flat(b ui.Element, down func() bool) ui.Element {
	b.Style(style.Pressed(style.Background(style.Palette.SurfacePressed)))
	if down != nil {
		b.Style(style.Background(func() style.Color {
			if down() {
				return style.Palette.SurfacePressed
			}
			return style.Transparent
		}))
	}
	return b
}

// windowTheme is the theme of a window of the app's: the system's, with
// Xcode's grays, its text at the app's size as the user scales it, and
// its buttons as they are under the pointer, as AppKit's.
func windowTheme() *ui.Memo[*ui.Theme] {
	c := ui.Current()
	ui.Watch(func() bool { return c.Preferences().HighContrast }, func(more, _ bool) { moreContrast.Set(more) })
	return ui.NewMemo(func() *ui.Theme {
		t := *c.Theme()
		pr := c.Preferences()
		xcodeGrays(&t, pr.HighContrast)
		t.FontSize = fontSize * textScale(pr)
		t.SurfaceHover, t.AccentHover = t.Surface, t.Accent
		return &t
	})
}

// textScale is how much larger than the system's the user has text.
func textScale(pr ui.Preferences) float32 {
	if pr.TextScale == 0 {
		return 1
	}
	return pr.TextScale
}

// changedTheme is the theme around with change made to it, for a part of
// the view.
func changedTheme(theme *ui.Memo[*ui.Theme], change func(t *ui.Theme)) *ui.Memo[*ui.Theme] {
	return ui.NewMemo(func() *ui.Theme {
		t := *theme.Get()
		change(&t)
		return &t
	})
}

// shortDate tells when, as Mail's list does: the time today, then
// Yesterday, the day of the week within a week, and the date before.
func shortDate(t, now time.Time) string {
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	switch {
	case !t.Before(today):
		return t.Format("15:04")
	case !t.Before(today.AddDate(0, 0, -1)):
		return "Yesterday"
	case !t.Before(today.AddDate(0, 0, -6)):
		return t.Format("Monday")
	case t.Year() == now.Year():
		return t.Format("Jan 2")
	}
	return t.Format("2006/1/2")
}

// toolButton is a button of the toolbar as the state has it: what it
// shows, whether it may be clicked and what a click does; or, while its
// work is under way (busy), what that is, and the button stopping it,
// named stop.
type toolButton struct {
	label, tooltip string
	disabled       bool
	click          func()
	busy           bool
	// elapsed is how long the work under way has taken, stop names the
	// button that stops it and cancel stops it.
	elapsed string
	stop    string
	cancel  func()
}

// drawTool draws a button of the toolbar as tool has it now, or the
// activity of its work.
func (a *app) drawTool(tool func() toolButton) {
	// The clicks run what the state has then.
	click := func(of func(b toolButton) func()) func() {
		return a.do(func() {
			if fn := of(tool()); fn != nil {
				fn()
			}
		})
	}
	text := func(of func(b toolButton) string) func() string {
		return on(a, func() string { return of(tool()) })
	}
	tooltip := text(func(b toolButton) string { return b.tooltip })
	a.when(func() bool { return tool().busy }, func() {
		a.activity(text(func(b toolButton) string {
			if b.elapsed != "" {
				return b.label + " " + b.elapsed
			}
			return b.label
		}), tooltip, text(func(b toolButton) string { return b.stop }), click(func(b toolButton) func() { return b.cancel }))
	}, func() {
		ui.Button(text(func(b toolButton) string { return b.label })).Style(style.NoShrink(true)).
			Disabled(on(a, func() bool { return tool().disabled })).Tooltip(tooltip).
			OnClick(click(func(b toolButton) func() { return b.click }))
	})
}

// activity is a task under way in the toolbar, as Xcode's activity view
// beside its Stop button: a small spinner, what it does, muted, and the
// button that stops it, named stop.
func (a *app) activity(text, tooltip, stop func() string, cancel func()) {
	ui.Row().Style(style.Shrink(1), style.MinWidth(0), style.Gap(sp(1.5)), style.Align(style.Center)).Tooltip(tooltip).Children(func() {
		ui.Spinner().Style(style.Width(12), style.Height(12), style.NoShrink(true))
		ui.Text(text).Style(style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
	})
	ui.Button("").Style(style.NoShrink(true)).Label(stop).Tooltip(stop).
		Children(func() { stopIcon.show(12) }).OnClick(cancel)
}

// alertState is an alert about what failed meanwhile, such as a push,
// over the window until the user answers it.
type alertState struct {
	open           bool
	title, message string
}

// showAlert tells of a failure in an alert, as AppKit's.
func (a *app) showAlert(title, message string) {
	a.alert = alertState{open: true, title: title, message: message}
}

// alerts shows the alert as the project shows: in an NSAlert, a sheet of
// the window, where there are windows.
func (a *app) alerts() {
	if !a.native() {
		ui.AlertDialog(boundTo(a, &a.alert.open), on(a, func() string { return a.alert.title }), on(a, func() string { return a.alert.message }),
			ui.AlertButton{Label: "OK"})
		return
	}
	ui.Watch(on(a, func() alertState { return a.alert }), func(alert, _ alertState) {
		if !alert.open {
			return
		}
		win := a.win
		go func() {
			mygo.Dialog.Message(mygo.MessageOptions{Parent: win, Type: mygo.MessageWarning, Message: alert.title, Detail: alert.message})
			a.update(func() {
				if a.alert == alert {
					a.alert = alertState{}
				}
			})
		}()
	})
}

// xcodeGrays gives the theme the neutral grays of Xcode's and AppKit's
// windows in place of its own, cooler and darker ones: the text over the
// editor's gray, the controls' fills and the separators between them,
// and the labels' grays, as they are over it. The accent is the
// system's still, and Increase Contrast sharpens them as it does the
// theme's.
func xcodeGrays(t *ui.Theme, highContrast bool) {
	if t.Dark {
		t.Background = style.Hex("#262626")
		t.Surface, t.SurfaceHover, t.SurfacePressed = style.Hex("#323232"), style.Hex("#3a3a3a"), style.Hex("#454545")
		t.Border = style.Hex("#3c3c3c")
		t.Text, t.TextMuted = style.Hex("#dfdfdf"), style.Hex("#9f9f9f")
	} else {
		t.Background = style.Hex("#ffffff")
		t.Surface, t.SurfaceHover, t.SurfacePressed = style.Hex("#f2f2f2"), style.Hex("#e8e8e8"), style.Hex("#dddddd")
		t.Border = style.Hex("#e3e3e3")
		t.Text, t.TextMuted = style.Hex("#262626"), style.Hex("#808080")
	}
	if highContrast {
		t.Border = t.Border.Mix(t.Text, 0.45)
		t.TextMuted = t.TextMuted.Mix(t.Text, 0.4)
	}
}

// chromeColor is the band of the toolbar and the jump bar over the text,
// a shade off the text's, as Xcode's over its editor.
func chromeColor() style.Color { return chrome }

// chrome is the light band and the dark one, off xcodeGrays'.
var chrome = style.LightDark(style.Hex("#ffffff").Mix(style.Hex("#000000"), 0.025), style.Hex("#262626").Mix(style.Hex("#ffffff"), 0.035))

package app

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// withToolbar is view with the toolbar of the project cur returns over the
// room it takes, as AppKit shows it in the window: a button for each of
// its items, named as it is, and for each segment of its controls.
func withToolbar(cur func() *app, view func()) func() {
	return func() {
		view()
		c := ui.Current()
		ui.DynamicOn(cur, func(a *app) {
			if a == nil {
				return
			}
			items := func() []mygo.ToolbarItem {
				a.rev.Get()
				var items []mygo.ToolbarItem
				for _, it := range a.toolbarSpec(c.Size().Get().Width).Items {
					if it.Label != "" && !it.Hidden {
						items = append(items, it)
					}
				}
				return items
			}
			button := func(it mygo.ToolbarItem, label, title string, click func()) {
				ui.ButtonBase().Style(s.NoShrink(true), s.MinWidth(20), s.Height(20)).Label(label).Disabled(it.Disabled).OnClick(click).Children(func() {
					ui.Text(title).Style(s.FontSize(4))
				})
			}
			ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Height(titleBarHeight)).Children(func() {
				ui.Dynamic(func() {
					for _, it := range items() {
						if it.Kind != mygo.ToolbarSegmented {
							button(it, it.Label, it.Title, it.Click)
							continue
						}
						for i, name := range it.Segments {
							label := name
							if it.ID == "navigator" {
								label = it.Label + ": " + name
							}
							button(it, label, "", func() { it.Select(i) })
						}
					}
				})
			})
		})
	}
}

// shownApp is the project shown, followed as it changes.
func (p *projects) shownApp() *app {
	p.rev.Get()
	return p.cur
}

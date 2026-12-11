package app

import (
	"path"
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// nativeToolbar shows the toolbar as AppKit's (mygo.Toolbar), over the
// columns its separators follow, as Xcode's and Mail's: the repository's
// controls over the sidebar, the mode and the page on GitHub over the
// text, and the actions over the history; a column hidden, its controls
// keep their room, where it left them. It follows the state, and reports
// whether it shows: not in tests, which have no window and draw the
// toolbar in the view (toolbarPart).
func (a *app) nativeToolbar() bool {
	if !a.native() {
		return false
	}
	c := ui.Current()
	if !a.win.SetToolbar(a.toolbarSpec(c.Size().Peek().Width)) {
		return false
	}
	a.columns = ui.NewSignal(a.columnWidths())
	type state struct {
		rev   int
		width float32
	}
	ui.Watch(func() state { return state{a.rev.Get(), c.Size().Get().Width} }, func(s, _ state) { a.win.SetToolbar(a.toolbarSpec(s.width)) })
	return true
}

// columnWidths returns the widths the columns of AppKit's split view
// show at, the sidebar's, the text's and the history's, or those asked for
// before it is laid out.
func (a *app) columnWidths() [3]float32 {
	if at := a.win.ToolbarColumnWidths(); len(at) == 3 {
		return [3]float32{float32(at[0]), float32(at[1]), float32(at[2])}
	}
	var at [3]float32
	if a.showTree {
		at[0] = a.treeWidth
	}
	if a.showHistory {
		at[2] = a.historyWidth
	}
	return at
}

// minSidebar and maxSidebar bound the widths the user drags the sidebar
// and the history to.
const minSidebar, maxSidebar = 220, 560

// toolbarSpec is the toolbar as the state has it now. Its items stay the
// same, hidden where they do not apply, for the arrangement the user
// chooses to keep.
func (a *app) toolbarSpec(width float32) *mygo.Toolbar {
	// The side columns with the line between them and the text, which
	// shows what is under it: their color.
	// They slide as the view's do (reveal), and keep their part of the
	// toolbar while they hide, its items staying where they stop, as
	// Xcode's: collapsed, the items would jump to the next column's.
	tree, history := float64(a.treeWidth), float64(a.historyWidth)
	text := float64(width) - tree - history
	page := a.githubPage()
	busy := a.push.running || a.review.running || a.pull.running
	// The sidebar's button at its end, by the line, where it stays as the
	// sidebar slides and in full screen, without the window's buttons, as
	// Xcode's navigator's; the project and its branch then, as the text's
	// title. The sidebar's navigators are its segments, as Xcode's
	// navigators and coding assistant: the one shown chosen again hides
	// the sidebar.
	navigator := -1
	if a.showTree {
		navigator = a.navigator
	}
	items := []mygo.ToolbarItem{
		{ID: "sidebar-start", Kind: mygo.ToolbarFlexibleSpace},
		{ID: "navigator", Kind: mygo.ToolbarSegmented, Segments: []string{"Files", "Conversations"},
			SegmentSymbols: []string{"list.bullet", "bubble.left.and.text.bubble.right"}, Selected: navigator, Label: "Navigator",
			ToolTip: "Show the files or the conversations with Codex, or hide the sidebar", Select: func(i int) { a.chooseNavigator(i); a.changed() }},
	}
	items = append(items,
		mygo.ToolbarItem{ID: "sidebar-separator", Kind: mygo.ToolbarSeparator, Divider: 0},
		mygo.ToolbarItem{ID: "project", Title: path.Base(a.repo), Label: "Switch Project", ToolTip: a.repo,
			Click: a.switchProject},
		mygo.ToolbarItem{ID: "branch", Symbol: "arrow.triangle.branch", Title: a.branch, Label: "Switch Branch", ToolTip: a.branch,
			Hidden: a.branch == "", Disabled: busy, Click: a.do(a.toggleSwitcher)},
	)
	items = append(items, a.pullItems()...)
	items = append(items,
		mygo.ToolbarItem{ID: "text-start", Kind: mygo.ToolbarFlexibleSpace},
		mygo.ToolbarItem{ID: "mode", Kind: mygo.ToolbarSegmented, Segments: []string{"Changes", "Files"}, Selected: a.mode, Label: "Mode",
			Select: func(i int) { a.setMode(i); a.changed() }},
		mygo.ToolbarItem{ID: "text-end", Kind: mygo.ToolbarFlexibleSpace},
		mygo.ToolbarItem{ID: "github", Symbol: "arrow.up.forward.app", Label: "Open on GitHub", ToolTip: "Open on GitHub", Hidden: page == "",
			Click: func() { a.openURL(page) }},
		mygo.ToolbarItem{ID: "terminal", Symbol: "terminal", Label: showOrHide(a.terminal.shown, "Terminal"),
			ToolTip: terminalTip(a.terminal.shown), Click: a.do(a.toggleTerminal)},
		mygo.ToolbarItem{ID: "history-separator", Kind: mygo.ToolbarSeparator, Divider: 1},
		mygo.ToolbarItem{ID: "history-start", Kind: mygo.ToolbarFlexibleSpace},
	)
	items = append(items, a.toolItems("push", a.pushTool())...)
	items = append(items, a.codexItems(a.codexTool())...)
	items = append(items, mygo.ToolbarItem{ID: "history", Symbol: "sidebar.right", Label: showOrHide(a.showHistory, "History"),
		ToolTip: showOrHide(a.showHistory, "History"), Click: a.do(func() { a.toggle(&a.showHistory, &a.collapsedHistory) })})
	return &mygo.Toolbar{
		Items: items,
		Columns: []mygo.ToolbarColumn{
			// The sidebar and the history over the window's color, as
			// Xcode's navigator and inspector, around the text.
			// The user drags their dividers, and AppKit slides them in and
			// out, as Xcode's.
			{Width: tree, Collapsed: !a.showTree, Sidebar: true, Resizable: true, MinWidth: minSidebar, MaxWidth: maxSidebar},
			{Width: text},
			{Width: history, Collapsed: !a.showHistory, Sidebar: true, Resizable: true, MinWidth: minSidebar, MaxWidth: maxSidebar},
		},
		ColumnsChanged: func(widths []float64, user bool) {
			if len(widths) != 3 {
				return
			}
			a.columns.Set([3]float32{float32(widths[0]), float32(widths[1]), float32(widths[2])})
			// The widths the user drags the columns to, which they keep.
			if !user {
				return
			}
			if widths[0] > 0 {
				a.treeWidth = float32(widths[0])
			}
			if widths[2] > 0 {
				a.historyWidth = float32(widths[2])
			}
			a.changed()
		},
		Customizable: true,
		AutosaveName: "peek.toolbar",
	}
}

// toolItems are the items of a button of the toolbar: the button, or the
// activity of its work under way, which stops it, as one button of the
// same capsule. Its stage alone shows, for its width to stay as the
// seconds pass, and the time it has taken in its tooltip.
func (a *app) toolItems(key string, b toolButton) []mygo.ToolbarItem {
	tooltip := b.stop + "\n" + b.tooltip
	if b.elapsed != "" {
		tooltip += " (" + b.elapsed + ")"
	}
	return []mygo.ToolbarItem{
		{ID: key, Title: b.label, Label: b.label, ToolTip: b.tooltip, Disabled: b.disabled, Hidden: b.busy, Click: a.do(b.click)},
		{ID: key + "-activity", Kind: mygo.ToolbarActivity, Title: b.label, Label: b.stop, ToolTip: tooltip, Hidden: !b.busy, Click: a.do(b.cancel)},
	}
}

// codexItems are the items of Codex's button: the button, a bubble and
// the verdict of the review where it came last, or the request under way,
// which stops it, as toolItems.
func (a *app) codexItems(b toolButton) []mygo.ToolbarItem {
	items := a.toolItems("codex", b)
	if !b.busy {
		items[0].Symbol, items[0].Label = "plus.bubble", "Ask Codex"
	}
	return items
}

// pullItems are the Pull button's: the commits to pull, or the pull under
// way.
func (a *app) pullItems() []mygo.ToolbarItem {
	tooltip := "Pull " + count(a.behind, "new commit") + " from " + a.upstream + ", fast-forward only"
	busy := a.push.running || a.review.running || a.switcher.running != ""
	return []mygo.ToolbarItem{
		{ID: "pull", Symbol: "arrow.down", Title: strconv.Itoa(a.behind), Label: "Pull", ToolTip: tooltip,
			Hidden: a.behind == 0 || a.pull.running, Disabled: busy, Click: a.do(a.startPull)},
		{ID: "pull-activity", Kind: mygo.ToolbarActivity, Title: "Pulling…", Label: "Pull", ToolTip: "Pulling " + a.upstream + "…",
			Hidden: !a.pull.running},
	}
}

// switchProject lists the projects to switch to under the project's name.
func (a *app) switchProject() {
	if a.projects == nil {
		return
	}
	r, _ := a.win.ToolbarItemBounds("project")
	a.projects.switcher(a.win, float32(r.X), float32(r.Y+r.Height+4))
}

// toggleSwitcher opens the branch switcher, or closes it.
func (a *app) toggleSwitcher() {
	if a.switcher.open {
		a.switcher.open = false
		return
	}
	a.openSwitcher()
}

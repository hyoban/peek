// Package app is Peek's window: the history of a repository, the files
// of the chosen commit, and their diffs or texts.
package app

import (
	"fmt"
	"image"
	"log"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"peek/internal/fileicons"
	"peek/internal/git"
	"peek/internal/review"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

// The modes of the window: the files the chosen commit changes, with
// their diffs, or all of its files, to read.
const (
	modeChanges = iota
	modeFiles
)

// app is the state the window shows: the history, the files of the chosen
// commit, and the diff or the text of the chosen file.
type app struct {
	win      *mygo.Window
	unwatch  func()    // stops watching the project, as its window closes
	projects *projects // the windows', nil in tests
	avatars  *avatars  // nil shows initials alone
	repo     string
	branch   string
	github   string // the repository's page on GitHub, "" for none
	// branchURL is the branch's page on GitHub, which the button opens
	// over the repository's where there is one.
	branchURL string
	// pullReq is the branch's pull request, nil for none, as read for the
	// branch's page pullFor: the button opens its page over the branch's,
	// and the branch's changes show it over their diffs.
	pullReq     *git.BranchPull
	pullFor     string
	pullReading bool // gh is asked for it
	// pullMarkdown shows its description, and checksOpen tells, by its
	// page, whether its checks list where the user chose.
	pullMarkdown *markdown.Options
	// answerMarkdown is how Codex's answers read, and codeLinks where the
	// code in them goes, by repository and code, "" for none (codeLink).
	answerMarkdown *markdown.Options
	codeLinks      map[string]string
	checksOpen     map[string]bool
	// rev counts the changes of the state, which the views reading it
	// follow (changed); the projects of a window share one. shown tells
	// that the window shows the project, and syncing that the changes are
	// being followed, syncAgain that they made more.
	rev                       *ui.Signal[int]
	shown, syncing, syncAgain bool
	// inline runs loads on the UI thread, as tests and snapshots want, and
	// publishes them at once, or with holding, as tests ask, in held.
	inline, holding bool
	held            []func()
	err             string
	push            pushState
	canPush         bool   // work tree changes or commits not yet pushed
	dirty           int    // the files the work tree changes, as last read
	behind          int    // the upstream's commits, as fetched, the branch has not
	upstream        string // the upstream's name, where the branch is behind it
	fetchedAt       time.Time
	pull            pullState
	review          reviewState
	answer          answerState
	ask             askState    // the popover's
	compose         askState    // a new conversation's field's
	lastCodex       codexResult // which result came last
	// conversations are those with Codex about the repository, newest
	// first, kept in convFile; convRow is the one chosen, and navigator
	// which the sidebar lists, the files or the conversations.
	conversations []*conversation
	convRow       int
	convFile      string
	navigator     int
	reply         string // the request to follow up with
	// reviewSource is what a review is of where the work tree or a commit
	// shows: the uncommitted changes, else the commits not pushed yet.
	reviewSource    review.Snapshot
	reviewSourceErr string
	// branchReview is what it is of where the branch's changes show.
	branchReview review.Snapshot
	switcher     switcherState
	// now is the window's clock, for what its bindings show of it.
	now               func() time.Time
	theme             *ui.Memo[*ui.Theme] // the window's (windowTheme)
	alert             alertState
	confirming        confirmState
	discarding        bool // the changes are being discarded
	removingWorktrees bool // worktrees are being listed or removed
	worktreeProgress  worktreeProgress
	// shot is the view the app is to open at, for screenshots, nil for
	// none or once it is shown.
	shot *shot
	// nativeBar tells that AppKit's toolbar shows (nativeToolbar), over the
	// room the columns leave it, and columns are the widths its split view
	// shows them at (columnWidths).
	nativeBar bool
	columns   *ui.Signal[[3]float32]
	// The windows of AppKit's own the sheets and the switcher show in.
	switcherPopover, askPopoverWin child

	showHistory, showTree   bool
	historyWidth, treeWidth float32
	// collapsedHistory and collapsedTree are the columns the window's
	// narrowing hid, which its widening shows again.
	collapsedHistory, collapsedTree bool
	// historyShown and treeShown are how far the columns show, from 0 to
	// 1, as they slide in and out, where the columns are the view's.
	historyShown, treeShown *ui.Animated
	fitWidth                float32 // the window's width fit last
	mode                    int

	commits    []git.Commit
	commitList *ui.SourceListElement[string, string] // by hash, "" the work tree
	// pictures are the avatars and badges of the history's rows, drawn
	// for its list, by what they show.
	pictures  map[string]*image.RGBA
	commitRow int
	loadedRow int // the commit whose changes are loaded, or loading
	// worktreeChanges are the work tree's, read with the history, for
	// its entry's first load.
	worktreeChanges []git.Change
	// refreshing is while the history is read again, and refreshAgain
	// that files changed meanwhile.
	refreshing, refreshAgain bool
	// landOnBranch is that a branch was just checked out, for the history
	// read for it to show the branch's changes.
	landOnBranch bool

	// Changes mode.
	changes    map[string]git.Change // by new path
	changeTree pathTree
	file       string // the file at the top of the diffs
	diffs      []*fileDiff
	diffOf     map[string]*fileDiff // the diffs by path
	// groupDiffs are the diffs of each group of the change tree, which its
	// row's badges count each time the sidebar asks for it.
	groupDiffs map[string][]*fileDiff
	diffGen    int // counts the lists of diffs, to drop stale loads
	// diffList is the list showing the diffs, nil for none, diffScroll
	// where it is, which it keeps as another mode shows, and diffPending
	// the row to scroll to once it shows, -1 for none.
	diffList    *ui.ListElement[diffItem, diffRowKey]
	diffScroll  *ui.ScrollState
	diffPending int
	read        map[string]bool // diffs marked read or not, by commit and path
	// scrollTarget is the file the diffs scroll to for the tree, -1 once
	// there; settledFirst the first row then, until the user scrolls.
	scrollTarget, settledFirst int
	split                      bool                  // the diffs side by side
	change                     changeMark            // the change Next and Previous Change went to last
	comments                   map[string][]*comment // the user's comments on lines, by commit and path
	// diffWidth is the width of the diffs' column, for their annotations.
	diffWidth func() float32

	// Files mode.
	allTree            pathTree
	filesFor           int    // the row of the commit whose files are listed, or load; -1 for none
	openFile           string // the file whose text shows, or loads
	code               *editor.State
	codePath, codeHash string // the source actually displayed, while another may load
	textGen            int    // rejects older file loads, including the same path in another commit
	closed             bool
	navigation         navigationState
	packages           packagesState
	openURL            func(string)   // opens pages, as the window's services do
	picture            ui.ImageSource // the file's picture, in place of code
	codeNote           string         // why the text does not show
	preview            *mdPreview     // a Markdown file's, beside its code
	anchor             previewAnchor  // the heading the preview to load shows first
	// previewed is the Markdown files shown as their previews, their
	// sources showing by default.
	previewed map[string]bool
	// restoring is how the project showed as it last closed, until the
	// file it showed shows again (restoreView).
	restoring *repoView

	terminal terminalState
}

func newApp(repo string) *app {
	return &app{
		repo:         repo,
		rev:          ui.NewSignal(0),
		columns:      ui.NewSignal([3]float32{}),
		diffScroll:   ui.NewScrollState(),
		diffPending:  -1,
		showHistory:  true,
		showTree:     true,
		historyWidth: 360,
		treeWidth:    320,
		commitRow:    -1,
		loadedRow:    -1,
		scrollTarget: -1,
		settledFirst: -1,
		filesFor:     -1,
		changeTree:   newPathTree(),
		allTree:      newPathTree(),
		ask:          askState{template: -1},
		compose:      askState{template: -1},
		convRow:      -1,
		terminal:     terminalState{height: 240, find: terminalFind{status: ui.NewSignal(terminal.SearchStatus{})}},
	}
}

// The title bar is a compact toolbar's, one row tall, the traffic lights
// as far from its top as from its left.
const titleBarHeight = 38

var trafficLightsAt = mygo.Point{X: 13, Y: 12}

// The sizes of text, the system's: 13 for the body, 11 for captions and
// 12 for code, as Xcode's, which the user scales in their preferences.
const (
	fontSize  = 13
	smallSize = 11 // secondary text
	codeSize  = 12
)

// columnSlide is how the columns and the terminal slide in and out as
// they show and hide, as Xcode's navigator and inspector do, at once where
// the desktop asks for less motion.
var columnSlide = ui.Animation{Duration: 250 * time.Millisecond, Ease: ui.EaseInOut}

// view is the project's, the window's whole content.
func (a *app) view() {
	c := ui.Current()
	if a.openURL == nil {
		a.openURL = c.OpenURL
	}
	a.shown, a.now = true, c.Now
	ui.OnCleanup(func() { a.shown = false })
	a.theme = windowTheme()
	// The shortcuts are the menu bar's (viewMenu, repositoryMenu), as it
	// holds every command of a Mac app.

	ui.Watch(func() float32 { return c.Size().Get().Width }, func(width, _ float32) {
		a.fit(width)
		a.changed() // which loads what shows first
	})
	for _, tree := range []*pathTree{&a.changeTree, &a.allTree} {
		ui.Watch(tree.sel.Get, func(p, was string) {
			if p != was {
				a.changed()
			}
		})
	}
	a.followSeconds()
	a.followShipped()
	a.followShot()

	// Each column has its part of the toolbar, which the dividers between
	// them run through, as AppKit splits a toolbar along a split view. The
	// tree and the text keep their places whichever mode shows, the
	// history at the end, as an inspector. Under AppKit's toolbar, the
	// columns are its split view's, which the user drags and which slides
	// them in and out: they show at its widths.
	a.nativeBar = a.nativeToolbar()
	slide := func(shown *bool) *ui.Animated {
		return ui.AnimateTo(on(a, func() float32 {
			if *shown {
				return 1
			}
			return 0
		}), columnSlide)
	}
	var tree, history func() float32
	if a.nativeBar {
		tree = func() float32 { return a.columns.Get()[0] }
		history = func() float32 { return a.columns.Get()[2] }
	} else {
		a.treeShown, a.historyShown = slide(&a.showTree), slide(&a.showHistory)
		tree = on(a, func() float32 { return a.treeWidth * a.treeShown.Get() })
		history = on(a, func() float32 { return a.historyWidth * a.historyShown.Get() })
	}
	a.diffWidth = func() float32 { return c.Size().Get().Width - tree() - history() }

	// Over the window's material the sidebar shows it, and the other
	// columns draw their own backgrounds, as AppKit's source lists do.
	background := func() style.Color {
		if c.Vibrancy().Get() {
			return style.Transparent
		}
		return style.Palette.Background
	}
	c.Root().Style(style.Background(background))
	ui.Themed(a.theme).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(background)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			a.column(tree, &a.treeWidth, true, a.treePane)
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(style.Fill), style.Background(style.Palette.Background)).Children(func() {
				// The toolbar's room over the text in its band, as the jump
				// bar under it, as Xcode's editor's.
				ui.Column().Style(style.NoShrink(true), style.Width(style.Fill), style.Background(chromeColor())).Children(func() {
					a.toolbar(func() bool { return tree() <= 0 }, func() bool { return history() <= 0 })
				})
				a.withTerminal(func() {
					part(a, func() *conversation { return a.shownConversation() }, func(conv *conversation) {
						if conv != nil {
							a.conversationPane(conv)
							return
						}
						part(a, func() int { return a.mode }, func(mode int) {
							if mode == modeFiles {
								a.codePane()
							} else {
								a.diffPane()
							}
						})
					})
				})
			})
			a.column(history, &a.historyWidth, false, a.history)
		})
		a.askPopover()
		a.branchSwitcher()
		a.alerts()
		a.confirmations()
		a.worktreeProgressSheet()
	})
}

// column is a side column, at the window's start or its end, as wide as
// at tells: of *width while it shows in full, and a part of it while it
// slides, its pane at its full width against the text, so that it slides
// past the window's edge rather than squeezes. Where the columns are the
// view's, the line between it and the text drags.
func (a *app) column(at func() float32, width *float32, start bool, pane func()) {
	edge := style.InsetStart(0)
	if start {
		edge = style.InsetEnd(0)
	}
	ui.Show(func() bool { return at() > 0 }, func() {
		if !start && !a.nativeBar {
			a.columnDivider(width, -1)
		}
		ui.Column().Style(style.Width(at), style.NoShrink(true), style.Height(style.Fill), style.Overflow(style.Clip)).Children(func() {
			ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), edge, style.Width(on(a, func() float32 { return *width }))).Children(pane)
		})
		if start && !a.nativeBar {
			a.columnDivider(width, 1)
		}
	})
}

// minColumn is the narrowest a side column drags to.
const minColumn = 160

// columnDivider is the line at the edge of a column, which the pointer
// drags: to widen it, the way of grows.
func (a *app) columnDivider(width *float32, grows float32) {
	var from, was float32
	held := false
	ui.Box().Style(style.Width(1), style.NoShrink(true), style.Height(style.Fill), style.Background(style.Palette.Border)).Children(func() {
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(-2), style.Width(5), style.Cursor(style.CursorResizeEW)).
			OnPointer(func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					held = ev.Button == 0
					from, was = ev.Window.X, *width
				case ui.PointerMove:
					if held {
						*width = max(was+(ev.Window.X-from)*grows, minColumn)
						a.changed()
					}
				default:
					held = false
				}
			})
	})
}

// minContent is the narrowest the text gets beside the side columns,
// room for the toolbar's controls over it.
const minContent = 480

// fit hides the history, then the sidebar, where the window is too narrow
// for them beside the text, and shows them again as it widens, as AppKit's
// split views collapse their sidebars as the window narrows. It acts as
// the width changes alone, so that a column shown or widened stays.
func (a *app) fit(width float32) {
	if width == a.fitWidth {
		return
	}
	a.fitWidth = width
	need := func() float32 {
		w := float32(minContent)
		if a.showTree {
			w += a.treeWidth
		}
		if a.showHistory {
			w += a.historyWidth
		}
		return w
	}
	if a.showHistory && need() > width {
		a.showHistory, a.collapsedHistory = false, true
	}
	if a.showTree && need() > width {
		a.showTree, a.collapsedTree = false, true
	}
	if a.collapsedTree && need()+a.treeWidth <= width {
		a.showTree, a.collapsedTree = true, false
	}
	if a.collapsedHistory && need()+a.historyWidth <= width {
		a.showHistory, a.collapsedHistory = true, false
	}
}

// toggle shows or hides a column as the user asks, which the window's
// resizing then leaves as it is.
func (a *app) toggle(on, collapsed *bool) {
	*on, *collapsed = !*on, false
}

// toolbarPart is the part of the window's toolbar over a column: a row of
// the title bar's height, which drags the window, leaving the traffic
// lights their room at the window's start and the window's edge at its
// end. Its groups of controls are ui.Toolbars, which take no face, Tab
// stopping on each once and the arrows moving among their controls; the
// names, which their toolbar would put in its overflow menu for want of
// room, are out of them, to be cut short. Under AppKit's toolbar, it is
// the room the toolbar takes, which shows the column's background.
func (a *app) toolbarPart(start, end func() bool, build func()) {
	c := ui.Current()
	if a.nativeBar {
		// Its room drags the window, and a double click zooms it, as the
		// toolbar's own does, where no item is.
		ui.Box().Style(style.Height(func() float32 { return max(c.TitleBar().Get().Height, titleBarHeight) }), style.NoShrink(true), style.Width(style.Fill)).DragWindow()
		return
	}
	ui.Row().Style(style.Height(titleBarHeight), style.NoShrink(true), style.Width(style.Fill), style.Align(style.Center), style.Padding(func() style.Edges {
		bar, left, right := c.TitleBar().Get(), sp(2), sp(2)
		if start() {
			left += bar.Left
		}
		if end() {
			right += bar.Right
		}
		return style.Edges{Left: left, Right: right}
	}), style.Gap(sp(1))).DragWindow().Children(build)
}

// always and never are toolbarPart's where it is at the window's edge
// whatever shows, or never is.
func always() bool { return true }
func never() bool  { return false }

// toolGroup is a group of the toolbar's controls, built by build, which
// show nothing under the pointer, as the items of AppKit's toolbars.
func (a *app) toolGroup(label string, build func()) ui.Element {
	bare := changedTheme(a.theme, func(t *ui.Theme) { t.SurfaceHover = style.Transparent })
	return ui.Themed(bare).Style(style.NoShrink(true), style.Background(style.Transparent)).Children(func() {
		ui.Toolbar(build).Style(style.NoShrink(true), style.Padding(0)).Label(label)
	})
}

// actions are the toolbar's work on the commits: shipping them, and
// asking Codex about the changes, which it explains and reviews, over the history, which they add to, or at the end
// of the text's part while the history hides.
func (a *app) actions() {
	a.pushButton()
	a.codexButton()
}

// repository is the toolbar's controls of the repository: the project,
// its branch and the commits to pull, over the sidebar, which lists its
// files, or at the start of the text's part while the sidebar hides, as
// Finder's title moves. The branch gives way first where room is short.
func (a *app) repository() ui.Element {
	return ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Align(style.Center), style.Gap(sp(1))).Children(func() {
		a.projectTitle()
		a.branchLabel()
		a.pullButton()
	})
}

// toolbar is the part of the toolbar over the text: the mode in the middle
// and the page on GitHub at the end, with the buttons and the controls of
// the columns hidden, which their own parts hold while they show.
func (a *app) toolbar(start, end func() bool) {
	a.toolbarPart(start, end, func() {
		ui.Show(start, func() {
			a.toolGroup("Sidebar", func() {
				a.paneButton(sidebarIcon, &a.showTree, &a.collapsedTree, "Sidebar")
			})
			a.repository()
		}, func() {
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
		})
		a.toolGroup("Mode", func() {
			modeSwitch(bound(a, func() int { return a.mode }, a.setMode), "Changes", "Files").Label("Mode")
		})
		// Both sides as wide, so that the mode stays in the middle, where
		// the controls at the end have the room, as they had last: else the
		// mode gives way, as an NSToolbar's centered item does.
		width := ui.NewSignal[float32](0)
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(width), style.Align(style.Center), style.Justify(style.End), style.Gap(sp(1))).Children(func() {
			tools := a.toolGroup("Toolbar", func() {
				a.when(func() bool { return a.githubPage() != "" }, func() {
					a.linkButton(githubIcon, "Open on GitHub", a.githubPage)
				})
				a.terminalButton()
				ui.Show(end, func() {
					a.actions()
					a.paneButton(historyIcon, &a.showHistory, &a.collapsedHistory, "History")
				})
			})
			ui.Watch(func() float32 { return tools.Size().Get().Width }, func(w, _ float32) { width.Set(w) })
		})
	})
}

// The faces of a segmented control: its track and the segment chosen.
var (
	segmentTrack  = style.LightDark(style.Hex("#262626").Alpha(0.06), style.Hex("#dfdfdf").Alpha(0.1))
	segmentChosen = style.LightDark(style.Hex("#ffffff"), style.Hex("#dfdfdf").Alpha(0.24))
)

// modeSwitch is a segmented control as macOS toolbars draw it: a filled
// track, 24 points tall, of segments as wide as one another, the chosen
// one raised from it. With Increase Contrast, the track is outlined.
func modeSwitch(selected *ui.Signal[int], labels ...string) ui.Element {
	c := ui.Current()
	const pad, inset = 10, 2
	size := func() float32 { return fontSize * textScale(c.Preferences()) }
	widest := func() float32 {
		var widest float32
		for _, label := range labels {
			widest = max(widest, ui.ShapeText(label, style.FontSize(size()), 0).Width)
		}
		return widest + 2*pad
	}
	parts := ui.SegmentedBase(selected)
	parts.Group.Style(style.Height(24), style.Align(style.Stretch), style.Padding(inset), style.Gap(inset), style.Radius(7), style.Background(segmentTrack),
		style.BorderColor(style.Palette.Border), style.BorderWidth(func() float32 {
			if highContrast() {
				return 1
			}
			return 0
		}))
	parts.Group.Children(func() {
		for i, label := range labels {
			// Nothing under the pointer, as NSSegmentedControl.
			parts.Segment().Style(style.Width(widest), style.Align(style.Center), style.Justify(style.Center), style.Radius(5), style.TextColor(style.Palette.Text), style.Dynamic(func() style.Attr {
				if i != selected.Get() {
					return style.Background(style.Transparent)
				}
				return style.Of(style.Background(segmentChosen), style.Shadow(style.BoxShadow{Y: 1, Blur: 2, Color: style.RGBA(0, 0, 0, 0.15)}))
			})).Children(func() { ui.Text(label).Style(style.FontSize(size), style.SingleLine(true)) })
		}
	})
	return parts.Group
}

// paneButton shows or hides a column, as the sidebar buttons of macOS
// toolbars: an icon alone, named for what a click does.
func (a *app) paneButton(svg glyph, shown, collapsed *bool, pane string) {
	action := on(a, func() string { return showOrHide(*shown, pane) })
	ui.Button("").Style(style.NoShrink(true)).Label(action).Tooltip(action).
		Children(func() { svg.show(16) }).OnClick(a.do(func() { a.toggle(shown, collapsed) }))
}

// terminalButton shows or hides the terminal under the text.
func (a *app) terminalButton() {
	ui.Button("").Style(style.NoShrink(true)).Label(on(a, func() string { return showOrHide(a.terminal.shown, "Terminal") })).
		Tooltip(on(a, func() string { return terminalTip(a.terminal.shown) })).
		Children(func() { terminalIcon.show(16) }).OnClick(a.do(a.toggleTerminal))
}

// projectTitle is the title of the window, the project's name, which a
// click on switches the project.
func (a *app) projectTitle() {
	b := ui.ButtonBase().Style(style.NoShrink(true), style.MaxWidth(160), style.Padding(sp(0.5), sp(2)), style.Radius(radius)).Label("Switch Project").Tooltip(a.repo)
	flat(b, nil)
	b.OnClick(func() {
		if a.projects != nil {
			r := b.Bounds()
			a.projects.switcher(a.win, r.X, r.Y+r.H+4)
		}
	})
	b.Children(func() {
		ui.Row().Style(style.MinWidth(0), style.Gap(sp(1)), style.Align(style.Center)).Children(func() {
			ui.Text(path.Base(a.repo)).Style(style.FontWeight(700), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
			chevronIcon.show(9).Style(style.NoShrink(true), style.TextColor(style.Palette.TextMuted))
		})
	})
}

// linkButton opens the page in the browser, its icon alone.
func (a *app) linkButton(svg glyph, label string, url func() string) {
	ui.Button("").Style(style.NoShrink(true)).Label(label).Tooltip(on(a, func() string { return label + " — " + strings.TrimPrefix(url(), "https://") })).
		Children(func() { svg.show(16) }).OnClick(func() { a.openURL(url()) })
}

// sideColumn builds a side column, the sidebar or the history: over bg,
// its part of the toolbar holding its button, then body.
func sideColumn[V style.ColorValue](bg V, toolbar, body func()) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(bg)).Children(func() {
		toolbar()
		body()
	})
}

// columnTitle is a side column's title, as a source list's section
// heading, small and muted, without a bar or a divider, with a detail at
// its end such as a count, its ends where its list's rows put what they
// show.
func columnTitle[V style.EdgesValue](title string, ends V, detail func()) {
	ui.Row().Style(style.NoShrink(true), style.Width(style.Fill), style.Align(style.Center), style.Gap(sp(2)), style.Padding(ends)).Children(func() {
		ui.Text(title).Style(style.FontSize(smallSize), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
		detail()
	})
}

// sideTitle is columnTitle in the sidebar.
func sideTitle(title string, detail func()) {
	columnTitle(title, style.Edges{Top: sp(1), Right: sp(4), Left: sp(4)}, detail)
}

// sidebarBackground is the sidebar's: none over the window's material,
// which shows through, and the gray of an opaque source list elsewhere,
// as with Reduce Transparency.
func sidebarBackground() style.Color {
	c := ui.Current()
	if c.Vibrancy().Get() {
		return style.Transparent
	}
	return style.Palette.Surface
}

// mutedDetail builds the detail of a heading, muted.
func mutedDetail(detail func() string) {
	ui.Show(func() bool { return detail() != "" }, func() {
		ui.Text(detail).Style(style.FontSize(smallSize), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.NoShrink(true))
	})
}

// noPage is jumpBar's repository for a title without references.
func noPage() string { return "" }

// jumpBar is the bar over the text, as Xcode's jump bar: the title, its
// references to pull requests and issues, as #123, linked to the GitHub
// repository at github where there is one, what detail builds at its end,
// a divider, and the body.
func jumpBar(title, github func() string, detail, body func()) {
	ui.Row().Style(style.Height(30), style.NoShrink(true), style.Width(style.Fill), style.Align(style.Center), style.Gap(sp(2)), style.Padding(0, sp(3)), style.Background(chromeColor())).Children(func() {
		ui.DynamicOn(func() [2]string { return [2]string{title(), github()} }, func(of [2]string) {
			ui.RichText(func() {
				linkedText(of[0], of[1])
			}).Style(style.FontWeight(600), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0)).Tooltip(of[0])
		})
		detail()
	})
	ui.Divider()
	body()
}

// issueRef finds a reference to a pull request or an issue, #123, not
// within a word or an entity such as &#123;.
var issueRef = regexp.MustCompile(`(^|[^\w&/])#([0-9]+)\b`)

// linkedText builds text, its references to pull requests and issues as
// links to the GitHub repository at github, where there is one.
func linkedText(text, github string) {
	if github == "" {
		ui.Text(text)
		return
	}
	for _, part := range splitRefs(text) {
		if num, ok := strings.CutPrefix(part, "#"); ok && issueRef.MatchString(" "+part) {
			ui.Link(part, github+"/issues/"+num)
		} else {
			ui.Text(part)
		}
	}
}

// splitRefs cuts text at its references to pull requests and issues, each
// a part of its own.
func splitRefs(text string) []string {
	var parts []string
	at := 0
	for _, m := range issueRef.FindAllStringSubmatchIndex(text, -1) {
		if start := m[4] - 1; start > at {
			parts = append(parts, text[at:start])
		}
		parts, at = append(parts, text[m[4]-1:m[5]]), m[5]
	}
	if at < len(text) {
		parts = append(parts, text[at:])
	}
	return parts
}

func (a *app) history() {
	c := ui.Current()
	bg := style.Palette.Background
	if a.nativeBar {
		bg = style.Transparent // over the window's color, as an inspector
	}
	sideColumn(bg, func() {
		a.toolbarPart(never, always, func() {
			ui.Spacer()
			a.toolGroup("History Toolbar", func() {
				a.actions()
				a.paneButton(historyIcon, &a.showHistory, &a.collapsedHistory, "History")
			})
		})
	}, func() {
		// The heading lines up with the rows' text, which AppKit's list puts
		// 18 points in from its edges, and in from the scroll bar where one
		// takes room, 15 points wide with 2 more of the list's beside it.
		columnTitle("History", func() style.Edges {
			ends := style.Edges{Top: sp(1), Right: 18, Left: 18}
			if c.Preferences().ScrollBarsAlways {
				ends.Right += 17
			}
			return ends
		}, func() {
			mutedDetail(on(a, func() string {
				n := 0
				for _, cm := range a.commits {
					if cm.Hash != git.Worktree && !git.IsRange(cm.Hash) {
						n++
					}
				}
				return count(n, "commit")
			}))
		})
		type state struct {
			err    string
			listed bool
		}
		part(a, func() state { return state{a.err, len(a.commits) > 0} }, func(s state) {
			switch {
			case s.err != "":
				emptyNote(s.err)
			case !s.listed:
				loading()
			default:
				a.commitsView()
			}
		})
	})
}

// commitsView is the history's list: of rows of two lines, without
// children, as Mail's messages.
func (a *app) commitsView() {
	chosen := bound(a, func() string {
		hash, _ := a.hashAt(a.commitRow)
		return hash
	}, func(hash string) { a.commitRow = a.rowOf(hash) })
	a.commitList = ui.SourceList(on(a, func() []string {
		hashes := make([]string, len(a.commits))
		for i, cm := range a.commits {
			hashes[i] = cm.Hash
		}
		return hashes
	}), func(hash string) string { return hash }, func(string) []string { return nil }, func(hash string) ui.SourceListItem {
		a.rev.Get()
		if i := a.rowOf(hash); i >= 0 {
			return a.commitItem(a.commits[i])
		}
		return ui.SourceListItem{}
	}).Select(chosen).Flat().RowHeight(44).Label("History").Style(style.Grow(1), style.Width(style.Fill))
	if a.commitRow > 0 {
		a.commitList.ScrollToKey(chosen.Peek())
	}
}

// commitItem describes the row of a commit of the history: its subject
// over when and who, after its author's avatar with the first
// co-author's over its corner, as GitHub stacks them; the work tree's and
// a range's with their badges, over their summaries.
func (a *app) commitItem(cm git.Commit) ui.SourceListItem {
	dark := a.theme.Get().Dark
	it := ui.SourceListItem{Title: cm.Subject}
	if cm.Hash == git.Worktree || git.IsRange(cm.Hash) {
		tint, glyph, name := systemOrange, worktreeIcon, "worktree"
		it.Tooltip = cm.Body
		if cm.Hash != git.Worktree {
			tint, glyph, name = systemPurple, branchIcon, "range"
			if pr := a.pullReq; pr != nil && a.pullFor == a.branchURL {
				if b, ok := checksBadge(pr); ok {
					it.Badges = []ui.SourceListBadge{b}
					it.Tooltip += "\n\n#" + strconv.Itoa(pr.Number) + ": " + checksSummary(pr)
				}
			}
		}
		it.Subtitle = cm.Summary
		color := system(tint)
		it.SubtitleImage = a.drawn(fmt.Sprint(name, dark, highContrast()), lineImage, lineImage, dark, func() {
			ui.Box().Style(style.Width(lineImage), style.Height(lineImage), style.Radius(999), style.Align(style.Center), style.Justify(style.Center), style.Background(color.Alpha(0.16)), style.TextColor(color)).
				Children(func() { glyph.show(10) })
		})
		return it
	}
	// Who made it and when lead the line under the subject, after their
	// avatars, as GitHub's history has them; the remote's branch and
	// the tags follow.
	var refs []string
	if cm.Remote != "" {
		refs = append(refs, cm.Remote)
	}
	// A Conventional Commit's subject keeps its scope, muted, and
	// leaves its type and its pull request to the line under it, after
	// when it was made.
	cs := parseSubject(cm.Subject)
	it.Title = cs.summary
	if cs.scope != "" {
		it.TitlePrefix = cs.scope + ": "
	}
	var about []string
	if cs.kind != "" {
		about = append(about, cs.kind)
	}
	if cs.pull != "" {
		about = append(about, "#"+cs.pull)
	}
	it.Subtitle = strings.Join(append(append(append([]string{authors(cm), shortDate(cm.Time, time.Now())}, about...), refs...), cm.Tags...), " · ")
	it.Tooltip = commitMessage(cm)
	if cm.Unpushed {
		// An arrow up, as Xcode marks the commits to push.
		it.Badges = append(it.Badges, ui.SourceListBadge{Text: "↑", Color: system(systemBlue), Bold: true})
		it.Tooltip += "\n\nNot pushed yet"
	}
	// The author's avatar over the co-authors', each in turn over the
	// next's, as GitHub stacks them.
	people := append([]git.Person{{Name: cm.Author, Email: cm.Email}}, cm.CoAuthors...)
	people = people[:min(len(people), 3)]
	key := fmt.Sprint("avatars", dark)
	pictures := make([]*ui.Bitmap, len(people))
	for i, p := range people {
		pictures[i] = a.avatar(p.Email)
		key += fmt.Sprintf("%s%s%p", p.Name, p.Email, pictures[i])
	}
	const step = lineImage - 5
	it.SubtitleImage = a.drawn(key, lineImage+step*float32(len(people)-1), lineImage, dark, func() {
		for i := len(people) - 1; i >= 0; i-- {
			avatarView(people[i].Name, pictures[i], lineImage).Style(style.Position(style.Absolute), style.Left(step*float32(i)), style.Top(0))
		}
	})
	it.Menu = func(m *ui.Menu) { a.commitMenu(m, cm) }
	return it
}

// subject is a commit's subject as the history shows it: its type and
// scope, as Conventional Commits write them, its summary, and the pull request GitHub
// adds when it merges.
type subject struct {
	kind, scope, summary, pull string
}

var (
	conventional = regexp.MustCompile(`^([A-Za-z]+)(?:\(([^)]*)\))?(!)?: +(.+)$`)
	pullSuffix   = regexp.MustCompile(` *\(#(\d+)\)$`)
)

// commitTypes are the types of Conventional Commits the history moves
// from the subject to the line under it: all but a revert, which reads as what it undoes without.
var commitTypes = map[string]bool{"feat": true, "fix": true, "perf": true, "test": true, "docs": true,
	"refactor": true, "style": true, "build": true, "ci": true, "chore": true}

// parseSubject reads s as Conventional Commits write it, leaving a subject
// written otherwise, or a breaking change's, its summary.
func parseSubject(s string) subject {
	var cs subject
	if m := pullSuffix.FindStringSubmatchIndex(s); m != nil {
		cs.pull, s = s[m[2]:m[3]], s[:m[0]]
	}
	cs.summary = s
	if m := conventional.FindStringSubmatch(s); m != nil && m[3] == "" {
		switch {
		case commitTypes[strings.ToLower(m[1])]:
			cs.kind, cs.scope, cs.summary = strings.ToLower(m[1]), m[2], m[4]
		case m[2] == "":
			// No type's but a scope's, as "web: …", where labels type it.
			cs.scope, cs.summary = m[1], m[4]
		}
	}
	return cs
}

// lineImage is the height of the pictures before the history's subtitles.
const lineImage = 16

// drawn draws view, w by h DIPs, light or dark, as a picture for a list of
// the system's, once for each key.
func (a *app) drawn(key string, w, h float32, dark bool, view func()) *image.RGBA {
	if pic, ok := a.pictures[key]; ok {
		return pic
	}
	if a.pictures == nil {
		a.pictures = map[string]*image.RGBA{}
	}
	theme := ui.LightTheme()
	if dark {
		theme = ui.DarkTheme()
	}
	pic := ui.Untrack(func() *image.RGBA {
		return ui.Render(func() {
			ui.Current().Root().Style(style.Background(style.Transparent))
			ui.Themed(theme).Style(style.Background(style.Transparent), style.Width(w), style.Height(h)).Children(view)
		}, int(math.Ceil(float64(w))), int(math.Ceil(float64(h))), 2)
	})
	a.pictures[key] = pic
	return pic
}

// commitMessage is a commit's whole message, its subject and body.
func commitMessage(cm git.Commit) string {
	return strings.TrimSpace(cm.Subject + "\n\n" + cm.Body)
}

// commitMenu is the context menu of a commit's row: copying its hash or
// message, and its page on GitHub.
func (a *app) commitMenu(m *ui.Menu, cm git.Commit) {
	c := ui.Current()
	m.Item("Copy Commit Hash").Icon(menuIcon("number")).OnClick(func() {
		c.WriteClipboard(cm.Hash)
		c.Toast("Commit Hash Copied")
	})
	m.Item("Copy Commit Message").Icon(menuIcon("doc.on.doc")).OnClick(func() {
		c.WriteClipboard(commitMessage(cm))
		c.Toast("Commit Message Copied")
	})
	if a.github != "" {
		m.Separator()
		m.Item("Open on GitHub").Icon(menuIcon("safari")).OnClick(func() {
			c.OpenURL(a.github + "/commit/" + cm.Hash)
		})
	}
}

// personAvatar is the picture of someone, size DIPs across, once it
// loads.
func (a *app) personAvatar(name, email string, size float32) {
	part(a, func() *ui.Bitmap { return a.avatar(email) }, func(bm *ui.Bitmap) {
		if bm != nil {
			a.avatars.show(bm)
		}
		avatarView(name, bm, size)
	})
}

// avatarView is the picture, or the initials of the name for none. Avatar
// lays out its picture and initials for its own size, not this one: the
// picture is cut to the circle here, and the initials scaled to it.
func avatarView(name string, bm *ui.Bitmap, size float32) ui.Element {
	c := ui.Current()
	box := ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(size/2)).Role(ui.RoleImage).Label(name)
	if bm != nil {
		return box.Style(style.Overflow(style.Clip)).Children(func() {
			ui.Image(bm).Fit(ui.Cover).Style(style.Width(size), style.Height(size))
		})
	}
	// Avatar at its own size, centered on the box out of its layout,
	// and scaled to it about its middle.
	own := ui.Untrack(c.Theme).FontSize * 2.25
	off := (size - own) / 2
	return box.Children(func() {
		ui.Avatar(name, nil).Style(style.Position(style.Absolute), style.Left(off), style.Top(off), style.Scale(size/own))
	})
}

// personLine is someone of a commit in its details: picture, then name,
// with their part where it is not the author's, over email.
func (a *app) personLine(p git.Person, role string) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(sp(2)), style.Align(style.Center)).Children(func() {
		a.personAvatar(p.Name, p.Email, 26)
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(sp(1.5)), style.Align(style.Baseline)).Children(func() {
				ui.Text(p.Name).Style(style.FontSize(smallSize), style.FontWeight(600), style.TextColor(style.Palette.Text), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
				if role != "" {
					ui.Text(role).Style(style.FontSize(smallSize-1), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.NoShrink(true), style.Padding(0, sp(1)), style.Radius(sp(1)), style.Background(style.Palette.TextMuted.Alpha(0.12)))
				}
			})
			ui.Text(p.Email).Style(style.FontSize(smallSize), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
		})
	})
}

// authors names who made the commit: the author and a co-author, or the
// author and how many others.
func authors(cm git.Commit) string {
	switch len(cm.CoAuthors) {
	case 0:
		return cm.Author
	case 1:
		return cm.Author + " and " + cm.CoAuthors[0].Name
	}
	return cm.Author + " and " + count(len(cm.CoAuthors), "other")
}

func (a *app) treePane() {
	sideColumn(sidebarBackground, func() {
		a.toolbarPart(always, never, func() {
			a.repository()
			a.toolGroup("Sidebar Toolbar", func() {
				a.paneButton(sidebarIcon, &a.showTree, &a.collapsedTree, "Sidebar")
			})
		})
		a.navigatorBar()
	}, func() {
		type lists struct{ navigator, mode int }
		part(a, func() lists { return lists{a.navigator, a.mode} }, func(l lists) {
			switch {
			case l.navigator == navConversations:
				sideTitle("Conversations", func() {})
				a.conversationsPane()
			case l.mode == modeFiles:
				a.filesPane("Files", "Files", &a.allTree)
			default:
				a.filesPane("Changed Files", "Changes", &a.changeTree)
			}
		})
	})
}

// filesPane is the sidebar's files: the tree's, under title, over the
// field filtering them.
func (a *app) filesPane(title, label string, tree *pathTree) {
	several := func() bool { return len(a.together()) > 1 }
	// The lines the changes add and delete in all, as GitHub's pull
	// requests total them, or how many files the filter keeps; each
	// repository's own where the sidebar lists several.
	sideTitle(title, func() {
		mutedDetail(on(a, func() string {
			if several() || tree.keep == nil {
				return ""
			}
			kept, all := tree.filterCount()
			return fmt.Sprintf("%d of %s", kept, count(all, "file"))
		}))
		a.when(func() bool { return !several() && tree.keep == nil && tree == &a.changeTree && len(a.diffs) > 0 }, func() {
			a.lineCounts(func() (int, int) { return sumLines(a.diffs) })
		})
	})
	a.when(several, func() { a.memberTrees(label) }, func() { a.treeBody(tree, label, nil) })
	a.filterBar(&tree.filterState, tree)
}

// treeBody is the sidebar's tree, or what shows while it has no rows;
// pick, where not nil, runs as a file's row is clicked.
func (a *app) treeBody(tree *pathTree, label string, pick func()) {
	const (
		listed = iota
		empty
		waiting
	)
	part(a, func() int {
		switch {
		case tree.dirs == nil:
			return waiting
		case tree.keep != nil && len(tree.entries("")) == 0:
			return empty
		}
		return listed
	}, func(state int) {
		switch state {
		case waiting:
			loading()
		case empty:
			emptyNote("No Results")
		default:
			a.treeView(tree, label, pick)
		}
	})
}

// sidebarTree is the tree the sidebar lists in the mode.
func (a *app) sidebarTree() *pathTree {
	if a.mode == modeFiles {
		return &a.allTree
	}
	return &a.changeTree
}

// filterBar is the field at the bottom of the sidebar that filters its
// tree, as Xcode's navigator has: Down moves to the tree, Escape clears it.
func (a *app) filterBar(f *filterState, tree *pathTree) {
	if !a.nativeBar {
		ui.Divider()
	}
	ui.Row().Style(style.NoShrink(true), style.Width(style.Fill), style.Padding(sp(2))).Children(func() {
		// The system's search field, as Xcode's navigator filters with.
		field := ui.NativeSearchField(f.filter).Placeholder("Filter").Label("Filter Files").OnFieldKey(func(k ui.Key) bool {
			if k != ui.KeyDown {
				return false
			}
			tree.focusList()
			a.changed()
			return true
		}).Style(style.Width(style.Fill))
		f.field = field.Element
		ui.Watch(f.filter.Get, func(q, was string) {
			if q != was {
				a.changed()
			}
		})
		a.each(func() {
			if f.focus {
				f.focus = false
				field.Focus()
			}
		})
	})
}

// filterFiles puts the keys in the sidebar's filter field, showing the
// sidebar where it is hidden, as Filter Files asks.
func (a *app) filterFiles() {
	if !a.showTree {
		a.toggle(&a.showTree, &a.collapsedTree)
	}
	a.sidebarTree().focus = true
}

func (a *app) treeView(tree *pathTree, label string, pick func()) {
	tree.view(label, func(p string) ui.SourceListItem {
		it := a.treeItem(tree, p)
		if pick != nil && !tree.isDir(p) {
			it.OnClick = pick
		}
		return it
	}).Style(style.Grow(1), style.Width(style.Fill))
}

// treeItem describes a row of the tree, as the sidebar's list asks for it.
func (a *app) treeItem(tree *pathTree, p string) ui.SourceListItem {
	a.rev.Get()
	dark := a.theme.Get().Dark
	isFile := !tree.isDir(p)
	it := ui.SourceListItem{Title: tree.labels[p], Tooltip: itemPath(p)}
	it.Menu = func(m *ui.Menu) {
		if tree == &a.changeTree {
			a.readMenu(m, p)
			m.Separator()
			a.discardMenu(m, a.diffsUnder(p))
			if isGroup(p) {
				return
			}
			m.Separator()
		}
		a.fileMenu(m, itemPath(p), !isFile)
	}
	if isGroup(p) {
		// The lines its files add and delete, and how many of them are
		// read, as their diffs fold.
		diffs := a.diffsUnder(p)
		added, deleted := sumLines(diffs)
		it.Group, it.Tooltip = true, ""
		it.Badges = []ui.SourceListBadge{
			{Text: fmt.Sprintf("+%d", added), Color: statusColor("A"), Digits: true},
			{Text: fmt.Sprintf("−%d", deleted), Color: statusColor("D"), Digits: true},
			{Text: fmt.Sprintf("%d/%d", countRead(diffs), len(diffs)), Digits: true},
		}
		return it
	}
	if !isFile {
		// A click on a folder chooses it, and its arrow alone opens and
		// closes it, as AppKit's outline views keep the two apart.
		if icon := fileicons.FolderPicture(p, tree.open.Has(p), 16, dark); icon != nil {
			it.Image = icon
		} else {
			it.Symbol = "folder" // in the accent, as Finder's sidebar
		}
		return it
	}
	it.Image, it.Template = fileicons.Picture(p, 16, dark)
	// Read, as the diffs fold it away.
	it.Dimmed = tree == &a.changeTree && a.readFile(p)
	if ch, changed := a.changes[p]; changed {
		it.Badges = []ui.SourceListBadge{{Text: ch.Status, Color: statusColor(ch.Status), Bold: true}}
	}
	return it
}

// fileMenu is the part of a file's or a folder's context menu about where
// it is: its path to copy, it in Finder or in its editor, as the work tree
// has it, and its page on GitHub, as the commit shown has it.
func (a *app) fileMenu(m *ui.Menu, p string, isDir bool) {
	c := ui.Current()
	local := filepath.Join(a.repo, filepath.FromSlash(p))
	there := exists(local)
	m.Item("Copy Path").Icon(menuIcon("doc.on.doc")).OnClick(func() {
		c.WriteClipboard(p)
	})
	m.Item("Show in Finder").Icon(menuIcon("folder")).Disabled(!there).OnClick(func() {
		mygo.Shell.ShowItemInFolder(local)
	})
	if !isDir {
		m.Item("Open with External Editor").Icon(menuIcon("arrow.up.forward.app")).Disabled(!there).OnClick(func() {
			mygo.Shell.OpenPath(local)
		})
	}
	cm, ok := a.current()
	if a.github == "" || !ok || cm.Hash == git.Worktree {
		return
	}
	kind := "blob/"
	if isDir {
		kind = "tree/"
	}
	m.Separator()
	gone := a.mode == modeChanges && a.changes[p].Status == "D"
	m.Item("Open on GitHub").Icon(menuIcon("safari")).Disabled(gone).OnClick(func() {
		c.OpenURL(a.github + "/" + kind + git.Tip(cm.Hash) + "/" + p)
	})
}

// statusMark is the letter of a change, as Xcode's navigator shows it.
func statusMark(status func() string) {
	ui.Text(status).Style(style.FontSize(smallSize), style.FontWeight(600), style.TextColor(func() style.Color { return statusColor(status()) }), style.TextAlign(style.Center), style.Width(16), style.NoShrink(true))
}

// loading is a column whose content loads, as AppKit's spinning
// indicator in the middle.
func loading() {
	ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.Spinner().Label("Loading")
	})
}

func emptyNote[V ui.StringValue](note V) {
	ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.Text(note).Style(style.TextColor(style.Palette.TextMuted))
	})
}

func (a *app) codePane() {
	c := ui.Current()
	jumpBar(on(a, func() string { return a.openFile }), noPage, func() {
		a.navigationTools()
		mutedDetail(on(a, func() string {
			if a.picture == nil {
				return ""
			}
			return pictureSize(a.picture)
		}))
		a.when(func() bool { return a.preview != nil && a.codeNote == "" }, a.previewButton)
	}, func() {
		type body struct {
			note    string
			picture ui.ImageSource
			code    *editor.State
			preview *mdPreview
		}
		ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
			part(a, func() body {
				b := body{note: a.codeNote, picture: a.picture, code: a.code}
				if a.previewing() {
					b.preview = a.preview
				}
				return b
			}, func(b body) {
				switch {
				case b.note != "":
					emptyNote(b.note)
				case b.picture != nil:
					ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(sp(4))).Children(func() {
						ui.Image(func() ui.ImageSource { return b.picture }).Fit(ui.ScaleDown).Style(style.MaxWidth(style.Percent(100)), style.MaxHeight(style.Percent(100)))
					})
				case b.code == nil:
					emptyNote("No file selected")
				case b.preview != nil:
					a.previewView(b.preview)
				default:
					ui.Watch(func() *editor.Theme {
						a.rev.Get()
						return codeTheme(a.prefs().CodeTheme, c.Theme().Dark)
					}, func(theme, _ *editor.Theme) {
						b.code.Theme = theme
						b.code.Refresh()
					})
					view := editor.View(b.code).Style(style.Grow(1), style.Width(style.Fill))
					a.each(func() {
						if a.navigation.focus {
							a.navigation.focus = false
							view.Focus()
						}
					})
				}
			})
			a.definitionChoices()
		})
	})
}

// sync starts loading what the choices in the history, the trees and the
// mode ask for, once for each new choice.
func (a *app) sync() {
	a.checkNavigation()
	a.applyShot()
	if a.codexRunning() {
		a.ask.open = false
	}
	cm, ok := a.loadChosen()
	a.syncMembers()
	if !ok {
		return
	}
	switch a.mode {
	case modeChanges:
		// A file chosen in the tree shows its diff, read or not, folded or
		// not.
		if p := a.changeTree.chosen(); p != "" && !a.changeTree.isDir(p) && p != a.file && a.commitRow == a.loadedRow {
			a.file = p
			if d := a.diffOf[p]; d != nil {
				d.flipped = d.read
			}
			a.scrollToFile(p)
		}
		a.releaseFarDiffs()
	case modeFiles:
		if p := a.allTree.chosen(); p != "" && !a.allTree.isDir(p) && p != a.openFile {
			a.openFile = p
			a.loadText(cm.Hash, p)
		}
		a.configureNavigation()
		a.checkFileDependencies()
	}
}

// loadChosen starts loading the changes of the commit chosen in the
// history, and its files in the files mode, for the sidebar to list,
// and returns the commit loaded, or loading.
func (a *app) loadChosen() (git.Commit, bool) {
	a.changeTree.applyFilter()
	a.allTree.applyFilter()
	if a.commitRow >= 0 && a.commitRow < len(a.commits) && a.commitRow != a.loadedRow {
		if a.loadedRow >= 0 {
			a.navigator = navFiles // the entry chosen shows its changes
		}
		a.loadedRow = a.commitRow
		hash := a.commits[a.commitRow].Hash
		a.loadCommit(hash)
		if a.projects != nil {
			a.projects.keepEntry(a.repo, hash)
		}
	}
	cm, ok := a.current()
	if ok && a.mode == modeFiles && a.filesFor != a.loadedRow {
		a.filesFor = a.loadedRow
		a.loadFiles(cm.Hash)
	}
	return cm, ok
}

// current returns the commit whose changes are loaded, or loading.
func (a *app) current() (git.Commit, bool) {
	if a.loadedRow < 0 || a.loadedRow >= len(a.commits) {
		return git.Commit{}, false
	}
	return a.commits[a.loadedRow], true
}

// setMode switches the mode, showing in it the file the other showed.
func (a *app) setMode(mode int) {
	if mode == a.mode {
		return
	}
	a.cancelNavigation()
	a.mode = mode
	a.restoring = nil
	cm, ok := a.current()
	if !ok {
		return
	}
	switch mode {
	case modeFiles:
		if a.filesFor == a.loadedRow && a.file != a.openFile {
			a.openInFiles(cm.Hash, a.file)
		}
	case modeChanges:
		if _, ok := a.changes[a.openFile]; ok && a.openFile != a.file {
			a.changeTree.show(a.openFile) // which the diffs scroll to
		}
	}
}

// openInFiles shows the file in the files mode where the commit has it.
func (a *app) openInFiles(hash, p string) bool {
	if p == "" || (!a.allTree.has(p) && !(hash == git.Worktree && filepath.IsAbs(p))) {
		return false
	}
	a.openFile = p // first, for the tree's choice not to load it too
	a.showFileInTree(p)
	a.loadText(hash, p)
	return true
}

// background runs work off the UI thread, then the function it returns
// on it, to publish the result.
func (a *app) background(work func() func()) {
	if !a.inline {
		go func() { a.update(work()) }()
		return
	}
	publish := work()
	if a.holding {
		a.held = append(a.held, publish)
		return
	}
	publish()
	a.changed()
}

func (a *app) loadCommits() {
	a.background(func() func() {
		h := readHistory(a.repo)
		return func() {
			if h.err != nil {
				a.err = h.err.Error()
				return
			}
			a.commits, a.worktreeChanges, a.branch, a.github, a.branchURL = h.commits, h.changes, h.branch, h.github, h.branchURL
			a.canPush, a.behind, a.upstream, a.dirty = h.canPush, h.behind, h.upstream, len(h.changes)
			a.updateReviewSource(h.review, h.reviewErr)
			a.updateBranchReview(h.branchReview)
			a.readPullRequest(false)
			a.learnUsers(a.github)
			if len(h.commits) > 0 {
				a.commitRow = landingRow(h)
				if row, ok := a.keptRow(); ok {
					a.commitRow = row // as the user left it
				}
			}
		}
	})
}

func (a *app) loadCommit(hash string) {
	seeded := a.worktreeChanges
	a.worktreeChanges = nil
	a.background(func() func() {
		changes, err := seeded, error(nil)
		if hash != git.Worktree || changes == nil {
			changes, err = git.LoadChanges(a.repo, hash)
		}
		byPath, paths := changesByPath(changes)
		tree := foldGrouped(paths)
		return func() {
			if cm, ok := a.current(); !ok || cm.Hash != hash {
				return // another commit was chosen meanwhile
			}
			if err != nil {
				a.err = err.Error()
				return
			}
			a.changes = byPath
			a.changeTree.set(tree)
			a.openChanges(nil)
			a.resetDiffs()
			a.file = ""
			if len(a.diffs) > 0 {
				a.file = a.diffs[0].change.Path
				a.changeTree.show(a.file)
			}
			a.restoreFile()
		}
	})
}

// loadFiles lists the files of the commit for the files mode, keeping the
// file open where the commit has it too. The files and the text of the
// commit shown before stay until the new ones come, not to flash empty.
func (a *app) loadFiles(hash string) {
	nest := a.prefs().NestFiles
	a.background(func() func() {
		files, err := git.ListFiles(a.repo, hash)
		tree := foldFiles(files, nest)
		return func() {
			if cm, ok := a.current(); !ok || cm.Hash != hash || a.filesFor != a.loadedRow {
				return
			}
			if err != nil {
				a.err = err.Error()
				return
			}
			a.allTree.replace(tree)
			keep := a.openFile
			if keep == "" {
				keep = a.file
			}
			if !a.openInFiles(hash, keep) {
				a.openFile, a.code, a.picture, a.codeNote, a.preview = "", nil, nil, "", nil
				a.restoring = nil // the file kept is gone
			}
		}
	})
}

func (a *app) loadText(hash, p string) {
	a.cancelNavigation()
	a.textGen++
	gen, repo := a.textGen, a.repo
	a.background(func() func() {
		limit := maxTextSize // a text too large to show is not read whole
		if isPicture(p) {
			limit = 0
		}
		text, err := sourceText(repo, hash, p, limit)
		picture, note := fileView(p, text, err)
		var buf *editor.Buffer
		if note == "" && picture == nil {
			buf = codeBuffer(p, text)
		}
		return func() {
			cm, ok := a.current()
			if !a.closed && gen == a.textGen && p == a.openFile && ok && cm.Hash == hash {
				var (
					code    *editor.State
					preview *mdPreview
				)
				if buf != nil {
					code = codeOf(buf, a.prefs())
					if isMarkdown(p) {
						preview = a.newPreview(hash, p, text)
					}
				}
				a.code, a.picture, a.codeNote, a.preview = code, picture, note, preview
				a.codePath, a.codeHash = p, hash
				a.restoreCaret(p)
				a.placeCaret(hash, p, code)
			}
		}
	})
}

// openApp returns the app of the repository, with the authors' pictures.
func openApp(repo string) *app {
	a := newApp(repo)
	a.avatars = newAvatars()
	return a
}

// extendPath adds where Homebrew and users install tools to the PATH, after
// what is there, for git to find what it runs, as git-lfs's filters and
// hooks, and for gh: a Finder-launched app has the system's PATH alone.
func extendPath() {
	home, _ := os.UserHomeDir()
	have := filepath.SplitList(os.Getenv("PATH"))
	dirs := have
	for _, d := range []string{"/opt/homebrew/bin", "/opt/homebrew/sbin", "/usr/local/bin", filepath.Join(home, ".local", "bin"), filepath.Join(home, "go", "bin"), filepath.Join(home, ".vite-plus", "bin"), filepath.Join(home, ".volta", "bin")} {
		if !slices.Contains(have, d) && exists(d) {
			dirs = append(dirs, d)
		}
	}
	os.Setenv("PATH", strings.Join(dirs, string(os.PathListSeparator)))
}

// Run opens the window over the repository the folder in args holds, or
// the one the working directory is in, and runs the app until it quits;
// run as the command line tool, it opens the repository in the app.
func Run(args []string) {
	extendPath()
	if forward(args) {
		return
	}
	dir := "."
	if len(args) > 0 {
		dir = args[0]
	}
	// Opened from Finder, the app starts outside any repository, and
	// opens the last one instead, or asks for one.
	repo, err := git.RepoRoot(dir)
	if err != nil && len(args) > 0 {
		log.Fatal(err)
	}
	// Checks the releases on GitHub in the background, and offers new
	// versions in a window of native UI.
	mygo.Use(updater.Plugin)
	p := newProjects()
	useAppearance(p.prefs().Appearance) // from the first window
	// The icons load while the app starts, ready by its first window.
	icons := make(chan struct{})
	go func() {
		fileicons.FollowVSCode()
		fileicons.Warm()
		close(icons)
	}()
	// Folders opened from Finder, the Dock or File ▸ Open Recent.
	mygo.App.OnOpenFile(func(path string) {
		go p.openFolder(path, nil)
	})
	// A Mac app stays open without windows, and opens one again as its
	// Dock icon is clicked.
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			mygo.App.Show() // where it hid as inactive
			p.showWindow()
		}
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		p.quitting = true
		p.keepViews()
	})
	p.followApp()
	if p.prefs().MenuBar {
		useDock(false) // from the start, its icon never showing
	}
	mygo.App.WhenReady(func() {
		<-icons
		p.setMenu()
		p.setDockMenu()
		p.showMenuBar(p.prefs().MenuBar)
		p.followNetwork()
		switch {
		case err == nil:
			p.open(repo)
		case mygo.App.WasOpenedAtLogin() && p.prefs().MenuBar:
			// Opened as the user logged in, it waits in the menu bar.
		default:
			p.restore()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

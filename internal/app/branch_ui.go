package app

import (
	"cmp"
	"context"
	"fmt"
	"peek/internal/git"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// switcherState is the branch switcher's: a popover under the branch's
// name listing the branches or the open pull requests to check out, as
// the tab chosen has it, and a field to filter them, or to name a pull
// request by number or page.
type switcherState struct {
	open     bool
	tab      int // switchBranches or switchPulls, kept from one opening to the next
	query    string
	gen      int // counts the openings, to drop stale lists
	branches git.Branches
	listed   bool // the branches are read
	prs      []git.PullRequest
	prRepo   string // the page of the repository they are of, "" until known
	prsRead  bool
	prErr    string
	running  string // what is checked out meanwhile, "" for nothing
	err      string
	// moved is the row the arrows or the pointer moved to, for the query
	// movedFor; reveal scrolls it into view.
	moved    int
	movedFor string
	reveal   bool
	button   ui.Element // the branch's name, under which the switcher shows
}

// The switcher's tabs: the branches, local then remote, and the open pull
// requests, each list of its own for neither to bury the other.
const (
	switchBranches = iota
	switchPulls
)

// switchTarget is a row of the switcher: a branch, local or remote, or a
// pull request of the repository on GitHub whose page prRepo is; or a
// branch of another work tree, which opens there.
type switchTarget struct {
	branch   string
	remote   bool
	pr       int
	prRepo   string
	worktree string
}

func (s switchTarget) String() string {
	if s.pr > 0 {
		return "#" + strconv.Itoa(s.pr)
	}
	return s.branch
}

// branchLabel is the branch checked out, muted beside the project's name,
// which gives way to it when the toolbar is narrow; a click on it lists
// the branches and pull requests to switch to.
func (a *app) branchLabel() {
	a.when(func() bool { return a.branch != "" }, func() {
		branch := on(a, func() string { return a.branch })
		open := boundTo(a, &a.switcher.open)
		b := ui.ButtonBase().Style(style.Shrink(1), style.MinWidth(0), style.Padding(sp(0.5), sp(1.5)), style.Radius(radius), style.TextColor(style.Palette.TextMuted)).
			Label("Switch Branch").Tooltip(branch).
			Disabled(on(a, func() bool { return a.push.running || a.review.running || a.pull.running }))
		flat(b, open.Get)
		b.OnClick(a.do(a.toggleSwitcher))
		b.ContextMenu(func(m *ui.Menu) { copyBranchItem(m, a.branch) })
		b.Children(func() {
			ui.Row().Style(style.MinWidth(0), style.Gap(sp(1)), style.Align(style.Center)).Children(func() {
				branchIcon.show(12).Style(style.NoShrink(true))
				ui.Text(branch).Style(style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
			})
		})
		a.switcher.button = b
		if !a.native() {
			ui.Popover(b, open, func(ui.Element) { a.switcherPanel() })
		}
	})
}

// branchSwitcher shows the switcher under the branch's name in an
// NSPopover, where there are windows: under the toolbar's item where
// AppKit's toolbar shows.
func (a *app) branchSwitcher() {
	if !a.native() {
		return // in a popover of the view's (branchLabel)
	}
	if a.switcherPopover.height == 0 {
		// As tall as it lays out, from the first: it would grow from a
		// guess in sight.
		a.switcherPopover.height = a.switcherHeight()
	}
	a.popover(&a.switcherPopover, boundTo(a, &a.switcher.open), func() mygo.Rectangle {
		if a.nativeBar {
			r, _ := a.win.ToolbarItemBounds("branch")
			return r
		}
		b := a.switcher.button.Bounds()
		return mygo.Rectangle{X: int(b.X), Y: int(b.Y), Width: int(b.W), Height: int(b.H)}
	}, switcherWidth+2*popoverPadding, a.switcherPanel)
}

// switcherWidth is the width of the switcher's content, and
// switcherListHeight the height of its list: a fixed one, as Xcode's
// branch menu, for the popover to keep its size as the branches and pull
// requests load and as the tabs change, rather than jump.
const switcherWidth, switcherListHeight = 380, 360

// switcherHeight is the height of the switcher's popover as it lays out
// at the app's text size, its list being of a fixed height: the field and
// the tabs over it.
func (a *app) switcherHeight() int {
	h := switcherListHeight + 2*popoverPadding + 33
	if a.github != "" {
		h += 32
	}
	return h
}

// openSwitcher shows the switcher and reads again what it lists: the
// branches at once, the pull requests as GitHub answers.
func (a *app) openSwitcher() {
	s := &a.switcher
	s.open, s.query, s.err = true, "", ""
	s.moved, s.movedFor = 0, "\x00" // none moved to yet
	s.gen++
	gen, repo := s.gen, a.repo
	a.background(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		b, err := git.ListBranches(ctx, repo)
		return func() {
			if s.gen != gen {
				return
			}
			s.branches, s.listed = b, true
			if err != nil {
				s.err = err.Error()
			}
		}
	})
	if a.github == "" {
		s.prs, s.prsRead, s.prErr = nil, true, ""
		return
	}
	s.prsRead = s.prs != nil // the last ones show until the new come
	github := a.github
	a.background(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		// One repository for the list, the links and the checkouts, as a
		// fork's gh may take its upstream's.
		page := git.PullRepository(ctx, repo, github)
		prs, err := git.ListPullRequests(ctx, repo, page)
		return func() {
			if s.gen != gen {
				return
			}
			s.prsRead, s.prErr, s.prRepo = true, "", page
			if err != nil {
				s.prErr = err.Error()
				return
			}
			s.prs = prs
		}
	})
}

// matches are the rows the query keeps: the branches and pull requests
// it is part of, and the pull request it names first, where it names one.
func (a *app) matches() (local, remote []string, prs []git.PullRequest, named int) {
	s := &a.switcher
	q := strings.ToLower(strings.TrimSpace(s.query))
	has := func(text string) bool { return strings.Contains(strings.ToLower(text), q) }
	for _, b := range s.branches.Local {
		if has(b) {
			local = append(local, b)
		}
	}
	for _, b := range s.branches.Remote {
		if has(b) {
			remote = append(remote, b)
		}
	}
	if n, ok := git.ParsePullRequest(s.query, s.prRepo); ok && s.prRepo != "" {
		named = n
	}
	for _, pr := range s.prs {
		if pr.Number == named || (named == 0 && (has(pr.Title) || has(pr.Branch) || has(pr.Author.Login))) {
			prs = append(prs, pr)
		}
	}
	return local, remote, prs, named
}

// switchRow is a row of the switcher, under its heading.
type switchRow struct {
	target        switchTarget
	heading       string // the section it starts, "" for none
	icon          glyph
	title, detail string
	branch        string // the branch's name to copy, "" for none
}

// tab is the switcher's tab that shows: the branches where the
// repository is not on GitHub, which has no pull requests.
func (a *app) tab() int {
	if a.github == "" {
		return switchBranches
	}
	return a.switcher.tab
}

// rows lists what the query keeps of the tab, in the switcher's order:
// the local branches and the remote ones, or the open pull requests; and
// in either, first, the pull request the query names. preferred is the
// row Enter picks before the arrows move: the pull request named, else
// the first.
func (a *app) rows() (rows []switchRow, preferred int) {
	local, remote, prs, named := a.matches()
	heading := func(title string) func() string {
		first := true
		return func() string {
			if first {
				first = false
				return title
			}
			return ""
		}
	}
	if a.tab() == switchBranches {
		if named > 0 && a.github != "" {
			rows = append(rows, a.namedRow(named, prs))
		}
		h := heading("Branches")
		for _, b := range local {
			rows = append(rows, switchRow{target: a.localTarget(b), heading: h(), icon: branchIcon, title: b, branch: b})
		}
		h = heading("Remote Branches")
		for _, b := range remote {
			rows = append(rows, switchRow{target: switchTarget{branch: b, remote: true}, heading: h(), icon: branchIcon, title: b, branch: b})
		}
		return rows, 0
	}
	if named > 0 {
		return []switchRow{a.namedRow(named, prs)}, 0
	}
	for _, pr := range prs {
		rows = append(rows, pullRow(a.listedTarget(pr), pr))
	}
	return rows, 0
}

// namedRow is the row of the pull request the query names: as listed,
// or to check out by its number where none listed is it.
func (a *app) namedRow(named int, prs []git.PullRequest) switchRow {
	if i := slices.IndexFunc(prs, func(pr git.PullRequest) bool { return pr.Number == named }); i >= 0 {
		return pullRow(a.listedTarget(prs[i]), prs[i])
	}
	return switchRow{target: a.pullTarget(named), icon: pullIcon, title: fmt.Sprintf("Check out pull request #%d", named)}
}

func pullRow(target switchTarget, pr git.PullRequest) switchRow {
	detail := pr.Branch
	if pr.Draft {
		detail = "Draft · " + detail
	}
	return switchRow{target: target, icon: pullIcon, title: fmt.Sprintf("#%d %s", pr.Number, pr.Title), detail: detail, branch: pr.Branch}
}

// submitSwitch checks out the row highlighted, as Enter in the field does.
func (a *app) submitSwitch() {
	rows, preferred := a.rows()
	i := a.highlighted(len(rows), preferred)
	if i >= 0 {
		a.switchTo(rows[i].target)
	}
}

// highlighted is the row the arrows have moved to for the query, else the
// preferred one; -1 for no rows.
func (a *app) highlighted(n, preferred int) int {
	s := &a.switcher
	if s.movedFor != s.query || s.moved >= n {
		return min(preferred, n-1)
	}
	return s.moved
}

// moveHighlight moves the highlight by delta rows, round the ends, as the
// arrows in the field ask.
func (a *app) moveHighlight(delta int) {
	s := &a.switcher
	rows, preferred := a.rows()
	n := len(rows)
	if n == 0 {
		return
	}
	s.moved, s.movedFor = (a.highlighted(n, preferred)+delta+n)%n, s.query
	s.reveal = true
}

// localTarget is the local branch's row: the work tree it is checked out
// in, where another has it.
func (a *app) localTarget(branch string) switchTarget {
	if branch == a.branch {
		return switchTarget{branch: branch}
	}
	return switchTarget{branch: branch, worktree: a.switcher.branches.Worktrees[branch]}
}

// pullTarget is the row of a pull request of the repository listed.
func (a *app) pullTarget(number int) switchTarget {
	return switchTarget{pr: number, prRepo: a.switcher.prRepo}
}

// listedTarget is the row of a pull request listed: the work tree its
// branch is checked out in, where another has it, as git keeps gh from
// checking it out here too.
func (a *app) listedTarget(pr git.PullRequest) switchTarget {
	target := a.pullTarget(pr.Number)
	if pr.Branch != a.branch {
		target.worktree = a.switcher.branches.Worktrees[pr.Branch]
	}
	return target
}

// switchTo checks out the branch or the pull request, closing the
// switcher once it is, or showing in it why not. A branch of another
// work tree opens that work tree as a project instead.
func (a *app) switchTo(target switchTarget) {
	s := &a.switcher
	if target.worktree != "" {
		if s.running == "" && a.projects != nil {
			s.open = false
			a.projects.open(target.worktree)
		}
		return
	}
	if s.running != "" || a.push.running || a.review.running || a.pull.running || (target.pr == 0 && target.branch == a.branch) {
		if target.branch == a.branch {
			s.open = false
		}
		return
	}
	s.running, s.err = target.String(), ""
	repo := a.repo
	a.background(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		var err error
		if target.pr > 0 {
			err = git.CheckoutPullRequest(ctx, repo, target.prRepo, target.pr)
		} else {
			err = git.SwitchBranch(ctx, repo, target.branch, target.remote)
		}
		// The branch as the checkout left it, for the next choice to see
		// before the history is read again.
		branch := git.CurrentBranch(repo)
		return func() {
			s.running = ""
			if branch != "" {
				a.branch = branch
			}
			if err != nil {
				s.err, s.open = err.Error(), true // the reason shows where it was asked
			} else {
				s.open, a.landOnBranch = false, true
			}
			a.refresh()
		}
	})
}

// switcherPanel is the switcher's content: the tabs, the field, then the
// local branches and the remote ones, or the open pull requests, and a
// note of
// what is checked out or why it was not. As a menu, the row under the
// pointer or that the arrows move to is highlighted, which Enter checks
// out.
func (a *app) switcherPanel() {
	s := &a.switcher
	ui.Column().Style(style.Width(switcherWidth), style.Gap(sp(1))).Children(func() {
		a.when(func() bool { return a.github != "" }, func() {
			tab := bound(a, func() int { return s.tab }, func(tab int) {
				s.tab = tab
				s.moved, s.movedFor = 0, "\x00" // the highlight starts again at the top
			})
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(0, 0, sp(1), 0)).Children(func() {
				modeSwitch(tab, "Branches", "Pull Requests").Label("Show")
			})
		})
		ui.TextInput(boundTo(a, &s.query)).
			Placeholder(on(a, func() string {
				if a.tab() == switchPulls {
					return "Pull request title, branch, author, number or link"
				}
				return "Branch, or pull request number or link"
			})).OnTextKey(func(k ui.TextKey) bool {
			switch {
			case k.Mods == 0 && k.Key == ui.KeyDown:
				a.moveHighlight(1)
			case k.Mods == 0 && k.Key == ui.KeyUp:
				a.moveHighlight(-1)
			case k.Mods == 0 && k.Key == ui.KeyEnter:
				a.submitSwitch()
			default:
				return false
			}
			a.changed()
			return true
		}).Label("Branch or pull request").AutoFocus()

		lit := ui.NewMemo(on(a, func() switchTarget {
			rows, preferred := a.rows()
			if i := a.highlighted(len(rows), preferred); i >= 0 {
				return rows[i].target
			}
			return switchTarget{}
		}))
		ui.ScrollView().Style(style.Width(style.Fill), style.Height(switcherListHeight), style.NoShrink(true)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
				a.when(func() bool { return !s.listed && a.tab() == switchBranches }, func() { switcherLoading("Loading") })
				ui.For(on(a, func() []switchRow {
					rows, _ := a.rows()
					return rows
				}), func(row switchRow) switchTarget { return row.target }, func(row switchRow) { a.switcherRow(row, lit) })
				part(a, a.switcherEmpty, func(note string) {
					if note != "" {
						switcherNote(note)
					}
				})
				a.when(func() bool {
					_, _, _, named := a.matches()
					return a.tab() == switchPulls && named == 0 && !s.prsRead
				}, func() { switcherLoading("Loading pull requests") })
			})
		})
		part(a, func() [2]string { return [2]string{s.running, s.err} }, func(st [2]string) {
			switch running, err := st[0], st[1]; {
			case running != "":
				ui.Row().Style(style.Width(style.Fill), style.Gap(sp(1.5)), style.Align(style.Center), style.Padding(sp(1), sp(2))).Children(func() {
					ui.Spinner().Style(style.Width(12), style.Height(12)).Label("Checking out")
					ui.Text("Checking out "+running+"…").Style(style.FontSize(smallSize), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
				})
			case err != "":
				ui.Text(err).Style(style.FontSize(smallSize), textColor(systemRed), style.Padding(sp(1), sp(2)), style.Width(style.Fill)).Selectable()
			}
		})
	})
}

// switcherEmpty tells why the tab lists nothing, "" where it does, or
// loads.
func (a *app) switcherEmpty() string {
	s := &a.switcher
	if a.tab() != switchPulls {
		if rows, _ := a.rows(); len(rows) == 0 && s.listed {
			return "No branches match"
		}
		return ""
	}
	_, _, prs, named := a.matches()
	switch {
	case named > 0 || !s.prsRead:
	case s.prErr != "":
		return s.prErr
	case len(prs) == 0 && s.query != "":
		return "No pull requests match"
	case len(prs) == 0:
		return "No open pull requests"
	}
	return ""
}

func switcherLoading(label string) {
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(sp(2))).Children(func() { ui.Spinner().Label(label) })
}

func switcherHeading(title string) {
	ui.Text(title).Style(style.FontSize(smallSize), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Padding(sp(1.5), sp(2), sp(0.5), sp(2)))
}

func switcherNote(note string) {
	ui.Text(note).Style(style.FontSize(smallSize), style.TextColor(style.Palette.TextMuted), style.Padding(sp(1), sp(2)), style.Width(style.Fill))
}

// switcherRow is a row to check out, the branch checked out marked, and
// those of other work trees; in the accent where it is the one lit, as a
// menu's highlighted item, which the pointer moving on it makes it.
func (a *app) switcherRow(row switchRow, lit *ui.Memo[switchTarget]) {
	if row.heading != "" {
		switcherHeading(row.heading)
	}
	target, title, detail := row.target, row.title, row.detail
	isLit := func() bool { return lit.Get() == target }
	// ink is the color of a part of the row, which shows on the accent
	// where it is lit.
	ink := func(plain, onAccent style.Color) func() style.Color {
		return func() style.Color {
			if isLit() {
				return onAccent
			}
			return plain
		}
	}
	current := on(a, func() bool { return target.pr == 0 && !target.remote && target.branch == a.branch })
	tooltip := title
	if target.worktree != "" {
		detail, tooltip = "Worktree", title+"\nOpens the worktree at "+target.worktree
	}
	b := ui.ButtonBase().Style(style.Width(style.Fill), style.Padding(sp(1), sp(2)), style.Radius(radius), style.Background(ink(style.Transparent, style.Palette.Accent))).
		Label(title).Tooltip(tooltip).Disabled(on(a, func() bool { return a.switcher.running != "" || a.pull.running }))
	a.each(func() {
		if a.switcher.reveal && lit.Peek() == target {
			a.switcher.reveal = false
			// In the middle of the list, as the arrows move to it.
			b.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center})
		}
	})
	b.OnPointerMove(func(_, _ float32) {
		if lit.Peek() == target {
			return
		}
		rows, _ := a.rows()
		if i := slices.IndexFunc(rows, func(r switchRow) bool { return r.target == target }); i >= 0 {
			a.switcher.moved, a.switcher.movedFor = i, a.switcher.query
			a.changed()
		}
	})
	b.OnClick(a.do(func() { a.switchTo(target) }))
	if row.branch != "" || target.worktree != "" {
		b.ContextMenu(func(m *ui.Menu) {
			if row.branch != "" {
				copyBranchItem(m, row.branch)
			}
			if target.worktree != "" {
				m.Separator()
				m.Item("Remove Worktree…").Icon(menuIcon("trash")).Disabled(a.worktreeBusy()).OnClick(a.do(func() {
					a.switcher.open = false
					a.confirmRemoveWorktree(target.worktree, cmp.Or(row.branch, target.branch))
				}))
			}
		})
	}
	muted := ink(style.Palette.TextMuted, style.Palette.AccentText.Alpha(0.72))
	b.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(sp(2)), style.Align(style.Center)).Children(func() {
			row.icon.show(14).Style(style.NoShrink(true), style.TextColor(muted))
			ui.Text(title).Style(style.FontWeight(func() style.Weight {
				if current() {
					return 600
				}
				return 400
			}), style.TextColor(ink(style.Palette.Text, style.Palette.AccentText)), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.Shrink(1), style.MinWidth(0))
			if detail != "" {
				ui.Text(detail).Style(style.FontSize(smallSize), style.TextColor(muted), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(2), style.MinWidth(0), style.MaxWidth(150))
			}
			ui.Show(current, func() {
				checkIcon.show(12).Style(style.NoShrink(true), style.TextColor(ink(style.Palette.Accent, style.Palette.AccentText)))
			})
		})
	})
}

// copyBranchItem is the item of a branch's context menu that copies its
// name.
func copyBranchItem(m *ui.Menu, branch string) {
	c := ui.Current()
	m.Item("Copy Branch Name").Icon(menuIcon("doc.on.doc")).OnClick(func() {
		c.WriteClipboard(branch)
		c.Toast("Branch Name Copied")
	})
}

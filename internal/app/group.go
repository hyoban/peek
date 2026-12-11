package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A group is repositories the window shows together, as the projects of
// Xcode's workspace: the sidebar lists the files of each under its name,
// and the one whose file is chosen shows its diffs, history, terminal and
// Codex, as the toolbar and the menu bar act on it. Each repository is in
// one group at most, kept in the app's folder for the next launch.

// groupOf returns the group the repository is in, nil for none.
func (p *projects) groupOf(repo string) []string {
	for _, g := range p.groups {
		if slices.Contains(g, repo) {
			return g
		}
	}
	return nil
}

// together returns the projects the sidebar lists with this one, in the
// order they were added, this one among them; nil where it shows alone.
func (a *app) together() []*app {
	if a.projects == nil {
		return nil
	}
	g := a.projects.groupOf(a.repo)
	if len(g) < 2 {
		return nil
	}
	members := make([]*app, 0, len(g))
	for _, repo := range g {
		members = append(members, a.projects.app(repo))
	}
	return members
}

// add shows the repository in the window together with the project shown,
// and chooses it, as File ▸ Add Folder… does; it opens it alone where no
// project shows.
func (p *projects) add(repo string) {
	cur := p.cur
	if cur == nil || cur.repo == repo {
		p.open(repo)
		return
	}
	if !slices.Contains(p.groupOf(cur.repo), repo) {
		p.ungroup(repo)
		var g []string
		if i := p.groupIndex(cur.repo); i >= 0 {
			g = append(p.groups[i], repo)
			p.groups[i] = g
		} else {
			p.groups = append(p.groups, []string{cur.repo, repo})
		}
		p.saveGroups()
	}
	p.open(repo)
}

// remove takes the repository out of its group, the window showing it
// alone again among the projects open; the group's next shows where it
// showed.
func (p *projects) remove(repo string) {
	g := p.groupOf(repo)
	if g == nil {
		return
	}
	p.ungroup(repo)
	p.saveGroups()
	if p.cur != nil && p.cur.repo == repo {
		i := slices.Index(g, repo)
		rest := slices.Delete(slices.Clone(g), i, i+1)
		p.open(rest[min(i, len(rest)-1)])
	}
}

// ungroup takes the repository out of its group, which goes where one
// repository is left.
func (p *projects) ungroup(repo string) {
	i := p.groupIndex(repo)
	if i < 0 {
		return
	}
	g := slices.DeleteFunc(slices.Clone(p.groups[i]), func(r string) bool { return r == repo })
	if len(g) < 2 {
		p.groups = slices.Delete(p.groups, i, i+1)
		return
	}
	p.groups[i] = g
}

func (p *projects) groupIndex(repo string) int {
	return slices.IndexFunc(p.groups, func(g []string) bool { return slices.Contains(g, repo) })
}

// readGroups reads the groups kept, a line each, its repositories apart
// by tabs, of those that still exist.
func (p *projects) readGroups() [][]string {
	var groups [][]string
	for _, line := range p.readLines("groups") {
		var g []string
		for _, repo := range strings.Split(line, "\t") {
			if repo != "" && exists(repo) && !slices.Contains(g, repo) {
				g = append(g, repo)
			}
		}
		if len(g) > 1 {
			groups = append(groups, g)
		}
	}
	return groups
}

func (p *projects) saveGroups() {
	lines := make([]string, len(p.groups))
	for i, g := range p.groups {
		lines[i] = strings.Join(g, "\t")
	}
	p.writeList("groups", lines)
}

// chooseToAdd asks for a folder and shows the repository it is in with
// the project shown, asking again while the folder is in none.
func (p *projects) chooseToAdd() {
	win := p.win
	go func() {
		for {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent:      win,
				Title:       "Add Folder",
				ButtonLabel: "Add",
				Message:     "Choose a folder in a Git repository to show in this window",
				Directory:   true,
			})
			if err != nil || len(paths) == 0 {
				return
			}
			if p.addFolder(paths[0], win) {
				return
			}
		}
	}()
}

// takeLayout gives the project the columns, the mode and the terminal of
// the one shown before it, as the projects of a group share the window.
func (a *app) takeLayout(from *app) {
	a.showHistory, a.showTree = from.showHistory, from.showTree
	a.collapsedHistory, a.collapsedTree = from.collapsedHistory, from.collapsedTree
	a.historyWidth, a.treeWidth = from.historyWidth, from.treeWidth
	a.terminal.shown, a.terminal.height = from.terminal.shown, from.terminal.height
	a.split = from.split
	a.setMode(from.mode)
}

// syncMembers starts loading what the sidebar lists of the repositories
// shown together with this one: their files in the mode shown, filtered as
// the filter field asks. One whose file the user chose shows next.
func (a *app) syncMembers() {
	for _, m := range a.together() {
		if m == a {
			continue
		}
		m.setMode(a.mode)
		m.loadChosen()
		tree, query := m.sidebarTree(), a.sidebarTree().filter.Peek()
		if tree.filter.Peek() != query {
			tree.filter.Set(query)
		}
		tree.applyFilter()
		if m.choseInSidebar() {
			a.projects.next = m
		}
	}
}

// memberTrees lists in the sidebar the files of each repository of the
// group under its name, in the mode shown, filtered as the filter field
// asks: each repository's part as tall as the others'. A file chosen in
// another repository's shows that repository.
func (a *app) memberTrees(label string) {
	ui.For(on(a, a.together), func(m *app) *app { return m }, func(m *app) {
		tree := m.sidebarTree()
		folded := on(a, func() bool { return a.projects.isFolded(m.repo) })
		var pick func()
		if m != a {
			pick = func() {
				a.projects.next = m
				a.changed()
			}
			ui.Watch(tree.sel.Get, func(p, was string) {
				if p != was {
					a.changed()
				}
			})
		}
		ui.Column().Style(s.MinHeight(0), s.Width(s.Fill), s.Dynamic(func() s.Attr {
			if folded() {
				return s.NoShrink(true)
			}
			return s.Of(s.Grow(1), s.Basis(0))
		})).Children(func() {
			heading := ui.Row().Style(s.NoShrink(true), s.Width(s.Fill), s.Align(s.Center), s.Gap(sp(2)), s.Padding(sp(2), sp(4), sp(1), sp(4))).Tooltip(m.repo)
			// A click on the name folds the repository's files away, or
			// shows them again, as the sections of Finder's sidebar.
			heading.KeepFocus().OnClick(a.do(func() { a.projects.fold(m.repo, !a.projects.isFolded(m.repo)) }))
			heading.ContextMenu(func(menu *ui.Menu) {
				menu.Item("Discard All Changes…").Icon(menuIcon("arrow.uturn.backward")).Disabled(!m.discardable()).OnClick(a.do(func() {
					m.confirmDiscard(m.diffs)
				}))
				menu.Separator()
				menu.Item("Remove from Window").Icon(menuIcon("minus.circle")).OnClick(a.do(func() {
					a.projects.remove(m.repo)
				}))
			})
			heading.Children(func() {
				chevronIcon.show(10).Style(s.NoShrink(true), s.TextColor(s.Palette.TextMuted), s.Rotate(func() float32 { return foldAngle(folded()) }))
				color := s.Palette.TextMuted
				if m == a {
					color = s.Palette.Text // the repository shown
				}
				ui.Text(on(a, func() string { return a.projects.label(m.repo) })).Style(s.FontSize(smallSize), s.FontWeight(700), s.TextColor(color), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0)).TruncateMiddle()
				a.when(func() bool { return m.mode == modeChanges && len(m.diffs) > 0 }, func() {
					a.lineCounts(func() (int, int) { return sumLines(m.diffs) })
				})
			})
			type body struct {
				folded bool
				note   string
			}
			part(a, func() body {
				b := body{folded: folded(), note: m.err}
				if b.note == "" && m.mode == modeChanges && tree.dirs != nil && len(tree.dirs[""]) == 0 && tree.keep == nil {
					b.note = "No Changes"
				}
				return b
			}, func(b body) {
				switch {
				case b.folded:
				case b.note != "":
					emptyNote(b.note)
				default:
					m.treeBody(tree, label, pick)
				}
			})
		})
	})
}

// showNext shows the project of the group the user chose a file of in the
// sidebar, which keeps the keys.
func (p *projects) showNext() {
	next := p.next
	if next == nil {
		return
	}
	p.next = nil
	next.sidebarTree().toList = true
	p.open(next.repo)
}

// isFolded reports whether the sidebar hides the repository's files under
// its name.
func (p *projects) isFolded(repo string) bool {
	return slices.Contains(p.folded, repo)
}

// fold hides the repository's files in the sidebar under its name, or
// shows them again, kept for the next launch.
func (p *projects) fold(repo string, fold bool) {
	if p.isFolded(repo) == fold {
		return
	}
	if fold {
		p.folded = append(p.folded, repo)
	} else {
		p.folded = slices.DeleteFunc(p.folded, func(r string) bool { return r == repo })
	}
	p.writeList("folded", p.folded)
}

// choseInSidebar reports whether the user chose a file in the sidebar that
// the project does not show yet.
func (a *app) choseInSidebar() bool {
	tree := a.sidebarTree()
	p := tree.chosen()
	if p == "" || tree.isDir(p) {
		return false
	}
	if a.mode == modeFiles {
		return p != a.openFile
	}
	return p != a.file && a.commitRow == a.loadedRow
}

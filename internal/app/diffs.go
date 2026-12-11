package app

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"peek/internal/fileicons"
	"peek/internal/filekind"
	"peek/internal/git"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// fileDiff is the diff of one file of the commit, loaded as its rows come
// into view.
type fileDiff struct {
	change  git.Change
	state   *editor.DiffState
	picture *pictureDiff // the diff of a changed picture, in place of state
	note    string       // why the diff does not show
	loading bool
	stale   bool // the file may have changed since it loaded
	// patch marks a diff of the patch's lines alone, as of a file too
	// large to show whole, whose lines are not numbered as the file's.
	patch bool
	deps  dependencyNotes // what npmx found of a manifest's new text
	read  bool            // marked read: its diff folds away under its header
	// flipped marks a diff shown the other way from its mark by a click
	// on its header: a read one shown, or one not read folded.
	flipped bool
	// mounted counts the rows showing it, which its diff is kept for.
	mounted int
}

// folded reports whether the diff folds away under its header.
func (d *fileDiff) folded() bool { return d.read != d.flipped }

// diffRowKey keys a file's row of the stacked diffs.
type diffRowKey struct {
	header bool
	path   string
}

// The stacked diffs list the commit's message first, then two rows a
// file: its header, pinned at the top while its diff scrolls under it,
// then its diff.
func diffFile(row int) int   { return max(row-1, 0) / 2 }
func headerRow(file int) int { return file*2 + 1 }
func isHeader(row int) bool  { return row%2 == 1 }

// resetDiffs lists the files changed, in the tree's order, their diffs
// not loaded yet, scrolled to the top.
func (a *app) resetDiffs() {
	a.diffs = nil
	a.diffGen++
	for _, p := range a.changeTree.files() {
		a.diffs = append(a.diffs, a.newDiff(a.changes[p]))
	}
	a.indexDiffs()
	a.diffList, a.diffScroll, a.diffPending = nil, ui.NewScrollState(), -1
	a.scrollTarget, a.settledFirst = -1, -1
}

// newDiff is the diff of a changed file of the commit, read where it was
// marked so, or else where it is a test, docs or generated, as the user
// chose.
func (a *app) newDiff(ch git.Change) *fileDiff {
	read, ok := a.read[a.readKey(ch.Path)]
	if !ok {
		read = a.prefs().FoldKinds && filekind.Of(ch.Path) != filekind.Code
	}
	return &fileDiff{change: ch, read: read}
}

// openChanges opens the change tree's folders but those it had before,
// known, which stay as they were, and the groups of tests, docs and
// generated files, which start closed as their diffs start read.
func (a *app) openChanges(known map[string][]string) {
	t := &a.changeTree
	for dir := range t.dirs {
		if _, ok := known[dir]; ok || dir == "" {
			continue
		}
		if !isGroup(dir) || dir == groupPrefix+filekind.Names[filekind.Code] || !a.prefs().FoldKinds {
			t.open.Add(dir)
		}
	}
	t.choose(t.chosen()) // whose row the folders opened move
}

func (a *app) indexDiffs() {
	a.diffOf = make(map[string]*fileDiff, len(a.diffs))
	for _, d := range a.diffs {
		a.diffOf[d.change.Path] = d
	}
	a.groupDiffs = map[string][]*fileDiff{}
	for _, item := range a.changeTree.dirs[""] {
		if isGroup(item) {
			a.groupDiffs[item] = a.filesDiffs(a.changeTree.filesUnder(item))
		}
	}
}

// readKey is the key of the file's mark in the commit shown, and of its
// comments.
func (a *app) readKey(p string) string {
	cm, _ := a.current()
	return a.entryKey(cm.Hash) + "\x00" + p
}

// entryKey is the key of the marks and comments of the commit: for the
// branch's changes, the branch's and where it left, which its new commits
// keep.
func (a *app) entryKey(hash string) string {
	if base, _, ok := git.SplitRange(hash); ok {
		return base + ".." + a.branch
	}
	return hash
}

// setRead marks the file's diff read or not, for as long as the app runs.
func (a *app) setRead(d *fileDiff, read bool) {
	d.read, d.flipped = read, false
	if a.read == nil {
		a.read = map[string]bool{}
	}
	a.read[a.readKey(d.change.Path)] = read
}

// diffsUnder returns the diffs of the files the item of the change tree
// holds: a group's or a folder's, or a file's own.
func (a *app) diffsUnder(item string) []*fileDiff {
	t := &a.changeTree
	if !t.isDir(item) {
		return a.filesDiffs([]string{item})
	}
	if diffs, ok := a.groupDiffs[item]; ok {
		return diffs
	}
	return a.filesDiffs(t.filesUnder(item))
}

// filesDiffs returns the diffs of these files.
func (a *app) filesDiffs(files []string) []*fileDiff {
	var diffs []*fileDiff
	for _, p := range files {
		if d := a.diffOf[p]; d != nil {
			diffs = append(diffs, d)
		}
	}
	return diffs
}

// lineCounts shows the lines added and deleted, green and red as GitHub's.
func (a *app) lineCounts(counts func() (added, deleted int)) {
	for _, n := range []struct {
		status string
		text   func() string
	}{
		{"A", func() string { added, _ := counts(); return fmt.Sprintf("+%d", added) }},
		{"D", func() string { _, deleted := counts(); return fmt.Sprintf("−%d", deleted) }},
	} {
		ui.Text(on(a, n.text)).Style(style.FontSize(smallSize), style.Font(monoFamily), style.TextColor(func() style.Color { return statusColor(n.status) }), style.SingleLine(true), style.NoShrink(true))
	}
}

// sumLines adds up the lines the changes of these diffs add and delete.
func sumLines(diffs []*fileDiff) (added, deleted int) {
	for _, d := range diffs {
		added += d.change.Added
		deleted += d.change.Deleted
	}
	return added, deleted
}

// countRead counts the diffs read among these.
func countRead(diffs []*fileDiff) int {
	n := 0
	for _, d := range diffs {
		if d.read {
			n++
		}
	}
	return n
}

// readMenu marks the files of the item of the change tree read, or not,
// all at once.
func (a *app) readMenu(m *ui.Menu, item string) {
	diffs := a.diffsUnder(item)
	n := countRead(diffs)
	m.Item("Mark as Viewed").Icon(menuIcon("eye")).Disabled(n == len(diffs)).OnClick(a.do(func() {
		for _, d := range diffs {
			a.setRead(d, true)
		}
	}))
	m.Item("Mark as Not Viewed").Icon(menuIcon("eye.slash")).Disabled(n == 0).OnClick(a.do(func() {
		for _, d := range diffs {
			a.setRead(d, false)
		}
	}))
}

// readFile reports whether the file's diff is marked read.
func (a *app) readFile(p string) bool {
	d := a.diffOf[p]
	return d != nil && d.read
}

func (a *app) diffIndex(p string) int {
	for i, d := range a.diffs {
		if d.change.Path == p {
			return i
		}
	}
	return -1
}

// heldLines is how many lines the diffs keep loaded at most, both sides
// counted: past it, those farthest from the view let theirs go, to load
// again as they come back into view, as a change of thousands of long
// files would else keep them all once scrolled through.
var heldLines = 1_000_000

// releaseFarDiffs lets the diffs farthest from the view go, past
// heldLines, but those near it or with what a reload would lose: lines
// selected, a comment being written, or the change gone to.
func (a *app) releaseFarDiffs() {
	lines := func(d *fileDiff) int { return d.state.Old.LineCount() + d.state.New.LineCount() }
	total := 0
	var loaded []int
	for i, d := range a.diffs {
		if d.state != nil {
			total += lines(d)
			loaded = append(loaded, i)
		}
	}
	if total <= heldLines {
		return
	}
	first, last := a.visibleRows()
	lo, hi := diffFile(first)-2, diffFile(last-1)+2
	distance := func(i int) int { return max(lo-i, i-hi, 0) }
	slices.SortFunc(loaded, func(i, j int) int { return distance(j) - distance(i) })
	for _, i := range loaded {
		d := a.diffs[i]
		if total <= heldLines || distance(i) == 0 {
			return
		}
		if _, selected := d.state.SelectedLines(); selected || d.mounted > 0 || d.loading || a.change.file == d.change.Path ||
			slices.ContainsFunc(a.commentsOf(d), func(cm *comment) bool { return cm.editing }) {
			continue
		}
		total -= lines(d)
		d.state, d.stale = nil, false
	}
}

// visibleRows are the rows of the diffs in view, from first until before
// last, none before the list is laid out.
func (a *app) visibleRows() (first, last int) {
	if a.diffList == nil {
		return 0, 0
	}
	return a.diffList.Visible()
}

// scrollDiffs scrolls the row of the diffs to the top, once they show.
func (a *app) scrollDiffs(row int) {
	if a.diffList == nil {
		a.diffPending = row
		return
	}
	a.diffList.ScrollTo(row, style.Start)
}

// scrollToFile shows the file's diff at the top of the column, as a click
// on it in the tree asks: the first's with the message over it, the top
// of the column, as the message, a pull request's read later, would
// otherwise grow above it, out of sight.
func (a *app) scrollToFile(p string) {
	if i := a.diffIndex(p); i >= 0 {
		a.scrollTarget = i
		row := headerRow(i)
		if i == 0 {
			row = 0
		}
		a.scrollDiffs(row)
	}
}

// followScroll chooses in the tree the file at the top of the column as
// the user scrolls, once a scroll the tree asked for has come. It runs as
// the diffs scroll.
func (a *app) followScroll() {
	first, last := a.visibleRows()
	if len(a.diffs) == 0 || last <= first || a.diffScroll.Scrolling() { // gliding to a change (markChange)
		return
	}
	if a.scrollTarget >= 0 {
		row := headerRow(a.scrollTarget)
		a.scrollTarget = -1
		if row >= first && row < last {
			a.settledFirst = first
			return
		}
	}
	if first == a.settledFirst {
		return
	}
	a.settledFirst = -1
	i := diffFile(first)
	if i < 0 || i >= len(a.diffs) {
		return
	}
	if p := a.diffs[i].change.Path; p != a.file {
		a.file = p
		a.changeTree.show(p)
		a.changed()
	}
}

// diffItem is a row of the stacked diffs: of a file, or the message.
type diffItem struct {
	key diffRowKey
	d   *fileDiff
}

// diffItems are the rows of the stacked diffs.
func (a *app) diffItems() []diffItem {
	items := make([]diffItem, 0, len(a.diffs)*2+1)
	items = append(items, diffItem{})
	for _, d := range a.diffs {
		p := d.change.Path
		items = append(items, diffItem{diffRowKey{true, p}, d}, diffItem{diffRowKey{false, p}, d})
	}
	return items
}

func (a *app) diffPane() {
	any := func() bool { return len(a.diffs) > 0 }
	jumpBar(on(a, func() string {
		cm, _ := a.current()
		return cm.Subject
	}), on(a, func() string { return a.github }), func() {
		a.when(any, func() {
			mutedDetail(on(a, func() string { return count(len(a.diffs), "file") }))
			a.commentsButton()
			a.toolGroup("Diff Toolbar", func() {
				a.changeButtons()
				a.layoutButton()
			})
		})
	}, func() {
		type shown struct {
			any bool
			gen int
		}
		part(a, func() shown { return shown{any(), a.diffGen} }, func(s shown) {
			if !s.any {
				emptyNote("No changes")
				return
			}
			a.diffsView()
		})
	})
}

// diffsView is the list of the stacked diffs, where it was before another
// mode showed.
func (a *app) diffsView() {
	// The same rows are not given again as the rest of the state changes,
	// as the file chosen does while the diffs scroll: the list forgets how
	// high its rows are with rows given, and a touchpad scrolling it then
	// pulls at an end it isn't at.
	rows := ui.NewMemoFunc(on(a, a.diffItems), slices.Equal[[]diffItem])
	list := ui.List(rows, func(it diffItem) diffRowKey { return it.key }, func(it diffItem, _ ui.ListRow) {
		switch {
		case it.d == nil:
			a.commitMessage()
		case it.key.header:
			a.diffHeader(it.d)
		default:
			a.diffBody(it.d)
		}
	}).Header(func(it diffItem) bool { return it.key.header })
	list.TrackScroll(a.diffScroll).Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Label("Diffs")
	a.diffList = list
	ui.OnCleanup(func() {
		if a.diffList == list {
			a.diffList = nil
		}
	})
	if row := a.diffPending; row >= 0 {
		a.diffPending = -1
		a.scrollDiffs(row)
	}
	ui.Watch(a.diffScroll.Y, func(_, _ float32) {
		a.followScroll()
		a.releaseFarDiffs()
	})
}

// commitMessage is the first row of the diffs, as Mail shows a message's
// header over it: who made the commit and when, its hash, and its message,
// to read at a glance, its subject being the jump bar's. The work tree has
// none, and the branch's changes their pull request's, where there is one.
func (a *app) commitMessage() {
	type message struct {
		pull *git.BranchPull
		hash string
	}
	part(a, func() message {
		cm, ok := a.current()
		if pr := a.shownPull(); pr != nil {
			return message{pull: pr}
		}
		if !ok || git.IsRange(cm.Hash) {
			return message{hash: git.Worktree}
		}
		return message{hash: cm.Hash}
	}, func(m message) {
		if m.pull != nil {
			a.pullHeader(m.pull)
			return
		}
		cm, ok := a.current()
		if !ok || m.hash == git.Worktree {
			// A line, not nothing, for the list to keep its place by it at the
			// top: a pull request's header, read later, then grows down from
			// it, not up out of sight.
			ui.Row().Style(style.Width(style.Fill), style.Height(1))
			return
		}
		a.messageView(cm)
	})
}

// messageView is commitMessage's of a commit.
func (a *app) messageView(cm git.Commit) {
	c := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Gap(sp(3)), style.Padding(sp(3), sp(4), sp(4), sp(4))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(sp(4)), style.Align(style.Start)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(sp(1.5))).Children(func() {
				a.personLine(git.Person{Name: cm.Author, Email: cm.Email}, "")
				for _, co := range cm.CoAuthors {
					a.personLine(co, "Co-author")
				}
			})
			ui.Column().Style(style.NoShrink(true), style.Align(style.End), style.Gap(sp(0.5))).Children(func() {
				ui.Text(cm.Time.Format("Monday, January 2, 2006 at 15:04")).Style(style.FontSize(smallSize), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
				if len(cm.Tags) > 0 {
					commitTags(cm.Tags)
				}
				ui.Text(cm.Short).Style(style.FontSize(smallSize), style.Font(monoFamily), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).
					Tooltip(cm.Hash).ContextMenu(func(m *ui.Menu) {
					m.Item("Copy Commit Hash").Icon(menuIcon("number")).OnClick(func() {
						c.WriteClipboard(cm.Hash)
						c.Toast("Commit Hash Copied")
					})
				})
			})
		})
		if body := strings.TrimSpace(cm.Body); body != "" {
			ui.Text(body).Style(style.TextColor(style.Palette.Text), style.Width(style.Fill)).Selectable()
		}
	})
}

// commitTags are the tags on a commit, each in a capsule of its own.
func commitTags(tags []string) {
	c := ui.Current()
	ui.Row().Style(style.Gap(sp(1)), style.Align(style.Center)).Children(func() {
		for _, tag := range tags {
			ui.Row().Style(style.Gap(sp(1)), style.Align(style.Center), style.Padding(0, sp(1.5)), style.Radius(999), style.Background(style.Palette.TextMuted.Alpha(0.12)), style.TextColor(style.Palette.TextMuted)).Tooltip("Tag " + tag).
				ContextMenu(func(m *ui.Menu) {
					m.Item("Copy Tag Name").Icon(menuIcon("tag")).OnClick(func() {
						c.WriteClipboard(tag)
						c.Toast("Tag Name Copied")
					})
				}).Children(func() {
				tagIcon.show(10).Style(style.NoShrink(true))
				ui.Text(tag).Style(style.FontSize(smallSize), style.FontWeight(500), style.SingleLine(true))
			})
		}
	})
}

// diffHeaderHeight is the height of a file's bar, pinned over its diff,
// which the diff's find bar and the match it finds show below.
const diffHeaderHeight = 32

// selectedLines are the lines of a diff selected by their numbers, ok
// where there are any to refer to.
type selectedLines struct {
	editor.DiffLineRange
	ok bool
}

func (d *fileDiff) selected() selectedLines {
	if d.state == nil || d.patch {
		return selectedLines{}
	}
	r, ok := d.state.SelectedLines()
	return selectedLines{r, ok}
}

// diffHeader is a file's bar, pinned while its diff scrolls.
func (a *app) diffHeader(d *fileDiff) {
	p := d.change.Path
	dir, name := path.Split(p)
	bar := ui.Row().Style(style.Width(style.Fill), style.Height(diffHeaderHeight), style.Align(style.Center), style.Gap(sp(2)), style.Padding(0, sp(4)), style.Background(style.Palette.Surface), style.BorderColor(style.Palette.Border.Alpha(0.6)), style.BorderWidth(0, 0, 1))
	bar.ContextMenu(func(m *ui.Menu) {
		a.readMenu(m, p)
		m.Separator()
		a.linesMenu(m, d)
		m.Separator()
		a.discardMenu(m, []*fileDiff{d})
		m.Separator()
		a.fileMenu(m, p, false)
	})
	// A click on a file's bar folds its diff or shows it again, as
	// GitHub's do, leaving its mark as it was. The arrow, not a pointing
	// hand, tells it, as the hand is for links on a Mac.
	bar.KeepFocus().OnClick(a.do(func() { d.flipped = !d.flipped }))
	bar.Children(func() {
		chevronIcon.show(10).Style(style.NoShrink(true), style.TextColor(style.Palette.TextMuted), style.Rotate(on(a, func() float32 {
			return foldAngle(d.folded())
		})))
		fileicons.View(p, 16, style.Palette.TextMuted, style.Color{})
		// The name first, then where it is, as Xcode's jump bar.
		ui.Text(name).Style(style.FontWeight(600), style.SingleLine(true), style.NoShrink(true))
		ui.Text(on(a, func() string {
			if d.change.Old != p {
				return "from " + d.change.Old
			}
			return strings.TrimSuffix(dir, "/")
		})).Style(style.FontSize(smallSize), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0)).TruncateMiddle()
		part(a, d.selected, func(r selectedLines) {
			if r.ok {
				a.linesButton(d, r.DiffLineRange)
			}
		})
		a.when(func() bool { return d.state != nil }, func() {
			a.lineCounts(func() (int, int) {
				if d.state == nil {
					return 0, 0
				}
				return d.state.Stats()
			})
		})
		statusMark(on(a, func() string { return d.change.Status }))
		// Marked read, as GitHub's Viewed, which folds the diff away.
		ui.Checkbox(bound(a, func() bool { return d.read }, func(read bool) { a.setRead(d, read) }), "Viewed").Style(style.FontSize(smallSize), style.NoShrink(true))
	})
}

// foldAngle turns the chevron of what folds: down while it shows, and to
// the side while it is folded.
func foldAngle(folded bool) float32 {
	if folded {
		return -90
	}
	return 0
}

func (a *app) diffBody(d *fileDiff) {
	d.mounted++
	ui.OnCleanup(func() { d.mounted-- })
	ui.Watch(on(a, func() bool {
		return (d.state == nil && d.picture == nil && d.note == "" || d.stale) && !d.loading
	}), func(load, _ bool) {
		if load {
			a.loadDiff(d) // for its counts too, where it is read
		}
	})
	type body struct {
		folded  bool
		split   bool // DiffView takes its layout as it is made
		note    string
		picture *pictureDiff
		state   *editor.DiffState
	}
	part(a, func() body {
		if d.folded() {
			return body{folded: true}
		}
		return body{split: a.split, note: d.note, picture: d.picture, state: d.state}
	}, func(b body) {
		switch {
		case b.folded:
			ui.Row().Style(style.Width(style.Fill), style.Height(0))
		case b.note != "":
			ui.Text(b.note).Style(style.TextColor(style.Palette.TextMuted), style.Padding(sp(4), sp(3)))
		case b.picture != nil:
			pictureDiffView(b.picture)
		case b.state == nil:
			ui.Row().Style(style.Width(style.Fill), style.Padding(sp(4), sp(3))).Children(func() { ui.Spinner().Label("Loading") })
		default:
			a.followDiff(d)
			// The room below is the column's: a diff as high as its lines
			// (FitContent) takes its height with its padding, which would
			// cover its last line.
			ui.Column().Style(style.Width(style.Fill), style.Padding(0, 0, sp(4))).Children(func() {
				editor.DiffView(b.state).Style(style.Width(style.Fill))
			})
		}
	})
}

// loadDiff reads the file's texts and diffs them off the UI thread.
func (a *app) loadDiff(d *fileDiff) {
	d.loading, d.stale = true, false
	cm, _ := a.current()
	gen := a.diffGen
	shown := d.state // which a reload updates where it is
	ch := d.change   // a refresh may change its counts meanwhile
	prefs := a.prefs()
	a.background(func() func() {
		// A text too large to show is not read whole: its patch shows.
		limit := maxTextSize
		if isBitmap(ch.Path) {
			limit = 0
		}
		before, after, err := git.FileTextsAtMost(a.repo, cm.Hash, ch, limit)
		if isBitmap(ch.Path) && before != after {
			picture, note := decodePictures(ch.Path, before, after)
			return func() {
				d.loading = false
				if gen == a.diffGen {
					d.note, d.picture = note, picture
				}
			}
		}
		note := textNote(before, after)
		if errors.Is(err, git.ErrTooLarge) {
			note = tooLarge
		}
		if note == "" && before == after {
			note = "Only the file's mode changed"
		}
		// A file too large to show whole shows its patch's lines.
		var patch *editor.FilePatch
		if note == tooLarge {
			patch = filePatch(a.repo, cm.Hash, ch)
		}
		// The texts shown are compared here, a long file's being long to
		// read back.
		oldSame, newSame := false, false
		if shown != nil && note == "" && patch == nil {
			oldSame, newSame = shown.Old.String() == before, shown.New.String() == after
		}
		var state *editor.DiffState
		if patch != nil || note == "" && shown == nil {
			if patch != nil {
				before, after, note = "", "", ""
			}
			state = &editor.DiffState{
				Old:        codeBuffer(ch.Path, before),
				New:        codeBuffer(ch.Path, after),
				Layout:     a.diffLayout(),
				FitContent: true,
				// Long lines wrap, as Xcode's do: a diff that scrolled
				// sideways would drift with the slant of every vertical
				// swipe on a touchpad, the list taking the swipe's height
				// and the diff under the pointer its width.
				Wrap: true,
				// A click expands 20 unchanged lines, as GitHub's: 100 ran
				// past the view, and the change with them.
				ExpansionLines:   20,
				IgnoreWhitespace: prefs.IgnoreWhitespace,
				Font:             prefs.codeFont(),
				Theme:            codeTheme(prefs.CodeTheme, false), // the window's appearance's as it shows
			}
			if patch != nil {
				state.SetPatch(*patch)
			}
			state.Stats() // diffs the texts here rather than in a frame
		}
		return func() {
			d.loading = false
			if gen != a.diffGen {
				return // another commit was chosen meanwhile
			}
			d.patch = patch != nil
			if d.patch {
				d.note, d.state = "", state
				return
			}
			if note == "" && d.state != nil {
				// The diff shown follows its texts, keeping its place
				// and the lines expanded.
				if d.state != shown {
					oldSame, newSame = false, false
				}
				if !oldSame {
					resetText(d.state.Old, before)
				}
				if !newSame {
					resetText(d.state.New, after)
				}
				d.note = ""
				return
			}
			if note == "" && state == nil {
				d.stale = true // its diff went meanwhile, and loads anew
				return
			}
			d.note, d.state = note, state
		}
	})
}

// resetText puts the text in the buffer where it differs.
func resetText(b *editor.Buffer, text string) {
	if b.String() != text {
		b.Reset(text)
	}
}

const (
	maxTextSize  = 8 << 20
	maxPatchSize = 4 << 20
)

const tooLarge = "This file is too large to show"

// filePatch reads the patch of the change to a file, nil where it has
// none of lines to show or is too large too.
func filePatch(repo, hash string, ch git.Change) *editor.FilePatch {
	out, err := git.Patch(repo, hash, ch, maxPatchSize)
	if err != nil {
		return nil
	}
	files, err := editor.ParsePatch(out)
	if err != nil || len(files) != 1 || files[0].Binary || len(files[0].Hunks) == 0 {
		return nil
	}
	return &files[0]
}

// monoFamily is the font of code: MonoLisa where it is installed, else
// the system's monospaced font.
const monoFamily = "MonoLisaCode, MonoLisa Variable, monospace"

// textNote tells why these texts do not show, "" where they do.
func textNote(texts ...string) string {
	for _, text := range texts {
		if isBinary(text) {
			return "Binary file"
		}
	}
	for _, text := range texts {
		if len(text) > maxTextSize {
			return tooLarge
		}
	}
	return ""
}

func isBinary(text string) bool {
	return strings.IndexByte(text[:min(len(text), 8000)], 0) >= 0
}

// codeBuffer holds a file's text, highlighted as its language is.
func codeBuffer(p, text string) *editor.Buffer {
	buf := editor.NewBuffer(text)
	buf.SetLanguage(editor.LanguageFor(p))
	return buf
}

// newCode shows a file's text, its imports folded away, as they are
// seldom what a file is read for.
func newCode(p, text string) *editor.State { return codeOf(codeBuffer(p, text), defaultSettings) }

// codeOf shows the text of a buffer made off the UI thread, as a long
// file's takes a while to, wrapped and its imports folded as the user
// chose.
func codeOf(buf *editor.Buffer, s settings) *editor.State {
	st := &editor.State{Buffer: buf, ReadOnly: true, SoftWrap: s.WrapLines, Font: s.codeFont(), Theme: codeTheme(s.CodeTheme, false)}
	if s.FoldImports {
		st.FoldImports()
	}
	return st
}

// count says how many of a noun: "1 file", "3 files".
func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

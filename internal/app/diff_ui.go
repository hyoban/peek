package app

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"time"

	"peek/internal/definition"
	"peek/internal/git"
	"peek/internal/review"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The diffs only show: no change is reverted, kept or staged from them.

// diffLayout is how the diffs lay out their texts: side by side, or the
// new one with the lines deleted above where they were.
func (a *app) diffLayout() editor.DiffLayout {
	if a.split {
		return editor.DiffSplit
	}
	return editor.DiffUnified
}

// layoutButton switches the diffs between side by side and one over the
// other, its icon the layout a click shows.
func (a *app) layoutButton() {
	label := on(a, func() string {
		if a.split {
			return "Show Unified"
		}
		return "Show Side by Side"
	})
	ui.Button("").Style(style.NoShrink(true)).Label(label).Tooltip(label).Children(func() {
		a.when(func() bool { return a.split }, func() { unifiedIcon.show(16) }, func() { splitIcon.show(16) })
	}).OnClick(a.do(func() { a.split = !a.split }))
}

// followDiff keeps the options of a file's diff that shows as the window
// has them (configure).
func (a *app) followDiff(d *fileDiff) {
	c := ui.Current()
	type state struct {
		rev   int
		theme *editor.Theme
		width float32
	}
	ui.Watch(func() state {
		return state{a.rev.Get(), codeTheme(a.prefs().CodeTheme, c.Theme().Dark), a.diffWidth()}
	}, func(s, _ state) {
		if d.state != nil {
			a.configure(d, s.theme, s.width)
		}
	})
}

// configure sets the options of a file's diff that follow the window: its
// theme and its layout, the lines selected by their numbers, the comments
// asked for at the gutter, and what shows under lines, in a column width
// wide.
func (a *app) configure(d *fileDiff, theme *editor.Theme, width float32) {
	st := d.state
	layout, selects := a.diffLayout(), !d.patch // a patch's lines are not numbered as the file's, for references
	changed := st.Layout != layout || st.Theme != theme || st.LineSelection != selects || st.PinnedTop != diffHeaderHeight
	st.Layout, st.Theme, st.LineSelection, st.PinnedTop = layout, theme, selects, diffHeaderHeight
	if st.RenderAnnotation == nil {
		st.RenderAnnotation = func(an editor.DiffAnnotation) { a.annotation(d, an) }
		st.OnLineSelection = func(editor.DiffLineRange) { a.changed() }
		if !d.patch {
			st.OnGutterButton = func(r editor.DiffLineRange) {
				a.addComment(d, r)
				a.changed()
			}
		}
		changed = true
	}
	a.checkDiffDependencies(d)
	if annotations := a.annotations(d, width); !slices.Equal(annotations, st.Annotations) {
		st.Annotations, changed = annotations, true
	}
	if changed {
		st.Refresh()
	}
}

// changeMark is a change of the diffs, the hunk of a file's, as Next and
// Previous Change step through them.
type changeMark struct {
	file string
	hunk int // in the file's Hunks; lastHunk for its last, once it loads
	// reveal scrolls it into view once its diff shows, and n counts the
	// changes gone to.
	reveal bool
	n      int
}

const lastHunk = -2

// hunkCount counts the changes of a file's diff that Next Change stops
// at: its hunks, or the file itself where it shows no lines; -1 where it
// has not loaded yet.
func hunkCount(d *fileDiff) int {
	switch {
	case d.state != nil:
		return len(d.state.Hunks())
	case d.note != "" || d.picture != nil:
		return 1
	}
	return -1
}

// goChange goes to the next change of the diffs, or the previous with
// step -1, from the one gone to last, or from the top of the file at the
// top where the user scrolled away: the next file's first where the file
// has no more, skipping those folded.
func (a *app) goChange(step int) {
	if len(a.diffs) == 0 {
		return
	}
	i, h := a.diffIndex(a.change.file), a.change.hunk
	if i < 0 || a.change.file != a.file {
		i, h = max(a.diffIndex(a.file), 0), -1
		if step < 0 {
			h = 0
		}
	}
	if h == lastHunk {
		h = max(hunkCount(a.diffs[i]), 0)
	}
	for {
		d := a.diffs[i]
		if !d.folded() {
			n := hunkCount(d)
			if n < 0 {
				a.markChange(i, h+step)
				return
			}
			if next := h + step; next >= 0 && next < n {
				a.markChange(i, next)
				return
			}
		}
		i += step
		if i < 0 || i >= len(a.diffs) {
			return // none further, as at the last change
		}
		h = -1
		if step < 0 {
			h = lastHunk
			if n := hunkCount(a.diffs[i]); n >= 0 {
				h = n
			}
		}
	}
}

// markChange goes to hunk h of the i'th diff, the file's first or its
// last where it has not loaded yet: its file at the top, and the hunk in
// view once its diff shows.
func (a *app) markChange(i, h int) {
	d := a.diffs[i]
	if hunkCount(d) < 0 {
		h = max(h, 0)
		if h > 0 {
			h = lastHunk
		}
	}
	a.change = changeMark{file: d.change.Path, hunk: h, reveal: true, n: a.change.n + 1}
	a.file = d.change.Path
	a.changeTree.show(d.change.Path)
	first, last := a.visibleRows()
	if body := headerRow(i) + 1; d.state == nil || body < first || body >= last {
		a.scrollTarget = i
		a.scrollDiffs(headerRow(i))
	}
	if d.state == nil && hunkCount(d) >= 0 {
		a.change.reveal = false // a file without lines: its header is the change
	}
}

// revealKey keys the annotation that scrolls the change gone to into
// view, findingKey a finding of the review's, commentKey a comment and
// dependencyKey what npmx found of a dependency: each tells what its
// annotation shows, which shows anew as it changes.
type (
	revealKey  struct{ n int }
	findingKey struct {
		i int
		f review.Finding
	}
	commentKey    struct{ cm *comment }
	dependencyKey struct {
		i        int
		severity definition.Severity
		message  string
	}
)

// revealAnnotation is the annotation over the change gone to, where its
// diff shows: under the line before it, the change at the top of the file being under the file's header.
func (a *app) revealAnnotation(d *fileDiff) (editor.DiffAnnotation, bool) {
	m := &a.change
	if m.n == 0 || m.file != d.change.Path || d.state == nil {
		return editor.DiffAnnotation{}, false
	}
	hunks := d.state.Hunks()
	if m.hunk == lastHunk || m.hunk >= len(hunks) {
		m.hunk = len(hunks) - 1
	}
	if m.hunk < 0 || hunks[m.hunk].NewStart == 0 {
		if m.reveal {
			m.reveal = false
			if i := a.diffIndex(d.change.Path); i >= 0 {
				a.scrollDiffs(headerRow(i))
			}
		}
		return editor.DiffAnnotation{}, false
	}
	return editor.DiffAnnotation{Side: editor.DiffNew, Line: hunks[m.hunk].NewStart - 1, Key: revealKey{m.n}}, true
}

// changeButtons go to the previous and the next change, as Xcode's
// arrows of its comparison do.
func (a *app) changeButtons() {
	for _, b := range []struct {
		label string
		step  int
		angle float32
	}{{"Previous Change", -1, 180}, {"Next Change", 1, 0}} {
		ui.Button("").Style(style.NoShrink(true)).Label(b.label).Tooltip(b.label).Children(func() {
			chevronIcon.show(12).Style(style.Rotate(b.angle))
		}).OnClick(a.do(func() { a.goChange(b.step) }))
	}
}

// lineReference names lines of a file's diff as an editor or an agent
// takes them: path:10-20, a deleted line's path as it was.
func lineReference(ch git.Change, r editor.DiffLineRange) string {
	p, lines := ch.Path, fmt.Sprint(r.Start+1)
	if r.End > r.Start {
		lines += fmt.Sprintf("-%d", r.End+1)
	}
	if r.Side == editor.DiffOld {
		return ch.Old + ":" + lines + " (before)"
	}
	return p + ":" + lines
}

// lineLink is the address of lines of a commit's diff on GitHub, as its
// commit page anchors them, or the branch's comparing page for its
// changes: L for the old side's, R for the new one's.
func lineLink(github, hash string, ch git.Change, r editor.DiffLineRange) string {
	page := "commit/" + hash
	if base, head, ok := git.SplitRange(hash); ok {
		page = "compare/" + base + "..." + head
	}
	side := "R"
	if r.Side == editor.DiffOld {
		side = "L"
	}
	anchor := fmt.Sprintf("%s%d", side, r.Start+1)
	if r.End > r.Start {
		anchor += fmt.Sprintf("-%s%d", side, r.End+1)
	}
	return fmt.Sprintf("%s/%s#diff-%x%s", github, page, sha256.Sum256([]byte(ch.Path)), anchor)
}

// linesButton is the lines selected by their numbers in the file's
// header, which a click copies a reference to.
func (a *app) linesButton(d *fileDiff, r editor.DiffLineRange) {
	c := ui.Current()
	label := fmt.Sprintf("Line %d", r.Start+1)
	if r.End > r.Start {
		label = fmt.Sprintf("Lines %d–%d", r.Start+1, r.End+1)
	}
	b := ui.ButtonBase().Style(style.NoShrink(true), style.Padding(sp(0.5), sp(1.5)), style.Radius(radius), style.TextColor(style.Palette.Accent)).Label("Copy Reference to " + label).Tooltip("Copy Reference to " + label)
	flat(b, nil)
	b.OnClick(func() {
		c.WriteClipboard(lineReference(d.change, r))
		c.Toast("Reference Copied")
	})
	b.ContextMenu(func(m *ui.Menu) { a.linesMenu(m, d) })
	b.Children(func() { ui.Text(label).Style(style.FontSize(smallSize), style.FontWeight(600), style.SingleLine(true)) })
}

// linesMenu is the part of a file's menu about the lines selected by
// their numbers: a reference to copy, their place on GitHub, a comment.
func (a *app) linesMenu(m *ui.Menu, d *fileDiff) {
	c := ui.Current()
	if d.state == nil || d.patch {
		return
	}
	r, ok := d.state.SelectedLines()
	m.Item("Copy Reference to Lines").Icon(menuIcon("doc.on.doc")).Disabled(!ok).OnClick(func() {
		c.WriteClipboard(lineReference(d.change, r))
		c.Toast("Reference Copied")
	})
	cm, _ := a.current()
	online := ok && a.github != "" && cm.Hash != git.Worktree
	m.Item("Copy GitHub Link to Lines").Icon(menuIcon("link")).Disabled(!online).OnClick(func() {
		c.WriteClipboard(lineLink(a.github, cm.Hash, d.change, r))
		c.Toast("Link Copied")
	})
	m.Item("Open Lines on GitHub").Icon(menuIcon("safari")).Disabled(!online).OnClick(func() {
		c.OpenURL(lineLink(a.github, cm.Hash, d.change, r))
	})
	m.Item("Comment on Lines").Icon(menuIcon("text.bubble")).Disabled(!ok).OnClick(a.do(func() {
		a.addComment(d, r)
	}))
}

// comment is the user's note on lines of a diff, kept while the app runs,
// to copy as a prompt for an agent with what it is about.
type comment struct {
	lines   editor.DiffLineRange
	text    string
	draft   string
	editing bool
}

func (a *app) commentsOf(d *fileDiff) []*comment { return a.comments[a.readKey(d.change.Path)] }

// addComment starts a comment under the lines, or edits the one there.
func (a *app) addComment(d *fileDiff, r editor.DiffLineRange) {
	key := a.readKey(d.change.Path)
	for _, cm := range a.comments[key] {
		if cm.lines == r {
			cm.editing, cm.draft = true, cm.text
			return
		}
	}
	if a.comments == nil {
		a.comments = map[string][]*comment{}
	}
	a.comments[key] = append(a.comments[key], &comment{lines: r, editing: true})
}

func (a *app) deleteComment(d *fileDiff, cm *comment) {
	key := a.readKey(d.change.Path)
	a.comments[key] = slices.DeleteFunc(a.comments[key], func(o *comment) bool { return o == cm })
}

// hasComments reports whether the commit shown has comments written.
func (a *app) hasComments() bool {
	cm, _ := a.current()
	prefix := a.entryKey(cm.Hash) + "\x00"
	for key, cms := range a.comments {
		if strings.HasPrefix(key, prefix) && slices.ContainsFunc(cms, func(c *comment) bool { return c.text != "" }) {
			return true
		}
	}
	return false
}

// shownComments lists the comments on the diffs shown, in their order and
// their lines', those still drafted left out.
func (a *app) shownComments() (diffs []*fileDiff, comments []*comment) {
	if !a.hasComments() {
		return nil, nil // asked at each change, which a walk of every diff would slow
	}
	for _, d := range a.diffs {
		cms := slices.Clone(a.commentsOf(d))
		slices.SortStableFunc(cms, func(x, y *comment) int { return x.lines.Start - y.lines.Start })
		for _, cm := range cms {
			if cm.text != "" {
				diffs, comments = append(diffs, d), append(comments, cm)
			}
		}
	}
	return diffs, comments
}

// commentsPrompt is the comments on the diffs shown as a prompt: each
// comment under the reference to its lines and their text, quoted.
func (a *app) commentsPrompt() string {
	diffs, comments := a.shownComments()
	var b strings.Builder
	for i, cm := range comments {
		d := diffs[i]
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(lineReference(d.change, cm.lines) + "\n")
		if d.state != nil {
			buf := d.state.New
			if cm.lines.Side == editor.DiffOld {
				buf = d.state.Old
			}
			for l := cm.lines.Start; l <= cm.lines.End && l < buf.LineCount(); l++ {
				b.WriteString("> " + strings.TrimRight(buf.Line(l), "\r\n") + "\n")
			}
		}
		b.WriteString(cm.text)
	}
	return b.String()
}

// commentsButton tells how many comments the diffs shown have, and copies
// them as a prompt.
func (a *app) commentsButton() {
	number := func() int {
		_, comments := a.shownComments()
		return len(comments)
	}
	a.when(func() bool { return number() > 0 }, func() {
		c := ui.Current()
		label := on(a, func() string { return count(number(), "comment") })
		b := ui.ButtonBase().Style(style.NoShrink(true), style.Padding(sp(0.5), sp(1.5)), style.Radius(radius), style.TextColor(style.Palette.TextMuted)).Label(label).Tooltip("Copy the comments as a prompt")
		flat(b, nil)
		b.Menu(func(m *ui.Menu) {
			m.Item("Copy Comments").Icon(menuIcon("doc.on.doc")).OnClick(func() {
				c.WriteClipboard(a.commentsPrompt())
				c.Toast("Comments Copied")
			})
			m.Separator()
			m.Item("Delete Comments").Icon(menuIcon("trash")).OnClick(a.do(func() {
				cm, _ := a.current()
				for key := range a.comments {
					if strings.HasPrefix(key, a.entryKey(cm.Hash)+"\x00") {
						delete(a.comments, key)
					}
				}
			}))
		})
		b.Children(func() {
			ui.Row().Style(style.Gap(sp(1)), style.Align(style.Center)).Children(func() {
				commentIcon.show(13).Style(style.NoShrink(true))
				ui.Text(label).Style(style.FontSize(smallSize), style.SingleLine(true))
			})
		})
	})
}

// findings are those of the review shown that are about the file's diff:
// the uncommitted changes' where the review was of them, the branch's
// changes' where it was of those, else the commits' at the head it was of.
func (a *app) findings(d *fileDiff) []review.Finding {
	r := &a.review
	cm, ok := a.current()
	if r.result == nil || r.stale || !ok || d.patch {
		return nil
	}
	if r.base == "" && cm.Hash != git.Worktree || r.base != "" && git.Tip(cm.Hash) != r.head ||
		(r.scope == review.BranchScope) != git.IsRange(cm.Hash) && r.base != "" {
		return nil
	}
	var fs []review.Finding
	for _, f := range r.result.Findings {
		if f.Path == d.change.Path {
			fs = append(fs, f)
		}
	}
	return fs
}

// Annotations sit a little apart from the lines around them, a card of
// smallSize text in each.
const (
	annotationMargin = 4
	annotationPad    = 8
	annotationGap    = 4
	commentBarHeight = 18
	commentInput     = 72
	commentButtons   = 24
)

// annotationWidth is the width of the text of the annotations of a diff,
// at most: the diffs' column, less a gutter and the card's insets, half of
// it side by side.
func (a *app) annotationWidth(column float32) float32 {
	w := column - 72
	if a.split {
		w /= 2
	}
	return max(w-2*annotationPad-24, 120)
}

// annotations lists what shows under the lines of the diff: the review's
// findings, what npmx found of the dependencies added, the comments, and
// what scrolls the change gone to into view.
func (a *app) annotations(d *fileDiff, column float32) []editor.DiffAnnotation {
	st := d.state
	var list []editor.DiffAnnotation
	w := a.annotationWidth(column)
	text := func(s string, weight style.Weight) float32 {
		return ui.ShapeText(s, style.Of(style.FontSize(smallSize), style.FontWeight(weight)), w).Height
	}
	card := func(h float32) float32 { return h + 2*annotationMargin + 2*annotationPad }
	for i, f := range a.findings(d) {
		line := f.Line - 1
		if line < 0 || line >= st.New.LineCount() {
			continue
		}
		h := card(text(findingTitle(f), 600) + annotationGap + text(f.Body, 400))
		list = append(list, editor.DiffAnnotation{Side: editor.DiffNew, Line: line, Height: h, Key: findingKey{i, f}})
	}
	for i, f := range dependencyFindings(d) {
		h := card(text(f.Message, 400))
		list = append(list, editor.DiffAnnotation{Side: editor.DiffNew, Line: f.Range.Start.Line, Height: h, Key: dependencyKey{i, f.Severity, f.Message}})
	}
	for _, cm := range a.commentsOf(d) {
		h := card(commentBarHeight + annotationGap + text(cm.text, 400))
		if cm.editing {
			h = card(commentInput + annotationPad + commentButtons)
		}
		list = append(list, editor.DiffAnnotation{Side: cm.lines.Side, Line: cm.lines.End, Height: h, Key: commentKey{cm}})
	}
	if an, ok := a.revealAnnotation(d); ok {
		list = append(list, an)
	}
	return list
}

func findingTitle(f review.Finding) string { return fmt.Sprintf("[P%d] %s", f.Priority, f.Title) }

// annotation builds what shows under a line of the diff.
func (a *app) annotation(d *fileDiff, an editor.DiffAnnotation) {
	switch k := an.Key.(type) {
	case revealKey:
		// A box a little over the change, lined up with the top of the
		// view, under the pinned header, gliding there as the user steps
		// from change to change.
		box := ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(-56), style.Width(1), style.Height(1))
		if a.change.reveal && k.n == a.change.n {
			a.change.reveal = false
			// Once the scroll to its file has come, and the diff has placed
			// the box at its line.
			ui.OnCleanup(ui.Current().After(20*time.Millisecond, func() {
				box.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Start, Animation: &ui.Smooth})
			}))
		}
	case findingKey:
		findingCard(k.f)
	case dependencyKey:
		dependencyCard(k.severity, k.message)
	case commentKey:
		a.commentCard(d, k.cm)
	}
}

// annotationCard is the card of an annotation, a bar of color at its
// start, as GitHub's review comments sit under their lines.
func annotationCard[V style.ColorValue](bar V, build func()) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(annotationMargin, sp(4), annotationMargin, annotationMargin)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(annotationGap), style.Padding(annotationPad, annotationPad, annotationPad, annotationPad+3), style.Radius(radius), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).Children(func() {
			ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0), style.Width(3), style.Background(bar))
			build()
		})
	})
}

// findingCard is a finding of the review under its line, red where it
// fails the review, orange for a minor one.
func findingCard(f review.Finding) {
	color := systemOrange
	if f.Priority < 3 {
		color = systemRed
	}
	annotationCard(func() style.Color { return system(color) }, func() {
		ui.Text(findingTitle(f)).Style(style.FontSize(smallSize), style.FontWeight(600), style.TextColor(style.Palette.Text), style.Width(style.Fill)).Selectable()
		ui.Text(f.Body).Style(style.FontSize(smallSize), style.TextColor(style.Palette.Text), style.Width(style.Fill)).Selectable()
	})
}

// commentCard is a comment under its lines: its text, or a field to write
// it in, Return with Command saving it and Escape leaving it as it was.
func (a *app) commentCard(d *fileDiff, cm *comment) {
	annotationCard(style.Palette.Accent, func() {
		a.when(func() bool { return cm.editing }, func() { a.commentField(d, cm) }, func() {
			ui.Row().Style(style.Width(style.Fill), style.Height(commentBarHeight), style.Align(style.Center), style.Gap(sp(1))).Children(func() {
				ui.Text("Comment").Style(style.FontSize(smallSize), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.Grow(1))
				ui.Button("Edit").Style(style.FontSize(smallSize)).OnClick(a.do(func() { cm.editing, cm.draft = true, cm.text }))
				ui.Button("Delete").Style(style.FontSize(smallSize)).OnClick(a.do(func() { a.deleteComment(d, cm) }))
			})
			ui.Text(on(a, func() string { return cm.text })).Style(style.FontSize(smallSize), style.TextColor(style.Palette.Text), style.Width(style.Fill)).Selectable()
		})
	})
}

// commentField is the field a comment is written in.
func (a *app) commentField(d *fileDiff, cm *comment) {
	save := func(text string) {
		cm.text, cm.editing = strings.TrimSpace(text), false
		if cm.text == "" {
			a.deleteComment(d, cm)
		}
		a.changed()
	}
	cancel := func() {
		cm.editing = false
		if cm.text == "" {
			a.deleteComment(d, cm)
		}
		a.changed()
	}
	ui.TextArea(boundTo(a, &cm.draft)).Placeholder("Leave a comment").OnTextKey(func(k ui.TextKey) bool {
		switch {
		case k.Key == ui.KeyEnter && k.Mods == ui.Cmd:
			save(k.Text())
			return true
		case k.Key == ui.KeyEscape && k.Mods == 0:
			cancel()
			return true
		}
		return false
	}).Style(style.FontSize(smallSize), style.Width(style.Fill), style.Height(commentInput)).Label("Comment Text").AutoFocus()
	ui.Row().Style(style.Width(style.Fill), style.Height(commentButtons), style.Gap(sp(2)), style.Justify(style.End), style.Align(style.Center)).Children(func() {
		ui.Button("Cancel").OnClick(cancel)
		ui.PrimaryButton("Comment").Disabled(on(a, func() bool { return strings.TrimSpace(cm.draft) == "" })).OnClick(func() { save(cm.draft) })
	})
}

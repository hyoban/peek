package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"peek/internal/definition"
	"peek/internal/git"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type definitionClient interface {
	Definition(context.Context, string, string, int) ([]definition.Location, error)
	Hover(context.Context, string, string, int, int) (definition.Hover, error)
	Restart()
	Close()
}

type filePlace struct {
	path       string // repository-relative, or absolute for files outside the tree
	start, end definition.Position
	scroll     float64
	restore    bool
}

type navigationSource struct {
	code    *editor.State
	version uint64
	gen     int
	path    string
}

type navigationState struct {
	client        definitionClient
	cancel        context.CancelFunc
	seq           int
	source        *navigationSource
	busy          bool
	note          string
	targets       []definition.Location
	back, forward []filePlace
	focus         bool
	// hovers counts the hovers asked for, the last of which shows.
	hovers atomic.Int64
}

func (a *app) worktreeFiles() bool {
	cm, ok := a.current()
	return !a.closed && ok && cm.Hash == git.Worktree && a.commitRow == a.loadedRow && a.mode == modeFiles && a.shownConversation() == nil
}

func (a *app) readableSource() bool {
	return a.worktreeFiles() && a.code != nil && a.codePath == a.openFile && a.codeHash == git.Worktree && a.codeNote == ""
}

func (a *app) canDefine() bool {
	return a.readableSource() && !a.previewing() && definition.Language(a.openFile) != ""
}

func (a *app) configureNavigation() {
	if a.code == nil {
		return
	}
	offered := a.code.OnDefinition != nil
	defer func() {
		if offered != (a.code.OnDefinition != nil) {
			a.code.Refresh() // for the pointer over a name to tell
		}
	}()
	a.code.OnDefinition = nil
	a.code.OnHover = nil
	a.code.ContextMenu = nil
	switch {
	case a.canDefine():
		a.code.OnDefinition = func(offset int) { a.goDefinition(offset); a.changed() }
		a.code.OnHover = a.hover
		a.code.ContextMenu = func(m *ui.Menu) {
			m.Item("Go to Definition").Icon(menuIcon("arrow.right")).OnClick(a.do(func() {
				a.goDefinition(a.code.Cursor())
			}))
		}
	case a.canOpenPackage():
		a.code.OnDefinition = func(offset int) { a.goPackage(offset, false); a.changed() }
		a.code.OnHover = a.packageHover
		a.code.ContextMenu = func(m *ui.Menu) {
			m.Item("Go to Definition").Icon(menuIcon("arrow.right")).OnClick(a.do(func() {
				a.goPackage(a.code.Cursor(), false)
			}))
			m.Item("Open Package on npmx").Icon(menuIcon("safari")).OnClick(a.do(func() {
				a.goPackage(a.code.Cursor(), true)
			}))
		}
	}
}

func (a *app) navigationSource() navigationSource {
	return navigationSource{code: a.code, version: a.code.Buffer.Version(), gen: a.textGen, path: a.openFile}
}

func (a *app) sourceIs(s navigationSource) bool {
	return a.readableSource() && a.code == s.code && a.openFile == s.path && a.textGen == s.gen && a.code.Buffer.Version() == s.version
}

func (a *app) cancelNavigation() {
	n := &a.navigation
	if n.cancel != nil {
		n.cancel()
		n.cancel = nil
	}
	n.seq++
	n.busy, n.source, n.targets, n.note = false, nil, nil, ""
}

// Servers have no unsaved documents between queries. A repository refresh
// restarts them too, for changes in unopened files and config, at the
// next lookup or hover: one the refresh cut short would show nothing, as
// the first hover did while the window's first fetch wrote to .git.
func (a *app) restartDefinitions() {
	if a.navigation.client != nil {
		a.navigation.client.Restart()
	}
}

func (a *app) invalidateDefinitions() {
	a.cancelNavigation()
	if a.navigation.client != nil {
		a.navigation.client.Close()
		a.navigation.client = nil
	}
}

func (a *app) checkNavigation() {
	n := &a.navigation
	if n.source != nil && !a.sourceIs(*n.source) {
		a.cancelNavigation()
	}
	if cm, ok := a.current(); ok && (cm.Hash != git.Worktree || a.commitRow != a.loadedRow) {
		n.back, n.forward = nil, nil
	}
}

func (a *app) goDefinition(offset int) {
	if !a.canDefine() {
		return
	}
	a.cancelNavigation()
	n := &a.navigation
	if n.client == nil {
		n.client = definition.New(a.repo)
	}
	client, source, seq := n.client, a.navigationSource(), n.seq
	text := a.code.Buffer.String()
	path := a.sourcePath(a.openFile)
	timeout := 45 * time.Second
	if definition.Language(path) == "kotlin" {
		// The first lookup imports the Gradle/Maven project before resolving.
		timeout = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	n.cancel, n.source, n.busy, n.note = cancel, &source, true, "Finding definition…"
	a.background(func() func() {
		locations, err := client.Definition(ctx, path, text, offset)
		cancel()
		return func() {
			if seq != a.navigation.seq || !a.sourceIs(source) {
				return
			}
			n := &a.navigation
			n.busy, n.cancel = false, nil
			switch {
			case err != nil:
				n.note = "Could not find definition: " + err.Error()
			case len(locations) == 0:
				n.note = "No definition found"
			case len(locations) == 1:
				a.openDefinition(locations[0])
			default:
				n.note, n.targets = "Choose a definition", locations
			}
		}
	})
}

func (a *app) sourcePath(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(a.repo, filepath.FromSlash(p))
}

func (a *app) filePlace() filePlace {
	s := a.code.Selection()
	text := a.code.Buffer.String()
	return filePlace{path: a.openFile, start: definition.PositionAt(text, s.Anchor), end: definition.PositionAt(text, s.Head), scroll: a.code.ScrollY(), restore: true}
}

func (a *app) openDefinition(loc definition.Location) {
	p := loc.Path
	if rel, err := filepath.Rel(a.repo, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		// Ignored dependencies need not be in the sidebar to be opened.
		if a.allTree.has(filepath.ToSlash(rel)) {
			p = filepath.ToSlash(rel)
		}
	}
	a.visit(filePlace{path: p, start: loc.Range.Start, end: loc.Range.End}, 0)
}

func (a *app) goBack(step int) {
	if !a.readableSource() || a.navigation.busy {
		return
	}
	stack := a.navigation.back
	if step > 0 {
		stack = a.navigation.forward
	}
	if len(stack) > 0 {
		a.visit(stack[len(stack)-1], step)
	}
}

// visit only changes the file and history once the destination is readable.
// A failed lookup leaves both the source and the Back command intact.
func (a *app) visit(target filePlace, step int) {
	if !a.readableSource() {
		return
	}
	from, source := a.filePlace(), a.navigationSource()
	a.cancelNavigation()
	n := &a.navigation
	seq, repo := n.seq, a.repo
	n.busy, n.source, n.note = true, &source, "Opening definition…"
	a.background(func() func() {
		text, err := sourceText(repo, git.Worktree, target.path, maxTextSize)
		_, note := fileView(target.path, text, err)
		var buf *editor.Buffer
		if note == "" {
			buf = codeBuffer(target.path, text)
			// Editor offsets refer to its normalized LF text, even when the
			// file on disk uses CRLF. LSP line/column positions work in both.
			text = buf.String()
		}
		return func() {
			if seq != a.navigation.seq || !a.sourceIs(source) {
				return
			}
			n := &a.navigation
			n.busy, n.source, n.note = false, nil, ""
			if buf == nil {
				n.note = "Could not open definition: " + note
				return
			}
			switch {
			case step < 0:
				n.back = n.back[:len(n.back)-1]
				n.forward = appendPlace(n.forward, from)
			case step > 0:
				n.forward = n.forward[:len(n.forward)-1]
				n.back = appendPlace(n.back, from)
			default:
				n.back = appendPlace(n.back, from)
				n.forward = nil
			}
			a.textGen++
			a.openFile, a.codePath, a.codeHash = target.path, target.path, git.Worktree
			a.code = codeOf(buf, a.prefs())
			a.code.Select(definition.OffsetAt(text, target.start), definition.OffsetAt(text, target.end))
			if target.restore {
				a.code.SetScrollY(target.scroll)
			}
			a.picture, a.preview, a.codeNote = nil, nil, ""
			if isMarkdown(target.path) {
				a.preview = a.newPreview(git.Worktree, target.path, text)
			}
			a.showFileInTree(target.path)
			n.focus = true
		}
	})
}

func appendPlace(stack []filePlace, p filePlace) []filePlace {
	if len(stack) > 0 && stack[len(stack)-1] == p {
		return stack
	}
	if len(stack) >= 100 {
		stack = stack[1:]
	}
	return append(stack, p)
}

func (a *app) showFileInTree(p string) {
	if a.allTree.has(p) {
		// A filtered-out destination must still be selected and revealed.
		if a.allTree.keep != nil && !a.allTree.keep[p] {
			a.allTree.filter.Set("")
		}
		a.allTree.show(p)
	} else {
		a.allTree.sel.Set("")
	}
}

// sourceText is bounded for external dependencies too. They are only read
// in the working tree; git continues to supply every historical file.
func sourceText(repo, hash, p string, limit int) (string, error) {
	if !filepath.IsAbs(p) {
		return git.FileTextAtMost(repo, hash, p, limit)
	}
	if hash != git.Worktree {
		return "", errors.New("external files are only available in the working tree")
	}
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() {
		return "", errors.New("not a regular file")
	}
	if limit <= 0 {
		limit = maxTextSize
	}
	b, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if len(b) > limit {
		return "", git.ErrTooLarge
	}
	return string(b), err
}

func (a *app) navigationTools() {
	a.when(a.worktreeFiles, func() {
		for _, b := range []struct {
			name  string
			svg   glyph
			step  int
			stack *[]filePlace
		}{
			{"Go Back", backIcon, -1, &a.navigation.back},
			{"Go Forward", forwardIcon, 1, &a.navigation.forward},
		} {
			button := ui.ButtonBase().Style(style.Width(24), style.Height(22), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(5), style.TextColor(style.Palette.TextMuted)).Label(b.name).Tooltip(b.name).
				Disabled(on(a, func() bool { return len(*b.stack) == 0 || !a.readableSource() || a.navigation.busy }))
			flat(button, nil)
			button.Children(func() { b.svg.show(14) }).OnClick(a.do(func() { a.goBack(b.step) }))
		}
		a.definitionStatus()
	})
}

// Keep lookup status in the existing file bar so starting or finishing a
// request never moves the symbol under the pointer.
func (a *app) definitionStatus() {
	n := &a.navigation
	a.when(func() bool { return n.note != "" }, func() {
		note := on(a, func() string { return n.note })
		ui.Row().Style(style.Width(260), style.Height(22), style.NoShrink(true), style.Gap(6), style.Align(style.Center)).Children(func() {
			a.when(func() bool { return n.busy }, func() { ui.Spinner().Style(style.Width(12), style.Height(12)) })
			ui.Text(note).Style(style.FontSize(smallSize), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0)).Tooltip(note)
			ui.Button("Dismiss").Style(style.Height(22)).OnClick(a.do(a.cancelNavigation))
		})
	})
}

func (a *app) definitionChoices() {
	n := &a.navigation
	a.when(func() bool { return a.worktreeFiles() && len(n.targets) > 0 }, func() {
		// A choice overlays the editor, rather than changing its viewport.
		ui.Column().Style(style.Position(style.Absolute), style.Top(6), style.Right(8), style.Width(style.Percent(95)), style.MaxWidth(480), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(6), style.Padding(6), style.Shadow(style.BoxShadow{X: 0, Y: 3, Blur: 10, Spread: 0, Color: style.RGBA(0, 0, 0, 0.12)})).Children(func() {
			ui.ScrollView().Style(style.Width(style.Fill), style.MaxHeight(180)).Children(func() {
				ui.For(on(a, func() []definition.Location { return n.targets }), func(loc definition.Location) definition.Location { return loc }, func(loc definition.Location) {
					name := loc.Path
					if rel, err := filepath.Rel(a.repo, name); err == nil && !strings.HasPrefix(rel, "..") {
						name = rel
					}
					ui.Button(fmt.Sprintf("%s:%d:%d", name, loc.Range.Start.Line+1, loc.Range.Start.Character+1)).Style(style.Width(style.Fill)).
						OnClick(a.do(func() { a.openDefinition(loc) }))
				})
			})
		})
	})
}

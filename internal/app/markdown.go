package app

import (
	"errors"
	"maps"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"peek/internal/git"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

var markdownExts = []string{".md", ".markdown", ".mdx"}

func isMarkdown(p string) bool { return extIn(p, markdownExts) }

// mdPreview is the rendered Markdown of the file the files mode shows,
// which a file shows once asked, its source showing until then.
type mdPreview struct {
	text string // the file's source
	opts markdown.Options
	// pictures is those of its HTML, by their addresses, nil while they
	// load and where they do not.
	pictures map[string]ui.ImageSource
	// read is the files of the pictures it read, by their paths, for a
	// refresh to tell whether they changed; the views read them on
	// goroutines of their own.
	mu   sync.Mutex
	read map[string]string
	repo string
	hash string
	path string
	// anchor is the heading to show first, of the link that opened the
	// file, "" for its top.
	anchor string
}

// newPreview is the preview of the Markdown file of the commit, its
// pictures read from the commit too.
func (a *app) newPreview(hash, p, text string) *mdPreview {
	md := &mdPreview{text: text, pictures: map[string]ui.ImageSource{}, read: map[string]string{}, repo: a.repo, hash: hash, path: p}
	if to := a.anchor; to.path == p && to.hash == hash {
		md.anchor = to.anchor
	}
	a.anchor = previewAnchor{}
	load := func(u string) (ui.ImageSource, error) {
		pic, ok := picturePath(p, u)
		if !ok {
			return nil, errors.New("not a picture of the repository")
		}
		data, err := git.FileText(md.repo, hash, pic)
		md.mu.Lock()
		md.read[pic] = data
		md.mu.Unlock()
		if err != nil {
			return nil, err
		}
		src, note := decodePicture(pic, data)
		if note != "" {
			return nil, errors.New(note)
		}
		return src, nil
	}
	md.opts = markdown.Options{
		Theme:     &markdown.Theme{CodeFont: monoFamily},
		WrapCode:  true,
		LoadImage: load,
		Anchor:    func() string { return md.anchor },
		HTML: func(html string) {
			a.htmlBlock(md, html, func(u string) {
				a.background(func() func() {
					src, _ := load(u)
					return func() { md.pictures[u] = src }
				})
			})
		},
	}
	return md
}

// stale reports, off the UI thread, whether the preview no longer shows
// the file's text, or the pictures it read.
func (md *mdPreview) stale(text string) bool {
	if text != md.text {
		return true
	}
	md.mu.Lock()
	read := maps.Clone(md.read)
	md.mu.Unlock()
	for pic, data := range read {
		if now, _ := git.FileText(md.repo, md.hash, pic); now != data {
			return true
		}
	}
	return false
}

// picturePath is the path of a picture the Markdown file links to, a
// path within the repository.
func picturePath(file, link string) (string, bool) {
	p, _, ok := linkedPath(file, link)
	if !ok || !isPicture(p) {
		return "", false
	}
	return p, true
}

// linkedPath is the path within the repository the Markdown file links
// to, relative to the file, or to the root where it starts with a slash,
// and the link's fragment.
func linkedPath(file, link string) (p, fragment string, ok bool) {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Path == "" {
		return "", "", false
	}
	if strings.HasPrefix(u.Path, "/") {
		p = path.Clean(u.Path[1:])
	} else {
		p = path.Join(path.Dir(file), u.Path)
	}
	if p == ".." || strings.HasPrefix(p, "../") {
		return "", "", false
	}
	return p, u.Fragment, true
}

// previewAnchor is the heading a link to a file of the commit names, for
// its preview to show first.
type previewAnchor struct{ hash, path, anchor string }

// lineFragment is a link's fragment that names a line, as GitHub's do.
var lineFragment = regexp.MustCompile(`^L(\d+)(?:C(\d+))?(?:-|$)`)

// followLink opens what a link of the preview goes to, and returns a note
// where it can't: a page in the browser, a file of the repository in the
// files, as of the commit shown, at its line or heading, and a folder in
// the sidebar. A Markdown file opens as its preview, as it was read from
// one, unless the link names a line.
func (a *app) followLink(md *mdPreview, link string) string {
	if ui.SafeToOpen(link) {
		a.openURL(link)
		return ""
	}
	p, fragment, ok := linkedPath(md.path, link)
	if !ok {
		return "Can’t Open Link"
	}
	if a.allTree.isDir(p) {
		a.showTree, a.navigator = true, navFiles
		a.allTree.open.Add(p)
		a.allTree.show(p)
		return ""
	}
	if !a.allTree.has(p) {
		return "File Not Found"
	}
	if a.readableSource() {
		n := &a.navigation
		n.back, n.forward = appendPlace(n.back, a.filePlace()), nil
	}
	a.terminal.at = nil
	line := lineFragment.FindStringSubmatch(fragment)
	if line != nil {
		at := &terminalPlace{hash: md.hash, path: p}
		at.line, _ = strconv.Atoi(line[1])
		at.col, _ = strconv.Atoi(line[2])
		a.terminal.at = at
	}
	if isMarkdown(p) {
		if a.previewed == nil {
			a.previewed = map[string]bool{}
		}
		a.previewed[p] = line == nil
		if line == nil {
			a.anchor = previewAnchor{md.hash, p, fragment}
		}
	}
	a.openInFiles(md.hash, p)
	return ""
}

// previewing reports whether the file open shows its preview.
func (a *app) previewing() bool {
	return a.preview != nil && a.previewed[a.openFile]
}

// previewButton switches the Markdown file open between its source and
// its preview, which it keeps for the file as long as the app runs.
func (a *app) previewButton() {
	shown := on(a, func() bool { return a.previewed[a.openFile] })
	label := func() string {
		if shown() {
			return "Show Source"
		}
		return "Show Preview"
	}
	// Borderless, as the buttons of Xcode's jump bar: the icon alone, a
	// fill while pressed, and the accent while the preview shows.
	b := ui.ButtonBase().Style(s.Width(22), s.Height(22), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(5), s.Dynamic(func() s.Attr {
		if shown() {
			return s.Of(s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(0.12)))
		}
		return s.TextColor(s.Palette.TextMuted)
	})).Label(label).Tooltip(label)
	flat(b, nil)
	b.OnClick(a.do(func() {
		if a.previewed == nil {
			a.previewed = map[string]bool{}
		}
		a.previewed[a.openFile] = !a.previewed[a.openFile]
	}))
	b.Children(func() { previewIcon.show(15) })
}

// previewView shows the Markdown as it reads, in a column no wider than
// GitHub shows a README.
func (a *app) previewView(md *mdPreview) {
	c := ui.Current()
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(sp(6), sp(8))).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(880)).Children(func() {
				var view *markdown.ViewElement
				md.opts.OnLink = func(link string) {
					if strings.HasPrefix(link, "#") {
						view.ScrollToAnchor(link)
						return
					}
					if note := a.followLink(md, link); note != "" {
						c.Toast(note)
					}
					a.changed()
				}
				view = markdown.View(md.text, &md.opts)
			})
		})
	})
}

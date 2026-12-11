package app

import (
	"errors"
	"maps"
	"net/url"
	"path"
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
}

// newPreview is the preview of the Markdown file of the commit, its
// pictures read from the commit too.
func (a *app) newPreview(hash, p, text string) *mdPreview {
	md := &mdPreview{text: text, pictures: map[string]ui.ImageSource{}, read: map[string]string{}, repo: a.repo, hash: hash}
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
// path within the repository: relative to the file, or to the root where
// it starts with a slash.
func picturePath(file, link string) (string, bool) {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Path == "" {
		return "", false
	}
	p := u.Path
	if strings.HasPrefix(p, "/") {
		p = path.Clean(p[1:])
	} else {
		p = path.Join(path.Dir(file), p)
	}
	if p == ".." || strings.HasPrefix(p, "../") || !isPicture(p) {
		return "", false
	}
	return p, true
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
func previewView(md *mdPreview) {
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(sp(6), sp(8))).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(880)).Children(func() {
				markdown.View(md.text, &md.opts)
			})
		})
	})
}

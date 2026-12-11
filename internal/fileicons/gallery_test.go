package fileicons

import (
	"image/png"
	"os"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestGallery draws the icons of common files, light and dark, to check
// their sizes and alignment: PEEK_GALLERY=/tmp/icons go test -run Gallery,
// and PEEK_VSCODE=1 for those of VS Code's icon theme.
func TestGallery(t *testing.T) {
	out := os.Getenv("PEEK_GALLERY")
	if out == "" {
		t.Skip("PEEK_GALLERY not set")
	}
	if os.Getenv("PEEK_VSCODE") != "" {
		FollowVSCode()
		defer vscode.Store(nil)
	}
	files := []string{"main.go", "go.mod", "package.json", "README.md", "LICENSE", "Dockerfile", ".gitignore",
		"App.tsx", "index.ts", "a.test.ts", "index.js", "x.kt", "strings.xml", "style.css", "config.yml",
		"Makefile", "pnpm-lock.yaml", ".env", "notes.txt", "photo.png", "x.rs", "x.swift", "x.py", "x.rb",
		"x.sh", "x.json", "x.html", "x.vue", "x.svelte", "x.java", "x.c", "x.cpp", "x.h", "x.php", "x.sql",
		"x.lua", "x.toml", "x.zip", "x.pdf", "x.svg", "tsconfig.json", "CHANGELOG.md", "x.scss", "x.dart"}
	view := func() {
		c := ui.Current()
		ui.Box().Style(s.Columns(s.Repeat(4, s.Fr(1))), s.Gap(6), s.Padding(12), s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
			for _, f := range files {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					View(f, 16, s.Palette.TextMuted, s.Color{})
					ui.Text(f).Style(s.FontSize(15))
				})
			}
			// And folders, closed and open, where VS Code's theme has them.
			for _, d := range []string{"src", "internal", "docs", ".github", "fonts", "lib"} {
				for _, open := range []bool{false, true} {
					if icon := Folder(d, open, c.Theme().Dark); icon != nil {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Image(icon).Style(s.Width(16), s.Height(16), s.NoShrink(true))
							ui.Text(d).Style(s.FontSize(15))
						})
					}
				}
			}
		})
	}
	tt := ui.NewTester(view, 760, 400)
	tt.SetScale(2)
	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		tt.Frame()
		name := out + "-light.png"
		if dark {
			name = out + "-dark.png"
		}
		f, _ := os.Create(name)
		png.Encode(f, tt.Image())
		f.Close()
	}
}

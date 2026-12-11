package app

import (
	"os"
	"strconv"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestSnapshot draws the window's content over a real repository, light
// and dark, without its toolbar, which is AppKit's:
//
//	PEEK_REPO=~/i/hyoban.cc PEEK_OUT=/tmp/peek go test ./internal/app -run Snapshot
//
// PEEK_MODE=files draws the files mode, PEEK_COMMIT chooses the history's
// row, PEEK_FILE the file to show, and PEEK_SCROLL scrolls into the
// second file's diff, under its pinned header. The README's screenshots
// are the app's own (scripts/screenshots.sh).
func TestSnapshot(t *testing.T) {
	a, out := realApp(t)
	if os.Getenv("PEEK_MODE") == "files" {
		a.mode = modeFiles
	}
	tt := ui.NewTester(a.view, 1280, 800)
	tt.SetScale(2)
	settle(tt)
	if row, err := strconv.Atoi(os.Getenv("PEEK_COMMIT")); err == nil {
		a.commitRow = row
		a.changed()
		settle(tt)
	}
	if p := os.Getenv("PEEK_FILE"); p != "" {
		if a.mode == modeFiles {
			a.allTree.show(p)
		} else {
			a.changeTree.show(p)
		}
		settle(tt)
	}
	if os.Getenv("PEEK_SCROLL") != "" {
		a.diffList.ScrollTo(headerRow(1)+1, s.Start)
		settle(tt)
	}
	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		settle(tt)
		name := out + "-light.png"
		if dark {
			name = out + "-dark.png"
		}
		save(t, name, tt.Image())
	}
}

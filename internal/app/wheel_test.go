package app

import (
	"bytes"
	"os"
	"path/filepath"
	"peek/internal/testutil"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A swipe down a touchpad slants a little: the diffs scroll down, and
// their text must not slide sideways with it.
func TestSlantedSwipeKeepsDiffsInPlace(t *testing.T) {
	repo := testutil.Repo(t)
	long := "package main\n\n// " + strings.Repeat("a long comment that runs past the edge ", 12) + "\n"
	os.WriteFile(filepath.Join(repo, "main.go"), []byte(long+strings.Repeat("var x = 1\n", 80)), 0o644)
	_, tt := testApp(t, repo, func(a *app) { a.showHistory, a.showTree = false, false })
	tt.Wheel(ui.Point{X: 600, Y: 400}, 0, 0, true, 0) // the pointer over the diff
	settle(tt)
	before := bytes.Clone(tt.Image().Pix)
	for range 6 {
		tt.Wheel(ui.Point{X: 600, Y: 400}, 30, 0, true, 0) // sideways alone: nothing should move
	}
	settle(tt)
	if after := tt.Image().Pix; !bytes.Equal(before, after) {
		t.Error("the diffs moved sideways under a sideways swipe")
	}
}

// The diffs are as far down as they were scrolled, past files as high as
// they are: each file scrolled to changes the state, and the list gone over
// anew for it would forget the heights, take its end to be elsewhere, and
// leave a touchpad pulling at an end it isn't at.
func TestDiffsKeepTheirHeights(t *testing.T) {
	repo := testutil.Repo(t)
	for i, lines := range []int{300, 2, 200, 1, 2, 1} {
		os.WriteFile(filepath.Join(repo, string(rune('a'+i))+".go"), []byte("package main\n"+strings.Repeat("var x = 1\n", lines)), 0o644)
	}
	a, tt := testApp(t, repo, nil)
	const notches, notch = 50, 120
	for range notches {
		tt.Wheel(ui.Point{X: 600, Y: 400}, 0, notch, true, 0)
	}
	settle(tt)
	if a.file != "c.go" {
		t.Fatalf("scrolled to %s, not c.go", a.file)
	}
	if y := a.diffScroll.Y(); y != notches*notch {
		t.Errorf("scrolled down %d, the diffs are at %v", notches*notch, y)
	}
}

// A diff is as high as its lines wrap at the window's width, not at the
// one it had, which would leave room below it or cut it.
func TestDiffHeightFollowsWidth(t *testing.T) {
	repo := testutil.Repo(t)
	long := "// " + strings.Repeat("a long comment that wraps ", 12) + "\n"
	os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\n\n"+strings.Repeat(long, 5)), 0o644)
	a, tt := testApp(t, repo, nil)
	fresh, freshTT := testApp(t, repo, nil)
	for _, width := range []float32{1600, 1000, 1400} {
		tt.Resize(width, 900)
		settle(tt)
		freshTT.Resize(width, 900)
		settle(freshTT)
		fresh.resetDiffs() // read anew at this width
		fresh.changed()
		settle(freshTT)
		if got, want := a.diffList.ContentHeight(), fresh.diffList.ContentHeight(); got != want {
			t.Errorf("%v wide, the diffs are %v high, and %v opened at that width", width, got, want)
		}
	}
}

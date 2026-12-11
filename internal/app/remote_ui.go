package app

import (
	"cmp"
	"context"
	"peek/internal/git"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// fetchTick is how often a project asks whether its remote is due to be
// fetched (fetchIfDue).
const fetchTick = 30 * time.Second

type pullState struct {
	fetching bool
	running  bool
}

// pullButton tells of the commits the branch's upstream has and the
// branch has not, beside its name, as last fetched; a click brings them
// in by fast-forward.
func (a *app) pullButton() {
	a.when(func() bool { return a.behind > 0 || a.pull.running }, func() {
		b := ui.ButtonBase().Style(style.NoShrink(true), style.Padding(sp(0.5), sp(1.5)), style.Radius(radius), style.TextColor(style.Palette.Accent)).Label("Pull").
			Tooltip(on(a, func() string {
				if a.pull.running {
					return "Pulling " + a.upstream + "…"
				}
				return "Pull " + count(a.behind, "new commit") + " from " + a.upstream + ", fast-forward only"
			})).
			Disabled(on(a, func() bool {
				return a.push.running || a.review.running || a.switcher.running != "" || a.pull.running
			}))
		flat(b, nil)
		b.OnClick(a.do(a.startPull))
		b.Children(func() {
			a.when(func() bool { return a.pull.running }, func() {
				ui.Spinner().Style(style.Width(12), style.Height(12)).Label("Pulling")
			}, func() {
				ui.Row().Style(style.Gap(sp(0.5)), style.Align(style.Center)).Children(func() {
					pullArrow.show(11).Style(style.NoShrink(true))
					ui.Text(on(a, func() string { return strconv.Itoa(a.behind) })).Style(style.FontSize(smallSize), style.FontWeight(600), style.SingleLine(true))
				})
			})
		})
	})
}

func (a *app) startPull() {
	if a.pull.running || a.push.running || a.review.running || a.switcher.running != "" {
		return
	}
	a.pull.running = true
	repo := a.repo
	a.background(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		err := git.PullUpstream(ctx, repo)
		return func() {
			a.pull.running = false
			if err != nil {
				a.showAlert("Couldn’t Pull "+a.upstream, err.Error())
			}
			a.refresh()
		}
	})
}

// fetchIfDue fetches the remote where the interval the user chose has
// passed since it last did, as the user and the network allow, and reads
// the branch's pull request again while its checks run or GitHub works
// out whether it merges.
func (a *app) fetchIfDue() {
	if a.closed || !a.projects.fetchAllowed() {
		return
	}
	if pr := a.pullReq; pr != nil && pr.State == "OPEN" {
		// While GitHub works out whether it merges too.
		s, ok := pr.ChecksState()
		if ok && s == git.CheckPending || pr.Mergeable == "UNKNOWN" || pr.MergeState == "UNKNOWN" {
			a.readPullRequest(true)
		}
	}
	if time.Since(a.fetchedAt) >= a.projects.fetchEvery() {
		a.fetchRemote()
	}
}

// fetchRemote fetches the remote the branch tracks, unless git is busy
// with the branch meanwhile, and reads the history again where the
// upstream moved. Failures, as offline, pass quietly until the next.
func (a *app) fetchRemote() {
	if a.pull.fetching || a.pull.running || a.push.running || a.switcher.running != "" {
		return
	}
	a.pull.fetching = true
	a.fetchedAt = time.Now()
	repo := a.repo
	a.background(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		moved, _ := git.FetchUpstream(ctx, repo)
		return func() {
			a.pull.fetching = false
			a.readPullRequest(true) // a pull request opened since
			if moved {
				a.refresh()
			}
		}
	})
}

// githubPage is the page the GitHub button opens: the branch's pull
// request, else the branch's page, else the repository's.
func (a *app) githubPage() string {
	if a.pullReq != nil && a.pullFor == a.branchURL {
		return a.pullReq.URL
	}
	return cmp.Or(a.branchURL, a.github)
}

// readPullRequest asks gh for the branch's pull request where the branch
// moved to another page since, or always with again. Only a branch of
// its own on GitHub, not the default one, has one. What gh cannot tell,
// as offline, leaves the pull request as last read.
func (a *app) readPullRequest(again bool) {
	page := a.branchURL
	if page == a.pullFor && !again {
		return
	}
	if !strings.Contains(page, "/tree/") {
		a.pullReq, a.pullFor = nil, page
		return
	}
	if page != a.pullFor {
		a.pullReq, a.pullFor = nil, page
	}
	if a.pullReading {
		return
	}
	a.pullReading = true
	repo := a.repo
	a.background(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		pr, err := git.BranchPullRequest(ctx, repo)
		return func() {
			a.pullReading = false
			switch {
			case a.branchURL != page:
				a.readPullRequest(true) // the branch's now, which waited
			case err == nil:
				a.pullReq = pr
			}
		}
	})
}

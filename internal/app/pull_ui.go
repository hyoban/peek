package app

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"

	"peek/internal/git"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// shownPull is the branch's pull request where the branch's changes show,
// nil where it has none or they do not show.
func (a *app) shownPull() *git.BranchPull {
	cm, ok := a.current()
	if !ok || !git.IsRange(cm.Hash) || a.pullFor != a.branchURL {
		return nil
	}
	return a.pullReq
}

// htmlComment is a comment of a description's HTML, as templates leave,
// which GitHub does not show.
var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// pullDescription is a pull request's description as GitHub shows it.
func pullDescription(body string) string {
	return strings.TrimSpace(htmlComment.ReplaceAllString(strings.ReplaceAll(body, "\r\n", "\n"), ""))
}

// pullHeader is the first row of the branch's changes where the branch
// has a pull request, as commitMessage is a commit's: its title and where
// it stands, whether it merges, its checks, and its description.
func (a *app) pullHeader(pr *git.BranchPull) {
	c := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Gap(sp(3)), style.Padding(sp(3), sp(4), sp(4), sp(4))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(sp(2)), style.Align(style.Center)).Children(func() {
			pullIcon.show(16).Style(style.NoShrink(true), style.TextColor(func() style.Color { return pullTint(pr) }))
			ui.RichText(func() {
				ui.Text(pr.Title + " ")
				ui.Link("#"+strconv.Itoa(pr.Number), pr.URL)
			}).Style(style.FontWeight(600), style.FontSize(fontSize+1), style.Grow(1), style.MinWidth(0))
			pullCapsule(pullStateLabel(pr), func() style.Color { return pullTint(pr) })
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(sp(1.5)), style.Align(style.Center)).Children(func() {
			by := "By " + pr.Author
			if pr.Base != "" {
				by += " into " + pr.Base
			}
			ui.Text(by).Style(style.FontSize(smallSize), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			if r := reviewLabel(pr.Review); r != "" && pr.State == "OPEN" {
				ui.Text("·").Style(style.FontSize(smallSize), style.TextColor(style.Palette.TextMuted))
				ui.Text(r).Style(style.FontSize(smallSize), style.TextColor(func() style.Color { return reviewTint(pr.Review) }), style.SingleLine(true))
			}
		})
		// Whether it merges first, as what the reader wants most, over the
		// checks it may tell of, a long list of them below.
		if pr.State == "OPEN" {
			mergeBox(mergeStatusOf(pr))
		}
		if len(pr.Checks) > 0 {
			a.pullChecks(pr)
		}
		if body := pullDescription(pr.Body); body != "" {
			ui.Column().Style(style.Width(style.Fill)).Children(func() {
				if a.pullMarkdown == nil {
					a.pullMarkdown = &markdown.Options{Theme: &markdown.Theme{CodeFont: monoFamily}, WrapCode: true,
						OnLink: func(u string) { c.OpenURL(u) }, Resolve: func(in parser.Inline) (string, bool) { return githubRef(in, a.github) }}
				}
				markdown.View(body, a.pullMarkdown)
			})
		} else {
			ui.Text("No description provided.").Style(style.TextColor(style.Palette.TextMuted), style.Italic(true))
		}
	})
}

// pullChecks are the checks of the pull request: how they stand, over
// the list of them, which a click on the summary shows or hides, shown at
// first where one failed. A check's row opens its details.
func (a *app) pullChecks(pr *git.BranchPull) {
	c := ui.Current()
	state, _ := pr.ChecksState()
	open := on(a, func() bool {
		if open, ok := a.checksOpen[pr.URL]; ok {
			return open
		}
		return state == git.CheckFailed
	})
	ui.Column().Style(style.Width(style.Fill), style.Radius(8), style.BorderWidth(1), style.BorderColor(style.Palette.Text.Alpha(0.08)), style.Background(style.Palette.Text.Alpha(0.03)), style.Overflow(style.Clip)).Children(func() {
		summary := ui.ButtonBase().Style(style.Width(style.Fill), style.Padding(sp(1.5), sp(2.5))).
			Label(func() string { return showOrHide(open(), "Checks") }).KeepFocus()
		flat(summary, nil)
		summary.OnClick(a.do(func() {
			if a.checksOpen == nil {
				a.checksOpen = map[string]bool{}
			}
			a.checksOpen[pr.URL] = !open()
		}))
		summary.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(sp(2)), style.Align(style.Center)).Children(func() {
				checkMark(state, 14)
				ui.Text(checksSummary(pr)).Style(style.FontWeight(600), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				chevronIcon.show(10).Style(style.NoShrink(true), style.TextColor(style.Palette.TextMuted), style.Rotate(func() float32 { return foldAngle(!open()) }))
			})
		})
		ui.Show(open, func() {
			for _, ch := range pr.Checks {
				ui.Divider()
				row := ui.ButtonBase().Style(style.Width(style.Fill), style.Padding(sp(1.25), sp(2.5))).
					Label(ch.Name).Tooltip(checkTooltip(ch)).Disabled(ch.URL == "").KeepFocus()
				flat(row, nil)
				url := ch.URL
				row.OnClick(func() { c.OpenURL(url) })
				row.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Gap(sp(2)), style.Align(style.Center)).Children(func() {
						checkMark(ch.State, 12)
						ui.Text(ch.Name).Style(style.FontSize(smallSize), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
						if ch.Required {
							ui.Text("Required").Style(style.FontSize(smallSize-1), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.NoShrink(true), style.Padding(0, sp(1)), style.Radius(sp(1)), style.Background(style.Palette.TextMuted.Alpha(0.12)))
						}
						if ch.Workflow != "" {
							ui.Text(ch.Workflow).Style(style.FontSize(smallSize), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
						} else {
							ui.Spacer()
						}
						ui.Text(checkStateLabel(ch.State)).Style(style.FontSize(smallSize), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.NoShrink(true))
					})
				})
			}
		})
	})
}

// checkMark is the mark of where a check stands, as GitHub's: a tick, a
// cross, a spinner while it runs, or a dash where it was skipped.
func checkMark(s git.CheckState, size float32) {
	switch s {
	case git.CheckPending:
		ui.Spinner().Style(style.Width(size), style.Height(size), style.NoShrink(true)).Label("Running")
	default:
		glyph, label := checkStateGlyph(s)
		glyph.show(size).Style(style.NoShrink(true), style.TextColor(func() style.Color { return checkTint(s) })).Role(ui.RoleImage).Label(label)
	}
}

func checkStateGlyph(s git.CheckState) (glyph, string) {
	switch s {
	case git.CheckFailed:
		return crossCircleIcon, "Failed"
	case git.CheckSkipped:
		return skipCircleIcon, "Skipped"
	}
	return checkCircleIcon, "Passed"
}

func checkTint(s git.CheckState) style.Color {
	switch s {
	case git.CheckFailed:
		return system(systemRed)
	case git.CheckPending:
		return system(systemOrange)
	case git.CheckPassed:
		return system(systemGreen)
	}
	return style.Palette.TextMuted
}

func checkStateLabel(s git.CheckState) string {
	return [...]string{"Failed", "Running", "Passed", "Skipped"}[s]
}

func checkTooltip(ch git.Check) string {
	name := ch.Name
	if ch.Workflow != "" {
		name = ch.Workflow + " / " + name
	}
	if ch.URL == "" {
		return name
	}
	return name + "\nOpen the check’s details"
}

// checksSummary tells how the checks stand, as GitHub's merge box: those
// failing, running and passing, or all of them where they agree.
func checksSummary(pr *git.BranchPull) string {
	n := pr.Counts()
	all := len(pr.Checks)
	for s, done := range map[git.CheckState]string{git.CheckFailed: "failed", git.CheckPending: "running", git.CheckPassed: "passed", git.CheckSkipped: "skipped"} {
		if n[s] == all {
			if all == 1 {
				return "1 check " + done
			}
			return "All " + strconv.Itoa(all) + " checks " + done
		}
	}
	var parts []string
	for _, p := range []struct {
		s    git.CheckState
		word string
	}{{git.CheckFailed, "failed"}, {git.CheckPending, "running"}, {git.CheckPassed, "passed"}, {git.CheckSkipped, "skipped"}} {
		if n[p.s] > 0 {
			parts = append(parts, strconv.Itoa(n[p.s])+" "+p.word)
		}
	}
	return count(all, "check") + ": " + strings.Join(parts, ", ")
}

// checksBadge is the mark of the checks of the branch's pull request on
// the row of its changes in the history: a tick, a cross or a dot.
func checksBadge(pr *git.BranchPull) (ui.SourceListBadge, bool) {
	s, ok := pr.ChecksState()
	if !ok || pr.State != "OPEN" {
		return ui.SourceListBadge{}, false
	}
	text := map[git.CheckState]string{git.CheckFailed: "✕", git.CheckPending: "●", git.CheckPassed: "✓"}[s]
	return ui.SourceListBadge{Text: text, Color: checkTint(s), Bold: true}, true
}

func pullStateLabel(pr *git.BranchPull) string {
	switch {
	case pr.State == "MERGED":
		return "Merged"
	case pr.Draft:
		return "Draft"
	}
	return "Open"
}

// pullTint is the color of the pull request's state, as GitHub's: green
// open, gray a draft, purple merged.
func pullTint(pr *git.BranchPull) style.Color {
	switch {
	case pr.State == "MERGED":
		return system(systemPurple)
	case pr.Draft:
		return style.Palette.TextMuted
	}
	return system(systemGreen)
}

func reviewLabel(decision string) string {
	switch decision {
	case "APPROVED":
		return "Approved"
	case "CHANGES_REQUESTED":
		return "Changes requested"
	case "REVIEW_REQUIRED":
		return "Review required"
	}
	return ""
}

func reviewTint(decision string) style.Color {
	switch decision {
	case "APPROVED":
		return system(systemGreen)
	case "CHANGES_REQUESTED":
		return system(systemRed)
	}
	return style.Palette.TextMuted
}

// pullCapsule is a label in a capsule of its color, as GitHub's state.
func pullCapsule(label string, tint func() style.Color) {
	ui.Text(label).Style(style.FontSize(smallSize), style.FontWeight(600), style.TextColor(tint), style.SingleLine(true), style.NoShrink(true), style.Padding(sp(0.25), sp(2)), style.Radius(999), style.Background(func() style.Color { return tint().Alpha(0.14) }))
}

// mergeLevel is how a pull request's merging stands, as the color of
// GitHub's merge box.
type mergeLevel int

const (
	mergeReady    mergeLevel = iota // green
	mergeWarning                    // orange: it merges, though not all is well
	mergeBlocked                    // red
	mergeChecking                   // muted, while GitHub works it out
)

// mergeStatus is where merging a pull request stands: a headline, and
// what holds it back.
type mergeStatus struct {
	level    mergeLevel
	headline string
	reasons  []string
}

// mergeStatusOf tells whether the pull request can be merged, and where
// not, why: a draft, conflicts, the reviews, the checks and the
// conversations the base's rules want, or the base having moved on.
func mergeStatusOf(pr *git.BranchPull) mergeStatus {
	base := cmp.Or(pr.Base, "the base branch")
	if pr.Draft {
		return mergeStatus{mergeBlocked, "This pull request is still a draft",
			[]string{"Mark it ready for review on GitHub to merge it"}}
	}
	var reasons []string
	conflicts := pr.Mergeable == "CONFLICTING" || pr.MergeState == "DIRTY"
	if conflicts {
		reasons = append(reasons, "This branch has conflicts with "+base+" that must be resolved")
	}
	if pr.MergeState == "BEHIND" {
		reasons = append(reasons, "This branch is out of date with "+base+": update it to merge")
	}
	switch pr.Review {
	case "CHANGES_REQUESTED":
		reasons = append(reasons, "A reviewer requested changes")
	case "REVIEW_REQUIRED":
		reasons = append(reasons, "An approving review is required")
	}
	if pr.MergeState == "BLOCKED" {
		// The checks the rules require, where GitHub told which: else
		// any, which may be.
		n, which := pr.RequiredCounts(), "required "
		if pr.Unresolved < 0 {
			n, which = pr.Counts(), ""
		}
		if n[git.CheckFailed] > 0 {
			reasons = append(reasons, plural(n[git.CheckFailed], which+"check")+" failed")
		}
		if n[git.CheckPending] > 0 {
			reasons = append(reasons, plural(n[git.CheckPending], which+"check")+" "+isAre(n[git.CheckPending], "still running"))
		}
		if pr.Unresolved > 0 {
			reasons = append(reasons, plural(pr.Unresolved, "conversation")+" "+isAre(pr.Unresolved, "not resolved"))
		}
	}
	switch {
	case conflicts:
		return mergeStatus{mergeBlocked, "Can’t merge: conflicts", reasons}
	case pr.MergeState == "BLOCKED" || pr.MergeState == "BEHIND":
		if len(reasons) == 0 {
			reasons = []string{"The rules of " + base + " aren’t met yet"}
		}
		return mergeStatus{mergeBlocked, "Merging is blocked", reasons}
	case pr.MergeState == "UNSTABLE":
		return mergeStatus{mergeWarning, "Can merge, though checks that aren’t required failed", reasons}
	case pr.MergeState == "CLEAN" || pr.MergeState == "HAS_HOOKS":
		return mergeStatus{mergeReady, "Ready to merge into " + base, reasons}
	}
	return mergeStatus{mergeChecking, "Checking whether it can merge…", reasons}
}

// plural is a count of things, as "1 check" or "2 checks".
func plural(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return strconv.Itoa(n) + " " + thing + "s"
}

func isAre(n int, rest string) string {
	if n == 1 {
		return "is " + rest
	}
	return "are " + rest
}

// mergeBox is the merge status as GitHub's merge box shows it: its mark
// and headline, over what holds it back.
func mergeBox(m mergeStatus) {
	tint := func() style.Color {
		switch m.level {
		case mergeReady:
			return system(systemGreen)
		case mergeWarning:
			return system(systemOrange)
		case mergeBlocked:
			return system(systemRed)
		}
		return style.Palette.TextMuted
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(sp(1)), style.Padding(sp(1.5), sp(2.5)), style.Radius(8), style.BorderWidth(1), style.BorderColor(func() style.Color { return tint().Alpha(0.35) }), style.Background(func() style.Color { return tint().Alpha(0.06) })).Role(ui.RoleGroup).Label("Merge Status").Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(sp(2)), style.Align(style.Center)).Children(func() {
			switch m.level {
			case mergeChecking:
				ui.Spinner().Style(style.Width(14), style.Height(14), style.NoShrink(true)).Label("Checking")
			case mergeReady:
				checkCircleIcon.show(14).Style(style.NoShrink(true), style.TextColor(tint))
			case mergeWarning:
				warningIcon.show(14).Style(style.NoShrink(true), style.TextColor(tint))
			default:
				crossCircleIcon.show(14).Style(style.NoShrink(true), style.TextColor(tint))
			}
			ui.Text(m.headline).Style(style.FontWeight(600), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).Tooltip(m.headline)
		})
		for _, r := range m.reasons {
			ui.Row().Style(style.Width(style.Fill), style.Gap(sp(2)), style.Align(style.Start), style.Padding(0, 0, 0, 14+sp(2))).Children(func() {
				ui.Text("•").Style(style.FontSize(smallSize), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
				ui.Text(r).Style(style.FontSize(smallSize), style.TextColor(style.Palette.Text), style.Grow(1), style.MinWidth(0)).Selectable()
			})
		}
	})
}

// githubRef is where a mention or a reference to an issue or a pull
// request in GitHub's Markdown goes, as GitHub links them: a person's or
// a team's page, or the issue's, which GitHub sends on to the pull request
// of its number. A reference within the repository needs its page, github.
func githubRef(in parser.Inline, github string) (string, bool) {
	const site = "https://github.com/"
	if login := in.Login(); login != "" {
		if org, team, ok := strings.Cut(login, "/"); ok {
			return site + "orgs/" + org + "/teams/" + team, true
		}
		return site + login, true
	}
	repo, n := in.Ref()
	if n == 0 {
		return "", false
	}
	page := strings.TrimSuffix(github, "/")
	if repo != "" {
		page = site + repo
	}
	if page == "" {
		return "", false
	}
	return page + "/issues/" + strconv.Itoa(n), true
}

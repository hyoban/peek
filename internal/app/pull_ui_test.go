package app

import (
	"os"
	"path/filepath"
	"peek/internal/git"
	"peek/internal/testutil"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// The branch's changes show its pull request over their diffs: its title,
// its checks and its description, the failing check listed at once; the
// history's row of them marks how the checks stand.
func TestPullHeader(t *testing.T) {
	a, tt := testApp(t, pullRepo(t), nil)
	settle(tt)
	if cm, ok := a.current(); !ok || !git.IsRange(cm.Hash) {
		t.Fatalf("shown %+v, want the branch's changes", cm)
	}
	settle(tt)
	for _, want := range []string{"Add the switcher ", "#7", "Open", "By ada into main", "Review required", "3 checks: 1 failed, 1 running, 1 passed",
		"test", "Required", "Merging is blocked", "An approving review is required", "1 required check failed", "1 conversation is not resolved",
		"Lists the branches."} {
		if !tt.HasText(want) {
			t.Fatalf("no %q in %q", want, tt.Texts())
		}
	}
	if s, ok := a.pullReq.ChecksState(); !ok || s != git.CheckFailed {
		t.Fatalf("checks %v, %v, want failed", s, ok)
	}
	if err := tt.Click("Hide Checks"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("lint") {
		t.Fatal("checks still listed once hidden")
	}

	// A commit of the branch shows its own message.
	a.commitRow = 2
	a.changed()
	settle(tt)
	if tt.HasText("By ada into main") || !tt.HasText("Ada") {
		t.Fatalf("commit shows the pull request: %q", tt.Texts())
	}
}

func TestChecksSummary(t *testing.T) {
	pr := &git.BranchPull{Checks: []git.Check{{State: git.CheckPassed}, {State: git.CheckPassed}}}
	if got := checksSummary(pr); got != "All 2 checks passed" {
		t.Fatalf("summary %q", got)
	}
	pr.Checks = append(pr.Checks, git.Check{State: git.CheckSkipped})
	if got := checksSummary(pr); got != "3 checks: 2 passed, 1 skipped" {
		t.Fatalf("summary %q", got)
	}
	if got := pullDescription("<!-- template -->\r\nFixes it.\r\n<!--\nmore\n-->"); got != "Fixes it." {
		t.Fatalf("description %q", got)
	}
}

// Why a pull request cannot merge, as its state tells.
func TestMergeStatus(t *testing.T) {
	failing := []git.Check{{Name: "test", State: git.CheckFailed, Required: true}, {Name: "lint", State: git.CheckFailed},
		{Name: "build", State: git.CheckPending, Required: true}}
	for _, tc := range []struct {
		pr    git.BranchPull
		level mergeLevel
		want  []string
	}{
		{git.BranchPull{MergeState: "CLEAN", Base: "main"}, mergeReady, nil},
		{git.BranchPull{Draft: true, MergeState: "DRAFT"}, mergeBlocked, []string{"Mark it ready for review on GitHub to merge it"}},
		{git.BranchPull{Mergeable: "CONFLICTING", MergeState: "DIRTY", Base: "main"}, mergeBlocked,
			[]string{"This branch has conflicts with main that must be resolved"}},
		{git.BranchPull{MergeState: "BEHIND", Base: "main"}, mergeBlocked, []string{"This branch is out of date with main: update it to merge"}},
		{git.BranchPull{MergeState: "BLOCKED", Review: "CHANGES_REQUESTED", Checks: failing, Unresolved: 2}, mergeBlocked,
			[]string{"A reviewer requested changes", "1 required check failed", "1 required check is still running", "2 conversations are not resolved"}},
		// Where GitHub did not tell which checks are required, any.
		{git.BranchPull{MergeState: "BLOCKED", Checks: failing, Unresolved: -1}, mergeBlocked,
			[]string{"2 checks failed", "1 check is still running"}},
		{git.BranchPull{MergeState: "BLOCKED", Base: "main"}, mergeBlocked, []string{"The rules of main aren’t met yet"}},
		{git.BranchPull{MergeState: "UNSTABLE"}, mergeWarning, nil},
		{git.BranchPull{Mergeable: "UNKNOWN", MergeState: "UNKNOWN"}, mergeChecking, nil},
	} {
		m := mergeStatusOf(&tc.pr)
		if m.level != tc.level || !slices.Equal(m.reasons, tc.want) {
			t.Errorf("%+v: %+v, want level %d, reasons %q", tc.pr, m, tc.level, tc.want)
		}
	}
}

// A pull request read after the branch's changes show comes in at the
// top of their diffs, the first file chosen under it, not above out of
// sight.
func TestPullHeaderComesInView(t *testing.T) {
	repo, _ := testutil.RemoteRepo(t)
	testutil.Git(t, repo, "switch", "-q", "-c", "feature")
	if err := os.WriteFile(filepath.Join(repo, "feature.txt"), []byte(strings.Repeat("line\n", 200)), 0o644); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, repo, "add", "--all")
	testutil.Git(t, repo, "commit", "-q", "-m", "Add the feature")
	testutil.Git(t, repo, "push", "-q", "-u", "origin", "feature")
	testutil.Git(t, repo, "remote", "set-url", "origin", "https://github.com/hyoban/peek.git")
	testutil.FakeGH(t, "https://github.com/hyoban/peek")
	a, tt := testApp(t, repo, nil)
	pr := a.pullReq
	a.pullReq = nil // not read yet
	settle(tt)
	pr.Body = strings.Repeat("A paragraph of the description.\n\n", 80)
	a.pullReq = pr
	a.changed()
	settle(tt)
	if r, ok := tt.Find("By ada into main"); !ok || r.H == 0 {
		t.Fatalf("pull request's header out of sight: %+v", r)
	}
}

// pullRepo is a repository on a branch whose pull request gh tells of,
// with its checks: one failed, one running and one passed.
func pullRepo(t *testing.T) string {
	t.Helper()
	repo, _ := testutil.RemoteRepo(t)
	testutil.Git(t, repo, "switch", "-q", "-c", "feature")
	if err := os.WriteFile(filepath.Join(repo, "feature.txt"), []byte("feature\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, repo, "add", "--all")
	testutil.Git(t, repo, "commit", "-q", "-m", "Add the feature")
	testutil.Git(t, repo, "push", "-q", "-u", "origin", "feature")
	testutil.Git(t, repo, "remote", "set-url", "origin", "https://github.com/hyoban/peek.git")
	testutil.FakeGH(t, "https://github.com/hyoban/peek")
	return repo
}

// The system's list asks for the row of the branch's changes when it
// needs it, between frames too, and gets it with the checks' mark (#9).
func TestChecksBadgeBetweenFrames(t *testing.T) {
	a, _ := testApp(t, pullRepo(t), nil)
	var item func(git.Commit) ui.SourceListItem
	tt := ui.NewTester(func() {
		a.view()
		item = a.commitItem
	}, 1200, 800)
	settle(tt)
	settle(tt)
	i := slices.IndexFunc(a.commits, func(cm git.Commit) bool { return git.IsRange(cm.Hash) })
	if i < 0 || a.pullReq == nil {
		t.Fatalf("no branch's changes or pull request in %+v", a.commits)
	}
	if it := item(a.commits[i]); len(it.Badges) != 1 || it.Badges[0].Text != "✕" {
		t.Fatalf("badges %+v, want the failed checks' cross", it.Badges)
	}
}

// A pull request's description links its mentions and references as
// GitHub does: within the repository, in another, and of people and
// teams.
func TestGithubRef(t *testing.T) {
	const repo = "https://github.com/hyoban/peek"
	for _, c := range []struct {
		in   parser.Inline
		want string
	}{
		{parser.Inline{Kind: parser.Reference, Text: "#12"}, repo + "/issues/12"},
		{parser.Inline{Kind: parser.Reference, Text: "GH-7"}, repo + "/issues/7"},
		{parser.Inline{Kind: parser.Reference, Text: "egoist/mygo#1631"}, "https://github.com/egoist/mygo/issues/1631"},
		{parser.Inline{Kind: parser.Mention, Text: "@octocat"}, "https://github.com/octocat"},
		{parser.Inline{Kind: parser.Mention, Text: "@github/docs"}, "https://github.com/orgs/github/teams/docs"},
	} {
		if got, ok := githubRef(c.in, repo); !ok || got != c.want {
			t.Errorf("%s: %q, %v; want %q", c.in.Text, got, ok, c.want)
		}
	}
	if got, ok := githubRef(parser.Inline{Kind: parser.Reference, Text: "#12"}, ""); ok {
		t.Errorf("#12 without the repository's page went to %q", got)
	}
}

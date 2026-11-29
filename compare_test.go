package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"vael/internal/core"
	"vael/internal/workspace"
)

// TestCompareReadsCommittedAndWorkingChanges covers the base of a branch
// comparison: the files changed since the branches forked, and the
// uncommitted change of the working tree among them.
func TestCompareReadsCommittedAndWorkingChanges(t *testing.T) {
	a, _ := testDispatchApp(t)
	root := gitRepository(t)
	base := commitDiffGit(t, root, "branch", "--show-current")
	commitDiffWrite(t, root, "base.txt", "base\n")
	commitDiffGit(t, root, "add", ".")
	commitDiffGit(t, root, "commit", "-m", "base")
	fork := commitDiffGit(t, root, "rev-parse", "HEAD")

	commitDiffGit(t, root, "checkout", "-b", "topic")
	commitDiffWrite(t, root, "topic.txt", "topic\n")
	commitDiffGit(t, root, "add", ".")
	commitDiffGit(t, root, "commit", "-m", "topic")
	// A change that is not committed yet is part of the review as well.
	commitDiffWrite(t, root, "base.txt", "working\n")

	meta, files, err := readCompareDiff(context.Background(), a.backend, root, base)
	if err != nil {
		t.Fatal(err)
	}
	if meta.compare != base || meta.parent != fork {
		t.Fatalf("the comparison: %+v", meta)
	}
	if len(files) != 2 {
		t.Fatalf("the files: %+v", files)
	}
	want := map[string][3]string{
		"base.txt":  {"M", "base\n", "working\n"},
		"topic.txt": {"A", "", "topic\n"},
	}
	for _, f := range files {
		var old, next string
		if f.code[0] != 'A' {
			old, err = a.backend.Git(context.Background(), root, "show", meta.parent+":"+f.original)
		}
		if err == nil && f.code[0] != 'D' {
			next, err = a.backend.Read(context.Background(), filepath.Join(root, f.path))
		}
		if expected, ok := want[f.path]; !ok || err != nil || [3]string{f.code[0:1], old, next} != expected {
			t.Fatalf("the file %+v: %q -> %q: %v", f, old, next, err)
		}
	}
}

// TestCompareBranchesOffersTheOtherBranches checks the branches of the
// comparison: the branch that is open is left out, and the query filters
// the local and remote ones.
func TestCompareBranchesOffersTheOtherBranches(t *testing.T) {
	a := newApp()
	defer a.shutdown()
	a.repo = &workspace.Repository{Branch: "main"}
	a.branches = []string{"main", "dev", "feature/api"}
	a.remoteBranches = []string{"origin/dev", "origin/main"}
	if got := a.compareBranches(); len(got) != 4 || got[0] != "dev" || got[3] != "origin/main" {
		t.Fatalf("the branches: %v", got)
	}
	a.compareQuery = "dev"
	got := a.compareBranches()
	if len(got) != 2 || got[0] != "dev" || got[1] != "origin/dev" {
		t.Fatalf("the filtered branches: %v", got)
	}
}

// TestCompareOpensATabOfChangedFiles opens the comparison through the app,
// and draws it once its files are read.
func TestCompareOpensATabOfChangedFiles(t *testing.T) {
	a, queue := testDispatchApp(t)
	root := gitRepository(t)
	base := commitDiffGit(t, root, "branch", "--show-current")
	commitDiffWrite(t, root, "base.txt", "base\n")
	commitDiffGit(t, root, "add", ".")
	commitDiffGit(t, root, "commit", "-m", "base")
	commitDiffGit(t, root, "checkout", "-b", "topic")
	commitDiffWrite(t, root, "topic.txt", "topic\n")
	commitDiffGit(t, root, "add", ".")
	commitDiffGit(t, root, "commit", "-m", "topic")

	a.useProject(core.NewLocal(), nil, root)
	pumpUntil(t, queue, func() bool { return a.repo != nil })
	a.openCompare(base)
	pumpUntil(t, queue, func() bool {
		for _, tab := range a.tabs {
			if d := tab.commitDiff; d != nil && d.compare == base {
				return !d.loading
			}
		}
		return false
	})
	tab := a.active()
	if tab == nil || tab.commitDiff == nil || tab.commitDiff.compare != base {
		t.Fatalf("the tab: %+v", tab)
	}
	if len(tab.commitDiff.files) != 1 || tab.commitDiff.files[0].path != "topic.txt" {
		t.Fatalf("the files: %+v", tab.commitDiff.files)
	}
	tt := ui.NewTester(a.view, 1280, 840)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("与 "+base+" 比较") || !tt.HasText("topic.txt") {
		t.Fatalf("the comparison is not drawn: %v", tt.Texts())
	}
	// Opening the same comparison again returns to the tab.
	a.openCompare(base)
	if len(a.tabs) != 1 {
		t.Fatalf("the comparison opened twice: %+v", a.tabs)
	}
}

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"vael/internal/core"
	"vael/internal/workspace"
)

// TestConflictBlocksReadBothSides covers the markers Git writes: where the
// conflict is, what each side says, and an optional common ancestor.
func TestConflictBlocksReadBothSides(t *testing.T) {
	text := "top\n<<<<<<< HEAD\nours 1\nours 2\n=======\ntheirs\n>>>>>>> topic\n\nafter\n"
	blocks := conflictBlocks(text)
	if len(blocks) != 1 {
		t.Fatalf("the blocks: %+v", blocks)
	}
	block := blocks[0]
	if block.start != 4 || block.end != len(text)-len("\nafter\n") {
		t.Fatalf("the range: %d-%d", block.start, block.end)
	}
	if block.ours != "ours 1\nours 2\n" || block.theirs != "theirs\n" || block.base != "" {
		t.Fatalf("the sides: %+v", block)
	}
	if block.oursLabel != "HEAD" || block.theirsLabel != "topic" {
		t.Fatalf("the labels: %+v", block)
	}

	// diff3 adds the common ancestor between ||||||| and =======.
	diff3 := conflictBlocks("<<<<<<< ours\nA\n||||||| base\nB\n=======\nC\n>>>>>>> theirs\n")
	if len(diff3) != 1 || diff3[0].base != "B\n" || diff3[0].ours != "A\n" || diff3[0].theirs != "C\n" {
		t.Fatalf("the diff3 block: %+v", diff3)
	}
	if len(conflictBlocks("<<<<<<< HEAD\nnot closed\n")) != 0 {
		t.Fatal("an unclosed conflict was read")
	}
}

// TestConflictChoicesWriteTheSides checks what each button writes,
// including both sides in either order.
func TestConflictChoicesWriteTheSides(t *testing.T) {
	block := conflictBlock{ours: "ours\n", theirs: "theirs\n"}
	cases := []struct {
		choice conflictChoice
		want   string
	}{
		{keepOurs, "ours\n"},
		{keepTheirs, "theirs\n"},
		{keepBothOursFirst, "ours\ntheirs\n"},
		{keepBothTheirsFirst, "theirs\nours\n"},
	}
	for _, c := range cases {
		if got := conflictText(block, c.choice); got != c.want {
			t.Fatalf("choice %d: %q", c.choice, got)
		}
	}
}

// TestResolvingAConflictEditsTheBuffer checks that a side replaces the
// whole conflict, markers included, as one undoable edit.
func TestResolvingAConflictEditsTheBuffer(t *testing.T) {
	text := "top\n<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> topic\nafter\n"
	b := editor.NewBuffer(text)
	tab := &fileTab{path: "/p/a.txt", state: &editor.State{Buffer: b}}
	a := newApp()
	defer a.shutdown()
	a.tabs = []*fileTab{tab}
	a.selected = 0
	a.resolveConflict(tab, 0, keepBothTheirsFirst)
	want := "top\ntheirs\nours\nafter\n"
	if got := b.String(); got != want {
		t.Fatalf("the text: %q", got)
	}
	if a.conflictOf(tab) != nil {
		t.Fatal("the conflict stayed after it was resolved")
	}
}

// TestConflictedFileIsResolvedAndStaged covers the whole path through the
// toolbar: a real merge leaves markers, the first side is kept, and the
// file is saved and staged.
func TestConflictedFileIsResolvedAndStaged(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	a, queue := testDispatchApp(t)
	root := gitRepository(t)
	commitDiffWrite(t, root, "a.txt", "base\n")
	commitDiffGit(t, root, "add", ".")
	commitDiffGit(t, root, "commit", "-m", "base")
	base := commitDiffGit(t, root, "branch", "--show-current")
	commitDiffGit(t, root, "checkout", "-b", "topic")
	commitDiffWrite(t, root, "a.txt", "topic\n")
	commitDiffGit(t, root, "commit", "-am", "topic")
	commitDiffGit(t, root, "checkout", base)
	commitDiffWrite(t, root, "a.txt", "main\n")
	commitDiffGit(t, root, "commit", "-am", "main")
	if err := exec.Command("git", "-C", root, "merge", "topic").Run(); err == nil {
		t.Fatal("the merge did not conflict")
	}

	a.useProject(core.NewLocal(), nil, root)
	pumpUntil(t, queue, func() bool { return a.repo != nil && len(a.conflictedChanges()) == 1 })
	path := filepath.Join(root, "a.txt")
	a.openFile(path)
	pumpUntil(t, queue, func() bool { return a.tabForPath(path) != nil })
	tab := a.tabForPath(path)
	if blocks := a.conflictOf(tab); len(blocks) != 1 {
		t.Fatalf("the conflicts: %+v", blocks)
	}
	a.sidebar, a.section = true, "commit"
	tt := ui.NewTester(a.view, 1280, 840)
	tt.Frame()
	if !tt.HasText("合并冲突") || !tt.HasText("a.txt") {
		t.Fatalf("the toolbar is not drawn: %v", tt.Texts())
	}
	if err := tt.Click("传入"); err != nil {
		t.Fatalf("the keep-incoming button: %v", err)
	}
	if strings.Contains(tab.state.Buffer.String(), "<<<<<<<") {
		t.Fatalf("the markers stayed: %q", tab.state.Buffer.String())
	}
	tt.Frame()
	if err := tt.Click("保存并暂存"); err != nil {
		t.Fatalf("the save and stage button: %v", err)
	}
	pumpUntil(t, queue, func() bool { return !tab.saving && len(a.conflictedChanges()) == 0 })
	content, err := os.ReadFile(path)
	if err != nil || string(content) != "topic\n" {
		t.Fatalf("the file: %q %v", content, err)
	}
	staged, err := a.backend.Git(context.Background(), root, "diff", "--cached", "--name-only")
	if err != nil || !strings.Contains(staged, "a.txt") {
		t.Fatalf("the staged files: %q %v", staged, err)
	}
	status, err := workspace.StatusContext(context.Background(), root)
	if err != nil || len(status.Changes) == 0 {
		t.Fatalf("the merge state: %+v %v", status, err)
	}
}

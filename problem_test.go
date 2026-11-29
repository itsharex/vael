package main

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestTheProblemsListShowsWhatTheServersFound(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(root+"/main.go", []byte("package main\n\nfunc main() {\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a, queue := lspTestApp(t, root)
	a.showBottom = true
	a.bottomTab = "problems"
	a.openFile(root + "/main.go")
	pumpUntil(t, queue, func() bool { return a.tabOf(root+"/main.go") != nil })
	tab := a.tabOf(root + "/main.go")
	pumpUntil(t, queue, func() bool { return len(tab.state.Diagnostics()) > 0 })

	if a.problems() != 1 || a.problemBadge() != "1" {
		t.Fatalf("problems: %d, badge %q", a.problems(), a.problemBadge())
	}
	tt := ui.NewTester(a.view, 1280, 840)
	tt.Frame()
	for _, text := range []string{"问题", "假的错误", "main.go", "fake · 1:1"} {
		found := false
		for _, shown := range tt.Texts() {
			if shown == text {
				found = true
			}
		}
		if !found {
			t.Fatalf("%q is not drawn: %v", text, tt.Texts())
		}
	}
	// A problem goes to its place in the file.
	tab.state.Select(2, 2)
	if err := tt.Click("假的错误"); err != nil {
		t.Fatal(err)
	}
	if selection := tab.state.Selection(); selection.Anchor != 0 || selection.Head != 7 {
		t.Fatalf("the problem did not go to its range: %+v", selection)
	}
}

func TestTheProblemsListSaysWhenThereAreNone(t *testing.T) {
	a := newApp()
	defer a.shutdown()
	a.root = t.TempDir()
	a.showBottom = true
	a.bottomTab = "problems"
	tt := ui.NewTester(a.view, 1280, 840)
	tt.Frame()
	if _, ok := tt.Find("没有发现问题"); !ok {
		t.Fatalf("the list does not say it is empty: %v", tt.Texts())
	}
	if a.problemBadge() != "" {
		t.Fatalf("the badge of no problems is %q", a.problemBadge())
	}
}

// TestNextProblemWalksTheProblemsOfTheFile covers F8: the caret goes to
// each problem in order, wraps at the end, and Shift+F8 walks back.
func TestNextProblemWalksTheProblemsOfTheFile(t *testing.T) {
	a := newApp()
	defer a.shutdown()
	text := "package main\n\nvar one = missing\nvar two = missing\n"
	b := editor.NewBuffer(text)
	tab := &fileTab{path: "/p/main.go", state: &editor.State{Buffer: b}}
	tab.state.SetDiagnostics(b.Version(), []editor.Diagnostic{
		{Start: 20, End: 27, Message: "one"},
		{Start: 36, End: 43, Message: "two"},
		{Start: 47, End: 54, Message: "two again"},
	})
	a.tabs = []*fileTab{tab}
	a.selected = 0
	tab.state.GoTo(editor.Pos{Line: 0, Col: 0})

	a.nextProblem(1)
	if selection := tab.state.Selection(); selection.Start() != 20 {
		t.Fatalf("the first problem: %+v", selection)
	}
	a.nextProblem(1)
	if selection := tab.state.Selection(); selection.Start() != 36 {
		t.Fatalf("the second problem: %+v", selection)
	}
	a.nextProblem(1)
	if selection := tab.state.Selection(); selection.Start() != 47 {
		t.Fatalf("the third problem: %+v", selection)
	}
	a.nextProblem(1)
	if selection := tab.state.Selection(); selection.Start() != 20 {
		t.Fatalf("no wrap at the end: %+v", selection)
	}
	a.nextProblem(-1)
	if selection := tab.state.Selection(); selection.Start() != 47 {
		t.Fatalf("no wrap at the start: %+v", selection)
	}
}

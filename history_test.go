package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"vael/internal/core"
)

// TestNavigationGoesBackAndForward covers the reading history: opening
// another file remembers where the editor was, back returns there with the
// caret, and forward goes back to what came after.
func TestNavigationGoesBackAndForward(t *testing.T) {
	a, queue := testDispatchApp(t)
	root := t.TempDir()
	first := filepath.Join(root, "first.go")
	second := filepath.Join(root, "second.go")
	third := filepath.Join(root, "third.go")
	for _, path := range []string{first, second, third} {
		source := "package demo\n\nfunc Something() {}\n\n\n\n\n\nfunc Other() {}\n"
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.useProject(core.NewLocal(), nil, root)

	a.openFile(first)
	pumpUntil(t, queue, func() bool { return a.tabForPath(first) != nil })
	// The caret is on line 5 when the editor leaves for the second file.
	a.active().state.GoTo(editor.Pos{Line: 2, Col: 5})
	a.openFile(second)
	pumpUntil(t, queue, func() bool { return a.tabForPath(second) != nil && a.active().path == second })
	a.openFile(third)
	pumpUntil(t, queue, func() bool { return a.tabForPath(third) != nil && a.active().path == third })

	a.goBack()
	pumpUntil(t, queue, func() bool { return a.active() != nil && a.active().path == second })
	a.goBack()
	pumpUntil(t, queue, func() bool { return a.active() != nil && a.active().path == first })
	if at := a.active().state.CursorPos(); at.Line != 2 || at.Col != 5 {
		t.Fatalf("the caret came back to %+v", at)
	}

	a.goForward()
	pumpUntil(t, queue, func() bool { return a.active() != nil && a.active().path == second })
	a.goForward()
	pumpUntil(t, queue, func() bool { return a.active() != nil && a.active().path == third })

	// A new jump after going back clears where forward would have gone.
	a.goBack()
	pumpUntil(t, queue, func() bool { return a.active() != nil && a.active().path == second })
	a.openFile(first)
	pumpUntil(t, queue, func() bool { return a.active() != nil && a.active().path == first })
	if len(a.navForward) != 0 {
		t.Fatalf("forward still holds %+v", a.navForward)
	}
}

// TestJumpingWithinAFileIsRemembered covers a jump inside one file: going
// back returns to the caret the jump left.
func TestJumpingWithinAFileIsRemembered(t *testing.T) {
	a, queue := testDispatchApp(t)
	root := t.TempDir()
	path := filepath.Join(root, "main.go")
	source := "package main\n\nfunc main() {}\n\nfunc other() {}\n"
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	a.useProject(core.NewLocal(), nil, root)
	a.openFile(path)
	pumpUntil(t, queue, func() bool { return a.tabForPath(path) != nil })
	a.active().state.GoTo(editor.Pos{Line: 0, Col: 1})
	a.openFileAt(path, len("package main\n\nfunc main() {}\n\n"), len("package main\n\nfunc main() {}\n\nfunc other"))
	if at := a.active().state.CursorPos(); at.Line != 4 {
		t.Fatalf("the jump did not move the caret: %+v", at)
	}
	a.goBack()
	pumpUntil(t, queue, func() bool { return a.active().state.CursorPos().Line == 0 })
	if at := a.active().state.CursorPos(); at.Col != 1 {
		t.Fatalf("the caret came back to %+v", at)
	}
}

// TestNextDeclarationMovesBetweenFunctions covers the method keys: the
// caret goes to each function or method in the file, and wraps.
func TestNextDeclarationMovesBetweenFunctions(t *testing.T) {
	a := newApp()
	defer a.shutdown()
	text := "package main\n\nfunc One() {}\n\nfunc Two() {}\n\nfunc (t T) Three() {}\n"
	b := editor.NewBuffer(text)
	tab := &fileTab{path: "/p/main.go", state: &editor.State{Buffer: b}}
	a.tabs = []*fileTab{tab}
	a.selected = 0
	tab.state.GoTo(editor.Pos{Line: 0, Col: 0})

	a.nextDeclaration(1)
	if at := tab.state.Selection().Head; at != 14 {
		t.Fatalf("the first declaration: %d", at)
	}
	a.nextDeclaration(1)
	if at := tab.state.Selection().Head; at != 29 {
		t.Fatalf("the second declaration: %d", at)
	}
	a.nextDeclaration(1)
	if at := tab.state.Selection().Head; at != 44 {
		t.Fatalf("the method: %d", at)
	}
	a.nextDeclaration(1)
	if at := tab.state.Selection().Head; at != 14 {
		t.Fatalf("no wrap at the end: %d", at)
	}
	a.nextDeclaration(-1)
	if at := tab.state.Selection().Head; at != 44 {
		t.Fatalf("no wrap at the start: %d", at)
	}
}

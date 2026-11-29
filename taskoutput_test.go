package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"vael/internal/core"
)

// TestTaskLocationsAreRead covers the places a compiler and a test runner
// print: relative, absolute, Windows, with and without a column, and what
// is not a place at all.
func TestTaskLocationsAreRead(t *testing.T) {
	cases := []struct {
		line   string
		path   string
		number int
		column int
		ok     bool
	}{
		{"./internal/core/server.go:42:7: undefined: foo", "./internal/core/server.go", 42, 7, true},
		{"/tmp/main.go:3: no such file", "/tmp/main.go", 3, 0, true},
		{"main.go:12: too many arguments", "main.go", 12, 0, true},
		{"C:\\src\\a.go:12:4: broken", "C:\\src\\a.go", 12, 4, true},
		{"https://example.com/a.go:1", "", 0, 0, false},
		{"notes.txt:3", "", 0, 0, false},
		{"no location here", "", 0, 0, false},
	}
	for _, c := range cases {
		path, number, column, ok := taskLocation(c.line)
		if path != c.path || number != c.number || column != c.column || ok != c.ok {
			t.Fatalf("%q: %q %d %d %v", c.line, path, number, column, ok)
		}
	}
}

// TestTaskOutputOpensItsPlace clicks a build error in the task panel and
// lands on the line and column it names.
func TestTaskOutputOpensItsPlace(t *testing.T) {
	a, queue := testDispatchApp(t)
	root := t.TempDir()
	path := filepath.Join(root, "main.go")
	if err := os.WriteFile(path, []byte("package main\n\nfunc main() {}\n\nfunc other() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.useProject(core.NewLocal(), nil, root)
	pumpUntil(t, queue, func() bool { return a.root == root })
	a.sidebar, a.section = true, "tasks"
	a.task.command = "go test ./..."
	a.task.code = 1
	a.task.output = "main.go:5:6: undefined: other\n\nok  \tvael\t0.1s\n"
	tt := ui.NewTester(a.view, 1280, 840)
	tt.Frame()
	if !tt.HasText("main.go:5:6: undefined: other") {
		t.Fatalf("the output is not drawn: %v", tt.Texts())
	}
	if err := tt.Click("main.go:5:6: undefined: other"); err != nil {
		t.Fatal(err)
	}
	pumpUntil(t, queue, func() bool { return a.tabForPath(path) != nil })
	if at := a.tabForPath(path).state.CursorPos(); at.Line != 4 || at.Col != 5 {
		t.Fatalf("the place: %+v", at)
	}
}

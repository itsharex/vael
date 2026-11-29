package main

import (
	"os"
	"path/filepath"
	"testing"

	"vael/internal/core"
)

// TestCounterpartNamesPairsTheFiles covers the pairs of each language.
func TestCounterpartNamesPairsTheFiles(t *testing.T) {
	cases := map[string]string{
		"server.go":      "server_test.go",
		"server_test.go": "server.go",
		"Widget.h":       "Widget.mm",
		"Widget.mm":      "Widget.h",
		"store.test.ts":  "store.ts",
		"store.ts":       "store.test.ts",
		"test_store.py":  "store.py",
		"store_test.py":  "store.py",
		"store.py":       "test_store.py",
	}
	for name, want := range cases {
		names := counterpartNames(name)
		found := false
		for _, got := range names {
			if got == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("%s: %v does not hold %s", name, names, want)
		}
	}
	if len(counterpartNames("README.md")) != 0 {
		t.Fatal("a Markdown file got a counterpart")
	}
}

// TestNextCounterpartOpensTheOtherFile walks from an implementation to its
// test and back, with the folder read by the project.
func TestNextCounterpartOpensTheOtherFile(t *testing.T) {
	a, queue := testDispatchApp(t)
	root := t.TempDir()
	for _, name := range []string{"server.go", "server_test.go", "other.go"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("package demo\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.useProject(core.NewLocal(), nil, root)
	pumpUntil(t, queue, func() bool { return len(a.entries[root]) > 0 })
	server := filepath.Join(root, "server.go")
	test := filepath.Join(root, "server_test.go")
	a.openFile(server)
	pumpUntil(t, queue, func() bool { return a.tabForPath(server) != nil })
	a.nextCounterpart(1)
	pumpUntil(t, queue, func() bool { return a.active() != nil && a.active().path == test })
	a.nextCounterpart(1)
	pumpUntil(t, queue, func() bool { return a.active() != nil && a.active().path == server })
}

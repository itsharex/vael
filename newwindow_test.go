package main

import "testing"

// TestLaunchArgsReadsAnotherWindow covers the arguments of a second window:
// the flag that keeps its session apart, and the project after it.
func TestLaunchArgsReadsAnotherWindow(t *testing.T) {
	root, another := launchArgs([]string{newWindowFlag, "/tmp/project"})
	if !another || root != "/tmp/project" {
		t.Fatalf("the arguments: %q %v", root, another)
	}
	root, another = launchArgs([]string{"/tmp/project", newWindowFlag})
	if !another || root != "/tmp/project" {
		t.Fatalf("the flag after the project: %q %v", root, another)
	}
	root, another = launchArgs(nil)
	if another || root != "" {
		t.Fatalf("no arguments: %q %v", root, another)
	}
	args := newWindowArgs("/tmp/project")
	if len(args) != 2 || args[0] != newWindowFlag || args[1] != "/tmp/project" {
		t.Fatalf("the new window's arguments: %v", args)
	}
	if args := newWindowArgs(""); len(args) != 1 || args[0] != newWindowFlag {
		t.Fatalf("a new window without a project: %v", args)
	}
}

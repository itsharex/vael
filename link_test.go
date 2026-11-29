package main

import (
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

// TestRemoteLinksReadTheFormsOfAGitRemote covers the addresses of a
// project: the scp form, ssh and https, with the .git suffix gone.
func TestRemoteLinksReadTheFormsOfAGitRemote(t *testing.T) {
	cases := []struct{ remote, base, host string }{
		{"git@github.com:tk103331/vael.git", "https://github.com/tk103331/vael", "github.com"},
		{"https://github.com/tk103331/vael.git", "https://github.com/tk103331/vael", "github.com"},
		{"ssh://git@gitlab.com/group/see.git", "https://gitlab.com/group/see", "gitlab.com"},
		{"git://github.com/tk103331/vael", "https://github.com/tk103331/vael", "github.com"},
	}
	for _, c := range cases {
		base, host, ok := linkRemote(c.remote)
		if !ok || base != c.base || host != c.host {
			t.Fatalf("%q: %q %q %v", c.remote, base, host, ok)
		}
	}
	if _, _, ok := linkRemote(""); ok {
		t.Fatal("an empty remote became a link")
	}
}

// TestLineLinksFollowTheHost checks the shape of the address and the line
// range it names.
func TestLineLinksFollowTheHost(t *testing.T) {
	github, ok := lineLink("git@github.com:tk103331/vael.git", "main", "internal/my file.go", 3, 5)
	if !ok || github != "https://github.com/tk103331/vael/blob/main/internal/my%20file.go#L3-L5" {
		t.Fatalf("github: %q", github)
	}
	gitlab, ok := lineLink("https://gitlab.com/group/see.git", "dev", "main.go", 7, 7)
	if !ok || gitlab != "https://gitlab.com/group/see/-/blob/dev/main.go#L7" {
		t.Fatalf("gitlab: %q", gitlab)
	}
}

// TestLineRangeEndsBeforeALineThatIsNotSelected checks the lines of a
// selection: a selection that ends at the start of a line does not include
// it, and a caret alone names its own line.
func TestLineRangeEndsBeforeALineThatIsNotSelected(t *testing.T) {
	b := editor.NewBuffer("one\ntwo\nthree\n")
	tab := &fileTab{path: "/p/a.go", state: &editor.State{Buffer: b}}
	tab.state.Select(4, 8) // "two\n": line 2 alone
	if first, last := lineRange(tab); first != 2 || last != 2 {
		t.Fatalf("the range: %d-%d", first, last)
	}
	tab.state.Select(4, 9) // "two\nthree"
	if first, last := lineRange(tab); first != 2 || last != 3 {
		t.Fatalf("the range: %d-%d", first, last)
	}
	tab.state.Select(0, 0)
	if first, last := lineRange(tab); first != 1 || last != 1 {
		t.Fatalf("the caret's line: %d-%d", first, last)
	}
}

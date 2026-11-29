package main

import (
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

// TestThePageGuideIsAColumn puts the guide at the column of the setting,
// or takes it away, on every editor styled after it changes.
func TestThePageGuideIsAColumn(t *testing.T) {
	a := newApp()
	defer a.shutdown()
	state := &editor.State{Buffer: editor.NewBuffer("package main\n")}
	a.pageGuide = 0
	a.styleEditor(state)
	if len(state.WrapGuides) != 0 {
		t.Fatalf("no guide: %v", state.WrapGuides)
	}
	a.pageGuide = 100
	a.styleEditor(state)
	if len(state.WrapGuides) != 1 || state.WrapGuides[0] != 100 {
		t.Fatalf("the guide: %v", state.WrapGuides)
	}
	a.pageGuide = 120
	a.styleEditor(state)
	if len(state.WrapGuides) != 1 || state.WrapGuides[0] != 120 {
		t.Fatalf("the moved guide: %v", state.WrapGuides)
	}
}

// TestThePageGuideSurvivesTheSession keeps the column in the saved layout.
func TestThePageGuideSurvivesTheSession(t *testing.T) {
	a := newApp()
	defer a.shutdown()
	a.pageGuide = 80
	b := newApp()
	defer b.shutdown()
	b.applyLayout(a.snapshot())
	if b.pageGuide != 80 {
		t.Fatalf("the restored guide: %d", b.pageGuide)
	}
}

package main

import "testing"

// TestSavedSearchesKeepTheNewest checks saving: a query is kept with its
// path filter and case, saving it again moves it first without a copy, and
// the current one can be removed.
func TestSavedSearchesKeepTheNewest(t *testing.T) {
	a := newApp()
	defer a.shutdown()
	a.searchQuery, a.searchPath, a.searchCase = "cat", "*.go", true
	a.saveCurrentSearch()
	a.searchQuery = "dog"
	a.saveCurrentSearch()
	if len(a.savedSearches) != 2 || a.savedSearches[0].Query != "dog" {
		t.Fatalf("the searches: %+v", a.savedSearches)
	}
	a.searchQuery, a.searchPath, a.searchCase = "cat", "*.go", true
	if !a.isCurrentSearchSaved() {
		t.Fatal("the current search is not known")
	}
	a.saveCurrentSearch()
	if len(a.savedSearches) != 2 || a.savedSearches[0].Query != "cat" {
		t.Fatalf("saving again duplicated: %+v", a.savedSearches)
	}
	a.removeCurrentSearch()
	if len(a.savedSearches) != 1 || a.savedSearches[0].Query != "dog" {
		t.Fatalf("the removal: %+v", a.savedSearches)
	}
	a.searchQuery = "not saved"
	a.removeCurrentSearch()
	if len(a.savedSearches) != 1 {
		t.Fatalf("an unsaved search was removed: %+v", a.savedSearches)
	}
}

// TestSavedSearchesSurviveTheSession keeps them in the saved layout.
func TestSavedSearchesSurviveTheSession(t *testing.T) {
	a := newApp()
	defer a.shutdown()
	a.searchQuery, a.searchPath, a.searchCase = "needle", "internal/", true
	a.searchWholeWord, a.searchRegex = true, true
	a.saveCurrentSearch()
	session := a.snapshot()
	b := newApp()
	defer b.shutdown()
	b.applyLayout(session)
	if len(b.savedSearches) != 1 || b.savedSearches[0].Query != "needle" ||
		b.savedSearches[0].Path != "internal/" || !b.savedSearches[0].MatchCase ||
		!b.savedSearches[0].WholeWord || !b.savedSearches[0].Regex {
		t.Fatalf("the restored searches: %+v", b.savedSearches)
	}
	if b.searchPath != "internal/" {
		t.Fatalf("the path filter: %q", b.searchPath)
	}
}

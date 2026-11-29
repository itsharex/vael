package main

import (
	"reflect"
	"testing"
)

// TestSearchPathFilters covers the terms of a path filter: a substring, a
// glob on the name, several terms that must all match, and an excluded
// one.
func TestSearchPathFilters(t *testing.T) {
	files := []string{
		"internal/store/store.go",
		"internal/store/store_test.go",
		"cmd/vael/main.go",
		"README.md",
		"docs/guide.md",
	}
	cases := []struct {
		filter string
		want   []string
	}{
		{"", files},
		{"internal", []string{"internal/store/store.go", "internal/store/store_test.go"}},
		{"store", []string{"internal/store/store.go", "internal/store/store_test.go"}},
		{"*.go", []string{"internal/store/store.go", "internal/store/store_test.go", "cmd/vael/main.go"}},
		{"internal *.go !test", []string{"internal/store/store.go"}},
		{"GO", []string{"internal/store/store.go", "internal/store/store_test.go", "cmd/vael/main.go"}},
		{"nothing", nil},
	}
	for _, c := range cases {
		if got := searchFiles(files, c.filter); !reflect.DeepEqual(got, c.want) {
			t.Fatalf("%q: %v", c.filter, got)
		}
	}
}

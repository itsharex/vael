package main

import (
	"path/filepath"
	"strings"
)

// Path filters: the files a project search or replacement looks in, as See
// filters its workspace search. Terms are separated by commas or spaces;
// a term with * ? or [ is a glob, a term starting with ! leaves files out,
// and every other term must be part of the path.
func searchFiles(files []string, filter string) []string {
	filter = strings.TrimSpace(filter)
	if filter == "" {
		return files
	}
	terms := strings.FieldsFunc(filter, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t'
	})
	var include, exclude []string
	for _, term := range terms {
		term = strings.TrimSpace(term)
		if term == "" || term == "!" {
			continue
		}
		if strings.HasPrefix(term, "!") && len(term) > 1 {
			exclude = append(exclude, strings.ToLower(term[1:]))
		} else {
			include = append(include, strings.ToLower(term))
		}
	}
	matches := func(term, path string) bool {
		lower := strings.ToLower(filepath.ToSlash(path))
		if strings.ContainsAny(term, "*?[") {
			if ok, err := filepath.Match(term, lower); err == nil && ok {
				return true
			}
			if ok, err := filepath.Match(term, strings.ToLower(filepath.Base(path))); err == nil && ok {
				return true
			}
		}
		return strings.Contains(lower, term)
	}
	var kept []string
	for _, path := range files {
		ok := true
		for _, term := range include {
			if !matches(term, path) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		for _, term := range exclude {
			if matches(term, path) {
				ok = false
				break
			}
		}
		if ok {
			kept = append(kept, path)
		}
	}
	return kept
}

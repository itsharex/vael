package main

import (
	"path/filepath"
	"sort"
	"strings"

	"vael/internal/workspace"
)

// Related files: the pair a file makes with another in the same folder,
// such as server_test.go with server.go, as See's Next Counterpart does.

// counterpartNames are the names a file is related to: the test of a Go
// file, the header of an implementation, and the other way around.
func counterpartNames(name string) []string {
	ext := strings.ToLower(filepath.Ext(name))
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	var names []string
	switch ext {
	case ".go":
		if strings.HasSuffix(stem, "_test") {
			names = append(names, strings.TrimSuffix(stem, "_test")+".go")
		} else {
			names = append(names, stem+"_test.go")
		}
	case ".h", ".hh", ".hpp":
		for _, other := range []string{".m", ".mm", ".c", ".cc", ".cpp", ".cxx"} {
			names = append(names, stem+other)
		}
	case ".m", ".mm", ".c", ".cc", ".cpp", ".cxx":
		names = append(names, stem+".h")
		names = append(names, stem+".hpp")
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		for _, suffix := range []string{".test", ".spec"} {
			names = append(names, stem+suffix+filepath.Ext(name))
		}
		if strings.HasSuffix(stem, ".test") || strings.HasSuffix(stem, ".spec") {
			if i := strings.LastIndex(stem, "."); i > 0 {
				names = append(names, stem[:i]+filepath.Ext(name))
			}
		}
	case ".py":
		if strings.HasPrefix(stem, "test_") {
			names = append(names, strings.TrimPrefix(stem, "test_")+".py")
		} else if strings.HasSuffix(stem, "_test") {
			names = append(names, strings.TrimSuffix(stem, "_test")+".py")
		} else {
			names = append(names, "test_"+stem+".py", stem+"_test.py")
		}
	}
	return names
}

// nextCounterpart opens the next or previous related file in the folder,
// wrapping at either end. When the folder has not been read yet it is read
// first.
func (a *app) nextCounterpart(delta int) {
	tab := a.active()
	if tab == nil || !a.requireProject() {
		a.message, a.messageKind = "请先打开一个文件。", "info"
		return
	}
	dir := filepath.Dir(tab.path)
	choose := func(entries []workspace.Entry) {
		names := counterpartNames(filepath.Base(tab.path))
		var matches []string
		for _, entry := range entries {
			if entry.Dir {
				continue
			}
			for _, name := range names {
				if entry.Name == name {
					matches = append(matches, entry.Name)
					break
				}
			}
		}
		if len(matches) == 0 {
			a.message, a.messageKind = "同目录里没有相关文件。", "info"
			return
		}
		sort.Strings(matches)
		index := -1
		current := filepath.Base(tab.path)
		for i, name := range matches {
			if delta >= 0 && name > current {
				index = i
				break
			}
			if delta < 0 && name < current {
				index = i
			}
		}
		if index < 0 {
			if delta >= 0 {
				index = 0
			} else {
				index = len(matches) - 1
			}
		}
		a.openFile(a.joinPath(dir, matches[index]))
	}
	if entries, ok := a.entries[dir]; ok {
		choose(entries)
		return
	}
	// The folder's tree may not have been expanded: read it, and choose
	// when its entries come back.
	generation, backend, ctx := a.generation, a.backend, a.projectCtx
	go func() {
		entries, err := backend.List(ctx, dir)
		a.update(func() {
			if generation != a.generation {
				return
			}
			if err != nil {
				a.report(err)
				return
			}
			a.entries[dir] = entries
			if a.active() != nil && a.active().path == tab.path {
				choose(entries)
			}
		})
	}()
}

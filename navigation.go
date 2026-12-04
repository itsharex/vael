package main

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"vael/internal/workspace"
)

func (a *app) refreshIndex() {
	if a.root == "" || a.disconnected {
		return
	}
	if a.indexCancel != nil {
		a.indexCancel()
	}
	ctx, cancel := context.WithCancel(a.projectCtx)
	a.indexCancel = cancel
	a.indexVersion++
	version, generation, root := a.indexVersion, a.generation, a.root
	a.indexing = true
	backend := a.backend
	go func() {
		index, err := backend.Index(ctx, root)
		a.update(func() {
			if generation != a.generation || version != a.indexVersion {
				return
			}
			a.indexing = false
			if ctx.Err() != nil {
				return
			}
			a.report(err)
			if err == nil {
				a.index = index
			}
		})
	}()
}
func (a *app) beginSearch() {
	if !a.requireProject() {
		return
	}
	if a.searchCancel != nil {
		a.searchCancel()
	}
	a.searchVersion++
	version := a.searchVersion
	a.searchResults = workspace.SearchResults{}
	if strings.TrimSpace(a.searchQuery) == "" {
		a.searching = false
		return
	}
	ctx, cancel := context.WithCancel(a.projectCtx)
	a.searchCancel = cancel
	generation, root, query, pathFilter := a.generation, a.root, a.searchQuery, a.searchPath
	searchOptions := workspace.SearchOptions{MatchCase: a.searchCase, WholeWord: a.searchWholeWord, Regex: a.searchRegex}
	a.searching = true
	backend := a.backend
	go func() {
		// Refresh the candidate list so newly created files and ignore rules apply.
		index, err := backend.Index(ctx, root)
		var results workspace.SearchResults
		if err == nil {
			results, err = backend.SearchOptions(ctx, root, searchFiles(index.Files, pathFilter), query, searchOptions)
			results.Limited = results.Limited || index.Limited
		}
		a.update(func() {
			if generation != a.generation || version != a.searchVersion {
				return
			}
			a.searching = false
			if ctx.Err() != nil {
				return
			}
			a.report(err)
			if err == nil {
				a.index = index
				a.searchResults = results
			}
		})
	}()
}

// replaceAll replaces the query of the search panel in the files of the
// project, and says what changed.
func (a *app) replaceAll() {
	if !a.requireProject() {
		return
	}
	query := strings.TrimSpace(a.searchQuery)
	if query == "" {
		return
	}
	ctx, cancel := context.WithCancel(a.projectCtx)
	a.searchCancel = cancel
	generation, root, replacement, pathFilter := a.generation, a.root, a.replaceWith, a.searchPath
	replaceOptions := workspace.ReplaceOptions{MatchCase: a.searchCase, WholeWord: a.searchWholeWord, Regex: a.searchRegex}
	backend := a.backend
	go func() {
		index, err := backend.Index(ctx, root)
		var result workspace.ReplaceResult
		if err == nil {
			result, err = backend.ReplaceAllOptions(ctx, root, searchFiles(index.Files, pathFilter), query, replacement, replaceOptions)
		}
		a.update(func() {
			if generation != a.generation {
				return
			}
			a.report(err)
			if err == nil {
				a.message = fmt.Sprintf("替换了 %d 处（%d 个文件）", result.Occurrences, result.Files)
				a.refreshGit()
				a.refreshIndex()
			}
		})
	}()
}

// currentSearch is the search as the panel has it now, for saving.
func (a *app) currentSearch() workspace.SavedSearch {
	return workspace.SavedSearch{
		Query:     strings.TrimSpace(a.searchQuery),
		Path:      strings.TrimSpace(a.searchPath),
		MatchCase: a.searchCase,
		WholeWord: a.searchWholeWord,
		Regex:     a.searchRegex,
	}
}

// sameSearch reports whether two saved searches ask the same thing.
func sameSearch(a, b workspace.SavedSearch) bool {
	return a.Query == b.Query && a.Path == b.Path && a.MatchCase == b.MatchCase &&
		a.WholeWord == b.WholeWord && a.Regex == b.Regex
}

// saveCurrentSearch keeps the search of the panel, the newest first, with
// its path filter and case setting.
func (a *app) saveCurrentSearch() {
	search := a.currentSearch()
	if search.Query == "" {
		a.message, a.messageKind = "请先输入要保存的搜索。", "info"
		return
	}
	kept := make([]workspace.SavedSearch, 0, len(a.savedSearches)+1)
	for _, saved := range a.savedSearches {
		if !sameSearch(saved, search) {
			kept = append(kept, saved)
		}
	}
	a.savedSearches = append([]workspace.SavedSearch{search}, kept...)
	if len(a.savedSearches) > 10 {
		a.savedSearches = a.savedSearches[:10]
	}
	a.message, a.messageKind = "已保存搜索“"+search.Query+"”。", "success"
}

// removeCurrentSearch forgets the search of the panel when it is kept.
func (a *app) removeCurrentSearch() {
	search := a.currentSearch()
	kept := make([]workspace.SavedSearch, 0, len(a.savedSearches))
	for _, saved := range a.savedSearches {
		if !sameSearch(saved, search) {
			kept = append(kept, saved)
		}
	}
	if len(kept) == len(a.savedSearches) {
		a.message, a.messageKind = "这个搜索还没有保存。", "info"
		return
	}
	a.savedSearches = kept
	a.message, a.messageKind = "已删除保存的搜索“"+search.Query+"”。", "success"
}

// isCurrentSearchSaved reports whether the panel's search is in the list.
func (a *app) isCurrentSearchSaved() bool {
	search := a.currentSearch()
	for _, saved := range a.savedSearches {
		if sameSearch(saved, search) {
			return true
		}
	}
	return false
}

// applySavedSearch puts a saved search in the panel and runs it.
func (a *app) applySavedSearch(search workspace.SavedSearch) {
	a.searchQuery, a.searchPath, a.searchCase = search.Query, search.Path, search.MatchCase
	a.searchWholeWord, a.searchRegex = search.WholeWord, search.Regex
	a.sidebar, a.section = true, "search"
	a.beginSearch()
}

// savedSearchMenu is the start button beside a search: save what is in the
// panel, run a saved query, or forget the current one.
func (a *app) savedSearchMenu(c *ui.Context, p palette) {
	b := ui.ButtonBase(c).Height(22).Padding(0, 6).Radius(4).Gap(4).Label("保存的搜索")
	b.Children(func() {
		ui.Icon(c, starIcon).Size(10, 10).TextColor(p.muted)
		ui.Text(c, "保存的搜索").FontSize(10.5).TextColor(p.muted)
	})
	if b.Hovered() {
		b.Background(p.edge)
	}
	b.Menu(func(m *ui.Menu) {
		if m.Item("保存当前查询").Chosen() {
			a.saveCurrentSearch()
		}
		if len(a.savedSearches) > 0 {
			m.Separator()
		}
		for _, saved := range a.savedSearches {
			saved := saved
			label := saved.Query
			if saved.Path != "" {
				label += " · " + saved.Path
			}
			if saved.MatchCase {
				label += " · Aa"
			}
			if saved.WholeWord {
				label += " · W"
			}
			if saved.Regex {
				label += " · .*"
			}
			if m.Item(label).Chosen() {
				a.applySavedSearch(saved)
			}
		}
		if a.isCurrentSearchSaved() {
			m.Separator()
			if m.Item("删除当前查询").Chosen() {
				a.removeCurrentSearch()
			}
		}
	})
}

func (a *app) searchView(c *ui.Context, p palette) {
	ui.Text(c, "项目搜索").FontSize(13).FontWeight(650).TextColor(p.text)
	input := ui.TextInput(c, &a.searchQuery).FillWidth().Placeholder("搜索文本，按 Enter 开始").Label("项目搜索文本")
	filter := ui.TextInput(c, &a.searchPath).FillWidth().Placeholder("路径过滤，如 internal/, *.go, !test").Label("搜索路径过滤")
	submitted := input.Submitted() || filter.Submitted()
	ui.TextInput(c, &a.replaceWith).FillWidth().Placeholder("替换为…").Label("项目替换文本")
	ui.Row(c).FillWidth().Gap(4).Children(func() {
		a.savedSearchMenu(c, p)
		if strings.TrimSpace(a.searchQuery) != "" {
			if quiet(c, "全部替换", false, p) {
				message := "把项目文件中的 “" + strings.TrimSpace(a.searchQuery) + "” 全部替换为 “" + a.replaceWith + "”。"
				if strings.TrimSpace(a.searchPath) != "" {
					message += "只处理路径匹配 “" + strings.TrimSpace(a.searchPath) + "” 的文件。"
				}
				a.confirm = &confirmation{"全部替换？", message, func() { a.replaceAll() }}
			}
		}
	})
	ui.Row(c).FillWidth().Gap(4).Children(func() {
		if quiet(c, "Aa", a.searchCase, p) {
			a.searchCase = !a.searchCase
		}
		if quiet(c, "W", a.searchWholeWord, p) {
			a.searchWholeWord = !a.searchWholeWord
		}
		if quiet(c, ".*", a.searchRegex, p) {
			a.searchRegex = !a.searchRegex
		}
		ui.Spacer(c)
		if a.searching {
			if quiet(c, "停止", false, p) {
				if a.searchCancel != nil {
					a.searchCancel()
				}
				a.searchVersion++
				a.searching = false
			}
		}
		if quiet(c, "搜索", false, p) || submitted {
			a.beginSearch()
		}
	})
	status := fmt.Sprintf("%d 处匹配", len(a.searchResults.Matches))
	if strings.TrimSpace(a.searchPath) != "" {
		status += " · 路径过滤：" + strings.TrimSpace(a.searchPath)
	}
	if a.searching {
		status = "正在搜索…"
	}
	ui.Text(c, status).FontSize(11).TextColor(p.muted)
	if a.searchResults.Limited {
		ui.Text(c, "结果已截断：最多 500 处匹配、64 MiB 文本。").FontSize(11).TextColor(p.muted)
	}
	if a.searchResults.Skipped > 0 {
		ui.Textf(c, "跳过 %d 个非文本、过大或不可读文件", a.searchResults.Skipped).FontSize(10).TextColor(p.muted)
	}
	ui.Scroll(c).FillWidth().Grow(1).Children(func() {
		ui.Column(c).FillWidth().Gap(3).Children(func() {
			previous := ""
			for _, match := range a.searchResults.Matches {
				match := match
				if previous != match.Path {
					ui.Text(c, match.Path).FontSize(11).FontWeight(650).TextColor(p.text).Padding(6, 2).SingleLine().Ellipsis("…")
					previous = match.Path
				}
				b := ui.ButtonBase(c).FillWidth().MinHeight(28).Padding(5).Radius(4).Label(fmt.Sprintf("%s:%d", match.Path, match.Line))
				if b.Hovered() {
					b.Background(p.edge)
				}
				b.Children(func() {
					ui.Text(c, fmt.Sprintf("%d  %s", match.Line, match.Text)).FontSize(11).TextColor(p.muted).SingleLine().Ellipsis("…")
				})
				if b.Clicked() {
					a.openSearchResult(match)
				}
			}
		})
	})
	ui.Text(c, "搜索磁盘文件 · 遵循 Git 忽略规则").FontSize(10).TextColor(p.muted)
}
func (a *app) openSearchResult(match workspace.SearchMatch) {
	path := a.joinPath(a.root, match.Path)
	// Search offsets are from disk; refuse to select a stale range in dirty buffers.
	for _, f := range a.tabs {
		if f.path == path && f.state != nil && f.state.Buffer.Modified() {
			a.openFile(path)
			a.message = "此文件有未保存的修改，搜索位置基于磁盘版本，请在编辑器中查找对应文本。"
			return
		}
	}
	a.openFileAt(path, match.Start, match.End)
}

// quickOpenMatches starts with the files the user opened last, then switches
// to ranked project matches as soon as they type a query.
func (a *app) quickOpenMatches(query string) ([]string, bool) {
	if strings.TrimSpace(query) == "" {
		known := make(map[string]bool, len(a.index.Files))
		for _, path := range a.index.Files {
			known[path] = true
		}
		recent := make([]string, 0, len(a.recentFiles))
		seen := make(map[string]bool, len(a.recentFiles))
		for _, path := range a.recentFiles {
			rel, err := a.relativePath(a.root, path)
			if err != nil || seen[rel] || (len(known) > 0 && !known[rel]) || (len(known) == 0 && !a.indexing) {
				continue
			}
			seen[rel] = true
			recent = append(recent, rel)
			if len(recent) == 80 {
				break
			}
		}
		if len(recent) > 0 {
			return recent, true
		}
	}
	return workspace.MatchFiles(a.index.Files, query, 80), false
}

func (a *app) quickOpenView(c *ui.Context, p palette) {
	if !a.quickOpen {
		return
	}
	parts := parseQuickQuery(a.quickQuery)
	if parts.symbolOnly {
		a.symbolQuickOpen(c, p, parts)
		return
	}
	matches, recent := a.quickOpenMatches(parts.file)
	if a.quickQuery != a.quickShown {
		// New results, new choice: the first match is what Enter opens.
		a.quickShown = a.quickQuery
		a.quickSelected = 0
		a.quickFileList = ui.ListState{}
	}
	if a.quickSelected >= len(matches) {
		a.quickSelected = max(0, len(matches)-1)
	}
	ui.Modal(c, &a.quickOpen, func() {
		ui.Column(c).Width(720).Padding(18).Gap(10).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "快速打开文件").FontSize(15).FontWeight(650).Grow(1)
				resultCount := fmt.Sprintf("%d / %d", len(matches), len(a.index.Files))
				if recent {
					resultCount = fmt.Sprintf("%d 个最近文件", len(matches))
				}
				ui.Text(c, resultCount).FontSize(10.5).TextColor(p.muted).FontFeatures("tnum")
			})
			input := ui.TextInput(c, &a.quickQuery).FillWidth().
				Placeholder("搜索文件名或路径 · :行号 · @符号").Label("快速打开文件名").AutoFocus()
			if a.indexing {
				ui.Text(c, "正在索引项目…").FontSize(11).TextColor(p.muted)
			}
			state := &a.quickFileList
			state.Selected = &a.quickSelected
			state.Key = func(i int) any { return matches[i] }
			state.Label = func(i int) string { return matches[i] }
			doubleOpened := false
			list := ui.List(c, state, len(matches), func(i int) {
				path := matches[i]
				b := ui.ButtonBase(c).FillWidth().Height(34).Padding(0, 8).Radius(5).Gap(8).Label(path).AlignItems(ui.Center).Justify(ui.Start)
				b.Children(func() {
					ui.Box(c).Width(22).Children(func() {
						a.markView(c, p, a.markFor(path))
					})
					name, dir := filepath.Base(path), filepath.Dir(path)
					if dir == "." {
						dir = "项目根目录"
					}
					ui.Text(c, name).FontSize(12).TextColor(p.text).SingleLine().Ellipsis("…")
					ui.Text(c, dir).FontSize(10.5).TextColor(p.muted).Grow(1).SingleLine().Ellipsis("…")
				})
				if b.DoubleClicked() {
					doubleOpened = true
					a.quickSelected = i
					a.quickOpen = false
					a.quickOpenFile(path, parts.line, parts.column, parts.symbol)
				} else if b.Clicked() {
					a.quickSelected = i
				}
			}).MaxHeight(360)
			if !doubleOpened && list.Submitted() && a.quickSelected >= 0 && a.quickSelected < len(matches) {
				a.quickOpen = false
				a.quickOpenFile(matches[a.quickSelected], parts.line, parts.column, parts.symbol)
			} else if input.Submitted() && len(matches) > 0 {
				a.quickOpen = false
				a.quickOpenFile(matches[max(0, a.quickSelected)], parts.line, parts.column, parts.symbol)
			}
			if len(matches) == 0 && !a.indexing {
				message := "没有匹配的文件"
				if strings.TrimSpace(parts.file) == "" && len(a.index.Files) == 0 {
					message = "项目文件正在载入，或此项目没有可打开的文件。"
				}
				ui.Text(c, message).FontSize(12).TextColor(p.muted)
			}
			count := "↑↓ 选择 · Enter 或双击打开 · Esc 关闭"
			if recent {
				count = "最近打开 · " + count
			} else {
				count = fmt.Sprintf("匹配结果 · %d 个项目文件 · ↑↓ 选择 · Enter 或双击打开 · Esc 关闭", len(a.index.Files))
			}
			if a.index.Limited {
				count = "索引已达到 100000 个文件上限 · " + count
			}
			ui.Text(c, count).FontSize(10).TextColor(p.muted)
		})
	})
}

// recentMatches are the files opened lately that belong to this project,
// filtered by the dialog's query, newest first.
func (a *app) recentMatches() []string {
	query := strings.ToLower(a.recentQuery)
	out := make([]string, 0, len(a.recentFiles))
	for _, path := range a.recentFiles {
		rel, err := a.relativePath(a.root, path)
		if err != nil {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(rel), query) {
			continue
		}
		out = append(out, path)
	}
	return out
}

// recentView is the dialog of the files opened lately, as an IDE's Recent
// Files: type to filter, Enter to open.
func (a *app) recentView(c *ui.Context, p palette) {
	if !a.recentOpen {
		return
	}
	matches := a.recentMatches()
	if a.recentQuery != a.recentShown {
		a.recentShown = a.recentQuery
		a.recentSelected = 0
	}
	if a.recentSelected >= len(matches) {
		a.recentSelected = max(0, len(matches)-1)
	}
	ui.Modal(c, &a.recentOpen, func() {
		ui.Column(c).Width(620).Padding(16).Gap(10).Children(func() {
			ui.Text(c, "最近的文件").FontSize(15).FontWeight(650)
			input := ui.TextInput(c, &a.recentQuery).FillWidth().Placeholder("输入文件名或路径…").Label("最近文件筛选").AutoFocus()
			state := ui.ListState{
				Selected: &a.recentSelected,
				Key:      func(i int) any { return matches[i] },
				Label:    func(i int) string { return matches[i] },
			}
			list := ui.List(c, &state, len(matches), func(i int) {
				path := matches[i]
				rel, _ := a.relativePath(a.root, path)
				b := ui.ButtonBase(c).FillWidth().Height(34).Padding(0, 8).Radius(5).Label(rel).AlignItems(ui.Start)
				b.Children(func() {
					ui.Box(c).Width(24).Children(func() {
						a.markView(c, p, a.markFor(path))
					})
					ui.Column(c).Grow(1).Gap(1).Children(func() {
						ui.Text(c, filepath.Base(path)).FontSize(12).TextColor(p.text).SingleLine().Ellipsis("…")
						if dir := filepath.Dir(rel); dir != "" && dir != "." {
							ui.Text(c, dir).FontSize(10).TextColor(p.muted).SingleLine().Ellipsis("…")
						}
					})
				})
			})
			if list.Submitted() && a.recentSelected >= 0 && a.recentSelected < len(matches) {
				a.recentOpen = false
				a.openFile(matches[a.recentSelected])
			} else if input.Submitted() && len(matches) > 0 {
				a.recentOpen = false
				a.openFile(matches[max(0, a.recentSelected)])
			}
			if len(matches) == 0 {
				ui.Text(c, "还没有最近打开的文件").FontSize(12).TextColor(p.muted)
			}
			ui.Text(c, "↑↓ 选择 · Enter 打开 · Esc 关闭").FontSize(10).TextColor(p.muted)
		})
	})
}

func (a *app) snapshot() workspace.Session {
	s := workspace.Session{Root: a.root, SideWidth: a.sideWidth, EditorShare: a.editorShare, Sidebar: a.sidebar, Terminal: a.showBottom, RightPanel: a.rightPanel, Dark: a.dark, Wrap: a.wrap, Section: a.section, FontSize: a.fontSize,
		TabSize: a.tabSize, Indent: a.indent, Whitespace: a.whitespace, LineHeight: a.lineHeight,
		NoGuides: !a.guides, NoAutoClose: !a.autoClose, NoNumbers: !a.numbers, PageGuide: a.pageGuide,
		Theme: a.themeID, Icons: a.iconID, FontFamily: a.fontFamily, ActivitySize: float32(a.activitySize),
		AutoSave: a.autoSave, TrimOnSave: a.trimOnSave, FinalNewline: a.finalNewline,
		FormatOnSave: a.formatOnSave, Minimap: &a.minimap,
		NoNotify: !a.notifyAgent, AgentIsolatedWorktree: a.agentIsolatedWorktree,
		CommitShare: a.commitShare, LogBranchShare: a.logBranchShare, CompactFolders: a.compactFolders, DiffUnified: a.diffLayout == editor.DiffUnified}
	s.DebugWatches = append([]string(nil), a.debugWatches...)
	s.DebugExceptionState = make(map[string]bool, len(a.debugExceptionEnabled))
	for filter, enabled := range a.debugExceptionEnabled {
		s.DebugExceptionState[filter] = enabled
	}
	inlineValues := a.debugInlineValues
	s.ShowDebugValues = &inlineValues
	for path, lines := range a.debugBreaks {
		for line := range lines {
			point := a.debugBreakpointOptions[path][line]
			point.Path, point.Line = path, line
			s.DebugBreakpoints = append(s.DebugBreakpoints, point)
		}
	}
	sort.Slice(s.DebugBreakpoints, func(i, j int) bool {
		if s.DebugBreakpoints[i].Path != s.DebugBreakpoints[j].Path {
			return s.DebugBreakpoints[i].Path < s.DebugBreakpoints[j].Path
		}
		return s.DebugBreakpoints[i].Line < s.DebugBreakpoints[j].Line
	})
	s.Recent = append([]string(nil), a.recentFiles...)
	s.SearchPath = a.searchPath
	s.SavedSearches = append([]workspace.SavedSearch(nil), a.savedSearches...)
	if a.connection != nil {
		s.ConnectionKind = a.connection.Kind
		s.Target = a.connection.Target
		s.Binary = a.connection.Binary
		s.Port = a.connection.Port
		s.ConnectionAuth = a.connection.Auth
		s.KeyPath = a.connection.KeyPath
		s.DockerHost = a.connection.DockerHost
	}
	for _, f := range a.tabs {
		if f.state != nil {
			s.Files = append(s.Files, workspace.OpenFile{Path: f.path, Cursor: f.state.Cursor()})
		}
	}
	if f := a.active(); f != nil && f.state != nil {
		s.Active = f.path
	}
	return s
}
func (a *app) applyLayout(s workspace.Session) {
	a.debugBreaks = dapBreaks{}
	a.debugBreakpointOptions = map[string]map[int]workspace.DebugBreakpoint{}
	for _, point := range s.DebugBreakpoints {
		if point.Path == "" || point.Line < 0 {
			continue
		}
		if a.debugBreaks[point.Path] == nil {
			a.debugBreaks[point.Path] = map[int]bool{}
			a.debugBreakpointOptions[point.Path] = map[int]workspace.DebugBreakpoint{}
		}
		a.debugBreaks[point.Path][point.Line] = true
		a.debugBreakpointOptions[point.Path][point.Line] = point
	}
	a.debugWatches = append([]string(nil), s.DebugWatches...)
	a.debugExceptionEnabled = make(map[string]bool, len(s.DebugExceptionState))
	for filter, enabled := range s.DebugExceptionState {
		a.debugExceptionEnabled[filter] = enabled
	}
	if s.ShowDebugValues != nil {
		a.debugInlineValues = *s.ShowDebugValues
	}
	a.dark, a.wrap, a.sidebar, a.showBottom, a.rightPanel = s.Dark, s.Wrap, s.Sidebar, s.Terminal, s.RightPanel
	// A session of before themes has only whether it was dark.
	a.themeID = s.Theme
	if s.Theme == "" {
		a.themeID = a.themeOfDark("vael-dark", s.Dark)
	}
	a.setTheme(a.themeID)
	if s.Icons != "" {
		a.iconID = s.Icons
	}
	if s.FontFamily != "" {
		a.fontFamily = s.FontFamily
	}
	if s.ActivitySize >= 24 && s.ActivitySize <= 36 {
		a.activitySize = int(s.ActivitySize)
	}
	if s.Minimap != nil {
		a.minimap = *s.Minimap
	}
	if s.AutoSave >= autoSaveOff && s.AutoSave <= autoSaveAfterDelay {
		a.autoSave = s.AutoSave
	}
	a.trimOnSave, a.finalNewline, a.formatOnSave = s.TrimOnSave, s.FinalNewline, s.FormatOnSave
	a.pageGuide = s.PageGuide
	a.notifyAgent = !s.NoNotify
	a.agentIsolatedWorktree = s.AgentIsolatedWorktree
	a.recentFiles = append([]string(nil), s.Recent...)
	a.searchPath = s.SearchPath
	a.savedSearches = append([]workspace.SavedSearch(nil), s.SavedSearches...)
	if s.SideWidth >= 160 && s.SideWidth <= 640 {
		a.sideWidth = s.SideWidth
	}
	if s.EditorShare >= 20 && s.EditorShare <= 90 {
		a.editorShare = s.EditorShare
	}
	if s.CommitShare > 0 && s.CommitShare < 100 {
		a.commitShare = s.CommitShare
	}
	if s.LogBranchShare >= 10 && s.LogBranchShare <= 40 {
		a.logBranchShare = s.LogBranchShare
	}
	a.compactFolders = s.CompactFolders
	a.diffLayout = editor.DiffSplit
	if s.DiffUnified {
		a.diffLayout = editor.DiffUnified
	}
	if s.FontSize >= 9 && s.FontSize <= 24 {
		a.fontSize = s.FontSize
	}
	if s.TabSize >= 0 && s.TabSize <= 8 {
		a.tabSize = s.TabSize
	}
	if s.Indent >= 0 && s.Indent <= 2 {
		a.indent = s.Indent
	}
	if s.Whitespace >= 0 && s.Whitespace <= 4 {
		a.whitespace = s.Whitespace
	}
	if s.LineHeight >= 80 && s.LineHeight <= 220 {
		a.lineHeight = s.LineHeight
	}
	a.guides, a.autoClose, a.numbers = !s.NoGuides, !s.NoAutoClose, !s.NoNumbers
	if panelAt(s.Section, panelLeft) != nil {
		a.section = s.Section
	}
}
func (a *app) restoreFiles(s workspace.Session) {
	if a.connection == nil && s.ConnectionKind != "" {
		return
	}
	if a.connection != nil && (s.ConnectionKind != a.connection.Kind || s.Target != a.connection.Target) {
		return
	}
	if filepath.Clean(s.Root) != filepath.Clean(a.root) {
		return
	}
	generation := a.generation
	backend := a.backend
	remote := a.connection != nil
	ctx := a.projectCtx
	go func() {
		var tabs []*fileTab
		selected := 0
		seen := map[string]bool{}
		for _, file := range s.Files {
			if seen[file.Path] || (!remote && !filepath.IsAbs(file.Path)) || (remote && !strings.HasPrefix(file.Path, "/")) {
				continue
			}
			seen[file.Path] = true
			if ctx.Err() != nil {
				return
			}
			text, err := backend.Read(ctx, file.Path)
			if err != nil {
				continue
			}
			b := editor.NewBuffer(text)
			b.SetLanguage(a.languageForFile(file.Path))
			state := &editor.State{Buffer: b, KeepScrollbars: true}
			cursor := max(0, min(file.Cursor, len(text)))
			state.Select(cursor, cursor)
			if file.Path == s.Active {
				selected = len(tabs)
			}
			tab := &fileTab{path: file.Path, original: text, state: state}
			tab.state.OnDefinition = func(offset int) { a.defineAt(tab, offset) }
			tabs = append(tabs, tab)
		}
		a.update(func() {
			if generation != a.generation {
				return
			}
			// Files opened during startup remain selected and do not get duplicated.
			if len(a.tabs) > 0 {
				for _, tab := range tabs {
					found := false
					for _, existing := range a.tabs {
						if existing.path == tab.path {
							found = true
							break
						}
					}
					if !found {
						a.tabs = append(a.tabs, tab)
					}
				}
				return
			}
			a.tabs = tabs
			a.selected = -1
			if len(tabs) > 0 {
				a.selected = selected
			}
			for _, tab := range a.tabs {
				a.refreshDiffBase(tab)
				a.debugMarks(tab)
			}
		})
	}()
}

// quickTarget splits what is typed in the quick open into the file it finds
// and the line to go to, as "main.go:42" says, as Sublime's Goto Anything
// opens a file at a line.
func quickTarget(query string) (string, int) {
	name, line, _ := quickTargetPos(query)
	return name, line
}

// quickTargetPos reads a line and a column too, as "main.go:42:8" names a
// place, the way See accepts "file:line:column".
func quickTargetPos(query string) (string, int, int) {
	at := strings.LastIndex(query, ":")
	if at < 0 {
		return query, 0, 0
	}
	last, err := strconv.Atoi(strings.TrimSpace(query[at+1:]))
	if err != nil || last <= 0 {
		return query, 0, 0
	}
	rest := strings.TrimSpace(query[:at])
	// A numeric part before the last one is the line, and the last the
	// column.
	if at2 := strings.LastIndex(rest, ":"); at2 >= 0 {
		if line, err := strconv.Atoi(strings.TrimSpace(rest[at2+1:])); err == nil && line > 0 {
			return strings.TrimSpace(rest[:at2]), line, last
		}
	}
	return rest, last, 0
}

// quickOpenFile opens what the quick open found, at the line and column it
// named, and at the declaration it named, if any.
func (a *app) quickOpenFile(path string, line, column int, symbol string) {
	full := a.joinPath(a.root, path)
	if line > 0 {
		a.pendingCaret[full] = editor.Pos{Line: line - 1, Col: max(0, column-1)}
	}
	if symbol != "" {
		a.pendingSymbol = full + "|" + symbol
	}
	a.openFile(full)
}

// quickQueryParts is what the quick open reads of what is typed: the file
// to find, the line and the declaration to go to in it, as Sublime Text's
// Goto Anything takes "file:42" and "file@name".
type quickQueryParts struct {
	file       string
	line       int
	column     int
	symbol     string
	symbolOnly bool
}

// parseQuickQuery reads what the quick open is given.
func parseQuickQuery(query string) quickQueryParts {
	parts := quickQueryParts{file: query}
	if at := strings.Index(query, "@"); at >= 0 {
		parts.symbol = strings.TrimSpace(query[at+1:])
		parts.file = strings.TrimSpace(query[:at])
		parts.symbolOnly = parts.file == ""
	}
	if !parts.symbolOnly {
		parts.file, parts.line, parts.column = quickTargetPos(parts.file)
	}
	return parts
}

// symbolQuickOpen lists the declarations of the file that is open, for
// typing "@name" in the quick open.
func (a *app) symbolQuickOpen(c *ui.Context, p palette, parts quickQueryParts) {
	var symbols []workspace.Symbol
	f := a.active()
	if f != nil && f.state != nil {
		symbols = workspace.SymbolsInFile(f.path, f.state.Buffer.String())
	}
	matches := workspace.MatchSymbols(symbols, parts.symbol, 80)
	if a.quickQuery != a.quickShown {
		a.quickShown = a.quickQuery
		a.quickSelected = 0
		a.quickSymbolList = ui.ListState{}
	}
	if a.quickSelected >= len(matches) {
		a.quickSelected = max(0, len(matches)-1)
	}
	ui.Modal(c, &a.quickOpen, func() {
		ui.Column(c).Width(560).Padding(16).Gap(10).Children(func() {
			ui.Text(c, "转到符号").FontSize(15).FontWeight(650)
			input := ui.TextInput(c, &a.quickQuery).FillWidth().
				Placeholder("输入符号名…（@ 后）").Label("转到文件中的符号").AutoFocus()
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				name := "没有打开的文件"
				if f != nil {
					name = filepath.Base(f.path)
				}
				ui.Text(c, "文件："+name).FontSize(11).TextColor(p.muted).Grow(1).SingleLine().Ellipsis("…")
			})
			state := &a.quickSymbolList
			state.Selected = &a.quickSelected
			state.Key = func(i int) any { return matches[i].Path + "|" + matches[i].Name }
			state.Label = func(i int) string { return matches[i].Name }
			list := ui.List(c, state, len(matches), func(i int) {
				symbol := matches[i]
				b := ui.ButtonBase(c).FillWidth().Height(30).Padding(0, 8).Gap(6).Radius(5).Label(symbol.Name)
				if b.Hovered() {
					b.Background(p.edge)
				}
				kindColor, lineColor := p.accent, p.muted
				if i == a.quickSelected {
					kindColor, lineColor = p.text, p.text
				}
				b.Children(func() {
					ui.Text(c, symbol.Kind).FontSize(9.5).TextColor(kindColor).Width(38)
					ui.Text(c, symbol.Name).FontSize(12).TextColor(p.text).Grow(1).SingleLine()
					ui.Text(c, "第 "+itoa(symbol.Line)+" 行").FontSize(10).TextColor(lineColor)
				})
				if b.Clicked() {
					a.quickOpen = false
					a.symbolJump(f, symbol)
				}
			})
			if list.Submitted() && a.quickSelected >= 0 && a.quickSelected < len(matches) {
				a.quickOpen = false
				a.symbolJump(f, matches[a.quickSelected])
			} else if input.Submitted() && len(matches) > 0 {
				a.quickOpen = false
				a.symbolJump(f, matches[max(0, a.quickSelected)])
			}
			if len(matches) == 0 {
				ui.Text(c, "没有匹配的符号。").FontSize(12).TextColor(p.muted)
			}
			ui.Text(c, "↑↓ 选择 · Enter 跳转 · Esc 关闭").FontSize(10).TextColor(p.muted)
		})
	})
}

// symbolJump puts the caret on a declaration of the file that is open.
func (a *app) symbolJump(tab *fileTab, symbol workspace.Symbol) {
	if tab == nil || tab.state == nil {
		return
	}
	tab.state.GoTo(editor.Pos{Line: symbol.Line - 1, Col: symbol.Column - 1})
}

// nextDeclaration moves the caret to the name of the next or previous
// function, method or class in the file that is open, wrapping at either
// end, as See's Next Method does.
func (a *app) nextDeclaration(delta int) {
	tab := a.active()
	if tab == nil || tab.state == nil || tab.diff != nil || tab.commitDiff != nil {
		a.message, a.messageKind = "请先打开一个文件。", "info"
		return
	}
	var symbols []workspace.Symbol
	for _, symbol := range workspace.SymbolsInFile(tab.path, tab.state.Buffer.String()) {
		switch symbol.Kind {
		case "func", "method", "class":
			symbols = append(symbols, symbol)
		}
	}
	if len(symbols) == 0 {
		a.message, a.messageKind = "这个文件里没有函数或类。", "info"
		return
	}
	sort.SliceStable(symbols, func(i, j int) bool { return symbols[i].Offset < symbols[j].Offset })
	cursor := tab.state.Cursor()
	index := -1
	if delta >= 0 {
		for i, symbol := range symbols {
			if symbol.Offset > cursor {
				index = i
				break
			}
		}
		if index < 0 {
			index = 0
		}
	} else {
		for i := len(symbols) - 1; i >= 0; i-- {
			if symbols[i].Offset < cursor {
				index = i
				break
			}
		}
		if index < 0 {
			index = len(symbols) - 1
		}
	}
	tab.state.Select(symbols[index].Offset, symbols[index].Offset)
}

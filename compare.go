package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"vael/internal/core"
)

// Comparing branches: the files that changed since the branch that is open
// forked from another one, working-tree changes included, as See's Compare
// Branches does.

// showCompare asks which branch to compare the working tree with.
func (a *app) showCompare() {
	if !a.requireProject() {
		return
	}
	if a.repo == nil {
		a.message, a.messageKind = "请先打开一个 Git 仓库。", "info"
		return
	}
	a.compareOpen = true
	a.compareQuery = ""
	a.compareSelected = 0
	a.compareShown = ""
	if len(a.branches) == 0 && len(a.remoteBranches) == 0 {
		a.loadBranches()
	}
}

// compareBranches are the branches the comparison can name: the local and
// remote ones but the branch that is open, filtered by what is typed.
func (a *app) compareBranches() []string {
	query := strings.ToLower(strings.TrimSpace(a.compareQuery))
	var found []string
	add := func(names []string) {
		for _, name := range names {
			if a.repo != nil && name == a.repo.Branch {
				continue
			}
			if query != "" && !strings.Contains(strings.ToLower(name), query) {
				continue
			}
			found = append(found, name)
		}
	}
	add(a.branches)
	add(a.remoteBranches)
	return found
}

// compareView is the dialog that chooses the branch to compare with.
func (a *app) compareView(c *ui.Context, p palette) {
	if !a.compareOpen {
		return
	}
	matches := a.compareBranches()
	if a.compareQuery != a.compareShown {
		a.compareShown, a.compareSelected = a.compareQuery, 0
	}
	if a.compareSelected >= len(matches) {
		a.compareSelected = max(0, len(matches)-1)
	}
	ui.Modal(c, &a.compareOpen, func() {
		ui.Column(c).Width(480).Padding(16).Gap(8).Children(func() {
			ui.Text(c, "与分支比较").FontSize(15).FontWeight(650)
			current := ""
			if a.repo != nil {
				current = a.repo.Branch
			}
			ui.Text(c, "自与“"+current+"”分叉以来的提交与工作区更改").FontSize(11).TextColor(p.muted)
			input := ui.TextInput(c, &a.compareQuery).FillWidth().
				Placeholder("输入分支名…").Label("比较分支").AutoFocus()
			state := ui.ListState{
				Selected: &a.compareSelected,
				Key:      func(i int) any { return matches[i] },
				Label:    func(i int) string { return matches[i] },
			}
			list := ui.List(c, &state, len(matches), func(i int) {
				name := matches[i]
				b := ui.ButtonBase(c).FillWidth().Height(30).Padding(0, 8).Gap(6).Radius(5).Label(name)
				if name == matches[a.compareSelected] {
					b.Background(p.selected)
				} else if b.Hovered() {
					b.Background(p.edge)
				}
				b.Children(func() {
					ui.Icon(c, branchIcon).Size(11, 11).TextColor(p.muted)
					ui.Text(c, name).FontSize(12).TextColor(p.text).Grow(1).SingleLine().Ellipsis("…")
				})
				if b.Clicked() {
					a.compareOpen = false
					a.openCompare(name)
				}
			})
			if list.Submitted() && len(matches) > 0 {
				a.compareOpen = false
				a.openCompare(matches[max(0, a.compareSelected)])
			} else if input.Submitted() && len(matches) > 0 {
				a.compareOpen = false
				a.openCompare(matches[max(0, min(a.compareSelected, len(matches)-1))])
			}
			if len(matches) == 0 {
				text := "没有匹配的分支。"
				if len(a.branches) == 0 && len(a.remoteBranches) == 0 {
					text = "正在读取分支…"
				}
				ui.Text(c, text).FontSize(12).TextColor(p.muted)
			}
			ui.Text(c, "↑↓ 选择 · Enter 比较 · Esc 关闭").FontSize(10).TextColor(p.muted)
		})
	})
}

// openCompare opens one tab of every file that changed since the branches
// forked, comparing it with the working tree. The tab stays while branches
// change: it is a reading of a moment, like a commit's diff.
func (a *app) openCompare(base string) {
	base = strings.TrimSpace(base)
	if base == "" || a.repo == nil || !a.requireProject() {
		return
	}
	for i, tab := range a.tabs {
		if d := tab.commitDiff; d != nil && d.compare == base {
			a.focusTab(i)
			return
		}
	}
	ctx, cancel := context.WithCancel(a.projectCtx)
	path := "与 " + base + " 比较"
	d := &commitDiff{compare: base, subject: path, loading: true, cancel: cancel}
	tab := &fileTab{path: path, commitDiff: d}
	a.tabs = append(a.tabs, tab)
	a.focusTab(len(a.tabs) - 1)
	backend, root, generation := a.backend, a.repo.Root, a.generation
	apply := func(fn func()) {
		a.update(func() {
			if generation != a.generation || ctx.Err() != nil {
				return
			}
			for _, open := range a.tabs {
				if open == tab {
					fn()
					return
				}
			}
		})
	}
	go func() {
		meta, files, err := readCompareDiff(ctx, backend, root, base)
		if err != nil {
			apply(func() {
				d.loading, d.err, d.cancel = false, err.Error(), nil
				cancel()
			})
			return
		}
		apply(func() {
			d.hash, d.parent, d.subject = meta.hash, meta.parent, meta.subject
			d.files = append([]commitDiffFile(nil), files...)
			if a.splitPath == path {
				a.splitPath = tab.path
			}
		})
		for i, file := range files {
			if ctx.Err() != nil {
				return
			}
			var old, next string
			var fileErr error
			if !strings.HasPrefix(file.code, "A") {
				old, fileErr = backend.Git(ctx, root, "show", meta.parent+":"+file.original)
			}
			if fileErr == nil && !strings.HasPrefix(file.code, "D") {
				next, fileErr = backend.Read(ctx, a.joinPath(root, file.path))
			}
			apply(func() {
				f := &d.files[i]
				if fileErr != nil {
					f.note = "读取差异失败：" + fileErr.Error()
					return
				}
				if strings.ContainsRune(old, '\x00') || strings.ContainsRune(next, '\x00') {
					f.note = "二进制文件"
					return
				}
				before, after := editor.NewBuffer(old), editor.NewBuffer(next)
				before.SetLanguage(editor.LanguageFor(file.original))
				after.SetLanguage(editor.LanguageFor(file.path))
				f.diff = &editor.DiffState{Old: before, New: after, Layout: editor.DiffSplit, FitContent: true}
			})
		}
		apply(func() {
			d.loading, d.cancel = false, nil
			cancel()
		})
	}()
}

// readCompareDiff lists the files that differ between the branch the
// working tree is on and where it forked from base. Comparing with the
// working tree means that uncommitted changes are part of the review.
func readCompareDiff(ctx context.Context, backend *core.Client, root, base string) (*commitDiff, []commitDiffFile, error) {
	head, err := backend.Git(ctx, root, "rev-parse", "HEAD")
	if err != nil {
		return nil, nil, err
	}
	fork, err := backend.Git(ctx, root, "merge-base", base, "HEAD")
	if err != nil {
		return nil, nil, fmt.Errorf("无法找到 %s 与当前分支的共同祖先：%w", base, err)
	}
	fork = strings.TrimSpace(fork)
	output, err := backend.Git(ctx, root, "diff", "--name-status", "-z", "-M", fork, "--")
	if err != nil {
		return nil, nil, err
	}
	return &commitDiff{
		hash:    strings.TrimSpace(head),
		parent:  fork,
		subject: "与 " + base + " 比较",
		compare: base,
	}, parseCommitDiffFiles(output), nil
}

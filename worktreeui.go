package main

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"vael/internal/workspace"
)

func (a *app) showWorktrees() {
	a.showBottom, a.bottomTab = true, "worktrees"
	a.loadWorktrees()
}

func (a *app) loadWorktrees() {
	if a.backend == nil || a.root == "" || a.worktreesLoading {
		return
	}
	a.worktreesLoading = true
	root, generation, backend, ctx := a.root, a.generation, a.backend, a.projectCtx
	go func() {
		output, err := backend.Git(ctx, root, "worktree", "list", "--porcelain")
		items := workspace.ParseWorktrees(output)
		a.update(func() {
			if generation != a.generation {
				return
			}
			a.worktreesLoading = false
			a.worktreesError = ""
			if err != nil {
				a.worktreesError = err.Error()
				return
			}
			a.worktrees = items
		})
	}()
}

func (a *app) worktreeView(c *ui.Context, p palette) {
	ui.Column(c).Fill().MinHeight(0).Gap(6).Padding(8).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "仓库 Worktree").FontSize(12).FontWeight(650).TextColor(p.text).Grow(1)
			if iconButton(c, refreshIcon, "刷新 Worktree", a.worktreesLoading, p) {
				a.loadWorktrees()
			}
		})
		ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
			input := ui.TextInput(c, &a.worktreeBranchInput).FillWidth().Height(28).
				Placeholder("新分支名称，例如 feature/search").Label("Worktree 分支名")
			if quiet(c, "创建 Worktree", a.gitBusy || strings.TrimSpace(a.worktreeBranchInput) == "", p) || input.Submitted() {
				a.createNamedWorktree()
			}
		})
		ui.Text(c, "每个 worktree 有独立工作目录；移除前 Git 会检查未提交更改。").FontSize(10.5).TextColor(p.muted)
		if a.worktreesError != "" {
			ui.Text(c, a.worktreesError).FontSize(11).TextColor(p.warn)
		}
		if a.worktreesLoading && len(a.worktrees) == 0 {
			ui.Text(c, "正在读取 worktree…").FontSize(11).TextColor(p.muted)
		}
		ui.Scroll(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				for _, worktree := range a.worktrees {
					worktree := worktree
					active := filepath.Clean(worktree.Path) == filepath.Clean(a.root)
					ui.Row(c).FillWidth().Gap(8).Padding(7).Background(p.card).Radius(6).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							label := worktree.Branch
							if label == "" && worktree.Detached {
								label = "分离 HEAD " + shortHash(worktree.Head)
							}
							if worktree.Bare {
								label = "Bare 仓库"
							}
							if label == "" {
								label = "未命名分支"
							}
							if active {
								label += " · 当前"
							}
							ui.Text(c, label).FontSize(11.5).FontWeight(650).TextColor(p.text).SingleLine().Ellipsis("…")
							ui.Text(c, worktree.Path).Font("monospace").FontSize(9.5).TextColor(p.muted).SingleLine().Ellipsis("…")
						})
						if !active && !worktree.Bare && quiet(c, "打开", false, p) {
							a.openProject(worktree.Path)
						}
						if !active && !worktree.Bare && quiet(c, "移除", a.gitBusy, p) {
							a.removeWorktree(worktree)
						}
					})
				}
				if len(a.worktrees) == 0 && !a.worktreesLoading && a.worktreesError == "" {
					ui.Text(c, "没有可显示的 Worktree。").FontSize(11).TextColor(p.muted)
				}
			})
		})
	})
}

func (a *app) createNamedWorktree() {
	if a.repo == nil || a.gitBusy {
		return
	}
	branch := strings.TrimSpace(a.worktreeBranchInput)
	if branch == "" {
		return
	}
	root, backend, ctx := a.repo.Root, a.backend, a.projectCtx
	a.gitAction(func() error {
		_, err := createNamedWorktree(ctx, backend, root, branch)
		return err
	})
	a.worktreeBranchInput = ""
}

func shortHash(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 8 {
		return value[:8]
	}
	return value
}

func (a *app) removeWorktree(worktree workspace.Worktree) {
	if a.repo == nil || filepath.Clean(worktree.Path) == filepath.Clean(a.root) {
		return
	}
	for _, tab := range a.chatTabs {
		if filepath.Clean(tab.worktreePath) == filepath.Clean(worktree.Path) && tab.state.session == a.agentSession && a.agentConn != nil {
			a.message, a.messageKind = "请先停止正在使用此 worktree 的 Agent，再移除。", "error"
			return
		}
	}
	root, path, backend, ctx := a.repo.Root, worktree.Path, a.backend, a.projectCtx
	a.gitAction(func() error {
		_, err := backend.Git(ctx, root, "worktree", "remove", path)
		return err
	})
}

package main

import (
	"context"
	"strings"

	"github.com/egoist/mygo/ui"
)

type gitStash struct {
	ref, hash, subject string
}

func (a *app) showGitStashes() {
	a.showBottom, a.bottomTab = true, "stashes"
	a.loadGitStashes()
}

func (a *app) loadGitStashes() {
	if a.repo == nil || a.gitStashLoading {
		return
	}
	if a.gitStashCancel != nil {
		a.gitStashCancel()
	}
	ctx, cancel := context.WithCancel(a.projectCtx)
	a.gitStashCancel = cancel
	a.gitStashLoading, a.gitStashError = true, ""
	a.gitStashRequest++
	request, generation, root, backend := a.gitStashRequest, a.generation, a.repo.Root, a.backend
	go func() {
		output, err := backend.Git(ctx, root, "stash", "list", "--format=%gd%x09%H%x09%gs")
		stashes := []gitStash{}
		if err == nil {
			for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
				fields := strings.SplitN(line, "\t", 3)
				if len(fields) == 3 {
					stashes = append(stashes, gitStash{ref: fields[0], hash: fields[1], subject: fields[2]})
				}
			}
		}
		a.update(func() {
			if request != a.gitStashRequest || generation != a.generation {
				return
			}
			a.gitStashLoading, a.gitStashCancel = false, nil
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				a.gitStashError = err.Error()
				return
			}
			a.gitStashes, a.gitStashError = stashes, ""
		})
	}()
}

func (a *app) createGitStash() {
	if a.repo == nil || a.gitBusy {
		return
	}
	root, message := a.repo.Root, strings.TrimSpace(a.gitStashMessage)
	if message == "" {
		message = "Vael stash"
	}
	a.gitAction(func() error {
		_, err := a.backend.Git(a.projectCtx, root, "stash", "push", "--include-untracked", "-m", message)
		return err
	})
}

func (a *app) applyGitStash(ref string, pop bool) {
	if a.repo == nil || a.gitBusy || ref == "" {
		return
	}
	root, backend := a.repo.Root, a.backend
	a.gitAction(func() error {
		action := "apply"
		if pop {
			action = "pop"
		}
		_, err := backend.Git(a.projectCtx, root, "stash", action, "--index", ref)
		return err
	})
}

func (a *app) dropGitStash(stash gitStash) {
	if a.repo == nil || a.gitBusy || stash.ref == "" {
		return
	}
	root, backend := a.repo.Root, a.backend
	a.gitAction(func() error {
		_, err := backend.Git(a.projectCtx, root, "stash", "drop", stash.ref)
		return err
	})
}

func (a *app) gitStashView(c *ui.Context, p palette) {
	if a.repo == nil {
		ui.Text(c, "当前文件夹没有可用的 Git 仓库。").FontSize(11).TextColor(p.muted).Padding(8)
		return
	}
	ui.Column(c).Fill().Gap(5).Children(func() {
		ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &a.gitStashMessage).FillWidth().Height(28).Padding(2, 7).
				Placeholder("暂存说明（可选）").Label("Git 暂存说明")
			if ui.PrimaryButton(c, "保存更改").Disabled(a.gitBusy).Clicked() {
				a.createGitStash()
			}
			if iconButton(c, refreshIcon, "刷新暂存列表", a.gitStashLoading, p) {
				a.loadGitStashes()
			}
		})
		if a.gitStashError != "" {
			ui.Text(c, a.gitStashError).FontSize(11).TextColor(p.warn).Padding(6, 4)
			return
		}
		if a.gitStashLoading {
			ui.Text(c, "正在读取 Git 暂存…").FontSize(11).TextColor(p.muted).Padding(6, 4)
			return
		}
		if len(a.gitStashes) == 0 {
			ui.Column(c).FillWidth().Padding(8, 6).Gap(3).Children(func() {
				ui.Text(c, "没有保存的更改").FontSize(11.5).TextColor(p.text)
				ui.Text(c, "保存更改会暂存工作区与暂存区的修改，并包含未跟踪文件。").FontSize(10.5).TextColor(p.muted)
			})
			return
		}
		ui.Scroll(c).FillWidth().Grow(1).Children(func() {
			ui.Column(c).FillWidth().Gap(2).Padding(2, 4).Children(func() {
				for _, stash := range a.gitStashes {
					stash := stash
					ui.Row(c).FillWidth().MinHeight(34).Padding(3, 6).Gap(7).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, stash.subject).FontSize(11.5).TextColor(p.text).SingleLine().Ellipsis("…")
							ui.Text(c, stash.ref+" · "+stash.hash[:min(10, len(stash.hash))]).Font("monospace").FontSize(9.5).TextColor(p.muted).SingleLine()
						})
						if quiet(c, "应用", a.gitBusy, p) {
							a.applyGitStash(stash.ref, false)
						}
						if quiet(c, "弹出", a.gitBusy, p) {
							a.applyGitStash(stash.ref, true)
						}
						if smallIconButton(c, trashIcon, "删除暂存 "+stash.ref, p) {
							a.confirm = &confirmation{"删除暂存？", "“" + stash.subject + "”的暂存记录将被永久删除。", func() { a.dropGitStash(stash) }}
						}
					})
				}
			})
		})
	})
}

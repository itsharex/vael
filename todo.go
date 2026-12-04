package main

import (
	"context"
	"path/filepath"
	"regexp"

	"github.com/egoist/mygo/ui"
	"vael/internal/workspace"
)

var todoPattern = regexp.MustCompile(`(?i)\b(?:TODO|FIXME|XXX)\b`)

// showTodos opens the TODO tool window and refreshes it when it has no scan
// in flight. The scan runs through the project core, including for remote
// workspaces.
func (a *app) showTodos() {
	a.showBottom, a.bottomTab = true, "todo"
	if !a.todoLoading {
		a.scanTodos()
	}
}

func (a *app) scanTodos() {
	if !a.requireProject() {
		return
	}
	if a.todoCancel != nil {
		a.todoCancel()
	}
	ctx, cancel := context.WithCancel(a.projectCtx)
	a.todoCancel = cancel
	a.todoLoading, a.todoError = true, ""
	a.todoRequest++
	request, generation := a.todoRequest, a.generation
	backend, root := a.backend, a.root
	go func() {
		index, err := backend.Index(ctx, root)
		var found workspace.SearchResults
		if err == nil {
			found, err = backend.SearchOptions(ctx, root, index.Files,
				`\b(?:TODO|FIXME|XXX)\b.*`, workspace.SearchOptions{Regex: true})
		}
		a.update(func() {
			if request != a.todoRequest || generation != a.generation {
				return
			}
			a.todoLoading, a.todoCancel = false, nil
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				a.todoError = err.Error()
				return
			}
			a.todoMatches = found.Matches
			a.todoError = ""
		})
	}()
}

// todoView lists TODO, FIXME and XXX comments found in indexed project files.
func (a *app) todoView(c *ui.Context, p palette) {
	ui.Row(c).FillWidth().Height(32).Padding(0, 10).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "TODO 与 FIXME").FontSize(12).FontWeight(650).TextColor(p.text).Grow(1)
		if a.todoLoading {
			ui.Text(c, "扫描中…").FontSize(10.5).TextColor(p.muted)
		}
		if iconButton(c, refreshIcon, "重新扫描 TODO", false, p) {
			a.scanTodos()
		}
	})
	if a.todoError != "" {
		ui.Text(c, a.todoError).FontSize(11).TextColor(p.warn).Padding(10, 8)
		return
	}
	if a.todoLoading && len(a.todoMatches) == 0 {
		ui.Text(c, "正在扫描工作区文件…").FontSize(11).TextColor(p.muted).Padding(10, 8)
		return
	}
	if len(a.todoMatches) == 0 {
		ui.Column(c).FillWidth().Padding(10, 8).Gap(4).Children(func() {
			ui.Text(c, "没有找到 TODO 注释").FontSize(11.5).TextColor(p.text)
			ui.Text(c, "扫描 TODO、FIXME 和 XXX；结果遵循项目忽略规则。").FontSize(10.5).TextColor(p.muted)
		})
		return
	}
	ui.Scroll(c).FillWidth().Grow(1).Children(func() {
		ui.Column(c).FillWidth().Padding(2, 4).Gap(1).Children(func() {
			for _, match := range a.todoMatches {
				match := match
				path := filepath.Join(a.root, match.Path)
				row := ui.ButtonBase(c).FillWidth().MinHeight(27).Padding(4, 8).Gap(7).Radius(4).AlignItems(ui.Center).Label(match.Text)
				if row.Hovered() {
					row.Background(p.edge)
				}
				row.Children(func() {
					kind := "TODO"
					if loc := todoPattern.FindString(match.Text); loc != "" {
						kind = loc
					}
					color := p.accent
					if kind == "FIXME" || kind == "XXX" {
						color = p.warn
					}
					ui.Text(c, kind).FontSize(9.5).FontWeight(700).TextColor(color).Width(42).SingleLine()
					ui.Text(c, match.Text).FontSize(11).TextColor(p.text).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
					name := match.Path
					if relative, err := a.relativePath(a.root, path); err == nil {
						name = relative
					}
					ui.Text(c, name+":"+itoa(match.Line)).FontSize(9.5).TextColor(p.muted).SingleLine()
				})
				if row.Clicked() {
					a.openFileAt(path, match.Start, match.End)
				}
			}
		})
	})
}

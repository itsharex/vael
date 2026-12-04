package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type gitBlameLine struct {
	Line    int
	Hash    string
	Author  string
	Date    string
	Summary string
	Text    string
}

// parseGitBlame reads git blame's line-porcelain format, which includes
// author information for every source line.
func parseGitBlame(output string) []gitBlameLine {
	lines := strings.Split(output, "\n")
	result := make([]gitBlameLine, 0, len(lines)/8)
	for i := 0; i < len(lines); {
		fields := strings.Fields(lines[i])
		if len(fields) < 3 || len(fields[0]) < 7 {
			i++
			continue
		}
		line := gitBlameLine{Hash: strings.TrimPrefix(fields[0], "^")}
		line.Line, _ = strconv.Atoi(fields[2])
		i++
		var authorTime int64
		for i < len(lines) && !strings.HasPrefix(lines[i], "\t") {
			key, value, ok := strings.Cut(lines[i], " ")
			if ok {
				switch key {
				case "author":
					line.Author = value
				case "author-time":
					authorTime, _ = strconv.ParseInt(value, 10, 64)
				case "summary":
					line.Summary = value
				}
			}
			i++
		}
		if i < len(lines) && strings.HasPrefix(lines[i], "\t") {
			line.Text = strings.TrimPrefix(lines[i], "\t")
			i++
		}
		if authorTime != 0 {
			line.Date = time.Unix(authorTime, 0).Local().Format("2006-01-02")
		}
		if line.Line > 0 {
			result = append(result, line)
		}
	}
	return result
}

func (a *app) showGitBlame() {
	a.showBottom, a.bottomTab = true, "blame"
	tab := a.active()
	if tab == nil || tab.state == nil {
		a.gitBlameError = "请先打开一个已纳入 Git 的文本文件。"
		return
	}
	if a.gitBlamePath == tab.path && len(a.gitBlameLines) > 0 {
		return
	}
	a.loadGitBlame(tab.path)
}

func (a *app) loadGitBlame(path string) {
	if a.repo == nil {
		a.gitBlameError = "当前项目没有可用的 Git 仓库。"
		return
	}
	relative, err := filepath.Rel(a.repo.Root, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		a.gitBlameError = "当前文件不属于这个 Git 仓库。"
		return
	}
	if a.gitBlameCancel != nil {
		a.gitBlameCancel()
	}
	ctx, cancel := context.WithCancel(a.projectCtx)
	a.gitBlameCancel = cancel
	a.gitBlameRequest++
	request, generation, root, backend := a.gitBlameRequest, a.generation, a.repo.Root, a.backend
	a.gitBlamePath, a.gitBlameLines = path, nil
	a.gitBlameLoading, a.gitBlameError = true, ""
	go func() {
		output, err := backend.Git(ctx, root, "blame", "--line-porcelain", "--", filepath.ToSlash(relative))
		blame := parseGitBlame(output)
		a.update(func() {
			if request != a.gitBlameRequest || generation != a.generation {
				return
			}
			a.gitBlameLoading, a.gitBlameCancel = false, nil
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				a.gitBlameError = err.Error()
				return
			}
			a.gitBlameLines = blame
			if len(blame) == 0 {
				a.gitBlameError = "Git 没有返回行注释；文件可能尚未提交。"
			}
		})
	}()
}

func (a *app) gitBlameView(c *ui.Context, p palette) {
	ui.Row(c).FillWidth().Height(30).Padding(0, 8).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "Git Blame").FontSize(12).FontWeight(650).TextColor(p.text)
		name := a.gitBlamePath
		if a.repo != nil && name != "" {
			if relative, err := filepath.Rel(a.repo.Root, name); err == nil {
				name = relative
			}
		}
		ui.Text(c, name).FontSize(10.5).TextColor(p.muted).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
		if a.gitBlameLoading {
			ui.Text(c, "读取中…").FontSize(10).TextColor(p.muted)
		}
		if iconButton(c, refreshIcon, "重新读取 Blame", a.gitBlameLoading, p) {
			if tab := a.active(); tab != nil {
				a.loadGitBlame(tab.path)
			}
		}
	})
	if a.gitBlameError != "" {
		ui.Text(c, a.gitBlameError).FontSize(11).TextColor(p.warn).Padding(8)
		return
	}
	if a.gitBlameLoading && len(a.gitBlameLines) == 0 {
		ui.Text(c, "正在读取每行的提交来源…").FontSize(11).TextColor(p.muted).Padding(8)
		return
	}
	if len(a.gitBlameLines) == 0 {
		ui.Text(c, "打开已提交的文件后可查看 Git Blame。").FontSize(11).TextColor(p.muted).Padding(8)
		return
	}
	ui.Scroll(c).FillWidth().Grow(1).Children(func() {
		ui.Column(c).FillWidth().Gap(0).Children(func() {
			for _, line := range a.gitBlameLines {
				line := line
				row := ui.ButtonBase(c).FillWidth().Height(22).Padding(0, 5).Gap(7).Radius(3).AlignItems(ui.Center).
					Label(fmt.Sprintf("%d %s %s %s", line.Line, line.Author, line.Summary, line.Text))
				if row.Hovered() {
					row.Background(p.edge)
				}
				row.Children(func() {
					ui.Text(c, fmt.Sprintf("%d", line.Line)).Font("monospace").FontSize(9.5).TextColor(p.muted).Width(42).TextAlign(ui.End)
					hash := line.Hash
					if len(hash) > 8 {
						hash = hash[:8]
					}
					ui.Text(c, hash).Font("monospace").FontSize(9.5).TextColor(p.accent).Width(64).SingleLine()
					ui.Text(c, line.Author).FontSize(10.5).TextColor(p.text).Width(120).SingleLine().Ellipsis("…")
					ui.Text(c, line.Date).FontSize(9.5).TextColor(p.muted).Width(72).SingleLine()
					ui.Text(c, line.Text).Font("monospace").FontSize(10.5).TextColor(p.text).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
				})
				if row.Clicked() && strings.Trim(line.Hash, "0") != "" {
					a.openCommitDiff(line.Hash, line.Summary)
				}
			}
		})
	})
}

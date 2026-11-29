package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// task is a command that was run in the project, and what it left behind.
type task struct {
	command  string
	output   string
	code     int
	duration int64
	timedOut bool
	running  bool
}

// runNamedTask shows the task panel and runs a command there, as the Go
// build and test commands do.
func (a *app) runNamedTask(command string) {
	if !a.requireProject() {
		return
	}
	a.taskCommand = command
	a.sidebar, a.section = true, "tasks"
	a.runTask(command)
}

// runTask runs a command in the project directory, through the core, so that
// it runs where the project is: on this machine, or in the environment the
// editor is connected to.
func (a *app) runTask(command string) {
	if !a.requireProject() {
		return
	}
	command = strings.TrimSpace(command)
	if command == "" {
		return
	}
	if a.task.running {
		return
	}
	a.task = task{command: command, running: true}
	ctx, cancel := context.WithCancel(a.projectCtx)
	a.taskCancel = cancel
	generation, root := a.generation, a.root
	backend := a.backend
	go func() {
		result, err := backend.RunStream(ctx, root, command, 5*time.Minute, func(chunk string) {
			// What the command prints shows as it prints it, where the
			// project is: on this machine or where the editor is connected.
			a.update(func() {
				if generation != a.generation {
					return
				}
				a.task.output = tailOf(a.task.output + chunk)
			})
		})
		a.update(func() {
			if generation != a.generation {
				return
			}
			a.task.running = false
			a.taskCancel = nil
			if ctx.Err() != nil {
				return
			}
			a.report(err)
			if err != nil {
				a.task.output = tailOf(err.Error())
				a.task.code = -1
				return
			}
			a.task.output = tailOf(result.Output)
			a.task.code = result.Code
			a.task.duration = result.Duration
			a.task.timedOut = result.TimedOut
			a.rememberTask(command)
		})
	}()
}

// tailOf keeps the last lines of a task's output, so that a noisy command
// cannot grow the window's memory without end.
func tailOf(output string) string {
	const limit = 128 << 10
	if len(output) <= limit {
		return output
	}
	output = output[len(output)-limit:]
	if i := strings.IndexByte(output, '\n'); i >= 0 {
		output = output[i+1:]
	}
	return output
}

// sendToTerminal types a command into the terminal that is open, as if the
// user had, so that an interactive program can take it from there.
func (a *app) sendToTerminal(command string) {
	command = strings.TrimSpace(command)
	if command == "" {
		return
	}
	if a.termSelected < 0 || a.termSelected >= len(a.terms) {
		a.message = "请先在下方打开一个终端，再发送命令。"
		return
	}
	a.terms[a.termSelected].term.Paste(command + "\n")
}

// rememberTask keeps the commands that were run, so that they can be run
// again with one keystroke.
func (a *app) rememberTask(command string) {
	for _, old := range a.taskHistory {
		if old == command {
			return
		}
	}
	a.taskHistory = append([]string{command}, a.taskHistory...)
	if len(a.taskHistory) > 20 {
		a.taskHistory = a.taskHistory[:20]
	}
}

// taskView shows the command that was run, and what it printed.
func (a *app) taskView(c *ui.Context, p palette) {
	ui.Text(c, "任务").FontSize(13).FontWeight(650).TextColor(p.text)
	ui.Text(c, "在项目目录中运行命令").FontSize(11).TextColor(p.muted)
	input := ui.TextInput(c, &a.taskCommand).FillWidth().Placeholder("例如 go build ./...").Label("任务命令")
	submitted := input.Submitted()
	ui.Row(c).FillWidth().Gap(4).Children(func() {
		label := "运行"
		if a.task.running {
			label = "运行中…"
		}
		if ui.PrimaryButton(c, label).Disabled(a.task.running).Clicked() || submitted {
			a.runTask(a.taskCommand)
		}
		if a.task.running && iconButton(c, stopIcon, "停止", false, p) {
			if a.taskCancel != nil {
				a.taskCancel()
			}
			a.task.running = false
			a.taskCancel = nil
		}
		if !a.task.running && strings.TrimSpace(a.taskCommand) != "" && iconButton(c, terminalIcon, "发送到终端", false, p) {
			a.sendToTerminal(a.taskCommand)
		}
		if !a.task.running && a.task.command != "" && iconButton(c, xCircleIcon, "清空输出", false, p) {
			a.task = task{}
		}
	})
	if len(a.taskHistory) > 0 {
		ui.Text(c, "最近运行").FontSize(11).FontWeight(650).TextColor(p.muted).Padding(6, 0, 0, 0)
		ui.Scroll(c).FillWidth().MaxHeight(120).Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				for _, command := range a.taskHistory {
					command := command
					row := ui.ButtonBase(c).FillWidth().Height(24).Padding(0, 6).Radius(4).Label(command)
					if row.Hovered() {
						row.Background(p.edge)
					}
					row.Children(func() {
						ui.Text(c, command).Font("monospace").FontSize(11).TextColor(p.muted).SingleLine().Ellipsis("…")
					})
					if row.Clicked() {
						a.taskCommand = command
						a.runTask(command)
					}
				}
			})
		})
	}
	if a.task.command != "" {
		ui.Text(c, "$ "+a.task.command).Font("monospace").FontSize(11.5).TextColor(p.text).Padding(8, 0, 0, 0)
	}
	status := ""
	if a.task.running {
		status = "运行中…"
	} else if a.task.command != "" {
		status = fmt.Sprintf("退出码 %d · %d ms", a.task.code, a.task.duration)
		if a.task.timedOut {
			status = "超时停止 · " + status
		}
	}
	if status != "" {
		color := p.muted
		if a.task.code != 0 && !a.task.running {
			color = p.warn
		}
		ui.Text(c, status).FontSize(11).TextColor(color)
	}
	if a.task.output != "" {
		lines, truncated := taskOutputLines(a.task.output)
		ui.Scroll(c).FillWidth().Grow(1).Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				for _, line := range lines {
					line := line
					shown := line
					if shown == "" {
						shown = " "
					}
					if path, number, column, ok := taskLocation(line); ok {
						b := ui.ButtonBase(c).FillWidth().Padding(0, 2).Radius(3).Label(line)
						if b.Hovered() {
							b.Background(p.edge)
						}
						b.Tooltip("打开 " + path + ":" + itoa(number) + locationColumn(column))
						b.Children(func() {
							ui.Text(c, shown).Font("monospace").FontSize(11.5).TextColor(p.accent).LineHeight(1.4)
						})
						if b.Clicked() {
							a.openTaskLocation(path, number, column)
						}
						continue
					}
					ui.Text(c, shown).Font("monospace").FontSize(11.5).TextColor(p.text).LineHeight(1.4).Padding(0, 2)
				}
				if truncated {
					ui.Text(c, "只显示最后 2000 行。").FontSize(10.5).TextColor(p.muted).Padding(4, 2)
				}
			})
		})
	} else if !a.task.running {
		ui.Text(c, "还没有运行过任务。").FontSize(12).TextColor(p.muted)
	}
}

// taskOutputLines splits a task's output for the panel, keeping the last
// lines of a long one so that a noisy command cannot build thousands of
// rows.
func taskOutputLines(output string) ([]string, bool) {
	output = strings.TrimSuffix(output, "\n")
	if output == "" {
		return nil, false
	}
	lines := strings.Split(output, "\n")
	const limit = 2000
	if len(lines) > limit {
		return lines[len(lines)-limit:], true
	}
	return lines, false
}

// taskExtensions are the files a line of task output can point at.
var taskExtensions = map[string]bool{
	".go": true, ".py": true, ".rs": true, ".c": true, ".h": true, ".cc": true,
	".cpp": true, ".hpp": true, ".js": true, ".jsx": true, ".ts": true, ".tsx": true,
	".java": true, ".kt": true, ".cs": true, ".swift": true, ".lua": true, ".rb": true,
	".php": true, ".sh": true, ".sql": true, ".md": true, ".json": true, ".yaml": true,
	".yml": true, ".toml": true, ".html": true, ".css": true,
}

// taskLocation reads a place from a line of task output, as the Go
// compiler and test runner print it: path:line or path:line:column.
func taskLocation(line string) (path string, number, column int, ok bool) {
	for _, field := range strings.Fields(line) {
		token := strings.Trim(field, "\"'()[]{}<>,;:")
		if token == "" || strings.Contains(token, "://") {
			continue
		}
		name, at, col := quickTargetPos(token)
		if at <= 0 || name == "" || strings.Contains(name, "://") {
			continue
		}
		if !taskExtensions[strings.ToLower(filepath.Ext(name))] {
			continue
		}
		return name, at, col, true
	}
	return "", 0, 0, false
}

// locationColumn writes the column of a task location for a tooltip.
func locationColumn(column int) string {
	if column <= 0 {
		return ""
	}
	return ":" + itoa(column)
}

// openTaskLocation opens the file a line of task output names, at its line
// and column.
func (a *app) openTaskLocation(path string, number, column int) {
	if !a.requireProject() || number <= 0 {
		return
	}
	full := path
	if !filepath.IsAbs(full) && !(a.connection != nil && strings.HasPrefix(full, "/")) {
		full = a.joinPath(a.root, strings.TrimPrefix(strings.TrimPrefix(full, ".\\"), "./"))
	}
	a.pendingCaret[full] = editor.Pos{Line: number - 1, Col: max(0, column-1)}
	a.openFile(full)
}

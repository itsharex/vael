package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"vael/internal/workspace"
)

// task is a command that was run in the project, and what it left behind.
type task struct {
	command  string
	output   string
	code     int
	duration int64
	timedOut bool
	running  bool
	isTest   bool
	tests    []taskTestResult
}

type taskTestResult struct {
	Name, Status, Detail string
	Path                 string
	Line, Column         int
}

var (
	tapTestLine    = regexp.MustCompile(`^(not ok|ok)\s+\d+\s*-\s*(.+?)(?:\s+#\s*(SKIP|TODO).*)?$`)
	pytestTestLine = regexp.MustCompile(`^(.+?::[^\s]+)\s+(PASSED|FAILED|SKIPPED|XFAIL|XPASS)(?:\s+.*)?$`)
)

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

func (a *app) saveRunConfiguration() {
	if a.runConfigurations == nil {
		a.runConfigurations = workspace.RunConfigurationStore{}
	}
	if err := a.runConfigurations.Put(a.root, workspace.RunConfiguration{Name: a.taskConfigName, Command: a.taskCommand, Test: strings.Contains(strings.ToLower(a.taskCommand), "test")}); err != nil {
		a.message, a.messageKind = err.Error(), "error"
		return
	}
	if err := workspace.SaveRunConfigurations(a.runConfigurationsPath, a.runConfigurations); err != nil {
		a.message, a.messageKind = "保存运行配置失败："+err.Error(), "error"
		return
	}
	a.message, a.messageKind = "运行配置已保存。", "success"
}

func (a *app) loadDetectedRunConfigurations() {
	if a.backend == nil || a.root == "" {
		return
	}
	ctx, cancel := context.WithCancel(a.projectCtx)
	if a.taskDetectCancel != nil {
		a.taskDetectCancel()
	}
	a.taskDetectCancel = cancel
	root, generation, backend := a.root, a.generation, a.backend
	go func() {
		index, err := backend.Index(ctx, root)
		configs := map[string]workspace.RunConfiguration{}
		if err == nil {
			files := map[string]bool{}
			for _, name := range index.Files {
				files[filepath.ToSlash(name)] = true
			}
			add := func(name, command string, test bool) {
				configs[name] = workspace.RunConfiguration{Name: name, Command: command, Test: test}
			}
			if files["go.mod"] || files["go.work"] {
				add("Go: Build", "go build ./...", false)
				add("Go: Test", "go test ./...", true)
			}
			if files["Cargo.toml"] {
				add("Cargo: Build", "cargo build", false)
				add("Cargo: Test", "cargo test", true)
			}
			if files["pyproject.toml"] || files["pytest.ini"] || files["tox.ini"] {
				add("Python: Test", "pytest", true)
			}
			if files["Makefile"] {
				add("Make", "make", false)
			}
			if files["package.json"] {
				packagePath := filepath.Join(root, "package.json")
				text, readErr := backend.Read(ctx, packagePath)
				if readErr == nil {
					var packageJSON struct {
						Scripts map[string]string `json:"scripts"`
					}
					if json.Unmarshal([]byte(text), &packageJSON) == nil {
						manager := "npm"
						switch {
						case files["pnpm-lock.yaml"]:
							manager = "pnpm"
						case files["yarn.lock"]:
							manager = "yarn"
						case files["bun.lock"] || files["bun.lockb"]:
							manager = "bun"
						}
						for script := range packageJSON.Scripts {
							command := manager + " run " + script
							if manager == "yarn" {
								command = "yarn " + script
							}
							if manager == "bun" {
								command = "bun run " + script
							}
							if manager == "pnpm" {
								command = "pnpm " + script
							}
							lower := strings.ToLower(script)
							add("Node: "+script, command, lower == "test" || strings.HasPrefix(lower, "test:") || strings.Contains(lower, "test"))
						}
					}
				}
			}
		}
		ordered := make([]workspace.RunConfiguration, 0, len(configs))
		for _, config := range configs {
			ordered = append(ordered, config)
		}
		sort.Slice(ordered, func(i, j int) bool { return ordered[i].Name < ordered[j].Name })
		a.update(func() {
			if generation != a.generation || ctx.Err() != nil {
				return
			}
			a.detectedRunConfigs = ordered
			a.taskDetectCancel = nil
		})
	}()
}

// runTask runs a command in the project directory, through the core, so that
// it runs where the project is: on this machine, or in the environment the
// editor is connected to.
func (a *app) runTask(command string) {
	a.runTaskKind(command, strings.Contains(strings.ToLower(command), "test"))
}

func (a *app) runTaskConfig(config workspace.RunConfiguration) {
	a.taskConfigName, a.taskCommand = config.Name, config.Command
	a.runTaskKind(config.Command, config.Test)
}

func (a *app) runTaskKind(command string, isTest bool) {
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
	a.task = task{command: command, running: true, isTest: isTest}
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
			if isTest {
				a.task.tests = parseTaskTestResults(result.Output)
			}
			a.rememberTask(command)
		})
	}()
}

func parseTaskTestResults(output string) []taskTestResult {
	var results []taskTestResult
	var active int = -1
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		name, status := "", ""
		if strings.HasPrefix(trimmed, "# Subtest: ") {
			results = append(results, taskTestResult{Name: strings.TrimPrefix(trimmed, "# Subtest: "), Status: "运行中"})
			active = len(results) - 1
			continue
		}
		if match := tapTestLine.FindStringSubmatch(trimmed); match != nil {
			status = "通过"
			if match[1] == "not ok" {
				status = "失败"
			}
			if match[3] == "SKIP" || match[3] == "TODO" {
				status = "跳过"
			}
			results = append(results, taskTestResult{Name: match[2], Status: status})
			active = len(results) - 1
			continue
		}
		if match := pytestTestLine.FindStringSubmatch(trimmed); match != nil {
			status = "通过"
			switch match[2] {
			case "FAILED", "XPASS":
				status = "失败"
			case "SKIPPED", "XFAIL":
				status = "跳过"
			}
			results = append(results, taskTestResult{Name: match[1], Status: status})
			active = len(results) - 1
			continue
		}
		for _, marker := range []struct{ text, status string }{{"--- PASS:", "通过"}, {"--- FAIL:", "失败"}, {"--- SKIP:", "跳过"}} {
			if strings.HasPrefix(trimmed, marker.text) {
				fields := strings.Fields(strings.TrimPrefix(trimmed, marker.text))
				if len(fields) > 0 {
					name, status = fields[0], marker.status
				}
				break
			}
		}
		if name != "" {
			results = append(results, taskTestResult{Name: name, Status: status})
			active = len(results) - 1
			continue
		}
		if active >= 0 {
			if path, lineNumber, column, ok := taskLocation(trimmed); ok && results[active].Path == "" {
				results[active].Path, results[active].Line, results[active].Column = path, lineNumber, column
				results[active].Detail = trimmed
			} else if trimmed != "" && (strings.HasPrefix(trimmed, "Error") || strings.HasPrefix(trimmed, "---")) && results[active].Detail == "" {
				results[active].Detail = trimmed
			}
		}
	}
	return results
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
	ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c, &a.taskConfigName).FillWidth().Placeholder("配置名称").Label("运行配置名称")
		if quiet(c, "保存配置", a.task.running, p) {
			a.saveRunConfiguration()
		}
	})
	if len(a.detectedRunConfigs) > 0 {
		ui.Text(c, "检测到的运行配置").FontSize(11).FontWeight(650).TextColor(p.muted).Padding(6, 0, 0, 0)
		ui.Scroll(c).FillWidth().MaxHeight(120).Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				for _, config := range a.detectedRunConfigs {
					config := config
					if quietRow(c, config.Name, false, p).Tooltip(config.Command).Clicked() {
						a.runTaskConfig(config)
					}
				}
			})
		})
	}
	if configs := a.runConfigurations[a.root]; len(configs) > 0 {
		ui.Text(c, "项目运行配置").FontSize(11).FontWeight(650).TextColor(p.muted).Padding(6, 0, 0, 0)
		ui.Scroll(c).FillWidth().MaxHeight(100).Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				for _, config := range configs {
					config := config
					if quietRow(c, config.Name, a.task.running, p).Tooltip(config.Command).Clicked() {
						a.runTaskConfig(config)
					}
				}
			})
		})
	}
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
	if a.task.isTest && len(a.task.tests) > 0 {
		passed, failed, skipped := 0, 0, 0
		for _, result := range a.task.tests {
			switch result.Status {
			case "通过":
				passed++
			case "失败":
				failed++
			case "跳过":
				skipped++
			}
		}
		ui.Text(c, fmt.Sprintf("测试 · %d 通过 · %d 失败 · %d 跳过", passed, failed, skipped)).FontSize(11).FontWeight(650).TextColor(p.text).Padding(5, 0, 0, 0)
		ui.Scroll(c).FillWidth().MaxHeight(110).Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				for _, result := range a.task.tests {
					result := result
					label := result.Status + "  " + result.Name
					if result.Detail != "" {
						label += "  ·  " + result.Detail
					}
					if quietRow(c, label, false, p).Tooltip(result.Path).Clicked() && result.Path != "" {
						a.openTaskLocation(result.Path, result.Line, result.Column)
					}
				}
			})
		})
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

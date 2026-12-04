package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"vael/internal/core"
)

type projectOpenPrompt struct {
	root       string
	connection *core.Connection
}

func (a *app) chooseProjectWindow(root string, connection ...*core.Connection) {
	if filepath.Clean(root) == filepath.Clean(a.root) {
		return
	}
	prompt := &projectOpenPrompt{root: root}
	if len(connection) > 0 {
		prompt.connection = connection[0]
	}
	a.projectOpenPrompt = prompt
}

func (a *app) projectOpenPromptView(c *ui.Context, p palette) {
	if a.projectOpenPrompt == nil {
		return
	}
	prompt := a.projectOpenPrompt
	open := true
	ui.Modal(c, &open, func() {
		ui.Column(c).Width(380).Padding(22).Gap(12).Children(func() {
			ui.Text(c, "打开项目").FontSize(17).FontWeight(650)
			ui.Text(c, prompt.root).FontSize(11).TextColor(p.muted).SingleLine().Ellipsis("…")
			ui.Text(c, "选择项目打开的位置。").FontSize(11).TextColor(p.muted)
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Spacer(c)
				if ui.Button(c, "取消").Clicked() {
					open = false
				}
				if prompt.connection == nil && ui.Button(c, "新建窗口").Clicked() {
					open = false
					a.launchWindow(prompt.root)
				}
				if ui.PrimaryButton(c, "使用当前窗口").Clicked() {
					open = false
					if prompt.connection == nil {
						a.openProjectLocal(prompt.root)
					} else {
						a.openProject(prompt.root)
					}
				}
			})
		})
	})
	if !open {
		a.projectOpenPrompt = nil
	}
}

// New windows: Vael opens another window by starting another copy of
// itself, with the flag that keeps this window's session out of it. Each
// window then works on its own project without fighting over the saved
// layout.

// newWindowFlag marks a process started as another window.
const newWindowFlag = "--new-window"

const cliUsage = `用法：vael [选项] [目录或文件…]

选项：
  --cwd DIR                 设置工作目录，所有相对路径以此为基准
  --new-window              在新窗口打开
  --mcp-stdio               通过标准输入/输出启动只读 MCP 服务
  --project DIR             MCP 服务使用的项目目录
  --new-file PATH           创建并打开空文件
  --goto FILE:LINE[:COLUMN] 打开文件并定位到行或列
  --help, -h                显示帮助
  --version                 显示版本`

type launchFile struct {
	path      string
	line, col int
}

type launchOptions struct {
	root, cwd string
	files     []launchFile
	newFiles  []string
	another   bool
	explicit  bool
	help      bool
	version   bool
	mcpStdio  bool
}

func parseLaunchOptions(args []string, currentDir string) (launchOptions, error) {
	options := launchOptions{cwd: currentDir}
	if !filepath.IsAbs(options.cwd) {
		absolute, err := filepath.Abs(options.cwd)
		if err != nil {
			return options, err
		}
		options.cwd = absolute
	}
	operands := []string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			operands = append(operands, args[i+1:]...)
			break
		}
		switch {
		case arg == "--mcp-stdio":
			options.mcpStdio, options.explicit = true, true
		case arg == "--project":
			if i+1 >= len(args) {
				return options, fmt.Errorf("--project 需要目录参数")
			}
			i++
			options.root = args[i]
			options.explicit = true
		case strings.HasPrefix(arg, "--project="):
			options.root = strings.TrimPrefix(arg, "--project=")
			options.explicit = true
		case arg == newWindowFlag:
			options.another, options.explicit = true, true
		case arg == "--help" || arg == "-h":
			options.help, options.explicit = true, true
		case arg == "--version":
			options.version, options.explicit = true, true
		case arg == "--cwd" || arg == "--working-directory":
			if i+1 >= len(args) {
				return options, fmt.Errorf("%s 需要目录参数", arg)
			}
			i++
			if strings.TrimSpace(args[i]) == "" {
				return options, fmt.Errorf("%s 需要有效目录", arg)
			}
			options.cwd = args[i]
			options.explicit = true
		case strings.HasPrefix(arg, "--cwd=") || strings.HasPrefix(arg, "--working-directory="):
			options.cwd = arg[strings.IndexByte(arg, '=')+1:]
			if strings.TrimSpace(options.cwd) == "" {
				return options, fmt.Errorf("%s 需要有效目录", arg[:strings.IndexByte(arg, '=')])
			}
			options.explicit = true
		case arg == "--goto":
			if i+1 >= len(args) {
				return options, fmt.Errorf("--goto 需要 FILE:LINE[:COLUMN]")
			}
			i++
			file, err := parseLaunchLocation(args[i])
			if err != nil {
				return options, err
			}
			options.files = append(options.files, file)
			options.explicit = true
		case strings.HasPrefix(arg, "--goto="):
			file, err := parseLaunchLocation(strings.TrimPrefix(arg, "--goto="))
			if err != nil {
				return options, err
			}
			options.files = append(options.files, file)
			options.explicit = true
		case arg == "--new-file":
			if i+1 >= len(args) {
				return options, fmt.Errorf("--new-file 需要文件路径")
			}
			i++
			if strings.TrimSpace(args[i]) == "" {
				return options, fmt.Errorf("--new-file 需要有效文件路径")
			}
			options.newFiles = append(options.newFiles, args[i])
			options.explicit = true
		case strings.HasPrefix(arg, "--new-file="):
			name := strings.TrimPrefix(arg, "--new-file=")
			if strings.TrimSpace(name) == "" {
				return options, fmt.Errorf("--new-file 需要有效文件路径")
			}
			options.newFiles = append(options.newFiles, name)
			options.explicit = true
		case strings.HasPrefix(arg, "-"):
			return options, fmt.Errorf("未知参数：%s", arg)
		default:
			operands = append(operands, arg)
			options.explicit = true
		}
	}
	absCwd, err := filepath.Abs(options.cwd)
	if err != nil {
		return options, fmt.Errorf("工作目录无效：%w", err)
	}
	options.cwd = filepath.Clean(absCwd)
	if info, err := os.Stat(options.cwd); err != nil || !info.IsDir() {
		if err != nil {
			return options, fmt.Errorf("工作目录无效：%w", err)
		}
		return options, fmt.Errorf("工作目录不是文件夹：%s", options.cwd)
	}
	for _, operand := range operands {
		name := operand
		if !filepath.IsAbs(name) {
			name = filepath.Join(options.cwd, name)
		}
		name, err = filepath.Abs(name)
		if err != nil {
			return options, err
		}
		if info, statErr := os.Stat(name); statErr == nil && info.IsDir() {
			options.root = name
			continue
		}
		options.files = append(options.files, launchFile{path: name, line: -1, col: -1})
	}
	for i := range options.files {
		if !filepath.IsAbs(options.files[i].path) {
			options.files[i].path = filepath.Join(options.cwd, options.files[i].path)
		}
		options.files[i].path, err = filepath.Abs(options.files[i].path)
		if err != nil {
			return options, err
		}
	}
	for i, name := range options.newFiles {
		if !filepath.IsAbs(name) {
			name = filepath.Join(options.cwd, name)
		}
		options.newFiles[i], err = filepath.Abs(name)
		if err != nil {
			return options, err
		}
	}
	return options, nil
}

func parseLaunchLocation(value string) (launchFile, error) {
	last := strings.LastIndexByte(value, ':')
	if last < 1 || last == len(value)-1 {
		return launchFile{}, fmt.Errorf("--goto 需要 FILE:LINE[:COLUMN]：%q", value)
	}
	line, err := strconv.Atoi(value[last+1:])
	if err != nil || line < 1 {
		return launchFile{}, fmt.Errorf("--goto 行号无效：%q", value)
	}
	filePath := value[:last]
	column := 1
	previous := strings.LastIndexByte(filePath, ':')
	if previous > 0 {
		if parsed, parseErr := strconv.Atoi(filePath[previous+1:]); parseErr == nil {
			column = line
			line = parsed
			filePath = filePath[:previous]
		}
	}
	if line < 1 || column < 1 || strings.TrimSpace(filePath) == "" {
		return launchFile{}, fmt.Errorf("--goto 位置无效：%q", value)
	}
	return launchFile{path: filePath, line: line, col: column}, nil
}

func (a *app) createLaunchFile(name string) {
	root, generation := a.root, a.generation
	go func() {
		relative, err := filepath.Rel(root, name)
		if err == nil && (relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator))) {
			err = fmt.Errorf("新文件必须位于当前项目中：%s", name)
		}
		if err == nil {
			err = os.MkdirAll(filepath.Dir(name), 0o755)
		}
		if err == nil {
			var file *os.File
			file, err = os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
			if err == nil {
				err = file.Close()
			}
		}
		a.update(func() {
			if generation != a.generation {
				return
			}
			if err != nil {
				a.report(fmt.Errorf("创建新文件失败：%w", err))
				return
			}
			a.openFile(name)
		}, nil)
	}()
}

// launchArgs reads what a process was started with: the project to open,
// and whether it is another window rather than the first one.
func launchArgs(args []string) (root string, anotherWindow bool) {
	for _, arg := range args {
		if arg == newWindowFlag {
			anotherWindow = true
			continue
		}
		if root == "" {
			root = arg
		}
	}
	return root, anotherWindow
}

// newWindowArgs is what another window starts with: the flag, and the
// project to open when one is named.
func newWindowArgs(root string) []string {
	args := []string{newWindowFlag}
	if strings.TrimSpace(root) != "" {
		args = append(args, root)
	}
	return args
}

// newWindow opens the project that is open in another window.
func (a *app) newWindow() {
	if a.connection != nil {
		a.message, a.messageKind = "远端项目暂不支持新窗口，请在本窗口切换项目。", "info"
		return
	}
	a.launchWindow(a.root)
}

// chooseProjectInNewWindow asks for a folder and opens it in another
// window, leaving this one as it is.
func (a *app) chooseProjectInNewWindow() {
	if a.connection != nil {
		a.message, a.messageKind = "远端项目暂不支持新窗口，请在本窗口切换项目。", "info"
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "在新窗口打开项目", Directory: true})
		a.update(func() {
			a.report(err)
			if len(paths) > 0 {
				a.launchWindow(paths[0])
			}
		})
	}()
}

// launchWindow starts another copy of the editor with args.
func (a *app) launchWindow(root string) {
	exe, err := os.Executable()
	if err != nil {
		a.report(err)
		return
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		// A macOS app is started through LaunchServices so that it gets
		// its menu bar and dock icon; open starts a second copy with the
		// arguments after --args.
		if i := strings.Index(exe, ".app/"); i >= 0 {
			appPath := exe[:i+len(".app")]
			cmd = exec.Command("open", append([]string{"-n", appPath, "--args"}, newWindowArgs(root)...)...)
		}
	}
	if cmd == nil {
		cmd = exec.Command(exe, newWindowArgs(root)...)
	}
	if err := cmd.Start(); err != nil {
		a.message, a.messageKind = "无法打开新窗口："+err.Error(), "error"
		return
	}
	_ = cmd.Process.Release()
	a.message, a.messageKind = "已在新窗口中打开。", "success"
}

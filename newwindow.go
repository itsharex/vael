package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type projectOpenPrompt struct{ root string }

func (a *app) chooseProjectWindow(root string) {
	if filepath.Clean(root) == filepath.Clean(a.root) {
		return
	}
	a.projectOpenPrompt = &projectOpenPrompt{root: root}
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
				if ui.Button(c, "新建窗口").Clicked() {
					open = false
					a.launchWindow(prompt.root)
				}
				if ui.PrimaryButton(c, "使用当前窗口").Clicked() {
					open = false
					a.openProject(prompt.root)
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

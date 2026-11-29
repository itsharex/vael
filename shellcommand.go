package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"
)

// The shell command: a small launcher in the user's bin folder that starts
// Vael on a folder, as See's see command does. Each launch is another
// window, with its own process, so a window with unsaved files is never
// taken over.

const shellCommandMarker = "Vael shell command"

// shellCommandPath is where the launcher is installed: ~/.local/bin, the
// folder See and Vael both use, with vael.cmd on Windows.
func shellCommandPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	name := "vael"
	if runtime.GOOS == "windows" {
		name = "vael.cmd"
	}
	return filepath.Join(home, ".local", "bin", name), nil
}

// shellCommandText is the launcher: a shell script that starts the editor
// on its arguments. On macOS the app bundle is opened through
// LaunchServices, so that the new window has its menu bar and dock icon.
func shellCommandText(exe, goos, appPath string) string {
	if goos == "windows" {
		return "@echo off\r\nrem " + shellCommandMarker + "\r\nstart \"\" " + cmdQuote(exe) + " --new-window %*\r\n"
	}
	shellQuote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	if goos == "darwin" && appPath != "" {
		app := shellQuote(appPath)
		return "#!/bin/sh\n# " + shellCommandMarker + "\nif [ \"$#\" -eq 0 ]; then\n  exec open -n " + app + " --args --new-window\nfi\nexec open -n " + app + " --args --new-window \"$@\"\n"
	}
	return "#!/bin/sh\n# " + shellCommandMarker + "\nexec " + shellQuote(exe) + " --new-window \"$@\"\n"
}

// cmdQuote quotes a path for a Windows batch file.
func cmdQuote(path string) string {
	return `"` + strings.ReplaceAll(path, `"`, `""`) + `"`
}

// shellCommandInstalled reports whether the launcher is there and is ours.
func (a *app) shellCommandInstalled() bool {
	path, err := shellCommandPath()
	if err != nil {
		return false
	}
	data, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(data), shellCommandMarker)
}

// installShellCommand writes the launcher, refusing to replace a command
// of another program that happens to have the same name.
func (a *app) installShellCommand() {
	path, err := shellCommandPath()
	if err != nil {
		a.report(err)
		return
	}
	if data, err := os.ReadFile(path); err == nil && !strings.Contains(string(data), shellCommandMarker) {
		a.message, a.messageKind = "“"+path+"” 已存在且不是 Vael 的命令，未覆盖。", "error"
		return
	}
	exe, err := os.Executable()
	if err != nil {
		a.report(err)
		return
	}
	appPath := ""
	if runtime.GOOS == "darwin" {
		if i := strings.Index(exe, ".app/"); i >= 0 {
			appPath = exe[:i+len(".app")]
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		a.report(err)
		return
	}
	if err := os.WriteFile(path, []byte(shellCommandText(exe, runtime.GOOS, appPath)), 0o755); err != nil {
		a.report(err)
		return
	}
	a.message, a.messageKind = "已安装 vael 命令："+path+"（把 ~/.local/bin 加进 PATH 后可用）。", "success"
}

// uninstallShellCommand removes the launcher, when it is ours.
func (a *app) uninstallShellCommand() {
	path, err := shellCommandPath()
	if err != nil {
		a.report(err)
		return
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), shellCommandMarker) {
		a.message, a.messageKind = "没有找到 Vael 的 vael 命令。", "info"
		return
	}
	if err := os.Remove(path); err != nil {
		a.report(err)
		return
	}
	a.message, a.messageKind = "已卸载 vael 命令。", "success"
}

// shellCommandSettings is the row of the About section that installs and
// removes the launcher.
func (a *app) shellCommandSettings(c *ui.Context, p palette) {
	a.settingsRow(c, p, "命令行", "安装 vael 命令到 ~/.local/bin，用 vael [项目] 打开一个窗口", func() {
		if a.shellCommandInstalled() {
			if quiet(c, "卸载", false, p) {
				a.uninstallShellCommand()
			}
			return
		}
		if quiet(c, "安装", false, p) {
			a.installShellCommand()
		}
	})
}

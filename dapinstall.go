package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// Installing the tool of a debugger: the command a debugger says installs it, run
// in the project, or the package it says, downloaded where the editor keeps its
// tools and unpacked there. The adapter is then started from the tool, on the port
// the editor chose. Vael installs nothing a debugger does not say to install, and
// nothing that is not the package its SHA-256 names.

// dapInstalls are the adapters whose tool the editor may install.
func (a *app) dapInstalls() []dapAdapter {
	var adapters []dapAdapter
	for _, adapter := range a.dapAdapters() {
		if adapter.Install != nil && (adapter.Install.Command != "" || adapter.Install.Download != nil) {
			adapters = append(adapters, adapter)
		}
	}
	return adapters
}

// dapInstall runs what installs the tool of an adapter, in the project, and says
// how it went. The work is done off the editor's goroutine; the panel stays live.
func (a *app) dapInstall(adapter dapAdapter) {
	if a.debugInstallBusy != "" {
		a.message = "正在安装 " + a.debugInstallBusy
		return
	}
	if adapter.Install == nil {
		a.message = adapter.Name + " 没有说怎么安装"
		return
	}
	if !a.requireProject() {
		return
	}
	a.debugInstallBusy = adapter.Type
	root, generation := a.root, a.generation
	backend := a.backend
	ctx := a.projectCtx
	a.debugSay("安装 " + adapter.Name + "：" + dapInstallLabel(adapter))
	go func() {
		var err error
		var output string
		switch {
		case adapter.Install.Download != nil:
			output, err = a.dapDownloadTool(adapter)
		case adapter.Install.Command != "":
			result, runErr := backend.Run(ctx, root, adapter.Install.Command, 10*time.Minute)
			err = runErr
			output = result.Output
			if err == nil && result.Code != 0 {
				err = fmt.Errorf("命令以 %d 退出", result.Code)
			}
		default:
			err = errors.New("没有可执行的安装步骤")
		}
		a.update(func() {
			if generation != a.generation {
				a.debugInstallBusy = ""
				return
			}
			a.debugInstallBusy = ""
			if lines := strings.TrimSpace(output); lines != "" {
				for _, line := range strings.Split(lines, "\n") {
					a.debugSay(line)
				}
			}
			if err != nil {
				a.message, a.messageKind = "安装 "+adapter.Name+" 失败："+firstLine(err.Error(), 200), "error"
				a.debugSay("安装失败：" + err.Error())
				return
			}
			a.message, a.messageKind = "已安装 "+adapter.Name+"，按 F5 再试", "success"
			a.debugSay("已安装 " + adapter.Name)
			a.debugInstallOpen = false
		})
	}()
}

// dapDownloadTool downloads the package of an adapter's tool, checks the SHA-256
// it says, and unpacks it where the editor keeps its tools.
func (a *app) dapDownloadTool(adapter dapAdapter) (string, error) {
	download := adapter.Install.Download
	if a.toolsDir == "" {
		return "", errors.New("没有工具目录")
	}
	url := a.dapExpandToolURL(download.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Vael")
	resp, err := (&http.Client{Timeout: 10 * time.Minute}).Do(req)
	if err != nil {
		return "", fmt.Errorf("下载失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载失败：%s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 512<<20))
	if err != nil {
		return "", fmt.Errorf("下载失败：%w", err)
	}
	if !verifySHA(data, download.SHA256) {
		return "", errors.New("下载的包校验失败（SHA-256 不符）")
	}
	dir := filepath.Join(a.toolsDir, adapter.Type)
	kind := download.Archive
	if kind == "" {
		kind = pluginPackageKind(data)
	}
	if kind != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		if err := extractPluginPackage(data, kind, dir); err != nil {
			return "", err
		}
	} else {
		bin := download.Bin
		if strings.TrimSpace(bin) == "" {
			bin = filepath.Base(adapter.Command)
			if bin == "" || bin == "." {
				return "", errors.New("下载的文件没有名字，调试器也没有说 bin")
			}
		}
		path := filepath.Join(dir, filepath.FromSlash(bin))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(path, data, 0o755); err != nil {
			return "", err
		}
		return fmt.Sprintf("已下载 %s，%d 字节", url, len(data)), nil
	}
	// The tool of a package is executable once it is unpacked.
	if path := a.dapToolPath(adapter); path != "" {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			_ = os.Chmod(path, 0o755)
		}
	}
	return fmt.Sprintf("已下载 %s，%d 字节", url, len(data)), nil
}

// dapExpandToolURL replaces the system and the machine in the address of a tool.
func (a *app) dapExpandToolURL(url string) string {
	arch := runtime.GOARCH
	switch arch {
	case "amd64":
		arch = "amd64"
	case "arm64":
		arch = "arm64"
	}
	replacements := []string{
		"${os}", runtime.GOOS,
		"${GOOS}", runtime.GOOS,
		"${arch}", arch,
		"${GOARCH}", arch,
	}
	for i := 0; i+1 < len(replacements); i += 2 {
		url = strings.ReplaceAll(url, replacements[i], replacements[i+1])
	}
	return a.dapExpand(url)
}

// dapInstallLabel is what installing the tool of an adapter says.
func dapInstallLabel(adapter dapAdapter) string {
	if adapter.Install == nil {
		return ""
	}
	if adapter.Install.Label != "" {
		return adapter.Install.Label
	}
	if adapter.Install.Command != "" {
		return adapter.Install.Command
	}
	return "下载 " + adapter.Install.Download.URL
}

// dapToolState is what the panel says of the tool of an adapter.
func (a *app) dapToolState(adapter dapAdapter) string {
	if path := a.dapToolPath(adapter); path != "" {
		if _, err := os.Stat(path); err == nil {
			return "已下载"
		}
	}
	if a.debugInstallBusy == adapter.Type {
		return "安装中…"
	}
	return ""
}

// dapInstallView is the list of the tools the editor may install, in the panel of
// no session, and after a session did not start for want of its adapter.
func (a *app) dapInstallView(c *ui.Context, p palette) {
	adapters := a.dapInstalls()
	if len(adapters) == 0 {
		return
	}
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Text(c, "调试工具").FontSize(11).FontWeight(600).TextColor(p.text)
		for _, adapter := range adapters {
			adapter := adapter
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					ui.Text(c, adapter.Name).FontSize(11.5).TextColor(p.text).
						SingleLine().Ellipsis("…")
					ui.Text(c, dapInstallLabel(adapter)).FontSize(9.5).TextColor(p.muted).
						SingleLine().Ellipsis("…")
				})
				if state := a.dapToolState(adapter); state != "" {
					ui.Text(c, state).FontSize(9.5).TextColor(p.muted)
				}
				if quiet(c, "安装", false, p) && a.debugInstallBusy == "" {
					a.dapInstall(adapter)
				}
			})
		}
	})
}

// dapWriteLaunchJSON writes the launch.json the adapters offer, for a project that
// brings none.
func (a *app) dapWriteLaunchJSON() {
	if !a.requireProject() {
		return
	}
	path := filepath.Join(a.root, filepath.FromSlash(launchJSON))
	if _, err := os.Stat(path); err == nil {
		a.message = "已有 " + launchJSON + "，请直接编辑"
		return
	}
	data := a.dapLaunchJSON()
	generation := a.generation
	backend, ctx := a.backend, a.projectCtx
	go func() {
		err := backend.WriteFile(ctx, path, string(data))
		a.update(func() {
			if generation != a.generation {
				return
			}
			if err != nil {
				a.report(err)
				return
			}
			a.message, a.messageKind = "已生成 "+launchJSON, "success"
			a.openFile(path)
		})
	}()
}

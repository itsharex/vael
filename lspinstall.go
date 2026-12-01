package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"vael/internal/workspace"
)

// lspInstall installs the external tool contributed by an LSP plugin in the
// active project environment, using the plugin's declared command or package.
func lspInstallCommand(install *workspace.PluginDebuggerInstall, goos string) string {
	if install == nil {
		return ""
	}
	if install.Command != "" {
		return install.Command
	}
	var fallback string
	for _, item := range install.Commands {
		if item.OS == goos {
			return item.Command
		}
		if item.OS == "" {
			fallback = item.Command
		}
	}
	return fallback
}

func (a *app) lspInstall(server lspServer) {
	if a.lspInstallBusy != "" {
		a.message = "正在安装 " + a.lspInstallBusy
		return
	}
	if server.Install == nil {
		return
	}
	if !a.requireProject() {
		return
	}
	goos, _ := a.registryPlatform()
	if goos == "" {
		goos = runtime.GOOS
	}
	command := lspInstallCommand(server.Install, goos)
	if command == "" && server.Install.Download == nil {
		a.message, a.messageKind = "没有适用于当前环境的安装步骤", "error"
		return
	}
	a.lspInstallBusy = server.Language
	root, generation := a.root, a.generation
	backend, ctx := a.backend, a.projectCtx
	go func() {
		info, err := backend.Info(ctx)
		if err == nil {
			if server.Install.Download != nil {
				program, args := splitCommand(server.Command)
				adapter := dapAdapter{
					Type: "lsp-" + server.Language, Command: filepath.Base(program),
					Install: &dapInstall{Download: server.Install.Download},
				}
				_, err = a.dapDownloadTool(adapter)
				if err == nil {
					path := a.dapToolPathFor(info, adapter)
					server.Command = strings.TrimSpace(strings.Join(append([]string{path}, args...), " "))
				}
			} else {
				result, runErr := backend.Run(ctx, root, command, 10*time.Minute)
				err = runErr
				if err == nil && result.Code != 0 {
					err = fmt.Errorf("命令以 %d 退出", result.Code)
				}
			}
		}
		a.update(func() {
			if generation != a.generation {
				a.lspInstallBusy = ""
				return
			}
			a.lspInstallBusy = ""
			a.environmentInfo = info
			if err != nil {
				a.message, a.messageKind = "安装 "+server.Name+" 失败："+firstLine(err.Error(), 180), "error"
				return
			}
			if server.Install.Download != nil {
				if command, ok := a.lspCmd[server.Language]; ok && command != nil {
					*command = server.Command
				}
				a.applyLSPSettings()
			}
			if session := a.lsps[server.Language]; session != nil {
				session.stop()
				delete(a.lsps, server.Language)
			}
			a.lspSessionFor(server.Language)
			a.message, a.messageKind = "已安装 "+server.Name, "success"
		})
	}()
}

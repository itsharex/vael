package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"vael/internal/core"
	"vael/internal/mcpserver"
	"vael/internal/workspace"
)

func main() {
	currentDir, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	launch, err := parseLaunchOptions(os.Args[1:], currentDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "vael:", err)
		fmt.Fprintln(os.Stderr, cliUsage)
		os.Exit(2)
	}
	if launch.help {
		fmt.Println(cliUsage)
		return
	}
	if launch.version {
		fmt.Printf("Vael %s\n", core.Version)
		return
	}
	if launch.mcpStdio {
		root := launch.root
		if root == "" {
			root = launch.cwd
		} else if !filepath.IsAbs(root) {
			root = filepath.Join(launch.cwd, root)
		}
		if err := mcpserver.Serve(os.Stdin, os.Stdout, root); err != nil {
			fmt.Fprintln(os.Stderr, "vael MCP:", err)
			os.Exit(1)
		}
		return
	}
	sessionPath, pathErr := workspace.SessionPath()
	session, sessionErr := workspace.LoadSession(sessionPath)
	root := launch.cwd
	if !launch.explicit && sessionErr == nil && session.ConnectionKind == "" {
		if info, err := os.Stat(session.Root); err == nil && info.IsDir() {
			root = session.Root
		}
	}
	if launch.root != "" {
		root = launch.root
	} else if launch.explicit {
		root = launch.cwd
	}
	mygo.App.SetName("Vael")
	mygo.App.WhenReady(func() {
		a := newApp()
		a.pendingLaunchFiles = append([]launchFile(nil), launch.files...)
		a.pendingNewFiles = append([]string(nil), launch.newFiles...)
		if pathErr == nil {
			a.pluginStore.URL = defaultPluginStoreURL
			a.agentsPath = filepath.Join(filepath.Dir(sessionPath), "agents.json")
			a.runConfigurationsPath = filepath.Join(filepath.Dir(sessionPath), "run-configurations.json")
			if saved, err := workspace.LoadRunConfigurations(a.runConfigurationsPath); err == nil {
				a.runConfigurations = saved
			} else if !os.IsNotExist(err) {
				log.Printf("读取运行配置失败: %v", err)
			}
			a.loadAgents()
			a.chatsPath = filepath.Join(filepath.Dir(sessionPath), "chats.json")
			if saved, err := workspace.LoadChats(a.chatsPath); err == nil {
				a.chats = saved
			} else if !os.IsNotExist(err) {
				log.Printf("读取对话记录失败: %v", err)
			}
			a.pluginsDir = filepath.Join(filepath.Dir(sessionPath), "plugins")
			a.pluginStatesPath = filepath.Join(filepath.Dir(sessionPath), "plugins.json")
			if saved, err := workspace.LoadPluginStates(a.pluginStatesPath); err == nil {
				a.pluginStates = saved
			}
			a.pluginStoragePath = filepath.Join(filepath.Dir(sessionPath), "plugin-storage.json")
			if saved, err := workspace.LoadPluginStorage(a.pluginStoragePath); err == nil {
				a.pluginStorage = saved
			}
			a.pluginStorePath = filepath.Join(filepath.Dir(sessionPath), "plugin-store.json")
			if saved, err := workspace.LoadPluginStore(a.pluginStorePath); err == nil {
				a.pluginStore = saved
			}
			if a.pluginStore.URL == "" {
				a.pluginStore.URL = defaultPluginStoreURL
			}
			a.loadPlugins()
			a.loadPluginStore(false)
			a.toolsDir = filepath.Join(filepath.Dir(sessionPath), "tools")
			a.lspPath = filepath.Join(filepath.Dir(sessionPath), "lsp.json")
			a.loadLSPSettings()
			a.environmentsPath = filepath.Join(filepath.Dir(sessionPath), "environments.json")
			if saved, err := workspace.LoadEnvironments(a.environmentsPath); err == nil {
				a.environments = saved
			} else if !os.IsNotExist(err) {
				log.Printf("读取连接配置失败: %v", err)
			}
		}
		if sessionErr == nil {
			a.applyLayout(session)
			if !launch.explicit {
				a.pendingSession = &session
			}
		}
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: "Vael", Width: 1280, Height: 840, StateKey: "main", Frameless: true, CornerRadius: 10, Content: ui.View(a.view)})
		mygo.App.OnNotificationClick(func(id string) {
			if strings.HasPrefix(id, "vael-agent-") {
				a.win.Show()
				a.win.Focus()
			}
		})
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.dirty() {
				e.PreventDefault()
				a.update(func() {
					a.confirm = &confirmation{"退出 Vael？", "仍有未保存的文件。退出将丢弃这些修改。", func() { a.win.Destroy() }}
				})
			}
		})
		a.win.OnClosed(func() {
			if pathErr == nil && a.root != "" && !launch.another {
				if err := workspace.SaveSession(sessionPath, a.snapshot()); err != nil {
					log.Printf("保存会话失败: %v", err)
				}
			}
			a.shutdown()
		})
		a.win.OnFileDrop(func(e *mygo.FileDropEvent) {
			a.update(func() { a.handleDrop(e.Paths) })
		})
		a.menus()
		go a.checkUpdates(false)
		if !launch.another && !launch.explicit && sessionErr == nil && session.ConnectionKind != "" {
			a.connectEnvironment(core.Connection{Kind: session.ConnectionKind, Target: session.Target, Root: session.Root, Binary: session.Binary,
				Port: session.Port, Auth: session.ConnectionAuth, KeyPath: session.KeyPath, DockerHost: session.DockerHost})
		} else {
			a.openProject(root)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// backAccelerator and forwardAccelerator are the reading history keys: the
// arrows that MyGo leaves to the app outside macOS, and Ctrl and the minus
// on macOS, where Alt and an arrow move by words.
func backAccelerator() string {
	if runtime.GOOS == "darwin" {
		return "Ctrl+-"
	}
	return "Alt+Left"
}

func forwardAccelerator() string {
	if runtime.GOOS == "darwin" {
		return "Ctrl+Shift+-"
	}
	return "Alt+Right"
}

// declarationAccelerator is the key that moves between functions, as See
// and JetBrains IDEs do: Ctrl and Option with an arrow on macOS, Alt and an
// arrow elsewhere.
func declarationAccelerator(delta int) string {
	key := "Down"
	if delta < 0 {
		key = "Up"
	}
	if runtime.GOOS == "darwin" {
		return "Ctrl+Alt+" + key
	}
	return "Alt+" + key
}

func (a *app) menus() {
	item := func(label, key string, fn func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Accelerator: key, Click: func(*mygo.MenuItem, *mygo.Window) { a.update(fn) }}
	}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			item("打开文件夹…", "CmdOrCtrl+O", a.chooseProject),
			item("在新窗口打开文件夹…", "", a.chooseProjectInNewWindow),
			item("新建窗口", "CmdOrCtrl+Shift+N", a.newWindow),
			item("新建项目…", "", a.openProjectPrompt),
			item("克隆仓库…", "", a.openClonePrompt),
			{Label: "工作环境", Submenu: []*mygo.MenuItem{
				item("连接工作环境…", "CmdOrCtrl+Shift+O", a.showConnectionPrompt),
				item("重新连接当前环境", "", a.reconnect),
				item("工作环境与最近项目…", "", func() { a.settingsOpen = true; a.settingsSection = settingsEnv }),
			}},
			mygo.Separator(),
			item("快速打开文件…", "CmdOrCtrl+P", func() { a.quickQuery = ""; a.quickOpen = true }),
			item("最近的文件…", "CmdOrCtrl+E", func() { a.recentQuery = ""; a.recentOpen = true }),
			item("新建文件…", "CmdOrCtrl+N", func() { a.prompt = &namePrompt{} }),
			item("保存", "CmdOrCtrl+S", a.save),
			mygo.Separator(),
			item("下一个标签页", "CmdOrCtrl+Shift+]", a.nextTab),
			item("上一个标签页", "CmdOrCtrl+Shift+[", a.prevTab),
			{Label: "关闭标签页", Submenu: []*mygo.MenuItem{
				item("关闭当前标签页", "CmdOrCtrl+W", func() { a.closeTab(a.activeIndex()) }),
				item("关闭其他标签页", "", func() { a.closeOtherTabs(a.activeIndex()) }),
				item("关闭右侧标签页", "", func() { a.closeTabsToRight(a.activeIndex()) }),
				item("关闭已保存的标签页", "", a.closeSavedTabs),
				item("关闭全部标签页", "", a.closeAllTabs),
			}},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "代码", Submenu: []*mygo.MenuItem{
			item("命令面板…", "CmdOrCtrl+Shift+P", func() { a.paletteOpen = true }),
			mygo.Separator(),
			item("代码操作（快速修复）…", "CmdOrCtrl+.", a.quickFixes),
			item("查找引用…", "Shift+F12", a.findReferences),
			item("重命名符号…", "F2", a.renameSymbol),
			item("格式化文件", "CmdOrCtrl+Shift+I", a.lspFormat),
			item("运行当前 HTTP 请求", "", a.runHTTPAtCursor),
			mygo.Separator(),
			item("复制所选行的链接", "", a.copyLink),
		}},
		{Label: "调试", Submenu: []*mygo.MenuItem{
			item("开始或继续", "F5", a.debugContinue),
			item("暂停", "F6", func() {
				if a.debug != nil {
					a.debug.pause()
				}
			}),
			item("停止", "Shift+F5", a.debugStop),
			item("单步跳过", "F10", func() { a.debugStep("next") }),
			item("单步进入", "F11", func() { a.debugStep("stepIn") }),
			item("单步跳出", "Shift+F11", func() { a.debugStep("stepOut") }),
			item("切换断点", "F9", a.debugToggleHere),
			mygo.Separator(),
			item("调试面板", "", func() { a.showBottom = true; a.bottomTab = "debug" }),
			{Label: "调试配置", Submenu: []*mygo.MenuItem{
				item("安装调试工具…", "", func() { a.showBottom = true; a.bottomTab = "debug"; a.debugInstallOpen = true }),
				item("生成 launch.json…", "", a.dapWriteLaunchJSON),
			}},
		}},
		{Label: "视图", Submenu: []*mygo.MenuItem{
			{Label: "面板", Submenu: []*mygo.MenuItem{
				item("显示/隐藏侧栏", "CmdOrCtrl+B", func() { a.sidebar = !a.sidebar }),
				item("项目全文搜索", "CmdOrCtrl+Shift+F", func() { a.sidebar = true; a.section = "search" }),
				item("显示/隐藏终端", "Ctrl+`", func() {
					if a.showBottom && a.bottomTab == "terminal" {
						a.showBottom = false
					} else {
						a.showTerminal()
					}
				}),
				item("新建终端", "Ctrl+Shift+`", a.newTerminal),
				item("显示/隐藏右侧面板", "", func() { a.rightPanel = !a.rightPanel }),
				item("Agent 面板", "", func() { a.rightSection = "agent"; a.rightPanel = true }),
				item("大纲面板", "", func() { a.rightSection = "outline"; a.rightPanel = true }),
			}},
			{Label: "导航", Submenu: []*mygo.MenuItem{
				item("转到文件中的符号…", "CmdOrCtrl+R", func() { a.quickQuery = "@"; a.quickOpen = true }),
				item("转到工作区符号…", "CmdOrCtrl+Shift+R", a.workspaceSymbolsCommand),
				item("转到行…", "CmdOrCtrl+G", func() {
					if f := a.active(); f != nil && f.state != nil {
						f.state.Run(editor.GoToLine)
					}
				}),
				item("后退", backAccelerator(), a.goBack),
				item("前进", forwardAccelerator(), a.goForward),
				item("下一个函数／方法", declarationAccelerator(1), func() { a.nextDeclaration(1) }),
				item("上一个函数／方法", declarationAccelerator(-1), func() { a.nextDeclaration(-1) }),
				item("下一个问题", "F8", func() { a.nextProblem(1) }),
				item("上一个问题", "Shift+F8", func() { a.nextProblem(-1) }),
				item("下一个相关文件", "", func() { a.nextCounterpart(1) }),
				item("上一个相关文件", "", func() { a.nextCounterpart(-1) }),
				{Label: "按位置切换标签页", Submenu: []*mygo.MenuItem{
					item("第 1 个标签页", "CmdOrCtrl+1", func() { a.focusTabNumber(1) }),
					item("第 2 个标签页", "CmdOrCtrl+2", func() { a.focusTabNumber(2) }),
					item("第 3 个标签页", "CmdOrCtrl+3", func() { a.focusTabNumber(3) }),
					item("第 4 个标签页", "CmdOrCtrl+4", func() { a.focusTabNumber(4) }),
					item("第 5 个标签页", "CmdOrCtrl+5", func() { a.focusTabNumber(5) }),
					item("第 6 个标签页", "CmdOrCtrl+6", func() { a.focusTabNumber(6) }),
					item("第 7 个标签页", "CmdOrCtrl+7", func() { a.focusTabNumber(7) }),
					item("第 8 个标签页", "CmdOrCtrl+8", func() { a.focusTabNumber(8) }),
					item("最后一个标签页", "CmdOrCtrl+9", func() { a.focusTabNumber(9) }),
				}},
			}},
			{Label: "编辑器", Submenu: []*mygo.MenuItem{
				item("拆分编辑器", "CmdOrCtrl+\\", a.splitEditor),
				item("移动到另一栏", "", a.moveTabToNextPane),
				item("查找与替换", "CmdOrCtrl+F", func() {
					if f := a.active(); f != nil && f.state != nil {
						f.state.Run(editorFind)
					}
				}),
				mygo.Separator(),
				item("切换源码／预览", "CmdOrCtrl+Shift+V", a.toggleMarkdownAnywhere),
				item("在当前标签内并排显示源码与预览", "", a.showDocumentPreviewBeside),
				item("显示字节", "", a.toggleBytesView),
				item("自动换行", "Alt+Z", func() { a.wrap = !a.wrap }),
				item("缩略图", "", func() { a.minimap = !a.minimap }),
				item("专注模式", "CmdOrCtrl+Shift+F12", func() { a.zen = !a.zen }),
			}},
			{Label: "缩放", Submenu: []*mygo.MenuItem{
				item("放大", "CmdOrCtrl+=", func() { a.zoom(1) }),
				item("缩小", "CmdOrCtrl+-", func() { a.zoom(-1) }),
				item("重置缩放", "CmdOrCtrl+0", a.zoomReset),
			}},
		}},
		{Label: "Git", Submenu: []*mygo.MenuItem{
			item("切换分支…", "CmdOrCtrl+Shift+B", func() {
				a.branchMenuOpen = true
				a.loadBranches()
			}),
			item("新建分支…", "", func() { a.branchPrompt = &branchPrompt{} }),
			item("检出标签或修订…", "", func() { a.revisionPrompt = &revisionPrompt{} }),
			mygo.Separator(),
			item("与分支比较…", "", a.showCompare),
			item("查看日志", "CmdOrCtrl+Shift+G", a.showLog),
			item("管理 Worktree…", "", a.showWorktrees),
			item("管理暂存…", "", a.showGitStashes),
			item("注释当前文件（Git Blame）", "", a.showGitBlame),
			mygo.Separator(),
			item("获取所有远程更新", "", func() { a.gitRemote("fetch", "--all", "--prune") }),
			item("更新项目（拉取）", "", func() { a.gitRemote("pull", "--ff-only") }),
			item("推送", "", func() { a.gitRemote("push") }),
			mygo.Separator(),
			{Label: "正在进行的操作", Submenu: []*mygo.MenuItem{
				item("合并：完成提交", "", func() { a.runGitOperation("merge", "--continue") }),
				item("合并：中止", "", func() { a.runGitOperation("merge", "--abort") }),
				item("变基：继续", "", func() { a.runGitOperation("rebase", "--continue") }),
				item("变基：跳过当前提交", "", func() { a.runGitOperation("rebase", "--skip") }),
				item("变基：中止", "", func() { a.runGitOperation("rebase", "--abort") }),
				item("Cherry-pick：继续", "", func() { a.runGitOperation("cherry-pick", "--continue") }),
				item("Cherry-pick：跳过", "", func() { a.runGitOperation("cherry-pick", "--skip") }),
				item("Cherry-pick：中止", "", func() { a.runGitOperation("cherry-pick", "--abort") }),
				item("Revert：继续", "", func() { a.runGitOperation("revert", "--continue") }),
				item("Revert：中止", "", func() { a.runGitOperation("revert", "--abort") }),
			}},
		}},
		{Label: "任务", Submenu: []*mygo.MenuItem{
			item("运行命令…", "", func() { a.sidebar = true; a.section = "tasks" }),
			item("Go：构建项目", "", func() { a.runNamedTask("go build ./...") }),
			item("Go：测试项目", "", func() { a.runNamedTask("go test ./...") }),
			mygo.Separator(),
			item("停止任务", "", func() {
				if a.taskCancel != nil {
					a.taskCancel()
				}
			}),
		}},
		{Label: "帮助", Submenu: []*mygo.MenuItem{
			item("检查更新…", "", a.showUpdates),
		}},
	})
	mygo.App.SetMenu(menu)
	a.win.SetMenu(menu)
}

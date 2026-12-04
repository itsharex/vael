package main

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
)

// command is one thing the command palette can do.
type command struct {
	title string
	hint  string
	run   func()
}

func commandParts(title string) (string, string) {
	if category, name, ok := strings.Cut(title, "："); ok {
		return category, name
	}
	return "命令", title
}

// useCommand counts a command's uses, so that the palette offers what the
// user runs first.
func (a *app) useCommand(title string) {
	a.commandUses[title]++
}

// commands are what the palette offers, in the order it shows them.
func (a *app) commands() []command {
	list := []command{
		{title: "文件：快速打开…", hint: "按文件名或路径查找", run: func() { a.quickQuery = ""; a.quickOpen = true }},
		{title: "文件：最近的文件…", hint: "重新打开最近编辑的文件", run: func() { a.recentQuery = ""; a.recentOpen = true }},
		{title: "文件：打开文件夹…", hint: "选择本地项目", run: a.chooseProject},
		{title: "文件：在新窗口打开文件夹…", hint: "另一个窗口打开另一个项目", run: a.chooseProjectInNewWindow},
		{title: "文件：新建窗口", hint: "CmdOrCtrl+Shift+N，当前项目开在另一个窗口", run: a.newWindow},
		{title: "文件：新建项目…", hint: "创建一个文件夹并打开", run: a.openProjectPrompt},
		{title: "文件：克隆仓库…", hint: "从 Git 地址克隆并打开", run: a.openClonePrompt},
		{title: "文件：新建文件…", hint: "在项目根目录创建", run: func() { a.prompt = &namePrompt{} }},
		{title: "文件：保存", hint: "保存当前文件", run: a.save},
		{title: "文件：关闭标签页", hint: "关闭当前文件", run: func() { a.closeTab(a.activeIndex()) }},
		{title: "文件：关闭右侧标签页", hint: "只留下当前标签页和它左边的", run: func() { a.closeTabsToRight(a.activeIndex()) }},
		{title: "文件：关闭已保存的标签页", hint: "留下有未保存修改的", run: a.closeSavedTabs},
		{title: "导航：后退", hint: "回到上一个位置（macOS 为 Ctrl+-，其他系统为 Alt+←）", run: a.goBack},
		{title: "导航：前进", hint: "回到后退前的位置（macOS 为 Ctrl+Shift+-，其他系统为 Alt+→）", run: a.goForward},
		{title: "视图：切换源码／预览", hint: "CmdOrCtrl+Shift+V，支持 Markdown、SVG 与 HTML", run: a.toggleMarkdownAnywhere},
		{title: "视图：并排显示源码与预览", hint: "在当前编辑器标签内并排显示 Markdown、SVG 或 HTML", run: a.showDocumentPreviewBeside},
		{title: "视图：显示字节", hint: "以十六进制查看当前文件的磁盘内容", run: a.toggleBytesView},
		{title: "导航：下一个相关文件", hint: "在同一目录的 server.go 与 server_test.go 等之间移动", run: func() { a.nextCounterpart(1) }},
		{title: "导航：上一个相关文件", hint: "同一目录里的相关文件，反向移动", run: func() { a.nextCounterpart(-1) }},
		{title: "导航：下一个函数／方法", hint: "移到下一个函数、方法或类", run: func() { a.nextDeclaration(1) }},
		{title: "导航：上一个函数／方法", hint: "移到上一个函数、方法或类", run: func() { a.nextDeclaration(-1) }},
		{title: "导航：下一个问题", hint: "F8，在本文件中循环", run: func() { a.nextProblem(1) }},
		{title: "导航：上一个问题", hint: "Shift+F8，在本文件中循环", run: func() { a.nextProblem(-1) }},
		{title: "代码：转到文件中的符号…", hint: "CmdOrCtrl+R，或快速打开里打 @", run: func() { a.quickQuery = "@"; a.quickOpen = true }},
		{title: "代码：转到工作区符号…", hint: "CmdOrCtrl+Shift+R", run: a.workspaceSymbolsCommand},
		{title: "代码：快速修复…", hint: "CmdOrCtrl+.", run: a.quickFixes},
		{title: "代码：查找引用…", hint: "Shift+F12", run: a.findReferences},
		{title: "代码：复制所选行的链接", hint: "GitHub、GitLab 等仓库里的地址", run: a.copyLink},
		{title: "代码：重命名符号…", hint: "F2，经语言服务器", run: a.renameSymbol},
		{title: "文件：重命名当前文件…", hint: "", run: a.renameActiveFile},
		{title: "搜索：全部替换…", hint: "把项目中的查询全部替换", run: func() { a.sidebar = true; a.section = "search" }},
		{title: "工作环境：连接…", hint: "SSH、WSL 或 Docker", run: a.showConnectionPrompt},
		{title: "工作环境：管理与最近项目", hint: "保存的连接配置", run: func() { a.settingsOpen = true; a.settingsSection = settingsEnv }},
		{title: "工作环境：重新连接当前环境", hint: "重建核心通道", run: a.reconnect},
		{title: "搜索：项目全文搜索", hint: "在项目文件中查找文本", run: func() { a.sidebar = true; a.section = "search" }},
		{title: "搜索：项目符号", hint: "查找函数、类型和类", run: a.symbolsCommand},
		{title: "视图：大纲", hint: "当前文件的结构", run: func() { a.rightSection = "outline"; a.rightPanel = true }},
		{title: "代码：格式化文件", hint: "用语言服务器格式化当前文件", run: a.lspFormat},
		{title: "视图：语言服务器设置", hint: "启用服务器、改启动命令", run: func() { a.settingsOpen = true; a.settingsSection = settingsLSP }},
		{title: "视图：Agent", hint: "与 Agent 对话", run: func() { a.rightSection = "agent"; a.rightPanel = true }},
		{title: "视图：插件面板（原型）", hint: "插件用声明式视图树画的界面", run: func() { a.rightSection = "plugin-demo"; a.rightPanel = true }},
		{title: "视图：插件面板", hint: "插件给出的面板", run: func() { a.rightSection = "plugin"; a.rightPanel = true }},
		{title: "插件：安装插件包…", hint: "从文件或网址装一个插件", run: a.choosePluginPackage},
		{title: "插件：从网址安装…", hint: "下载 zip 或 tar.gz 的插件包", run: func() { a.pluginURL = &pluginURLPrompt{} }},
		{title: "插件：插件商店…", hint: "从索引里找插件、安装与更新", run: func() { a.settingsOpen = true; a.settingsSection = settingsPlugin }},
		{title: "任务：运行命令…", hint: "在项目目录中运行命令", run: func() { a.sidebar = true; a.section = "tasks" }},
		{title: "任务：Go 构建（go build ./...）", hint: "在项目目录中构建全部包", run: func() { a.runNamedTask("go build ./...") }},
		{title: "任务：Go 测试（go test ./...）", hint: "在项目目录中运行全部测试", run: func() { a.runNamedTask("go test ./...") }},
		{title: "视图：切换侧栏", hint: "显示或隐藏文件树", run: func() { a.sidebar = !a.sidebar }},
		{title: "视图：切换终端", hint: "显示或隐藏终端面板", run: func() {
			if a.showBottom && a.bottomTab == "terminal" {
				a.showBottom = false
			} else {
				a.showTerminal()
			}
		}},
		{title: "视图：切换右侧面板", hint: "显示或隐藏大纲与 Agent", run: func() { a.rightPanel = !a.rightPanel }},
		{title: "视图：拆分编辑器", hint: "CmdOrCtrl+\\，左右两栏各一个文件", run: a.splitEditor},
		{title: "视图：移动到另一栏", hint: "把当前标签页放到另一侧的编辑器", run: a.moveTabToNextPane},
		{title: "视图：缩略图", hint: "在编辑器右侧显示或隐藏整份文件的缩略图", run: func() { a.minimap = !a.minimap }},
		{title: "视图：专注模式", hint: "隐藏工具窗，只留编辑器", run: func() { a.zen = !a.zen }},
		{title: "视图：切换明暗主题", hint: "在同一套主题的浅色与深色之间切换", run: a.toggleDark},
		{title: "视图：自动换行", hint: "长行是否折行显示", run: func() { a.wrap = !a.wrap }},
		{title: "视图：刷新文件树与仓库", hint: "重新读取目录和 Git 状态", run: func() { a.refreshIndex(); a.loadDir(a.root); a.refreshGit() }},
		{title: "终端：新建终端", hint: "在项目目录启动 shell", run: a.newTerminal},
		{title: "Git：提交已暂存的更改", hint: "使用暂存区内容创建提交", run: func() { a.sidebar = true; a.section = "commit" }},
		{title: "Git：查看日志", hint: "提交图、筛选与文件变更", run: a.showLog},
		{title: "Git：管理暂存", hint: "保存、恢复或删除 git stash", run: a.showGitStashes},
		{title: "Git：注释当前文件", hint: "查看每行的提交、作者与日期", run: a.showGitBlame},
		{title: "Git：与分支比较…", hint: "自与另一分支分叉以来的提交与工作区更改", run: a.showCompare},
		{title: "视图：问题", hint: "代码里的问题列表", run: func() { a.showBottom = true; a.bottomTab = "problems" }},
		{title: "代码：TODO 与 FIXME", hint: "扫描工作区 TODO、FIXME 和 XXX 注释", run: a.showTodos},
		{title: "HTTP：运行当前请求", hint: "在 .http 或 .rest 文件中运行光标所在请求", run: a.runHTTPAtCursor},
		{title: "调试：开始或继续", hint: "F5，运行选中的调试配置", run: a.debugContinue},
		{title: "调试：暂停", hint: "F6，停在当前行", run: func() {
			if a.debug != nil {
				a.debug.pause()
			}
		}},
		{title: "调试：单步跳过", hint: "F10", run: func() { a.debugStep("next") }},
		{title: "调试：单步进入", hint: "F11", run: func() { a.debugStep("stepIn") }},
		{title: "调试：单步跳出", hint: "Shift+F11", run: func() { a.debugStep("stepOut") }},
		{title: "调试：停止", hint: "Shift+F5，结束程序与适配器", run: a.debugStop},
		{title: "调试：切换断点", hint: "F9，当前行", run: a.debugToggleHere},
		{title: "调试：计算所选表达式", hint: "在暂停的帧中计算编辑器选区", run: a.debugEvaluateSelection},
		{title: "调试：面板", hint: "调用栈、变量与输出", run: func() { a.showBottom = true; a.bottomTab = "debug" }},
		{title: "调试：生成 launch.json…", hint: "把调试器给的默认配置写进 .vscode/launch.json", run: a.dapWriteLaunchJSON},
		{title: "调试：安装调试工具…", hint: "按调试器说明安装 dlv 等工具", run: func() {
			a.showBottom, a.bottomTab = true, "debug"
			a.debugInstallOpen = true
		}},
		{title: "Git：切换分支…", hint: "搜索分支与 Git 操作", run: func() { a.branchMenuOpen = true; a.loadBranches() }},
		{title: "Git：新建分支…", hint: "创建并切换到一个新分支", run: func() { a.branchPrompt = &branchPrompt{} }},
		{title: "环境：打开 Dev Container…", hint: "读取 .devcontainer/devcontainer.json，启动容器并连接", run: a.chooseDevcontainer},
		{title: "环境：端口转发", hint: "把容器或远程主机的端口带到本机", run: func() { a.showBottom = true; a.bottomTab = "ports" }},
		{title: "Git：检出标签或修订…", hint: "检出标签、提交或远程分支", run: func() { a.revisionPrompt = &revisionPrompt{} }},
	}
	if a.active() != nil {
		list = append(list, command{title: "文件：重新加载当前文件", hint: "放弃窗口中的内容并读取磁盘版本", run: func() {
			if tab := a.active(); tab != nil {
				a.reloadFile(tab)
			}
		}})
	}
	// The commands the plugins bring, as the editor's own.
	return append(list, a.pluginCommands()...)
}

// matchCommands keeps the commands whose title or hint holds the query, the
// ones whose words hold it in order first, the ones used often ahead.
func matchCommands(commands []command, query string, uses map[string]int) []command {
	ordered := append([]command(nil), commands...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return uses[ordered[i].title] > uses[ordered[j].title]
	})
	commands = ordered
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return commands
	}
	exact := []command{}
	fuzzy := []command{}
	for _, c := range commands {
		title := strings.ToLower(c.title)
		if strings.Contains(title, query) {
			exact = append(exact, c)
			continue
		}
		if strings.Contains(strings.ToLower(c.hint), query) {
			exact = append(exact, c)
			continue
		}
		needle := []rune(query)
		next := 0
		for _, r := range title {
			if next < len(needle) && r == needle[next] {
				next++
			}
		}
		if next == len(needle) {
			fuzzy = append(fuzzy, c)
		}
	}
	return append(exact, fuzzy...)
}

// runPaletteCommand runs the chosen command and closes the palette.
func (a *app) runPaletteCommand(matches []command, index int) {
	if index < 0 || index >= len(matches) {
		return
	}
	a.paletteOpen = false
	a.paletteQuery = ""
	matches[index].run()
}

func (a *app) paletteView(c *ui.Context, p palette) {
	if !a.paletteOpen {
		return
	}
	matches := matchCommands(a.commands(), a.paletteQuery, a.commandUses)
	if a.paletteQuery != a.paletteShown {
		a.paletteShown = a.paletteQuery
		a.paletteSelected = 0
		a.paletteList = ui.ListState{}
	}
	if a.paletteSelected >= len(matches) {
		a.paletteSelected = max(0, len(matches)-1)
	}
	run := func(index int) {
		if index >= 0 && index < len(matches) {
			a.useCommand(matches[index].title)
		}
		a.runPaletteCommand(matches, index)
	}
	ui.Modal(c, &a.paletteOpen, func() {
		ui.Column(c).Width(640).Padding(16).Gap(8).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "命令面板").FontSize(13).FontWeight(650).Grow(1)
				ui.Textf(c, "%d 条命令", len(matches)).FontSize(10).TextColor(p.muted)
			})
			ui.TextInput(c, &a.paletteQuery).FillWidth().Placeholder("搜索命令、类别或快捷键…").Label("命令面板").AutoFocus()
			if len(matches) == 0 {
				ui.Text(c, "没有匹配的命令").FontSize(12).TextColor(p.muted)
				ui.Text(c, "试试命令名称、类别或快捷键").FontSize(10).TextColor(p.muted)
				return
			}
			state := &a.paletteList
			state.Selected = &a.paletteSelected
			state.Key = func(i int) any { return matches[i].title }
			state.Label = func(i int) string { return matches[i].title }
			list := ui.List(c, state, len(matches), func(i int) {
				item := matches[i]
				category, name := commandParts(item.title)
				b := ui.ButtonBase(c).FillWidth().Height(42).Padding(4, 8).Radius(5).Label(item.title)
				b.Children(func() {
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, category).FontSize(9.5).TextColor(p.accent).Width(62).SingleLine().Ellipsis("…")
							ui.Text(c, name).FontSize(12.5).TextColor(p.text).Grow(1).SingleLine().Ellipsis("…")
						})
						if item.hint != "" {
							ui.Text(c, item.hint).FontSize(10).TextColor(p.muted).SingleLine().Ellipsis("…")
						}
					})
				})
			}).MaxHeight(370)
			if list.Submitted() {
				run(a.paletteSelected)
			}
			ui.Textf(c, "↑↓ 选择 · Enter 执行 · Esc 关闭 · %d 条结果", len(matches)).FontSize(10).TextColor(p.muted)
		})
	})
}

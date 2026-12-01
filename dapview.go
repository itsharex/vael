package main

import (
	"path/filepath"
	"strconv"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The editor's half of debugging in the window: the breakpoints of a file in its
// gutter, the line the program stopped at, the panel of the session, and the
// commands that go with them.

// debugMarks puts the breakpoints of a file in its gutter, and the line the program
// stopped at under it.
func (a *app) debugMarks(tab *fileTab) {
	if tab == nil || tab.state == nil {
		return
	}
	p := a.colors()
	var marks []editor.GutterMark
	for line := range a.debugBreaks[tab.path] {
		marks = append(marks, editor.GutterMark{Line: line, Color: p.danger})
	}
	tab.state.GutterMarks = marks
	var backgrounds []editor.LineBackground
	if a.debug != nil && a.debug.stopped && a.debugPath != "" && filepath.Clean(a.debugPath) == filepath.Clean(tab.path) && a.debugLine >= 0 {
		backgrounds = append(backgrounds, editor.LineBackground{
			First: a.debugLine, Last: a.debugLine, Color: p.accent.Alpha(0.16),
		})
	}
	tab.state.LineBackgrounds = backgrounds
}

// debugMarksAll puts the marks of the session in every file that is open.
func (a *app) debugMarksAll() {
	for _, tab := range a.tabs {
		if tab.state != nil && tab.diff == nil {
			a.debugMarks(tab)
		}
	}
}

// debugGutterClick is what a click on a line's number does: it adds or takes away
// the breakpoint there.
func (a *app) debugGutterClick(tab *fileTab, line int) {
	if tab == nil {
		return
	}
	a.toggleBreakpoint(tab.path, line)
}

// debugOpenFrame shows the file of the frame the program stopped in, at its line.
func (a *app) debugOpenFrame() {
	session := a.debug
	if session == nil || len(session.frames) == 0 {
		return
	}
	path, line := session.frames[0].where()
	if path == "" {
		return
	}
	a.debugPath, a.debugLine = path, line
	a.debugMarksAll()
	a.pendingCaret[path] = editor.Pos{Line: line, Col: 0}
	a.openFile(path)
	if tab := a.tabOf(path); tab != nil && tab.state != nil {
		tab.state.GoTo(editor.Pos{Line: line, Col: 0})
		// The stopped line shows in the gutter of the tab that opened.
		a.debugMarks(tab)
	}
	// The variables of the frame the program stopped in.
	if session.frameAt < len(session.frames) {
		session.loadVariables(session.frameAt)
	}
}

// debugStopHere points the editor at a frame of the stopped program, and reads its
// variables.
func (a *app) debugStopHere(frame int) {
	session := a.debug
	if session == nil || frame < 0 || frame >= len(session.frames) {
		return
	}
	session.frameAt = frame
	path, line := session.frames[frame].where()
	if path != "" {
		a.debugPath, a.debugLine = path, line
		a.debugMarksAll()
		a.openFile(path)
		if tab := a.tabOf(path); tab != nil && tab.state != nil {
			tab.state.GoTo(editor.Pos{Line: line, Col: 0})
		}
	}
	session.loadVariables(frame)
}

// debugConfigs are the configurations the palette and the panel offer: those of the
// project, and the one of its language when it brings none.
func (a *app) debugConfigsForMenu() []dapConfig {
	configs := a.dapConfigs()
	if len(configs) == 0 {
		language := ""
		if active := a.active(); active != nil {
			language = a.dapLanguageOf(active.path)
		}
		configs = a.dapTemplateConfigs(language)
		if len(configs) == 0 {
			configs = a.dapTemplateConfigs("")
		}
	}
	if len(configs) == 0 {
		if _, ok := a.dapAdapterOf("go"); ok {
			configs = []dapConfig{a.dapGoConfig()}
		}
	}
	return configs
}

// debugStartMenu starts the configuration chosen in the palette, or the first.
func (a *app) debugStart(which int) {
	configs := a.debugConfigsForMenu()
	if len(configs) == 0 {
		a.message = "没有可用的调试配置"
		return
	}
	if which < 0 || which >= len(configs) {
		if a.debugConfigIndex >= 0 && a.debugConfigIndex < len(configs) {
			which = a.debugConfigIndex
		} else {
			which = 0
		}
	}
	a.debugConfigIndex = which
	a.dapStart(configs[which])
}

// debugContinue goes on, or starts the configuration chosen.
func (a *app) debugContinue() {
	if a.debug == nil {
		a.debugStart(a.debugConfigIndex)
		return
	}
	a.debug.resume()
}

// debugStop ends the session, and the program.
func (a *app) debugStop() {
	if a.debug == nil {
		return
	}
	a.debug.stop()
	a.debugMarksAll()
}

// debugStep is a step of the session: over, into, or out.
func (a *app) debugStep(kind string) {
	if a.debug == nil {
		return
	}
	a.debug.step(kind)
}

// debugToggleHere adds or takes away the breakpoint at the caret, or on the line
// the panel shows.
func (a *app) debugToggleHere() {
	tab := a.active()
	if tab == nil || tab.state == nil || tab.diff != nil {
		return
	}
	pos := tab.state.CursorPos()
	a.toggleBreakpoint(tab.path, pos.Line)
}

// debugView is the panel of a session: the toolbar, the threads and frames of the
// program that stopped, and the variables of the frame chosen.
func (a *app) debugView(c *ui.Context, p palette) {
	session := a.debug
	configs := a.debugConfigsForMenu()
	ui.Column(c).FillWidth().FillHeight().Children(func() {
		a.debugToolbar(c, p, session, configs)
		ui.Divider(c)
		if session == nil {
			a.debugIdle(c, p, configs)
			return
		}
		ui.Row(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			ui.SplitPercent(c, &a.debugShare, func() { a.debugFrames(c, p, session) }, func() { a.debugVariables(c, p, session) }).Fill()
		})
		ui.Divider(c)
		a.debugLogView(c, p)
	})
}

// debugToolbar is the row of the session's buttons, and what it does.
func (a *app) debugToolbar(c *ui.Context, p palette, session *dapSession, configs []dapConfig) {
	ui.Row(c).FillWidth().Height(32).Padding(0, 6).Gap(2).AlignItems(ui.Center).Children(func() {
		name := "调试配置"
		if a.debugConfigIndex >= 0 && a.debugConfigIndex < len(configs) {
			name = configs[a.debugConfigIndex].Name
		} else if len(configs) > 0 {
			name = configs[0].Name
		}
		choice := ui.ButtonBase(c).Height(24).Padding(0, 8).Radius(5).Gap(5).AlignItems(ui.Center).Label("调试配置")
		if choice.Hovered() {
			choice.Background(p.edge)
		}
		choice.Children(func() {
			ui.Text(c, name).FontSize(11.5).TextColor(p.text).SingleLine().Ellipsis("…")
			ui.Icon(c, chevronDownIcon).Size(9, 9).TextColor(p.muted)
		})
		choice.Tooltip("选择调试配置")
		if choice.Clicked() {
			a.debugMenuOpen = !a.debugMenuOpen
		}
		ui.Popover(c, choice, &a.debugMenuOpen, func() {
			ui.Column(c).Width(280).Padding(4).Gap(1).Children(func() {
				for i, item := range configs {
					i, item := i, item
					a.logOption(c, p, dapConfigLabel(item), i == a.debugConfigIndex, func() {
						a.debugConfigIndex = i
						a.debugMenuOpen = false
					})
				}
				if len(configs) == 0 {
					ui.Text(c, "没有调试配置").FontSize(11).TextColor(p.muted).Padding(6, 8)
				}
			})
		})
		ui.Box(c).Grow(1)
		if session == nil || session.terminated {
			if iconButton(c, playIcon, "开始调试 (F5)", false, p) {
				a.debugContinue()
			}
			return
		}
		running := !session.stopped
		if running {
			if iconButton(c, pauseIcon, "暂停 (F6)", false, p) {
				session.pause()
			}
		} else {
			if iconButton(c, playIcon, "继续 (F5)", false, p) {
				session.resume()
			}
			if iconButton(c, stepOverIcon, "单步跳过 (F10)", false, p) {
				session.step("next")
			}
			if iconButton(c, stepInIcon, "单步进入 (F11)", false, p) {
				session.step("stepIn")
			}
			if iconButton(c, stepOutIcon, "单步跳出 (Shift+F11)", false, p) {
				session.step("stepOut")
			}
		}
		if iconButton(c, stopIcon, "停止 (Shift+F5)", false, p) {
			a.debugStop()
		}
		detail := session.reason
		if session.terminated {
			detail = "已结束"
		} else if session.stopped {
			detail = "已暂停 · " + session.reason
		} else {
			detail = "运行中"
		}
		ui.Text(c, detail).FontSize(10.5).TextColor(p.muted).Padding(0, 6, 0, 2)
	})
}

// debugIdle is the panel of no session: the configurations, and what starts one.
func (a *app) debugIdle(c *ui.Context, p palette, configs []dapConfig) {
	ui.Column(c).FillWidth().Padding(12).Gap(6).Children(func() {
		ui.Text(c, "没有调试会话").FontSize(12).TextColor(p.text)
		ui.Text(c, "在行号上单击可加断点，F5 启动当前配置。").
			FontSize(10.5).TextColor(p.muted)
		for i, config := range configs {
			i, config := i, config
			ui.Button(c, dapConfigLabel(config)).Height(26).OnClick(func() { a.debugStart(i) })
		}
		if len(configs) > 0 {
			if quiet(c, "生成 launch.json…", false, p) {
				a.dapWriteLaunchJSON()
			}
		}
		if len(a.dapConfigs()) == 0 {
			ui.Text(c, "项目还没有 .vscode/launch.json：上面是调试器给的默认配置，"+
				"「生成 launch.json…」把它们写下来再改。").
				FontSize(10).TextColor(p.muted)
		}
		ui.Divider(c)
		if a.debugInstallOpen || a.debugInstallBusy != "" {
			a.dapInstallView(c, p)
		} else {
			if quiet(c, "调试工具…", false, p) {
				a.debugInstallOpen = true
			}
		}
	})
}

// debugFrames is the threads of the program, and the frames of the one that
// stopped.
func (a *app) debugFrames(c *ui.Context, p palette, session *dapSession) {
	ui.Column(c).FillWidth().FillHeight().Children(func() {
		if len(session.frames) == 0 {
			ui.Text(c, "程序运行中").FontSize(11).TextColor(p.muted).Padding(10, 8)
			return
		}
		ui.Scroll(c).FillWidth().Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(0, 4).Gap(1).Children(func() {
				for i, frame := range session.frames {
					i, frame := i, frame
					row := ui.ButtonBase(c).FillWidth().Height(26).Padding(8, 8).Gap(8).
						Radius(4).AlignItems(ui.Center).Label(frame.Name)
					if i == session.frameAt {
						row.Background(p.selected)
					} else if row.Hovered() {
						row.Background(p.edge)
					}
					row.Children(func() {
						a.debugMark(c, p, i == session.frameAt)
						ui.Text(c, frame.Name).FontSize(11.5).TextColor(p.text).Grow(1).
							MinWidth(0).SingleLine().Ellipsis("…")
						where := filepath.Base(frame.Source.Path)
						if where == "" || where == "." {
							where = frame.Source.Name
						}
						if frame.Line > 0 {
							where += ":" + strconv.Itoa(frame.Line)
						}
						ui.Text(c, where).FontSize(10).TextColor(p.muted).SingleLine()
					})
					row.Cursor(ui.CursorPointer)
					if row.Clicked() {
						a.debugStopHere(i)
					}
				}
			})
		})
	})
}

// debugMark is the dot of the frame the session is at.
func (a *app) debugMark(c *ui.Context, p palette, current bool) {
	if current {
		ui.Icon(c, chevronRightIcon).Size(11, 11).TextColor(p.accent)
		return
	}
	ui.Box(c).Size(7, 7).Radius(3.5).Border(1, p.muted)
}

// debugVariables is the scopes of the frame that stopped, and the variables of the
// scope shown.
func (a *app) debugVariables(c *ui.Context, p palette, session *dapSession) {
	ui.Column(c).FillWidth().FillHeight().Children(func() {
		if len(session.scopes) == 0 {
			ui.Text(c, "没有变量").FontSize(11).TextColor(p.muted).Padding(10, 8)
			return
		}
		ui.Row(c).FillWidth().Height(28).Padding(0, 6).Gap(2).AlignItems(ui.Center).Children(func() {
			for i, scope := range session.scopes {
				i, scope := i, scope
				if quiet(c, scope.Name, i == session.scopeShown, p) {
					session.scopeShown = i
					session.loadScope()
				}
			}
		})
		ui.Divider(c)
		ui.Scroll(c).FillWidth().Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(0, 4).Children(func() {
				for _, variable := range session.variables {
					ui.Row(c).FillWidth().Height(24).Padding(8, 8).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, variable.Name).FontSize(11.5).TextColor(p.text).
							Shrink(0).SingleLine().Ellipsis("…")
						ui.Text(c, variable.Value).FontSize(11).TextColor(p.muted).Grow(1).
							MinWidth(0).SingleLine().Ellipsis("…")
						if variable.Type != "" {
							ui.Text(c, variable.Type).FontSize(9.5).TextColor(p.muted).SingleLine()
						}
					})
				}
			})
		})
	})
}

// debugLogView is what the session said, the last lines of it.
func (a *app) debugLogView(c *ui.Context, p palette) {
	if len(a.debugLog) == 0 {
		return
	}
	lines := a.debugLog
	if len(lines) > 4 {
		lines = lines[len(lines)-4:]
	}
	ui.Column(c).FillWidth().Padding(6, 8).Gap(1).Children(func() {
		for _, line := range lines {
			ui.Text(c, line).FontSize(10).TextColor(p.muted).SingleLine().Ellipsis("…")
		}
	})
}

// debugStatus is what the status bar says of the session, or "".
func (a *app) debugStatus() string {
	session := a.debug
	if session == nil {
		return ""
	}
	if session.terminated {
		return "调试 · 已结束"
	}
	if session.stopped {
		return "调试 · 已暂停"
	}
	return "调试 · 运行中"
}

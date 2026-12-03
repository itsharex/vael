package main

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// The sessions an agent knows about, as ACP names them: the button in the
// bar lists them with session/list, and a click loads one with session/load
// if the agent supports it.
// https://agentclientprotocol.com/protocol/v1/session-list

// agentHistoryButton is the button of the sessions in the bar of the
// agent, with the list that opens under it.
func (a *app) agentHistoryButton(c *ui.Context, p palette) {
	wasOpen := a.agentHistoryOpen
	open := wasOpen
	b := ui.ButtonBase(c).Size(24, 24).Radius(4).Center().Label("会话历史")
	if open {
		b.Background(p.selected)
	} else if b.Hovered() {
		b.Background(p.edge)
	}
	b.Children(func() {
		ui.Icon(c, historyIcon).Size(13, 13).TextColor(p.muted)
	})
	if b.Clicked() {
		if open {
			a.agentHistoryOpen = false
			a.agentImportOpen = false
		} else {
			a.agentHistoryOpen = true
			a.agentImportOpen = false
			a.loadAgentSessions()
		}
	}
	ui.Popover(c, b, &open, func() { a.agentHistoryMenu(c, p) })
	if wasOpen && !open {
		a.agentHistoryOpen = false
	}
}

// agentHistoryMenu is the list of sessions the agent told us of.
func (a *app) agentHistoryMenu(c *ui.Context, p palette) {
	ui.Column(c).Width(340).Padding(6).Gap(2).Children(func() {
		if a.agentImportOpen {
			a.agentImportAgentSelector(c, p)
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			if a.agentImportOpen {
				ui.Text(c, "导入会话").FontSize(11.5).FontWeight(650).TextColor(p.text).Grow(1)
				if quiet(c, "返回", false, p) {
					a.agentImportOpen = false
				}
			} else {
				ui.Text(c, "会话历史").FontSize(11.5).FontWeight(650).TextColor(p.text).Grow(1)
				if len(a.agents.Items) > 0 && quiet(c, "导入会话", false, p) {
					a.agentImportOpen = true
					a.agentImportName = a.agentActiveName
					if a.agentImportName == "" {
						a.agentImportName = a.chosenAgentName()
					}
					if a.agentConn != nil && a.agentCanList && !a.agentSessionsLoaded {
						a.loadAgentSessions()
					}
				}
			}
			if quiet(c, "刷新", false, p) {
				a.loadAgentSessions()
			}
		})
		switch {
		case a.agentImportOpen && a.agentStarting:
			ui.Text(c, "正在启动 Agent 并读取会话…").FontSize(10).TextColor(p.muted).Padding(4, 4)
		case a.agentConn == nil:
			ui.Text(c, "先启动 Agent 再查看会话历史。").
				FontSize(10).TextColor(p.muted).Padding(4, 4)
		case !a.agentCanList:
			ui.Text(c, "这个 Agent 不支持列出会话（session/list）。").
				FontSize(10).TextColor(p.muted).Padding(4, 4)
		case a.agentHistoryLoading:
			ui.Text(c, "读取中…").FontSize(10).TextColor(p.muted).Padding(4, 4)
		case a.agentHistoryErr != "":
			ui.Text(c, a.agentHistoryErr).FontSize(10).TextColor(p.danger).Padding(4, 4)
		case a.agentImportOpen && len(a.agentAvailableSessions) == 0:
			ui.Text(c, "Agent 没有可导入的会话。").FontSize(10).TextColor(p.muted).Padding(4, 4)
		case a.agentImportOpen:
			ui.Scroll(c).FillWidth().MaxHeight(340).Children(func() {
				ui.Column(c).FillWidth().Gap(1).Children(func() {
					for _, session := range a.agentAvailableSessions {
						a.agentImportRow(c, p, session)
					}
				})
			})
		case len(a.agentSessions) == 0:
			ui.Text(c, "还没有由 Vael 管理的历史会话。").FontSize(10).TextColor(p.muted).Padding(4, 4)
		default:
			now := time.Now()
			var pinned []acpSessionInfo
			for _, session := range a.agentSessions {
				if a.chatMetaOf(session.SessionID, session.Agent).Pinned {
					pinned = append(pinned, session)
				}
			}
			ui.Scroll(c).FillWidth().MaxHeight(340).Children(func() {
				ui.Column(c).FillWidth().Gap(1).Children(func() {
					if len(pinned) > 0 {
						a.agentHistoryHeader(c, p, "置顶", len(pinned))
						for _, session := range pinned {
							a.agentHistoryRow(c, p, session)
						}
					}
					for _, period := range chatPeriods {
						var group []acpSessionInfo
						for _, session := range a.agentSessions {
							if a.chatMetaOf(session.SessionID, session.Agent).Pinned {
								continue
							}
							if chatPeriod(session.UpdatedAt, now) == period {
								group = append(group, session)
							}
						}
						if len(group) == 0 {
							continue
						}
						a.agentHistoryHeader(c, p, period, len(group))
						for _, session := range group {
							a.agentHistoryRow(c, p, session)
						}
					}
				})
			})
		}
		if !a.agentImportOpen && !a.agentCanLoad {
			ui.Text(c, "这个 Agent 不支持加载历史会话。").FontSize(9.5).
				TextColor(p.muted).Padding(4, 2)
		}
	})
}

func (a *app) agentImportAgentSelector(c *ui.Context, p palette) {
	name := a.agentImportName
	if name == "" {
		name = a.agentActiveName
	}
	if name == "" {
		name = a.chosenAgentName()
	}
	label := name
	if label == "" {
		label = "选择 Agent"
	}
	open := a.agentImportAgentMenu
	b := ui.ButtonBase(c).FillWidth().Height(28).Padding(0, 8).Gap(5).Radius(5).AlignItems(ui.Center).Label("Agent：" + label)
	if open {
		b.Background(p.selected)
	} else if b.Hovered() {
		b.Background(p.edge)
	}
	b.Children(func() {
		ui.Text(c, "Agent："+label).FontSize(10.5).TextColor(p.text).Grow(1).SingleLine().Ellipsis("…")
		ui.Icon(c, chevronDownIcon).Size(9, 9).TextColor(p.muted)
	})
	if b.Clicked() {
		open = !open
		a.agentImportAgentMenu = open
	}
	ui.Popover(c, b, &open, func() {
		ui.Column(c).Width(260).Padding(5).Gap(1).Children(func() {
			for _, item := range a.agents.Items {
				item := item
				row := ui.ButtonBase(c).FillWidth().Height(28).Padding(0, 7).Radius(4).AlignItems(ui.Center).Label(item.Name)
				if item.Name == name {
					row.Background(p.selected)
				} else if row.Hovered() {
					row.Background(p.edge)
				}
				row.Children(func() {
					ui.Text(c, item.Name).FontSize(10.5).TextColor(p.text).Grow(1)
					if item.Name == name {
						ui.Icon(c, checkIcon).Size(10, 10).TextColor(p.accent)
					}
				})
				if row.Clicked() {
					open = false
					a.agentImportAgentMenu = false
					a.selectImportAgent(item.Name)
				}
			}
		})
	})
	if !open {
		a.agentImportAgentMenu = false
	}
}

func (a *app) selectImportAgent(name string) {
	if name == "" {
		return
	}
	a.agentImportName = name
	if a.agentConn != nil && a.agentActiveName == name {
		a.loadAgentSessions()
		return
	}
	if a.agentConn != nil {
		a.stopAgent()
	}
	a.agentChosen = name
	a.agentAvailableSessions = nil
	a.agentSessionsLoaded = false
	a.agentHistoryErr = ""
	a.agentImportOpen = true
	a.startAgent()
}

func (a *app) agentImportRow(c *ui.Context, p palette, session acpSessionInfo) {
	meta := a.chatMetaOf(session.SessionID, session.Agent)
	ui.Row(c).FillWidth().Height(38).Padding(0, 8).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			title := strings.TrimSpace(session.Title)
			if title == "" {
				title = shortSessionID(session.SessionID)
			}
			ui.Text(c, title).FontSize(11).TextColor(p.text).SingleLine().Ellipsis("…")
			ui.Text(c, shortSessionID(session.SessionID)+" · "+sessionWhen(session.UpdatedAt)).
				FontSize(9).TextColor(p.muted).SingleLine().Ellipsis("…")
		})
		if meta.CreatedByVael {
			ui.Text(c, "已导入").FontSize(9.5).TextColor(p.muted)
		} else if quiet(c, "导入", false, p) {
			a.importAgentSession(session)
		}
	})
}

func (a *app) importAgentSession(session acpSessionInfo) {
	agent := session.Agent
	if agent == "" {
		agent = a.agentActiveName
	}
	meta := a.chatMetaOf(session.SessionID, agent)
	meta.Agent = agent
	meta.SessionID = session.SessionID
	meta.CreatedByVael = true
	if meta.Title == "" {
		meta.Title = strings.TrimSpace(session.Title)
	}
	meta.UpdatedAt = session.UpdatedAt
	a.setChatMeta(session.SessionID, meta, agent)
	a.agentSessions = a.managedChatSessions(a.agentAvailableSessions)
	a.agentImportOpen = false
}

// agentHistoryHeader is one group of the history list.
func (a *app) agentHistoryHeader(c *ui.Context, p palette, label string, count int) {
	ui.Row(c).FillWidth().Height(20).Padding(2, 6, 0, 6).
		AlignItems(ui.Center).Gap(4).Children(func() {
		ui.Text(c, label).FontSize(9.5).FontWeight(650).TextColor(p.muted).Grow(1)
		ui.Textf(c, "%d", count).FontSize(9).TextColor(p.muted).FontFeatures("tnum")
	})
}

// agentHistoryRow is one session of the history: its name, when it was
// written, whether it is open and pinned, and what a right click offers.
func (a *app) agentHistoryRow(c *ui.Context, p palette, session acpSessionInfo) {
	title := a.chatTitleOfSession(session)
	meta := a.chatMetaOf(session.SessionID, session.Agent)
	b := ui.ButtonBase(c).FillWidth().Height(38).Padding(0, 8).Gap(6).
		Radius(5).AlignItems(ui.Center).Label("打开 " + title)
	if b.Hovered() {
		b.Background(p.edge)
	}
	b.Children(func() {
		meta := a.chatMetaOf(session.SessionID, session.Agent)
		if agent := a.agentByName(meta.Agent); agent != nil {
			a.drawAgentIcon(c, *agent, 13, p.accent)
		} else {
			ui.Icon(c, a.agentTabLogo(&chatTab{agent: meta.Agent})).Size(13, 13).Shrink(0).TextColor(p.accent)
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, title).FontSize(11).TextColor(p.text).SingleLine().Ellipsis("…")
			ui.Text(c, shortSessionID(session.SessionID)+" · "+sessionWhen(session.UpdatedAt)).
				FontSize(9).TextColor(p.muted).SingleLine().Ellipsis("…")
		})
		if meta.Pinned {
			ui.Icon(c, pinIcon).Size(10, 10).TextColor(p.warn)
		}
		if session.SessionID == a.agentSession {
			ui.Icon(c, checkIcon).Size(11, 11).TextColor(p.accent)
		}
	})
	b.ContextMenu(func(m *ui.Menu) {
		if m.Item("打开对话").Chosen() {
			a.agentHistoryOpen = false
			a.openHistorySession(session)
		}
		label := "置顶对话"
		if meta.Pinned {
			label = "取消置顶"
		}
		if m.Item(label).Chosen() {
			a.toggleChatPin(session.SessionID, session.Agent)
		}
		if m.Item("重命名…").Chosen() {
			a.chatRename = &chatRenamePrompt{session: session.SessionID, agent: session.Agent, value: title}
		}
		if a.agentCanFork {
			if m.Item("分叉对话…").Chosen() {
				a.agentHistoryOpen = false
				a.forkAgentSession(session.SessionID)
			}
		}
	})
	if b.Clicked() {
		a.agentHistoryOpen = false
		a.openHistorySession(session)
	}
}

// loadAgentSessions asks the agent for the sessions of this project.
func (a *app) loadAgentSessions() {
	if !a.agentCanList || a.agentConn == nil {
		return
	}
	a.agentHistoryLoading = true
	a.agentHistoryErr = ""
	conn, run, cwd := a.agentConn, a.agentRun, a.root
	agent := a.agentActiveName
	if agent == "" {
		agent = a.chosenAgentName()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var sessions []acpSessionInfo
		cursor := ""
		var err error
		for page := 0; page < 1000; page++ {
			params := map[string]any{"cwd": cwd}
			if cursor != "" {
				params["cursor"] = cursor
			}
			var list acpSessionList
			if err = conn.call(ctx, "session/list", params, &list); err != nil {
				break
			}
			sessions = append(sessions, list.Sessions...)
			if list.Next == "" || list.Next == cursor {
				break
			}
			cursor = list.Next
		}
		a.update(func() {
			if run != a.agentRun {
				return
			}
			a.agentHistoryLoading = false
			if err != nil {
				a.agentHistoryErr = "读取失败：" + err.Error()
				a.agentSessionsLoaded = true
				return
			}
			a.agentSessionsLoaded = true
			for i := range sessions {
				sessions[i].Agent = agent
			}
			a.agentAvailableSessions = sessions
			imported := a.managedChatSessions(sessions)
			sort.SliceStable(imported, func(i, j int) bool {
				return imported[i].UpdatedAt > imported[j].UpdatedAt
			})
			a.agentSessions = imported
		})
	}()
}

// managedChatSessions combines Vael's persisted session index with fresh
// details from the currently connected ACP Agent.
func (a *app) managedChatSessions(sessions []acpSessionInfo) []acpSessionInfo {
	byKey := make(map[string]acpSessionInfo, len(sessions)+len(a.chats))
	for _, s := range sessions {
		if s.Agent == "" {
			s.Agent = a.agentActiveName
		}
		if a.chatMetaOf(s.SessionID, s.Agent).CreatedByVael {
			byKey[chatMetaKey(s.Agent, s.SessionID)] = s
		}
	}
	for key, meta := range a.chats {
		if !meta.CreatedByVael {
			continue
		}
		id := meta.SessionID
		agent := meta.Agent
		if i := strings.IndexByte(key, '\x1f'); i >= 0 {
			if agent == "" {
				agent = key[:i]
			}
			if id == "" {
				id = key[i+1:]
			}
		}
		if id == "" {
			id = key
		}
		if agent == "" {
			agent = a.chosenAgentName()
		}
		if agent == "" || id == "" {
			continue
		}
		k := chatMetaKey(agent, id)
		if _, ok := byKey[k]; !ok {
			byKey[k] = acpSessionInfo{SessionID: id, Agent: agent, Title: meta.Title, UpdatedAt: meta.UpdatedAt}
		}
	}
	result := make([]acpSessionInfo, 0, len(byKey))
	for _, s := range byKey {
		result = append(result, s)
	}
	return result
}

// loadAgentSession brings a previous session back: the agent replays its
// conversation over session/update while it answers.
func (a *app) loadAgentSession(session acpSessionInfo) {
	if !a.agentCanLoad || a.agentConn == nil {
		a.message = "这个 Agent 不支持加载历史会话。"
		return
	}
	conn, run, cwd := a.agentConn, a.agentRun, a.root
	a.ensureChats()
	tab := a.chatActive()
	a.chatSave()
	a.agentLoading = true
	a.agentLines = nil
	a.agentStatus = "加载会话中…"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		var loaded acpSession
		err := conn.call(ctx, "session/load", map[string]any{
			"sessionId":  session.SessionID,
			"cwd":        cwd,
			"mcpServers": []any{},
		}, &loaded)
		a.update(func() {
			if run != a.agentRun {
				return
			}
			a.chatWithTab(tab, func() {
				a.agentLoading = false
				if err != nil {
					a.agentStatus = "加载失败"
					a.agentLines = append(a.agentLines, agentLine{Kind: "error", Text: err.Error()})
					return
				}
				if loaded.SessionID != "" {
					a.agentSession = loaded.SessionID
				} else {
					a.agentSession = session.SessionID
				}
				a.agentConfig = loaded.ConfigOptions
				a.agentModes = loaded.Modes.AvailableModes
				a.agentModeID = loaded.Modes.CurrentModeID
				if loaded.AvailableCommands != nil {
					a.agentCommands = loaded.AvailableCommands
				}
				a.agentStatus = "已连接"
				a.agentSessionsLoaded = false
				a.agentLines = append(a.agentLines, agentLine{Kind: "note", Text: "已加载会话：" + session.Title})
				a.followAgent()
			})
		})
	}()
}

// shortSessionID is a session's ID in a row, without making it the whole
// row: sessions are long tokens.
func shortSessionID(id string) string {
	if len(id) <= 12 {
		return id
	}
	return id[:8] + "…" + id[len(id)-4:]
}

// sessionWhen is when a session was last written, in short words.
func sessionWhen(updated string) string {
	if updated == "" {
		return ""
	}
	if at, err := time.Parse(time.RFC3339, updated); err == nil {
		since := time.Since(at)
		switch {
		case since < time.Minute:
			return "刚刚"
		case since < time.Hour:
			return itoa(int(since.Minutes())) + " 分钟前"
		case since < 24*time.Hour:
			return itoa(int(since.Hours())) + " 小时前"
		case since < 7*24*time.Hour:
			return itoa(int(since.Hours()/24)) + " 天前"
		}
		return at.Format("2006-01-02")
	}
	if len(updated) > 16 {
		return strings.ReplaceAll(updated[:16], "T", " ")
	}
	return updated
}

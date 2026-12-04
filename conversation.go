package main

import (
	"strings"
	"time"

	"vael/internal/workspace"
)

// The agent panel keeps its conversations as tabs of its own. Past
// sessions come from the agent's session/list and open in a tab when
// chosen; the history list groups them by how long ago they were written.

// chatPeriods are the groups of the history list, newest first.
var chatPeriods = []string{"今天", "昨天", "最近 7 天", "最近 30 天", "更早"}

// chatPeriod is the group a time belongs to.
func chatPeriod(when string, now time.Time) string {
	at, err := time.Parse(time.RFC3339, when)
	if err != nil {
		return "更早"
	}
	at, now = at.In(now.Location()), now.In(now.Location())
	day := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	}
	switch days := int(day(now).Sub(day(at)).Hours() / 24); {
	case days <= 0:
		return "今天"
	case days == 1:
		return "昨天"
	case days < 7:
		return "最近 7 天"
	case days < 30:
		return "最近 30 天"
	}
	return "更早"
}

// chatMetaOf is what the editor remembers of a session; a session it has
// not seen again gives the zero value.
func chatMetaKey(agent, session string) string { return agent + "\x1f" + session }

func (a *app) chatMetaOf(session string, agent ...string) workspace.Chat {
	if session == "" {
		return workspace.Chat{}
	}
	name := a.chosenAgentName()
	if len(agent) > 0 && agent[0] != "" {
		name = agent[0]
	}
	if meta, ok := a.chats[chatMetaKey(name, session)]; ok {
		return meta
	}
	// Read metadata saved before conversations were keyed by Agent and
	// session ID. The next edit saves it under the namespaced key.
	if meta, ok := a.chats[session]; ok && (meta.Agent == "" || meta.Agent == name) {
		return meta
	}
	return workspace.Chat{}
}

// setChatMeta remembers a name or a pin of a session, and writes them
// down.
func (a *app) setChatMeta(session string, meta workspace.Chat, agent ...string) {
	if session == "" {
		return
	}
	name := meta.Agent
	if len(agent) > 0 && agent[0] != "" {
		name = agent[0]
	}
	if name == "" {
		name = a.chosenAgentName()
	}
	meta.Agent, meta.SessionID = name, session
	key := chatMetaKey(name, session)
	if a.chats == nil {
		a.chats = workspace.Chats{}
	}
	if meta.Title == "" && !meta.Pinned && !meta.CreatedByVael {
		delete(a.chats, key)
		if legacy, ok := a.chats[session]; ok && (legacy.Agent == "" || legacy.Agent == name) {
			delete(a.chats, session)
		}
	} else {
		a.chats[key] = meta
		if legacy, ok := a.chats[session]; ok && (legacy.Agent == "" || legacy.Agent == name) {
			delete(a.chats, session)
		}
	}
	if a.chatsPath != "" {
		a.report(workspace.SaveChats(a.chatsPath, a.chats))
	}
}

// markChatCreated records that Vael created this ACP session, and which
// configured Agent owns it. This lets history exclude sessions created by
// other clients and show the right Agent icon.
func (a *app) markChatCreated(session, agent string) {
	if session == "" {
		return
	}
	meta := a.chatMetaOf(session, agent)
	meta.CreatedByVael = true
	meta.Agent = agent
	a.setChatMeta(session, meta, agent)
}

// chatTitleOfSession is the name the history shows: the user's, the
// agent's, or the short ID.
func (a *app) chatTitleOfSession(session acpSessionInfo) string {
	if title := strings.TrimSpace(a.chatMetaOf(session.SessionID, session.Agent).Title); title != "" {
		return title
	}
	if title := strings.TrimSpace(session.Title); title != "" {
		return title
	}
	return shortSessionID(session.SessionID)
}

// toggleChatPin pins a conversation above the others in the history, or
// takes the pin back.
func (a *app) toggleChatPin(session string, agent ...string) {
	meta := a.chatMetaOf(session, agent...)
	meta.Pinned = !meta.Pinned
	a.setChatMeta(session, meta, agent...)
	a.sortChatTabs()
}

// sortChatTabs puts the pinned conversations first, as the history does,
// and keeps the chosen tab chosen.
func (a *app) sortChatTabs() {
	active := a.chatActive()
	var pinned, rest []*chatTab
	for _, tab := range a.chatTabs {
		if a.chatMetaOf(tab.state.session, tab.agent).Pinned {
			pinned = append(pinned, tab)
		} else {
			rest = append(rest, tab)
		}
	}
	a.chatTabs = append(pinned, rest...)
	if i := a.chatIndexOf(active); i >= 0 {
		a.chatSel = i
	}
}

// openHistorySession opens a past session in a new tab of the agent
// panel, then loads it: the agent replays it over session/update.
func (a *app) openHistorySession(session acpSessionInfo) {
	a.ensureChats()
	if a.agentConn != nil && a.agentActiveName == session.Agent && !a.agentCanLoad {
		a.message = "这个 Agent 不支持加载历史会话。"
		return
	}
	for _, tab := range a.chatTabs {
		if tab.state.session == session.SessionID {
			a.chatSelect(a.chatIndexOf(tab))
			return
		}
	}
	a.chatSave()
	title := session.Title
	titled := strings.TrimSpace(title) != ""
	meta := a.chatMetaOf(session.SessionID, session.Agent)
	if meta.Title != "" {
		title, titled = meta.Title, true
	}
	if title == "" {
		title = shortSessionID(session.SessionID)
	}
	state := blankChatState()
	state.session, state.status = session.SessionID, "加载中…"
	updated := session.UpdatedAt
	if updated == "" {
		updated = time.Now().Format(time.RFC3339)
	}
	agent := session.Agent
	if agent == "" {
		agent = a.chosenAgentName()
	}
	tab := &chatTab{id: a.nextChatID(), title: title, agent: agent, titled: titled, renamed: meta.Title != "",
		updated: updated, state: state, worktreePath: meta.WorktreePath, worktreeBranch: meta.WorktreeBranch,
		worktreeRoot: meta.WorktreeRoot, isolated: meta.WorktreePath != ""}
	a.chatTabs = append(a.chatTabs, tab)
	a.sortChatTabs()
	a.chatActivate(a.chatIndexOf(tab))
	a.rightPanel, a.rightSection = true, "agent"
	if a.agentConn == nil || a.agentActiveName != agent {
		a.agentPendingHistory = &session
		a.agentChosen = agent
		if a.agentConn != nil {
			a.stopAgent()
		}
		a.startAgent()
		return
	}
	a.loadAgentSession(session)
}

// vaelChatSessions keeps only sessions whose creation Vael recorded.
func (a *app) vaelChatSessions(sessions []acpSessionInfo) []acpSessionInfo {
	filtered := make([]acpSessionInfo, 0, len(sessions))
	for _, session := range sessions {
		if session.Agent == "" {
			session.Agent = a.agentActiveName
			if session.Agent == "" {
				session.Agent = a.chosenAgentName()
			}
		}
		if a.chatMetaOf(session.SessionID, session.Agent).CreatedByVael {
			filtered = append(filtered, session)
		}
	}
	return filtered
}

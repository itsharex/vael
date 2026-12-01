package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"vael/internal/proc"
)

// The Agent Client Protocol, as Zed's ACP tells it: the editor starts an
// agent, and the two speak JSON-RPC, one message a line, over the
// agent's standard input and output.

const acpProtocolVersion = 1

// acpMessage is one message of the protocol: a request, the answer to
// one, or a notification.
type acpMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      *int            `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *acpError       `json:"error,omitempty"`
}

// acpError is what an agent answers a request it could not do with.
type acpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// acpInitialize is what an agent says of itself.
type acpInitialize struct {
	ProtocolVersion   int `json:"protocolVersion"`
	AgentCapabilities struct {
		LoadSession bool `json:"loadSession"`
		// Session is the fork capability of the agent: `session: {fork: {}}`
		// in the session/fork RFD.
		Session json.RawMessage `json:"session"`
		// SessionCapabilities.list is an empty object when the agent
		// supports listing its sessions.
		SessionCapabilities struct {
			List json.RawMessage `json:"list"`
			Fork json.RawMessage `json:"fork"`
		} `json:"sessionCapabilities"`
	} `json:"agentCapabilities"`
	AgentInfo struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"agentInfo"`
	AuthMethods []struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
	} `json:"authMethods"`
}

// acpSession is the answer to a new session.
type acpSession struct {
	SessionID string `json:"sessionId"`
	// ConfigOptions are the selectors the agent offers for the session:
	// its model, its mode, how much it thinks, and more.
	ConfigOptions []acpConfigOption `json:"configOptions"`
	// AvailableCommands are the slash commands of the session, when an
	// agent sends them with the session rather than in an update.
	AvailableCommands []acpAvailableCommand `json:"availableCommands"`
	// Modes are the ways the agent can be told to work, before session
	// config options replaced them.
	Modes struct {
		CurrentModeID  string    `json:"currentModeId"`
		AvailableModes []acpMode `json:"availableModes"`
	} `json:"modes"`
}

// acpMode is a way an agent of the older protocol can be told to work.
type acpMode struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// acpConfigOption is a selector an agent offers for a session, as its
// model or its mode: a choice among values, or a switch.
// https://agentclientprotocol.com/protocol/v1/session-config-options
type acpConfigOption struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Description  string            `json:"description"`
	Category     string            `json:"category"` // model, mode, model_config, thought_level
	Type         string            `json:"type"`     // select, or boolean
	CurrentValue json.RawMessage   `json:"currentValue"`
	Options      []acpConfigChoice `json:"options"`
}

// acpConfigChoice is one value of a selector.
type acpConfigChoice struct {
	Value       string `json:"value"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// acpAvailableCommand is a slash command an agent offers during a session.
// https://agentclientprotocol.com/protocol/v1/slash-commands
type acpAvailableCommand struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Input       struct {
		Hint string `json:"hint"`
		Kind string `json:"kind"`
	} `json:"input"`
}

// Value reads a selector's current value as words, and Bool as a switch.
func (o acpConfigOption) Value() string {
	var words string
	if json.Unmarshal(o.CurrentValue, &words) == nil {
		return words
	}
	return ""
}

// Bool reads a selector's current value as a switch.
func (o acpConfigOption) Bool() bool {
	var on bool
	_ = json.Unmarshal(o.CurrentValue, &on)
	return on
}

// IsBoolean tells whether a selector is a switch rather than a choice.
func (o acpConfigOption) IsBoolean() bool {
	return o.Type == "boolean"
}

// IsModel tells whether an option chooses the model, as the protocol's
// category says, or as agents that only name it do.
func (o acpConfigOption) IsModel() bool {
	return o.Category == "model" || (o.Category == "" && o.ID == "model")
}

// CurrentName is the name of the value a selector is on.
func (o acpConfigOption) CurrentName() string {
	if o.IsBoolean() {
		if o.Bool() {
			return "开"
		}
		return "关"
	}
	value := o.Value()
	for _, choice := range o.Options {
		if choice.Value == value {
			if choice.Name != "" {
				return choice.Name
			}
			return choice.Value
		}
	}
	if value == "" {
		return "—"
	}
	return value
}

// setConfigResult is what the agent answers when an option changes: the
// complete list, as options depend on each other.
type setConfigResult struct {
	ConfigOptions []acpConfigOption `json:"configOptions"`
}

// acpSessionInfo is one entry of what an agent says its sessions are.
type acpSessionInfo struct {
	SessionID string `json:"sessionId"`
	CWD       string `json:"cwd"`
	Title     string `json:"title"`
	UpdatedAt string `json:"updatedAt"`
	Agent     string `json:"-"`
}

// acpSessionList is the answer to session/list.
type acpSessionList struct {
	Sessions []acpSessionInfo `json:"sessions"`
	Next     string           `json:"nextCursor"`
}

// canListSessions tells whether the agent said it supports session/list:
// an empty object for "list" means it does.
func (i acpInitialize) canListSessions() bool {
	raw := strings.TrimSpace(string(i.AgentCapabilities.SessionCapabilities.List))
	return raw != "" && raw != "null"
}

// canForkSessions tells whether the agent said it can fork a session. The
// RFD puts the capability at `session.fork`; an agent that puts it with
// its other session capabilities works too.
// https://agentclientprotocol.com/rfds/session-fork
func (i acpInitialize) canForkSessions() bool {
	hasFork := func(raw json.RawMessage) bool {
		value := strings.TrimSpace(string(raw))
		if value == "" || value == "null" || value == "{}" {
			return false
		}
		var body struct {
			Fork json.RawMessage `json:"fork"`
		}
		if json.Unmarshal([]byte(value), &body) != nil {
			return false
		}
		flag := strings.TrimSpace(string(body.Fork))
		return flag != "" && flag != "null"
	}
	if hasFork(i.AgentCapabilities.Session) {
		return true
	}
	flag := strings.TrimSpace(string(i.AgentCapabilities.SessionCapabilities.Fork))
	return flag != "" && flag != "null"
}

// acpPromptResult is how a turn of the conversation ended.
type acpPromptResult struct {
	StopReason string `json:"stopReason"`
}

// acpContent is a block of what an agent says: its words, and the other
// kinds a session sends, which the panel names.
type acpContent struct {
	Type     string `json:"type"`
	Text     string `json:"text"`
	Name     string `json:"name"`
	URI      string `json:"uri"`
	MimeType string `json:"mimeType"`
}

// Reads says what a block of content reads as: its words, or what kind
// of thing it is.
func (c acpContent) Reads() string {
	switch c.Type {
	case "text":
		return c.Text
	case "image":
		return "[图片]"
	case "audio":
		return "[音频]"
	case "resource_link":
		if c.Name != "" {
			return "[" + c.Name + "]"
		}
		return "[" + c.URI + "]"
	case "resource":
		return "[资源 " + c.URI + "]"
	}
	if c.Text != "" {
		return c.Text
	}
	return ""
}

// acpToolContent is a part of what a tool of the agent gives: its words,
// a diff of a file, or a terminal.
type acpToolContent struct {
	Type     string      `json:"type"`
	Content  *acpContent `json:"content"`
	Path     string      `json:"path"`
	OldText  *string     `json:"oldText"`
	NewText  *string     `json:"newText"`
	Terminal string      `json:"terminalId"`
}

// acpPlanEntry is one line of the plan an agent keeps for its work.
type acpPlanEntry struct {
	Content  string `json:"content"`
	Priority string `json:"priority"`
	Status   string `json:"status"`
}

// acpLocation is a place of the project a tool works in.
type acpLocation struct {
	Path string `json:"path"`
	Line *int   `json:"line"`
}

// acpUpdate is a notification of what the agent does in a session.
type acpUpdate struct {
	SessionID string `json:"sessionId"`
	Update    struct {
		SessionUpdate string `json:"sessionUpdate"`
		// Content is a block for what the agent says, and parts of a
		// tool for what it does: what it is, the panel reads anew.
		Content json.RawMessage `json:"content"`
		// Entries are the plan's lines, when the update is a plan.
		Entries []acpPlanEntry `json:"entries"`
		// The tool a tool call is about.
		ToolCallID string `json:"toolCallId"`
		// Title names a tool call, or the session when the agent gives it
		// a new name as the conversation moves on.
		Title     string        `json:"title"`
		Kind      string        `json:"kind"`
		Status    string        `json:"status"`
		Locations []acpLocation `json:"locations"`
		RawInput  any           `json:"rawInput"`
		// The mode the agent works in, when the update says it.
		CurrentModeID string `json:"currentModeId"`
		// ConfigOptions are the session's selectors, as the agent changes
		// them itself.
		ConfigOptions []acpConfigOption `json:"configOptions"`
		// AvailableCommands are the slash commands the session offers.
		AvailableCommands []acpAvailableCommand `json:"availableCommands"`
		// UpdatedAt is when the session changed its name or metadata.
		UpdatedAt string `json:"updatedAt"`
		// Description is what a notice or a subagent says of itself.
		Description string `json:"description"`
		// Severity is how a notice wants to be shown.
		Severity string `json:"severity"`
		// CompactionID names a context compaction, and Summary is what
		// it kept of the conversation.
		CompactionID string       `json:"compactionId"`
		Summary      []acpContent `json:"summary"`
		// Plan is the plan the agent keeps, and PlanID the one a removal
		// talks about.
		Plan   *acpPlan `json:"plan"`
		PlanID string   `json:"planId"`
		// SessionID is the child session of a subagent update, and State
		// what that child is doing.
		SessionID string `json:"sessionId"`
		State     string `json:"state"`
		// MessageID, SenderSessionID and RecipientSessionID are about a
		// message between two sessions.
		MessageID          string `json:"messageId"`
		SenderSessionID    string `json:"senderSessionId"`
		RecipientSessionID string `json:"recipientSessionId"`
		// Used and Size are the context window the session has filled and
		// the one it has, in tokens; Cost is what it has spent so far.
		// https://agentclientprotocol.com/protocol/v1/prompt-turn#session-usage-updates
		Used int64    `json:"used"`
		Size int64    `json:"size"`
		Cost *acpCost `json:"cost"`
	} `json:"update"`
}

// acpCost is the cumulative cost of a session.
type acpCost struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

// acpPlan is the plan an agent keeps for its work, either as entries or
// as Markdown.
type acpPlan struct {
	Type     string         `json:"type"`
	Entries  []acpPlanEntry `json:"entries"`
	Markdown string         `json:"markdown"`
}

// Words reads the block of a message update.
func (u acpUpdate) Words() string {
	var block acpContent
	if len(u.Update.Content) == 0 {
		return ""
	}
	if err := json.Unmarshal(u.Update.Content, &block); err != nil {
		return ""
	}
	return block.Reads()
}

// ToolParts reads what a tool call gives.
func (u acpUpdate) ToolParts() []acpToolContent {
	var parts []acpToolContent
	if len(u.Update.Content) == 0 {
		return nil
	}
	if err := json.Unmarshal(u.Update.Content, &parts); err != nil {
		return nil
	}
	return parts
}

// acpPermission is what an agent asks before it does something of its
// own, as running a command.
type acpPermission struct {
	SessionID string `json:"sessionId"`
	ToolCall  struct {
		ToolCallID string          `json:"toolCallId"`
		Title      string          `json:"title"`
		Kind       string          `json:"kind"`
		RawInput   json.RawMessage `json:"rawInput"`
	} `json:"toolCall"`
	Options []acpPermissionOption `json:"options"`
}

// acpPermissionOption is a choice an agent offers for one of its
// requests: to allow the tool once or always, or to reject it.
type acpPermissionOption struct {
	OptionID string `json:"optionId"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
}

// acpConn is a running agent, and the messages the editor and it go on
// with.
type acpConn struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser

	mu     sync.Mutex
	nextID int
	wait   map[int]chan acpMessage
	closed bool

	// stderr keeps the last words of the agent's errors, for when it
	// will not start.
	stderrMu sync.Mutex
	stderr   []string

	// handler gets what the agent says on its own, and what it asks.
	handler func(acpMessage)
}

// agentEnv is the environment an agent starts with: the editor's, and
// what the registry asks of it, the registry's last.
func agentEnv(base []string, env map[string]string) []string {
	values := make(map[string]string, len(base)+len(env))
	for _, entry := range base {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			values[key] = value
		}
	}
	for key := range env {
		values[key] = env[key]
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		out = append(out, key+"="+values[key])
	}
	return out
}

// agentStartEnv adds the user's interactive shell paths. Desktop apps on
// macOS and Linux often start with a smaller PATH than the user's terminal,
// which leaves package managers such as npx and uvx unavailable.
func agentStartEnv(env map[string]string) []string {
	base := os.Environ()
	if path := agentLoginPath(); path != "" {
		merged := make(map[string]string, len(env)+1)
		for key, value := range env {
			merged[key] = value
		}
		if _, set := merged["PATH"]; !set {
			merged["PATH"] = path
		}
		env = merged
	}
	return agentEnv(base, env)
}

func agentLoginPath() string {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return ""
	}
	shell := "/bin/bash"
	if runtime.GOOS == "darwin" {
		shell = "/bin/zsh"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, shell, "-ilc", `printf '%s\0' "$PATH"`)
	output, err := command.Output()
	if err != nil {
		return ""
	}
	parts := strings.Split(string(output), "\x00")
	for i := len(parts) - 1; i >= 0; i-- {
		path := strings.TrimSpace(parts[i])
		if path != "" && strings.Contains(path, "/") {
			return path
		}
	}
	return ""
}

// startACP runs an agent, and starts reading what it says.
func startACP(ctx context.Context, command string, env map[string]string, handler func(acpMessage)) (*acpConn, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/c", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	// The environment is the editor's, what the registry asks of it, and
	// the package-manager paths from the user's interactive shell.
	cmd.Env = agentStartEnv(env)
	return startACPProcess(ctx, cmd, handler)
}

func startACPProcess(ctx context.Context, cmd *exec.Cmd, handler func(acpMessage)) (*acpConn, error) {
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	// The agent and what it starts go away with the editor.
	proc.SetGroup(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	conn := &acpConn{cmd: cmd, stdin: stdin, wait: map[int]chan acpMessage{}, handler: handler}
	go conn.read(stdout)
	go conn.readErrors(stderr)
	go func() { _ = cmd.Wait() }()
	return conn, nil
}

// read reads the messages of the agent, one a line.
func (c *acpConn) read(r io.Reader) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for scanner.Scan() {
		var message acpMessage
		if err := json.Unmarshal(scanner.Bytes(), &message); err != nil {
			continue
		}
		c.dispatch(message)
	}
	c.close()
}

// readErrors keeps what the agent wrote to its errors, which says why it
// died when it does.
func (c *acpConn) readErrors(r io.Reader) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 16*1024), 256*1024)
	for scanner.Scan() {
		c.stderrMu.Lock()
		c.stderr = append(c.stderr, scanner.Text())
		if len(c.stderr) > 20 {
			c.stderr = c.stderr[1:]
		}
		c.stderrMu.Unlock()
	}
}

// Errors is what the agent said on its errors, as one line.
func (c *acpConn) Errors() string {
	c.stderrMu.Lock()
	defer c.stderrMu.Unlock()
	return strings.Join(c.stderr, "\n")
}

// dispatch gives an answer to the call that waits for it, and everything
// else to the handler.
func (c *acpConn) dispatch(message acpMessage) {
	if message.ID != nil && message.Method == "" {
		c.mu.Lock()
		wait, ok := c.wait[*message.ID]
		delete(c.wait, *message.ID)
		c.mu.Unlock()
		if ok {
			wait <- message
		}
		return
	}
	if c.handler != nil {
		c.handler(message)
	}
}

// call sends a request, and waits for its answer.
func (c *acpConn) call(ctx context.Context, method string, params any, result any) error {
	_, wait, err := c.send(method, params)
	if err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case message := <-wait:
		if message.Error != nil {
			return fmt.Errorf("%s", message.Error.Message)
		}
		if result != nil && len(message.Result) > 0 {
			return json.Unmarshal(message.Result, result)
		}
		return nil
	}
}

// send writes a request, and returns what its answer will come through.
func (c *acpConn) send(method string, params any) (int, chan acpMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return 0, nil, fmt.Errorf("Agent 已断开")
	}
	c.nextID++
	id := c.nextID
	wait := make(chan acpMessage, 1)
	c.wait[id] = wait
	message := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
	if params != nil {
		message["params"] = params
	}
	data, err := json.Marshal(message)
	if err != nil {
		return 0, nil, err
	}
	if _, err := c.stdin.Write(append(data, '\n')); err != nil {
		return 0, nil, err
	}
	return id, wait, nil
}

// reply answers a request of the agent.
func (c *acpConn) reply(id int, result any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	message := map[string]any{"jsonrpc": "2.0", "id": id, "result": result}
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	_, err = c.stdin.Write(append(data, '\n'))
	return err
}

// replyError answers a request of the agent that the editor cannot do.
func (c *acpConn) replyError(id int, code int, message string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	data, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": id,
		"error": map[string]any{"code": code, "message": message},
	})
	if err != nil {
		return err
	}
	_, err = c.stdin.Write(append(data, '\n'))
	return err
}

// notify sends a notification, which no answer comes for.
func (c *acpConn) notify(method string, params any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	message := map[string]any{"jsonrpc": "2.0", "method": method}
	if params != nil {
		message["params"] = params
	}
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	_, err = c.stdin.Write(append(data, '\n'))
	return err
}

// close ends the agent.
func (c *acpConn) close() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	for id, wait := range c.wait {
		delete(c.wait, id)
		close(wait)
	}
	stdin := c.stdin
	c.mu.Unlock()
	if stdin != nil {
		_ = stdin.Close()
	}
	if c.cmd != nil {
		proc.KillGroup(c.cmd)
	}
}

// Closed tells whether the agent went away.
func (c *acpConn) Closed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

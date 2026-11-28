package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"vael/internal/core"
)

// A debug session: the adapter of a project, which speaks DAP, and what the editor
// asks of it. The adapter runs where the files are, as a language server does, so
// the program of a remote project is debugged by an adapter on its machine.
//
// The session's goroutine reads what the adapter says, and gives each message to the
// editor's goroutine, which alone touches the session's state. The requests the
// editor sends are numbered, and the answers to them come to the editor's goroutine
// too, by their number.

// dapIncoming is a message the adapter said.
type dapIncoming struct {
	Seq       int             `json:"seq"`
	Type      string          `json:"type"`
	Command   string          `json:"command"`
	Event     string          `json:"event"`
	RequestID int             `json:"request_seq"`
	Success   bool            `json:"success"`
	Message   string          `json:"message"`
	Body      json.RawMessage `json:"body"`
}

// dapThread is a goroutine, a thread or a process the adapter runs the program in.
type dapThread struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// dapFrame is a place of the program where a thread stopped.
type dapFrame struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Path   string `json:"-"`
	Line   int    `json:"line"`
	Source struct {
		Name string `json:"name"`
		Path string `json:"path"`
	} `json:"source"`
}

// where is the file and line of a frame, from 0.
func (f dapFrame) where() (string, int) {
	return f.Source.Path, f.Line - 1
}

// dapScope is a scope of a frame: its locals, its arguments, or the package.
type dapScope struct {
	Name      string `json:"name"`
	Reference int    `json:"variablesReference"`
}

// dapVariable is a variable of a scope, as the adapter names it.
type dapVariable struct {
	Name      string `json:"name"`
	Value     string `json:"value"`
	Type      string `json:"type"`
	Reference int    `json:"variablesReference"`
}

// dapSession is a debug session in flight.
type dapSession struct {
	app     *app
	backend *core.Client
	adapter *core.DAP
	process *core.DAP
	config  dapConfig
	name    string

	seq     int
	waiting map[int]func(dapIncoming, error)

	// The frames the adapter said, cut from what the core gave.
	buffer []byte

	// What the program does.
	threads     []dapThread
	frames      []dapFrame
	stopped     bool
	reason      string
	threadID    int
	frameAt     int
	variables   []dapVariable
	scopes      []dapScope
	scopeShown  int
	terminated  bool
	initialized bool
	configDone  bool

	// The requests the adapter makes of the editor, which Vael does not do.
	started time.Time
}

// dapStart runs the adapter of a configuration, and its session, in the project.
func (a *app) dapStart(config dapConfig) {
	if !a.requireProject() {
		return
	}
	if a.debug != nil {
		a.message = "已有调试会话在运行"
		return
	}
	adapter, ok := a.dapAdapterOf(config.Type)
	if !ok {
		a.message = "不认识的调试类型：" + config.Type
		return
	}
	port := dapFreePort()
	if port == 0 {
		a.message = "找不到可用的端口"
		return
	}
	root, generation := a.root, a.generation
	backend := a.backend
	ctx := a.projectCtx
	args := make([]string, 0, len(adapter.Args))
	for _, arg := range adapter.Args {
		args = append(args, strings.ReplaceAll(arg, "%d", strconv.Itoa(port)))
	}
	a.showBottom = true
	a.bottomTab = "debug"
	session := &dapSession{app: a, backend: backend, config: config, name: config.Name, waiting: map[int]func(dapIncoming, error){}, started: time.Now()}
	command := a.dapAdapterCommand(adapter)
	a.debug = session
	a.debugLog = nil
	a.debugSay("启动 " + adapter.Name + " · 端口 " + strconv.Itoa(port))
	go func() {
		process, err := backend.DAP(ctx, root, command, args)
		if err != nil {
			a.update(func() {
				if generation != a.generation {
					if process != nil {
						_ = process.Close()
					}
					if a.debug == session {
						a.debug = nil
					}
					return
				}
				a.debugFail(session, err, adapter)
			})
			return
		}
		stream, err := backend.DialDAP(ctx, port, 15*time.Second)
		a.update(func() {
			if generation != a.generation {
				if stream != nil {
					_ = stream.Close()
				}
				_ = process.Close()
				if a.debug == session {
					a.debug = nil
				}
				return
			}
			if err != nil {
				_ = process.Close()
				a.debugFail(session, err, adapter)
				return
			}
			session.process, session.adapter = process, stream
			session.read()
			session.initialize()
		})
	}()
}

// debugFail says why a session did not start, and how to install its adapter.
func (a *app) debugFail(session *dapSession, err error, adapter dapAdapter) {
	if a.debug == session {
		a.debug = nil
	}
	text := err.Error()
	if strings.Contains(text, "executable file not found") || strings.Contains(text, "not found") || strings.Contains(text, "no such file") {
		how := adapter.Command
		if adapter.Install != nil && adapter.Install.Label != "" {
			how = adapter.Install.Label
		}
		a.message = "找不到 " + adapter.Name + "，请先安装：" + how
		a.messageKind = "error"
		a.debugSay("找不到 " + adapter.Name + "，请先安装：" + how)
		a.debugInstallOpen = true
		a.showBottom, a.bottomTab = true, "debug"
		return
	}
	a.message = "调试启动失败：" + firstLine(text, 200)
	a.messageKind = "error"
	a.debugSay("启动失败：" + firstLine(text, 300))
}

// debugSay writes a line of the session to its panel.
func (a *app) debugSay(text string) {
	a.debugLog = append(a.debugLog, text)
	if len(a.debugLog) > 400 {
		a.debugLog = a.debugLog[len(a.debugLog)-400:]
	}
}

// read starts reading what the adapter says.
func (s *dapSession) read() {
	stream := s.adapter
	go func() {
		for chunk := range stream.Messages() {
			switch chunk.Method {
			case "dap/output":
				var payload struct {
					Data string `json:"data"`
				}
				if json.Unmarshal(chunk.Params, &payload) != nil {
					continue
				}
				s.app.update(func() {
					if s.app.debug != s {
						return
					}
					s.feed(payload.Data)
				})
			case "dap/exit":
				s.app.update(func() {
					if s.app.debug != s {
						return
					}
					s.ended()
				})
			}
		}
		s.app.update(func() {
			if s.app.debug == s {
				s.ended()
			}
		})
	}()
}

// feed cuts what the adapter wrote into the frames of DAP.
func (s *dapSession) feed(data string) {
	s.buffer = append(s.buffer, data...)
	for {
		length, rest, whole := dapHead(s.buffer)
		if !whole {
			return
		}
		if len(rest) < length {
			return
		}
		body := append([]byte(nil), rest[:length]...)
		s.buffer = rest[length:]
		s.dispatch(body)
	}
}

// dispatch gives a message of the adapter what it asks for.
func (s *dapSession) dispatch(body []byte) {
	message := dapIncoming{}
	if json.Unmarshal(body, &message) != nil {
		return
	}
	switch message.Type {
	case "response":
		waiting := s.waiting[message.RequestID]
		delete(s.waiting, message.RequestID)
		if waiting != nil {
			var err error
			if !message.Success {
				err = fmt.Errorf("%s", message.Message)
			}
			waiting(message, err)
		}
	case "event":
		s.event(message)
	case "request":
		// A request of the adapter, which Vael answers with no.
		s.seq++
		s.sendRaw(map[string]any{"seq": s.seq, "type": "response", "request_seq": message.Seq, "success": false, "command": message.Command, "message": "Vael 不支持 " + message.Command})
	}
}

// send writes a request to the adapter, and gives its answer to done, on the
// editor's goroutine.
func (s *dapSession) send(method string, args map[string]any, done func(dapIncoming, error)) {
	s.seq++
	seq := s.seq
	if done != nil {
		s.waiting[seq] = done
	}
	message := map[string]any{"seq": seq, "type": "request", "command": method}
	if args != nil {
		message["arguments"] = args
	}
	s.sendRaw(message)
}

// sendRaw writes a message of DAP to the adapter.
func (s *dapSession) sendRaw(message map[string]any) {
	stream := s.adapter
	if stream == nil {
		return
	}
	data, err := json.Marshal(message)
	if err != nil {
		return
	}
	frame := frameDAP(data)
	go func() { _ = stream.Write(context.Background(), string(frame)) }()
}

// initialize handshakes with the adapter, as DAP asks, and starts the program.
func (s *dapSession) initialize() {
	s.app.debugSay("已连接，握手")
	s.send("initialize", map[string]any{
		"clientID": "vael", "clientName": "Vael", "adapterID": s.config.Type,
		"pathFormat": "path", "linesStartAt1": true, "columnsStartAt1": true,
		"supportsRunInTerminalRequest": false, "supportsStartDebuggingRequest": false,
		"supportsVariableType": true, "supportsVariablePaging": false,
	}, func(_ dapIncoming, err error) {
		if err != nil {
			s.app.debugSay("握手被拒绝：" + err.Error())
			s.stop()
			return
		}
		body := s.app.dapExpandBody(s.config.Body)
		if _, ok := body["program"]; !ok && s.config.Program != "" {
			body["program"] = s.config.Program
		}
		s.send(s.config.Request, body, func(_ dapIncoming, err error) {
			if err != nil {
				s.app.debugSay(err.Error())
				s.stop()
			}
		})
	})
}

// event handles what the adapter says of itself.
func (s *dapSession) event(message dapIncoming) {
	var body struct {
		Reason      string `json:"reason"`
		ThreadID    int    `json:"threadId"`
		Description string `json:"description"`
		Text        string `json:"text"`
		Source      *struct {
			Path string `json:"path"`
		} `json:"source"`
		Line   int    `json:"line"`
		Output string `json:"output"`
	}
	_ = json.Unmarshal(message.Body, &body)
	switch message.Event {
	case "initialized":
		s.initialized = true
		s.app.debugSay("已初始化，发送断点")
		s.sendBreakpoints(func() {
			s.send("configurationDone", nil, nil)
			s.configDone = true
		})
	case "stopped":
		s.stopped = true
		s.reason = body.Reason
		s.threadID = body.ThreadID
		if body.Description != "" {
			s.app.debugSay("暂停：" + body.Reason + " · " + body.Description)
		} else {
			s.app.debugSay("暂停：" + body.Reason)
		}
		s.loadThreads(func() {
			s.loadFrames(func() {
				s.app.debugOpenFrame()
			})
		})
	case "continued":
		s.stopped = false
		s.reason = ""
		s.app.debugSay("继续运行")
	case "exited", "terminated":
		s.terminated = true
		s.stopped = false
		s.app.debugSay("程序结束")
		s.close()
	case "output":
		if text := strings.TrimRight(body.Output, "\n"); text != "" {
			for _, line := range strings.Split(text, "\n") {
				s.app.debugSay(line)
			}
		}
	case "breakpoint":
		// The adapter changed a breakpoint of its own: the marks stay as the
		// editor has them.
	}
}

// ended says the adapter went away.
func (s *dapSession) ended() {
	if s.app.debug != s {
		return
	}
	if !s.terminated {
		s.app.debugSay("调试适配器已结束")
	}
	s.close()
}

// close ends the session, and the adapter with it.
func (s *dapSession) close() {
	if s.app.debug == s {
		s.app.debug = nil
		s.app.debugPath, s.app.debugLine = "", -1
		s.app.debugMarksAll()
	}
	if s.adapter != nil {
		_ = s.adapter.Close()
		s.adapter = nil
	}
	if s.process != nil {
		_ = s.process.Close()
		s.process = nil
	}
}

// stop ends the program, and the session: disconnect, as DAP asks, then the
// adapter.
func (s *dapSession) stop() {
	if s.adapter != nil {
		s.send("disconnect", map[string]any{"terminateDebuggee": true}, nil)
	}
	adapter := s.adapter
	go func() {
		time.Sleep(300 * time.Millisecond)
		if adapter != nil {
			_ = adapter.Close()
		}
	}()
	s.app.debugSay("已停止")
	s.close()
}

// loadThreads reads the threads of the program.
func (s *dapSession) loadThreads(done func()) {
	s.send("threads", nil, func(message dapIncoming, err error) {
		if err != nil {
			s.app.debugSay("读取线程失败：" + err.Error())
		} else {
			var body struct {
				Threads []dapThread `json:"threads"`
			}
			_ = json.Unmarshal(message.Body, &body)
			s.threads = body.Threads
			if s.threadID == 0 && len(s.threads) > 0 {
				s.threadID = s.threads[0].ID
			}
		}
		if done != nil {
			done()
		}
	})
}

// loadFrames reads the frames of the thread that stopped.
func (s *dapSession) loadFrames(done func()) {
	thread := s.threadID
	s.send("stackTrace", map[string]any{"threadId": thread, "startFrame": 0, "levels": 40}, func(message dapIncoming, err error) {
		if err != nil {
			s.app.debugSay("读取调用栈失败：" + err.Error())
			if done != nil {
				done()
			}
			return
		}
		var body struct {
			Frames []dapFrame `json:"stackFrames"`
		}
		_ = json.Unmarshal(message.Body, &body)
		s.frames = body.Frames
		s.frameAt = 0
		if done != nil {
			done()
		}
	})
}

// loadVariables reads the scopes of a frame, and the variables of its first scope.
func (s *dapSession) loadVariables(frame int) {
	if frame < 0 || frame >= len(s.frames) {
		return
	}
	s.frameAt = frame
	id := s.frames[frame].ID
	s.send("scopes", map[string]any{"frameId": id}, func(message dapIncoming, err error) {
		if err != nil {
			s.app.debugSay("读取作用域失败：" + err.Error())
			return
		}
		var body struct {
			Scopes []dapScope `json:"scopes"`
		}
		_ = json.Unmarshal(message.Body, &body)
		s.scopes = body.Scopes
		s.scopeShown = 0
		s.loadScope()
	})
}

// loadScope reads the variables of the scope the panel shows.
func (s *dapSession) loadScope() {
	if s.scopeShown < 0 || s.scopeShown >= len(s.scopes) {
		return
	}
	reference := s.scopes[s.scopeShown].Reference
	s.send("variables", map[string]any{"variablesReference": reference}, func(message dapIncoming, err error) {
		if err != nil {
			s.app.debugSay("读取变量失败：" + err.Error())
			return
		}
		var body struct {
			Variables []dapVariable `json:"variables"`
		}
		_ = json.Unmarshal(message.Body, &body)
		s.variables = body.Variables
	})
}

// sendBreakpoints tells the adapter the breakpoints of every file that has one.
func (s *dapSession) sendBreakpoints(done func()) {
	files := make([]string, 0, len(s.app.debugBreaks))
	for file := range s.app.debugBreaks {
		files = append(files, file)
	}
	sort.Strings(files)
	if len(files) == 0 {
		if done != nil {
			done()
		}
		return
	}
	var set func(int)
	set = func(i int) {
		if i >= len(files) {
			if done != nil {
				done()
			}
			return
		}
		file := files[i]
		s.sendBreakpointsFile(file, func() { set(i + 1) })
	}
	set(0)
}

// sendBreakpointsFile tells the adapter the breakpoints of a file.
func (s *dapSession) sendBreakpointsFile(file string, done func()) {
	lines := s.app.debugBreakLines(file)
	points := make([]any, 0, len(lines))
	for _, line := range lines {
		points = append(points, map[string]any{"line": line + 1})
	}
	s.send("setBreakpoints", map[string]any{
		"source":      map[string]any{"path": file, "name": filepath.Base(file)},
		"breakpoints": points,
	}, func(message dapIncoming, err error) {
		if err != nil {
			s.app.debugSay(firstLine(file, 60) + " 的断点被拒绝：" + err.Error())
		}
		if done != nil {
			done()
		}
	})
}

// resume lets the program go on, or starts it going.
func (s *dapSession) resume() {
	if s.terminated {
		return
	}
	if !s.stopped {
		return
	}
	s.stopped = false
	s.send("continue", map[string]any{"threadId": s.threadID}, nil)
}

// pause stops the program where it is.
func (s *dapSession) pause() {
	if s.terminated || s.stopped {
		return
	}
	s.send("pause", map[string]any{"threadId": s.threadID}, nil)
}

// step asks the program to go a step, of a kind: "next", "stepIn", or "stepOut".
func (s *dapSession) step(kind string) {
	if s.terminated || !s.stopped {
		return
	}
	s.stopped = false
	s.send(kind, map[string]any{"threadId": s.threadID}, nil)
}

// breakpointsOf is the breakpoints of the editor, a file at a time, from 0.
type dapBreaks map[string]map[int]bool

// toggleBreakpoint adds or removes a breakpoint at a line of a file, and tells the
// adapter when a session runs.
func (a *app) toggleBreakpoint(path string, line int) {
	if a.debugBreaks == nil {
		a.debugBreaks = dapBreaks{}
	}
	file := a.debugBreaks[path]
	if file == nil {
		file = map[int]bool{}
		a.debugBreaks[path] = file
	}
	if file[line] {
		delete(file, line)
		if len(file) == 0 {
			delete(a.debugBreaks, path)
		}
	} else {
		file[line] = true
	}
	if tab := a.tabOf(path); tab != nil && tab.state != nil && tab.state.Buffer.Version() > 0 {
		a.debugMarks(tab)
	}
	if a.debug != nil {
		if a.debug.initialized {
			a.debug.sendBreakpointsFile(path, nil)
		}
	}
}

// debugBreakLines are the lines of a file that have a breakpoint, in order.
func (a *app) debugBreakLines(path string) []int {
	file := a.debugBreaks[path]
	lines := make([]int, 0, len(file))
	for line := range file {
		lines = append(lines, line)
	}
	sort.Ints(lines)
	return lines
}

// dapHead reads the header of a frame at the head of a buffer: the length of its
// body, and what follows the header. It is false when the buffer holds no whole
// header: one ends at a blank line, of \r\n\r\n, else of \n\n.
func dapHead(buffer []byte) (length int, rest []byte, whole bool) {
	at, next := -1, 0
	if i := bytes.Index(buffer, []byte("\r\n\r\n")); i >= 0 {
		at, next = i, 4
	} else if i := bytes.Index(buffer, []byte("\n\n")); i >= 0 {
		at, next = i, 2
	}
	if at < 0 {
		return 0, buffer, false
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(buffer[:at]), "\r\n", "\n"), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if ok && strings.EqualFold(strings.TrimSpace(key), "content-length") {
			length, _ = strconv.Atoi(strings.TrimSpace(value))
		}
	}
	return length, buffer[at+next:], length > 0
}

// frameDAP is a body as a message of DAP goes on the wire.
func frameDAP(body []byte) []byte {
	head := "Content-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n"
	frame := make([]byte, 0, len(head)+len(body))
	frame = append(frame, head...)
	frame = append(frame, body...)
	return frame
}

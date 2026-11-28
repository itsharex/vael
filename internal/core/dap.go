package core

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"vael/internal/proc"
)

// A debug adapter is a program a project brings, speaking DAP on its
// standard input and output: messages framed by the length of their bodies,
// the body being JSON. As with language servers, the core does not speak the
// protocol: it runs the adapter where the files are, hands the editor its
// pipes, and the editor sends the messages and reads the frames. The debug
// adapter of a remote project therefore runs on the remote machine, beside
// the program it debugs, and a session the adapter starts on a port of its
// own is the core's child the same.

// dapProcess is a debug adapter, or a session it speaks to: a program the core
// runs, and the pipes of it.
type dapProcess struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	output chan []byte
	done   chan struct{}

	mu     sync.Mutex
	said   []string
	closed bool
}

// dapChunk is how much of what a program prints is read at once.
const dapChunk = 32 << 10

// startDAP runs a debug adapter in a directory, and starts reading what it
// prints. The command is run by the shell, so that it may set the environment
// of the adapter, as a task's may.
func startDAP(ctx context.Context, dir, command string, args []string) (*dapProcess, error) {
	line := strings.Join(append([]string{command}, args...), " ")
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/c", line)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", line)
	}
	cmd.Dir = dir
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
	// The adapter and what it starts go away with the core.
	proc.SetGroup(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	process := &dapProcess{cmd: cmd, stdin: stdin, output: make(chan []byte, 64), done: make(chan struct{})}
	go process.pump(stdout)
	go process.readErrors(stderr)
	return process, nil
}

// dialDAP makes a session of an adapter that listens on a port of the machine
// the core runs on, which the adapter named in what it said. The port is tried
// for a while, as the session listens after the adapter starts.
func dialDAP(ctx context.Context, host string, port int, wait time.Duration) (*dapProcess, error) {
	if host == "" {
		host = "127.0.0.1"
	}
	address := fmt.Sprintf("%s:%d", host, port)
	deadline := time.Now().Add(wait)
	for {
		dialer := net.Dialer{Timeout: 2 * time.Second}
		conn, err := dialer.DialContext(ctx, "tcp", address)
		if err == nil {
			process := &dapProcess{stdin: conn, output: make(chan []byte, 16), done: make(chan struct{})}
			go process.pump(conn)
			return process, nil
		}
		if ctx.Err() != nil || time.Now().After(deadline) {
			return nil, fmt.Errorf("%s: %w", address, err)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// pump reads what the program prints, as it comes, and sends it on. The output
// is closed when the program ends.
func (p *dapProcess) pump(reader io.Reader) {
	defer close(p.done)
	defer close(p.output)
	buffer := make([]byte, dapChunk)
	for {
		count, err := reader.Read(buffer)
		if count > 0 {
			chunk := make([]byte, count)
			copy(chunk, buffer[:count])
			p.output <- chunk
		}
		if err != nil {
			return
		}
	}
}

// readErrors keeps what the program said on its errors, for when it ends.
func (p *dapProcess) readErrors(reader io.Reader) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 16<<10), 256<<10)
	for scanner.Scan() {
		p.mu.Lock()
		p.said = append(p.said, scanner.Text())
		if len(p.said) > 40 {
			p.said = p.said[1:]
		}
		p.mu.Unlock()
	}
}

// write sends what the editor wrote to the program.
func (p *dapProcess) write(data string) error {
	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	if closed {
		return io.ErrClosedPipe
	}
	_, err := io.WriteString(p.stdin, data)
	return err
}

// errors is what the program said on its errors, last.
func (p *dapProcess) errors() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	lines := p.said
	if len(lines) > 6 {
		lines = lines[len(lines)-6:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// stop ends the program, and what it started. An adapter is killed with what
// it started, as its session goes with it; a session over a socket is hung up
// on.
func (p *dapProcess) stop() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	p.mu.Unlock()
	// Closing its input ends a session; killing it, and what the adapter
	// started, ends every other.
	_ = p.stdin.Close()
	if p.cmd != nil {
		proc.KillGroup(p.cmd)
	}
	select {
	case <-p.done:
	case <-time.After(2 * time.Second):
	}
}

// writeDAP passes what the editor wrote to a debug adapter, or the session it
// speaks to.
func (s *Server) writeDAP(m Message) {
	var p struct {
		Stream uint64 `json:"stream"`
		Text   string `json:"text"`
	}
	if err := json.Unmarshal(m.Params, &p); err != nil {
		s.write(Message{Kind: KindError, ID: m.ID, Error: &Error{Code: CodeInvalid, Message: err.Error()}})
		return
	}
	s.mu.Lock()
	adapter := s.daps[p.Stream]
	s.mu.Unlock()
	if adapter == nil {
		s.write(Message{Kind: KindError, ID: m.ID, Error: &Error{Code: CodeNotFound, Message: "调试会话已结束"}})
		return
	}
	if err := adapter.write(p.Text); err != nil {
		s.write(Message{Kind: KindError, ID: m.ID, Error: &Error{Code: CodeInternal, Message: err.Error()}})
		return
	}
	s.write(Message{Kind: KindResponse, ID: m.ID, Result: json.RawMessage("{}")})
}

// startDAPStream runs a debug adapter in the client's project, and tells the
// client the stream what it says comes on, as a language server's does.
func (s *Server) startDAPStream(ctx context.Context, m Message) {
	var p struct {
		Root string   `json:"root"`
		Text string   `json:"text"`
		Args []string `json:"args"`
	}
	if err := json.Unmarshal(m.Params, &p); err != nil {
		s.write(Message{Kind: KindError, ID: m.ID, Error: &Error{Code: CodeInvalid, Message: err.Error()}})
		return
	}
	if strings.TrimSpace(p.Text) == "" {
		s.write(Message{Kind: KindError, ID: m.ID, Error: &Error{Code: CodeInvalid, Message: "请输入调试适配器的命令"}})
		return
	}
	// The adapter lasts as long as the client keeps the stream, not as
	// long as the request that began it.
	adapterCtx, cancel := context.WithCancel(s.ctx)
	adapter, err := startDAP(adapterCtx, p.Root, p.Text, p.Args)
	if err != nil {
		cancel()
		s.write(Message{Kind: KindError, ID: m.ID, Error: &Error{Code: CodeInternal, Message: err.Error()}})
		return
	}
	s.startDebugStream(adapter, cancel, m.ID)
}

// dialDAPStream connects the client to a debug session that a program of this
// machine listens for on a port.
func (s *Server) dialDAPStream(ctx context.Context, m Message) {
	var p struct {
		Port int `json:"port"`
		Wait int `json:"wait"` // milliseconds
	}
	if err := json.Unmarshal(m.Params, &p); err != nil {
		s.write(Message{Kind: KindError, ID: m.ID, Error: &Error{Code: CodeInvalid, Message: err.Error()}})
		return
	}
	if p.Port <= 0 || p.Port > 65535 {
		s.write(Message{Kind: KindError, ID: m.ID, Error: &Error{Code: CodeInvalid, Message: "端口无效"}})
		return
	}
	wait := time.Duration(p.Wait) * time.Millisecond
	if wait <= 0 {
		wait = 10 * time.Second
	}
	ctx, cancel := context.WithCancel(s.ctx)
	adapter, err := dialDAP(ctx, localhost, p.Port, wait)
	if err != nil {
		cancel()
		s.write(Message{Kind: KindError, ID: m.ID, Error: &Error{Code: CodeInternal, Message: err.Error()}})
		return
	}
	s.startDebugStream(adapter, cancel, m.ID)
}

// localhost is the machine the core runs on, on which an adapter of it listens.
const localhost = "127.0.0.1"

// startDebugStream makes a stream of a program the core runs: its output is what
// the stream says, and its end, what it said on its errors last.
func (s *Server) startDebugStream(adapter *dapProcess, cancel context.CancelFunc, id uint64) {
	s.mu.Lock()
	s.nextStream++
	streamID := s.nextStream
	s.streams[streamID] = &serverStream{id: streamID, cancel: cancel}
	if s.daps == nil {
		s.daps = map[uint64]*dapProcess{}
	}
	s.daps[streamID] = adapter
	s.mu.Unlock()
	result, _ := json.Marshal(map[string]uint64{"stream": streamID})
	s.write(Message{Kind: KindResponse, ID: id, Result: result})
	go func() {
		defer func() {
			s.mu.Lock()
			delete(s.daps, streamID)
			s.mu.Unlock()
		}()
		for chunk := range adapter.output {
			payload, _ := json.Marshal(map[string]string{"data": string(chunk)})
			s.notify(streamID, "dap/output", json.RawMessage(payload))
		}
		payload, _ := json.Marshal(map[string]string{"log": adapter.errors()})
		s.notify(streamID, "dap/exit", json.RawMessage(payload))
	}()
}

package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// forwardStream is a TCP connection the core holds for the client, so that a
// port of the environment reaches a browser or a tool of the local machine.
type forwardStream struct {
	conn   net.Conn
	cancel context.CancelFunc
}

// startForwardStream dials a TCP port where the core runs and carries its
// bytes to the client. The core runs inside the container or the remote host,
// so this needs no relay program in the environment.
func (s *Server) startForwardStream(ctx context.Context, m Message) {
	var p struct {
		Host string `json:"host"`
		Port int    `json:"port"`
	}
	if err := json.Unmarshal(m.Params, &p); err != nil {
		s.write(Message{Kind: KindError, ID: m.ID, Error: &Error{Code: CodeInvalid, Message: err.Error()}})
		return
	}
	host := strings.TrimSpace(p.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	if p.Port <= 0 || p.Port > 65535 {
		s.write(Message{Kind: KindError, ID: m.ID, Error: &Error{Code: CodeInvalid, Message: "端口无效"}})
		return
	}
	address := net.JoinHostPort(host, strconv.Itoa(p.Port))
	conn, err := net.DialTimeout("tcp", address, 10*time.Second)
	if err != nil {
		s.write(Message{Kind: KindError, ID: m.ID, Error: &Error{Code: CodeInternal, Message: fmt.Sprintf("无法连接 %s：%v", address, err)}})
		return
	}
	streamCtx, cancel := context.WithCancel(s.ctx)
	// Ending the stream closes the connection, which ends the read that
	// carries it.
	stop := func() {
		cancel()
		_ = conn.Close()
	}
	s.mu.Lock()
	s.nextStream++
	id := s.nextStream
	s.streams[id] = &serverStream{id: id, cancel: stop}
	if s.forwards == nil {
		s.forwards = map[uint64]*forwardStream{}
	}
	s.forwards[id] = &forwardStream{conn: conn, cancel: stop}
	s.mu.Unlock()
	result, _ := json.Marshal(map[string]uint64{"stream": id})
	s.write(Message{Kind: KindResponse, ID: m.ID, Result: result})
	go s.pumpForward(streamCtx, id, conn)
}

func (s *Server) pumpForward(ctx context.Context, id uint64, conn net.Conn) {
	defer func() {
		s.mu.Lock()
		delete(s.forwards, id)
		delete(s.streams, id)
		s.mu.Unlock()
		_ = conn.Close()
	}()
	buffer := make([]byte, 32<<10)
	for {
		n, err := conn.Read(buffer)
		if n > 0 {
			chunk := make([]byte, n)
			copy(chunk, buffer[:n])
			s.notify(id, "forward/output", map[string]any{"data": chunk})
		}
		if err != nil || ctx.Err() != nil {
			break
		}
	}
	s.notify(id, "forward/exit", map[string]any{})
}

// writeForward sends bytes from the client to the connection of a forward.
func (s *Server) writeForward(m Message) {
	var p struct {
		Stream uint64 `json:"stream"`
		Data   []byte `json:"data"`
	}
	if err := json.Unmarshal(m.Params, &p); err != nil {
		s.write(Message{Kind: KindError, ID: m.ID, Error: &Error{Code: CodeInvalid, Message: err.Error()}})
		return
	}
	s.mu.Lock()
	forward := s.forwards[p.Stream]
	s.mu.Unlock()
	if forward == nil {
		s.write(Message{Kind: KindError, ID: m.ID, Error: &Error{Code: CodeNotFound, Message: "端口转发已结束"}})
		return
	}
	if _, err := forward.conn.Write(p.Data); err != nil {
		s.write(Message{Kind: KindError, ID: m.ID, Error: &Error{Code: CodeInternal, Message: err.Error()}})
		return
	}
	s.write(Message{Kind: KindResponse, ID: m.ID})
}

// Forward is a port of the environment, reached through the core. Read and
// Write speak the connection as a stream, so a server of a container can be
// used from the local machine.
type Forward struct {
	client   *Client
	stream   Subscription
	messages <-chan Message
	buffer   []byte
	ended    bool
}

// Forward opens a TCP connection to a port of the environment the core runs
// in. The connection lasts until it is closed, or the server closes it.
func (c *Client) Forward(ctx context.Context, host string, port int) (*Forward, error) {
	streaming, ok := c.transport.(Streaming)
	if !ok {
		return nil, &Errorf{Code: CodeUnsupported, Err: errNoStream}
	}
	subscription, err := streaming.Subscribe(ctx, "forward", params{Host: host, Port: port})
	if err != nil {
		return nil, err
	}
	return &Forward{client: c, stream: subscription, messages: subscription.Messages()}, nil
}

func (f *Forward) Read(p []byte) (int, error) {
	for len(f.buffer) == 0 {
		if f.ended {
			return 0, io.EOF
		}
		message, ok := <-f.messages
		if !ok {
			f.ended = true
			return 0, io.EOF
		}
		switch message.Method {
		case "forward/output":
			var payload struct {
				Data []byte `json:"data"`
			}
			if json.Unmarshal(message.Params, &payload) == nil {
				f.buffer = payload.Data
			}
		case "forward/exit":
			f.ended = true
		}
	}
	n := copy(p, f.buffer)
	f.buffer = f.buffer[n:]
	return n, nil
}

func (f *Forward) Write(p []byte) (int, error) {
	if f.ended {
		return 0, io.ErrClosedPipe
	}
	if err := f.client.transport.Call(context.Background(), "forward/write", params{Stream: f.stream.Stream(), Data: p}, nil); err != nil {
		var coded *Error
		if errors.As(err, &coded) && coded.Code == CodeNotFound {
			f.ended = true
			return 0, io.ErrClosedPipe
		}
		return 0, err
	}
	return len(p), nil
}

func (f *Forward) Close() error {
	f.ended = true
	return f.stream.Close()
}

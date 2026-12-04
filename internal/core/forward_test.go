package core

import (
	"context"
	"io"
	"net"
	"testing"
	"time"
)

// TestForwardCarriesAPort covers the tunnel a browser here uses to reach a
// server that listens where the core runs.
func TestForwardCarriesAPort(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}()
		}
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	toServerReader, toServerWriter := io.Pipe()
	toClientReader, toClientWriter := io.Pipe()
	go func() { _ = Serve(ctx, toServerReader, toClientWriter) }()
	client := NewClient(NewStream(toServerWriter, toClientReader, nil))
	defer client.Close()

	port := listener.Addr().(*net.TCPAddr).Port
	forward, err := client.Forward(ctx, "127.0.0.1", port)
	if err != nil {
		t.Fatal(err)
	}
	defer forward.Close()
	if _, err := forward.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 5)
	done := make(chan error, 1)
	go func() {
		_, err := io.ReadFull(forward, buffer)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the forwarded port answered nothing")
	}
	if string(buffer) != "hello" {
		t.Fatalf("the port answered %q", buffer)
	}
}

// TestForwardRefusesAnInvalidPort covers a port that is not a port.
func TestForwardRefusesAnInvalidPort(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	toServerReader, toServerWriter := io.Pipe()
	toClientReader, toClientWriter := io.Pipe()
	go func() { _ = Serve(ctx, toServerReader, toClientWriter) }()
	client := NewClient(NewStream(toServerWriter, toClientReader, nil))
	defer client.Close()
	if _, err := client.Forward(ctx, "127.0.0.1", 0); err == nil {
		t.Fatal("port 0 was forwarded")
	}
}

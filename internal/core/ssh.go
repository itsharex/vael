package core

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func (c Connection) sshClient(ctx context.Context) (*ssh.Client, error) {
	host := c.Target
	username := ""
	if at := strings.LastIndex(host, "@"); at >= 0 {
		username, host = host[:at], host[at+1:]
	}
	if username == "" {
		current, err := user.Current()
		if err != nil {
			return nil, err
		}
		username = current.Username
	}
	port := c.Port
	if port == 0 {
		port = 22
	}
	address := net.JoinHostPort(host, fmt.Sprint(port))
	var auth []ssh.AuthMethod
	if c.Auth == "password" {
		auth = []ssh.AuthMethod{ssh.Password(c.Password)}
	} else {
		keyPath := strings.TrimSpace(c.KeyPath)
		if keyPath == "" {
			home, _ := os.UserHomeDir()
			for _, name := range []string{"id_ed25519", "id_ecdsa", "id_rsa"} {
				candidate := filepath.Join(home, ".ssh", name)
				if _, err := os.Stat(candidate); err == nil {
					keyPath = candidate
					break
				}
			}
		}
		if strings.HasPrefix(keyPath, "~/") {
			home, _ := os.UserHomeDir()
			keyPath = filepath.Join(home, keyPath[2:])
		}
		key, err := os.ReadFile(keyPath)
		if err != nil {
			return nil, fmt.Errorf("读取 SSH 私钥失败：%w", err)
		}
		signer, err := ssh.ParsePrivateKey(key)
		if err != nil {
			return nil, fmt.Errorf("解析 SSH 私钥失败：%w", err)
		}
		auth = []ssh.AuthMethod{ssh.PublicKeys(signer)}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	verifyHost, err := knownhosts.New(filepath.Join(home, ".ssh", "known_hosts"))
	if err != nil {
		return nil, fmt.Errorf("读取 ~/.ssh/known_hosts 失败：%w", err)
	}
	config := &ssh.ClientConfig{
		User: username, Auth: auth, HostKeyCallback: verifyHost,
		Timeout: 15 * time.Second,
	}
	dialer := &net.Dialer{Timeout: config.Timeout}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	clientConn, chans, reqs, err := ssh.NewClientConn(conn, address, config)
	if err != nil {
		conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return ssh.NewClient(clientConn, chans, reqs), nil
}

func (c Connection) runSSH(ctx context.Context, command string, input io.Reader) (string, error) {
	client, err := c.sshClient(ctx)
	if err != nil {
		return "", err
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()
	session.Stdin = input
	output, err := session.CombinedOutput(command)
	if err != nil {
		return string(output), fmt.Errorf("SSH 命令失败：%w\n%s", err, strings.TrimSpace(string(output)))
	}
	return string(output), nil
}

func (c Connection) sshCoreStream(ctx context.Context) (*Stream, *tailBuffer, error) {
	client, err := c.sshClient(ctx)
	if err != nil {
		return nil, nil, err
	}
	session, err := client.NewSession()
	if err != nil {
		client.Close()
		return nil, nil, err
	}
	stderr := &tailBuffer{}
	session.Stderr = stderr
	input, err := session.StdinPipe()
	if err != nil {
		session.Close()
		client.Close()
		return nil, nil, err
	}
	output, err := session.StdoutPipe()
	if err != nil {
		input.Close()
		session.Close()
		client.Close()
		return nil, nil, err
	}
	if err := session.Start(shellPath(c.corePath()) + " --stdio"); err != nil {
		input.Close()
		session.Close()
		client.Close()
		return nil, nil, err
	}
	stream := NewStream(input, io.NopCloser(output), func() error {
		_ = session.Close()
		return client.Close()
	})
	return stream, stderr, nil
}

type sshTerminalConn struct {
	client  *ssh.Client
	session *ssh.Session
	input   io.WriteCloser
	output  io.Reader
}

func (s *sshTerminalConn) Read(p []byte) (int, error)  { return s.output.Read(p) }
func (s *sshTerminalConn) Write(p []byte) (int, error) { return s.input.Write(p) }
func (s *sshTerminalConn) Resize(cols, rows int) error {
	return s.session.WindowChange(rows, cols)
}
func (s *sshTerminalConn) Close() error {
	_ = s.input.Close()
	err := s.session.Close()
	_ = s.client.Close()
	return err
}

func (c Connection) sshTerminal(ctx context.Context) (io.ReadWriteCloser, error) {
	client, err := c.sshClient(ctx)
	if err != nil {
		return nil, err
	}
	session, err := client.NewSession()
	if err != nil {
		client.Close()
		return nil, err
	}
	if err := session.RequestPty("xterm-256color", 24, 80, ssh.TerminalModes{}); err != nil {
		session.Close()
		client.Close()
		return nil, err
	}
	input, err := session.StdinPipe()
	if err != nil {
		session.Close()
		client.Close()
		return nil, err
	}
	output, err := session.StdoutPipe()
	if err != nil {
		input.Close()
		session.Close()
		client.Close()
		return nil, err
	}
	if err := session.Shell(); err != nil {
		input.Close()
		session.Close()
		client.Close()
		return nil, err
	}
	return &sshTerminalConn{client: client, session: session, input: input, output: output}, nil
}

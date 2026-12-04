package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// portForward carries a port of the environment to the local machine: a
// browser or a tool here reaches a server that runs in the container or on
// the remote host.
type portForward struct {
	LocalPort  int
	RemoteHost string
	RemotePort int
	Err        string
	listener   net.Listener
	cancel     context.CancelFunc
}

func (a *app) addPortForward(localPort int, host string, remotePort int) error {
	if a.backend == nil || a.connection == nil {
		return fmt.Errorf("端口转发需要远程或 Docker 环境")
	}
	if remotePort <= 0 || remotePort > 65535 {
		return fmt.Errorf("远程端口无效")
	}
	if localPort < 0 || localPort > 65535 {
		return fmt.Errorf("本地端口无效")
	}
	host = strings.TrimSpace(host)
	if host == "" {
		host = "127.0.0.1"
	}
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(localPort)))
	if err != nil {
		return fmt.Errorf("本地端口无法监听：%w", err)
	}
	ctx, cancel := context.WithCancel(a.projectCtx)
	forward := &portForward{
		LocalPort:  listener.Addr().(*net.TCPAddr).Port,
		RemoteHost: host, RemotePort: remotePort, listener: listener, cancel: cancel,
	}
	a.forwards = append(a.forwards, forward)
	go a.servePortForward(ctx, forward)
	return nil
}

func (a *app) servePortForward(ctx context.Context, forward *portForward) {
	for {
		client, err := forward.listener.Accept()
		if err != nil {
			return
		}
		go a.pipePortForward(ctx, forward, client)
	}
}

func (a *app) pipePortForward(ctx context.Context, forward *portForward, client net.Conn) {
	remote, err := a.backend.Forward(ctx, forward.RemoteHost, forward.RemotePort)
	if err != nil {
		_ = client.Close()
		a.update(func() {
			if forward.Err != err.Error() {
				forward.Err = err.Error()
			}
		})
		return
	}
	defer client.Close()
	defer remote.Close()
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(remote, client)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(client, remote)
		done <- struct{}{}
	}()
	<-done
}

func (a *app) stopPortForward(forward *portForward) {
	if forward == nil {
		return
	}
	if forward.cancel != nil {
		forward.cancel()
	}
	if forward.listener != nil {
		_ = forward.listener.Close()
	}
	for i, item := range a.forwards {
		if item == forward {
			a.forwards = append(a.forwards[:i], a.forwards[i+1:]...)
			break
		}
	}
}

func (a *app) closeAllForwards() {
	for _, forward := range a.forwards {
		if forward.cancel != nil {
			forward.cancel()
		}
		if forward.listener != nil {
			_ = forward.listener.Close()
		}
	}
	a.forwards = nil
}

func (a *app) applyPendingForwards() {
	ports := a.pendingForwardPorts
	a.pendingForwardPorts = nil
	for _, port := range ports {
		if err := a.addPortForward(0, "127.0.0.1", port); err != nil {
			a.message, a.messageKind = fmt.Sprintf("端口 %d 转发失败：%v", port, err), "error"
			return
		}
	}
}

func (a *app) portForwardView(c *ui.Context, p palette) {
	ui.Column(c).Fill().MinHeight(0).Gap(6).Padding(8).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "端口转发").FontSize(12).FontWeight(650).TextColor(p.text).Grow(1)
			ui.Text(c, "本地 → 环境").FontSize(10).TextColor(p.muted)
		})
		if a.connection == nil {
			ui.Text(c, "连接 Docker 容器或远程主机后，可以在这里转发它的端口。").FontSize(11).TextColor(p.muted)
			return
		}
		ui.Text(c, "服务在容器里监听 127.0.0.1 时，“远程主机”也填 127.0.0.1；转发通过目标环境中的核心完成。").
			FontSize(10.5).TextColor(p.muted)
		ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &a.forwardLocal).Width(80).Height(28).Placeholder("本地").Label("本地端口")
			ui.TextInput(c, &a.forwardRemote).Width(80).Height(28).Placeholder("远程").Label("远程端口")
			ui.TextInput(c, &a.forwardHost).Width(120).Height(28).Placeholder("127.0.0.1").Label("远程主机")
			if quiet(c, "添加", strings.TrimSpace(a.forwardRemote) == "", p) {
				a.addForwardFromInputs()
			}
		})
		ui.Scroll(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				for _, forward := range a.forwards {
					forward := forward
					ui.Row(c).FillWidth().Gap(6).Padding(7).Background(p.card).Radius(6).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							title := fmt.Sprintf("127.0.0.1:%d  →  %s:%d", forward.LocalPort, forward.RemoteHost, forward.RemotePort)
							ui.Text(c, title).Font("monospace").FontSize(11).TextColor(p.text).SingleLine().Ellipsis("…")
							if forward.Err != "" {
								ui.Text(c, forward.Err).FontSize(10).TextColor(p.warn).SingleLine().Ellipsis("…")
							}
						})
						if quiet(c, "停止", false, p) {
							a.stopPortForward(forward)
						}
					})
				}
				if len(a.forwards) == 0 {
					ui.Text(c, "还没有转发端口。").FontSize(11).TextColor(p.muted)
				}
			})
		})
	})
}

func (a *app) addForwardFromInputs() {
	remote, err := strconv.Atoi(strings.TrimSpace(a.forwardRemote))
	if err != nil || remote <= 0 || remote > 65535 {
		a.message, a.messageKind = "请输入有效的远程端口", "error"
		return
	}
	local := 0
	if text := strings.TrimSpace(a.forwardLocal); text != "" {
		number, parseErr := strconv.Atoi(text)
		if parseErr != nil || number <= 0 || number > 65535 {
			a.message, a.messageKind = "请输入有效的本地端口", "error"
			return
		}
		local = number
	}
	if err := a.addPortForward(local, a.forwardHost, remote); err != nil {
		a.message, a.messageKind = err.Error(), "error"
		return
	}
	a.forwardLocal, a.forwardRemote = "", ""
}

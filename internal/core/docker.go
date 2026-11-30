package core

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
)

func (c Connection) installDockerCore(ctx context.Context, remote string, data []byte) (string, error) {
	if c.Binary != "" {
		return "", fmt.Errorf("容器中没有可用的核心，且无法自动安装到自定义路径")
	}
	directory := path.Dir(remote)
	if _, err := c.runDocker(ctx, "mkdir -p "+QuoteShell(directory), nil); err != nil {
		return "", err
	}
	var archive bytes.Buffer
	w := tar.NewWriter(&archive)
	if err := w.WriteHeader(&tar.Header{Name: path.Base(remote), Mode: 0o755, Size: int64(len(data))}); err != nil {
		return "", err
	}
	if _, err := w.Write(data); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	cli, err := c.dockerClient()
	if err != nil {
		return "", err
	}
	defer cli.Close()
	if err := cli.CopyToContainer(ctx, c.Target, directory, &archive, container.CopyToContainerOptions{}); err != nil {
		return "", fmt.Errorf("上传核心到 Docker 容器失败：%w", err)
	}
	return remote, nil
}

func (c Connection) dockerClient() (*client.Client, error) {
	opts := []client.Opt{client.FromEnv, client.WithAPIVersionNegotiation()}
	if strings.TrimSpace(c.DockerHost) != "" {
		opts = append(opts, client.WithHost(strings.TrimSpace(c.DockerHost)))
	}
	return client.NewClientWithOpts(opts...)
}

// DockerContainer is a running container that can be selected as an environment.
type DockerContainer struct {
	ID, Name, Image string
}

// ListDockerContainers returns running containers from the selected Docker host.
func ListDockerContainers(ctx context.Context, host string) ([]DockerContainer, error) {
	c := Connection{Kind: KindDocker, Target: "placeholder", Root: "/", DockerHost: host}
	cli, err := c.dockerClient()
	if err != nil {
		return nil, err
	}
	defer cli.Close()
	items, err := cli.ContainerList(ctx, container.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("读取 Docker 容器列表失败：%w", err)
	}
	containers := make([]DockerContainer, 0, len(items))
	for _, item := range items {
		name := strings.TrimPrefix(firstContainerName(item.Names), "/")
		containers = append(containers, DockerContainer{ID: item.ID[:12], Name: name, Image: item.Image})
	}
	return containers, nil
}

func firstContainerName(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

func (c Connection) dockerExec(ctx context.Context, command []string, tty, stdin bool) (*client.Client, string, *dockerAttached, error) {
	if err := c.Validate(); err != nil {
		return nil, "", nil, err
	}
	cli, err := c.dockerClient()
	if err != nil {
		return nil, "", nil, err
	}
	created, err := cli.ContainerExecCreate(ctx, c.Target, container.ExecOptions{
		AttachStdin: stdin, AttachStdout: true, AttachStderr: !tty,
		Tty: tty, WorkingDir: c.Root, Cmd: command,
	})
	if err != nil {
		cli.Close()
		return nil, "", nil, fmt.Errorf("创建 Docker 命令失败：%w", err)
	}
	attached, err := cli.ContainerExecAttach(context.Background(), created.ID, container.ExecAttachOptions{Tty: tty})
	if err != nil {
		cli.Close()
		return nil, "", nil, fmt.Errorf("连接 Docker 容器失败：%w", err)
	}
	return cli, created.ID, &dockerAttached{conn: attached.Conn, reader: attached.Reader, closeWrite: attached.CloseWrite}, nil
}

type dockerAttached struct {
	conn       io.ReadWriteCloser
	reader     io.Reader
	closeWrite func() error
}

func (d *dockerAttached) Read(p []byte) (int, error)  { return d.reader.Read(p) }
func (d *dockerAttached) Write(p []byte) (int, error) { return d.conn.Write(p) }
func (d *dockerAttached) Close() error                { return d.conn.Close() }
func (d *dockerAttached) CloseWrite() error {
	if d.closeWrite != nil {
		return d.closeWrite()
	}
	return nil
}

func (c Connection) runDocker(ctx context.Context, command string, input io.Reader) (string, error) {
	cli, execID, stream, err := c.dockerExec(ctx, []string{"/bin/sh", "-c", command}, false, input != nil)
	if err != nil {
		return "", err
	}
	defer cli.Close()
	defer stream.Close()
	if input != nil {
		if _, err := io.Copy(stream, input); err != nil {
			return "", err
		}
		if err := stream.CloseWrite(); err != nil {
			return "", err
		}
	}
	var stdout, stderr bytes.Buffer
	if _, err := stdcopy.StdCopy(&stdout, &stderr, stream); err != nil && err != io.EOF {
		return stdout.String() + stderr.String(), err
	}
	inspection, err := cli.ContainerExecInspect(ctx, execID)
	if err != nil {
		return stdout.String() + stderr.String(), err
	}
	output := stdout.String() + stderr.String()
	if inspection.ExitCode != 0 {
		return output, fmt.Errorf("Docker 命令退出码 %d：%s", inspection.ExitCode, strings.TrimSpace(output))
	}
	return output, nil
}

func (c Connection) dockerCoreStream(ctx context.Context) (*Stream, error) {
	cli, _, attached, err := c.dockerExec(ctx, []string{"/bin/sh", "-c", shellPath(c.corePath()) + " --stdio"}, false, true)
	if err != nil {
		return nil, err
	}
	read, write := io.Pipe()
	go func() {
		_, copyErr := stdcopy.StdCopy(write, io.Discard, attached)
		_ = write.CloseWithError(copyErr)
	}()
	return NewStream(attached, read, func() error {
		_ = write.Close()
		err := attached.Close()
		cli.Close()
		return err
	}), nil
}

type dockerTerminalConn struct {
	*dockerAttached
	client *client.Client
	execID string
}

func (d *dockerTerminalConn) Resize(cols, rows int) error {
	return d.client.ContainerExecResize(context.Background(), d.execID, container.ResizeOptions{Height: uint(rows), Width: uint(cols)})
}
func (d *dockerTerminalConn) Close() error {
	err := d.dockerAttached.Close()
	d.client.Close()
	return err
}

func (c Connection) dockerTerminal(ctx context.Context) (io.ReadWriteCloser, error) {
	cli, execID, attached, err := c.dockerExec(ctx, []string{"/bin/sh", "-l"}, true, true)
	if err != nil {
		return nil, err
	}
	if err := cli.ContainerExecResize(ctx, execID, container.ResizeOptions{Height: 24, Width: 80}); err != nil {
		attached.Close()
		cli.Close()
		return nil, err
	}
	return &dockerTerminalConn{dockerAttached: attached, client: cli, execID: execID}, nil
}

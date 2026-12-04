package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"vael/internal/core"
	"vael/internal/workspace"
)

// devcontainerPrompt is a devcontainer the user asked to open, waiting for
// the confirmation that starts it.
type devcontainerPrompt struct {
	Root       string
	DockerHost string
	Config     *workspace.Devcontainer
	Error      string
	Loading    bool
}

// chooseDevcontainer asks for a folder, finds its devcontainer, and shows
// what starting it would do.
func (a *app) chooseDevcontainer() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "打开 Dev Container 项目", Directory: true})
		a.update(func() {
			a.report(err)
			if len(paths) == 0 {
				return
			}
			root := paths[0]
			config, err := workspace.FindDevcontainer(root)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					a.message, a.messageKind = fmt.Sprintf("%s 中没有 .devcontainer/devcontainer.json", shortPath(root)), "error"
				} else {
					a.message, a.messageKind = err.Error(), "error"
				}
				return
			}
			host := ""
			if a.connection != nil && a.connection.Kind == core.KindDocker {
				host = a.connection.DockerHost
			}
			a.devcontainerPrompt = &devcontainerPrompt{Root: root, DockerHost: host, Config: config}
		})
	}()
}

func (a *app) devcontainerDialog(c *ui.Context, p palette) {
	prompt := a.devcontainerPrompt
	if prompt == nil {
		return
	}
	config := prompt.Config
	open := true
	ui.Modal(c, &open, func() {
		ui.Column(c).Width(520).Padding(22).Gap(12).Children(func() {
			ui.Text(c, "Dev Container").FontSize(18).FontWeight(650)
			name := config.Name
			if name == "" {
				name = shortPath(prompt.Root)
			}
			ui.Text(c, name).FontSize(12).TextColor(p.muted)
			ui.Text(c, config.Path).Font("monospace").FontSize(10.5).TextColor(p.muted).SingleLine().Ellipsis("…")
			ui.TextInput(c, &prompt.DockerHost).FillWidth().Placeholder("自动检测本机 Docker").Label("Docker Host")
			ui.Divider(c)
			rows := [][2]string{}
			switch {
			case len(config.ComposeFiles) > 0:
				rows = append(rows, [2]string{"Compose", strings.Join(config.ComposeFiles, ", ")})
				if config.Service != "" {
					rows = append(rows, [2]string{"服务", config.Service})
				}
			case config.Dockerfile != "":
				rows = append(rows, [2]string{"Dockerfile", config.Dockerfile})
			default:
				rows = append(rows, [2]string{"镜像", config.Image})
			}
			rows = append(rows, [2]string{"工作目录", config.DefaultWorkspaceFolder()})
			if len(config.ForwardPorts) > 0 {
				ports := make([]string, 0, len(config.ForwardPorts))
				for _, port := range config.ForwardPorts {
					ports = append(ports, fmt.Sprint(port))
				}
				rows = append(rows, [2]string{"转发端口", strings.Join(ports, ", ")})
			}
			for _, row := range rows {
				ui.Row(c).FillWidth().Gap(10).Children(func() {
					ui.Text(c, row[0]).FontSize(11).TextColor(p.muted).Width(76)
					ui.Text(c, row[1]).Font("monospace").FontSize(11).TextColor(p.text).Grow(1).
						SingleLine().Ellipsis("…")
				})
			}
			ui.Text(c, "Vael 会用 Docker 启动或复用容器，然后在这个容器的项目目录里运行核心；容器里的 Agent 与端口转发随后可用。").
				FontSize(10.5).TextColor(p.muted)
			if prompt.Error != "" {
				ui.Text(c, prompt.Error).FontSize(11).TextColor(p.danger)
			}
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Spacer(c)
				if ui.Button(c, "取消").Clicked() {
					open = false
				}
				label := "启动并连接"
				if prompt.Loading {
					label = "正在启动…"
				}
				if ui.PrimaryButton(c, label).Disabled(prompt.Loading).Clicked() {
					a.launchDevcontainer()
				}
			})
		})
	})
	if !open {
		a.devcontainerPrompt = nil
	}
}

func (a *app) launchDevcontainer() {
	prompt := a.devcontainerPrompt
	if prompt == nil || prompt.Loading {
		return
	}
	prompt.Loading = true
	prompt.Error = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		id, folder, err := startDevcontainer(ctx, prompt.DockerHost, *prompt.Config)
		a.update(func() {
			prompt.Loading = false
			if err != nil {
				prompt.Error = err.Error()
				return
			}
			a.devcontainerPrompt = nil
			a.pendingForwardPorts = append([]int(nil), prompt.Config.ForwardPorts...)
			a.connectEnvironment(core.Connection{
				Kind: core.KindDocker, Target: id, Root: folder, DockerHost: prompt.DockerHost,
			})
		})
	}()
}

// startDevcontainer builds or starts the container of a devcontainer and
// returns its ID and the project folder inside it.
func startDevcontainer(ctx context.Context, host string, config workspace.Devcontainer) (string, string, error) {
	root := config.Root
	if root == "" {
		root = filepath.Dir(config.Path)
	}
	folder := config.DefaultWorkspaceFolder()
	hash := sha256.Sum256([]byte(filepath.Clean(root)))
	slug := fmt.Sprintf("%x", hash[:5])

	if len(config.ComposeFiles) > 0 {
		args := []string{"compose"}
		for _, file := range config.ComposeFiles {
			if !filepath.IsAbs(file) {
				file = filepath.Join(root, file)
			}
			args = append(args, "-f", file)
		}
		up := append(append([]string{}, args...), "up", "-d")
		if config.Service != "" {
			up = append(up, config.Service)
		}
		if _, err := runDocker(ctx, host, root, up...); err != nil {
			return "", "", err
		}
		ps := append(append([]string{}, args...), "ps", "-q")
		if config.Service != "" {
			ps = append(ps, config.Service)
		}
		out, err := runDocker(ctx, host, root, ps...)
		if err != nil {
			return "", "", err
		}
		id := devcontainerFirstLine(out)
		if id == "" {
			return "", "", fmt.Errorf("Compose 已启动，但没有找到服务容器")
		}
		return id, folder, nil
	}

	image := config.Image
	if config.Dockerfile != "" {
		contextDir := config.Context
		if contextDir == "" {
			contextDir = filepath.Dir(config.Path)
		} else if !filepath.IsAbs(contextDir) {
			contextDir = filepath.Join(filepath.Dir(config.Path), contextDir)
		}
		dockerfile := config.Dockerfile
		if !filepath.IsAbs(dockerfile) {
			dockerfile = filepath.Join(contextDir, dockerfile)
		}
		image = "vael-devcontainer:" + slug
		if _, err := runDocker(ctx, host, root, "build", "-f", dockerfile, "-t", image, contextDir); err != nil {
			return "", "", err
		}
	}
	if image == "" {
		return "", "", fmt.Errorf("devcontainer.json 没有 image 或 build")
	}

	name := "vael-dev-" + slug
	existing, err := runDocker(ctx, host, root, "ps", "-aq", "--filter", "name=^/"+name+"$")
	if err != nil {
		return "", "", err
	}
	id := devcontainerFirstLine(existing)
	if id != "" {
		if _, err := runDocker(ctx, host, root, "start", id); err != nil {
			return "", "", err
		}
	} else {
		id, err = runDevcontainerContainer(ctx, host, root, name, slug, folder, image, config, false)
		if err != nil {
			return "", "", err
		}
	}
	running, err := runDocker(ctx, host, root, "inspect", "-f", "{{.State.Running}}", id)
	if err != nil {
		return "", "", err
	}
	if strings.TrimSpace(running) != "true" {
		// The image's own command finished at once: start it with a shell
		// that keeps the container alive, as a devcontainer does.
		_, _ = runDocker(ctx, host, root, "rm", "-f", id)
		id, err = runDevcontainerContainer(ctx, host, root, name, slug, folder, image, config, true)
		if err != nil {
			return "", "", err
		}
	}
	return id, folder, nil
}

func runDevcontainerContainer(ctx context.Context, host, root, name, slug, folder, image string, config workspace.Devcontainer, keepAlive bool) (string, error) {
	args := []string{
		"run", "-d", "--name", name,
		"-l", "vael.devcontainer=" + slug,
		"-v", root + ":" + folder,
		"-w", folder,
	}
	keys := make([]string, 0, len(config.ContainerEnv))
	for key := range config.ContainerEnv {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		args = append(args, "-e", key+"="+config.ContainerEnv[key])
	}
	args = append(args, config.RunArgs...)
	if keepAlive {
		args = append(args, "--entrypoint", "/bin/sh")
	}
	args = append(args, image)
	if keepAlive {
		args = append(args, "-c", "while sleep 1000; do :; done")
	}
	out, err := runDocker(ctx, host, root, args...)
	if err != nil {
		return "", err
	}
	id := devcontainerFirstLine(out)
	if id == "" {
		return "", fmt.Errorf("Docker 没有返回容器 ID")
	}
	return id, nil
}

func runDocker(ctx context.Context, host, dir string, args ...string) (string, error) {
	full := args
	if strings.TrimSpace(host) != "" {
		full = append([]string{"-H", strings.TrimSpace(host)}, args...)
	}
	cmd := exec.CommandContext(ctx, "docker", full...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return stdout.String(), ctx.Err()
		}
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = err.Error()
		}
		return stdout.String(), fmt.Errorf("docker %s：%s", args[0], detail)
	}
	return stdout.String(), nil
}

func devcontainerFirstLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

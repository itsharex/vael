package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Version is the version of the core and of the app that speaks with it.
// It changes with the core's behavior, so that a remote one is replaced
// when it is older.
const Version = "0.9.4"

// Connection describes how to reach the machine the core runs on. The
// credentials are kept outside the editor's saved settings.
type Connection struct {
	Kind, Target, Root, Binary string
	Port                       int
	Auth, KeyPath, Password    string
	DockerHost                 string
}

// Command is a program to run, with its arguments.
type Command struct {
	Program string
	Args    []string
}

// The kinds of connection the editor knows.
const (
	KindSSH    = "ssh"
	KindWSL    = "wsl"
	KindDocker = "docker"
)

// Validate says whether the connection can be made.
func (c Connection) Validate() error {
	switch c.Kind {
	case KindSSH, KindWSL, KindDocker:
	default:
		return fmt.Errorf("不支持的连接方式: %s", c.Kind)
	}
	if c.Kind != KindWSL && (c.Target == "" || strings.HasPrefix(c.Target, "-") || strings.ContainsAny(c.Target, "\r\n\x00")) {
		return fmt.Errorf("请输入有效的目标名称")
	}
	if c.Kind == KindSSH && strings.ContainsAny(c.Target, " \t") {
		return fmt.Errorf("SSH 目标应为 user@host")
	}
	if c.Kind == KindSSH {
		if c.Auth != "" && c.Auth != "key" && c.Auth != "password" {
			return fmt.Errorf("SSH 认证方式无效")
		}
		if c.Auth == "password" && c.Password == "" {
			return fmt.Errorf("请输入 SSH 密码")
		}
	}
	if strings.ContainsAny(c.KeyPath+c.DockerHost, "\r\n\x00") {
		return fmt.Errorf("连接设置包含无效字符")
	}
	if !strings.HasPrefix(c.Root, "/") || strings.ContainsRune(c.Root, 0) {
		return fmt.Errorf("目标项目需要 Linux/Unix 绝对路径")
	}
	if c.Binary != "" && strings.ContainsAny(c.Binary, "\r\n\x00") {
		return fmt.Errorf("核心程序路径不应包含换行")
	}
	return nil
}

// DefaultCorePath is where the editor installs the core on a host, as Lapce
// installs its proxy at a path of its own. The home directory is written as
// $HOME, which the shell of the host expands.
const DefaultCorePath = "$HOME/.local/share/vael/core/vael-core"

// corePath is the path the core is run from: the one the connection names,
// or the one the editor installs it at.
func (c Connection) corePath() string {
	if c.Binary != "" {
		return expandTilde(c.Binary)
	}
	return DefaultCorePath
}

// expandTilde turns a leading ~ of a path into $HOME, which the shell of the
// host expands; a quoted ~ would name a directory of that literal name.
func expandTilde(path string) string {
	switch {
	case path == "~":
		return "$HOME"
	case strings.HasPrefix(path, "~/"):
		return "$HOME/" + path[2:]
	}
	return path
}

// shellPath quotes a path for the shell of the host. A path that holds $ is
// quoted with double quotes, so that $HOME expands.
func shellPath(path string) string {
	if strings.Contains(path, "$") {
		return `"` + strings.ReplaceAll(path, `"`, `\"`) + `"`
	}
	return QuoteShell(path)
}

// QuoteShell quotes a text for the shell of the host.
func QuoteShell(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }

// sshArgs are the options of every SSH connection the editor makes. The
// master connection is shared by the core's channel and the terminal's, as
// Lapce does, so that a remote project opens with one handshake.
func sshArgs() []string {
	return []string{
		"-o", "ControlMaster=auto",
		"-o", "ControlPath=~/.ssh/cm_%C",
		"-o", "ControlPersist=30m",
		"-o", "ConnectTimeout=15",
	}
}

// hostCommand is a command run on the host: a probe, an installation, the
// core itself.
func (c Connection) hostCommand(command string) (Command, error) {
	if err := c.Validate(); err != nil {
		return Command{}, err
	}
	switch c.Kind {
	case KindSSH:
		args := append([]string{"-T"}, sshArgs()...)
		if c.Port > 0 {
			args = append(args, "-p", fmt.Sprintf("%d", c.Port))
		}
		return Command{"ssh", append(args, c.Target, command)}, nil
	case KindDocker:
		return Command{"docker", []string{"exec", "--", c.Target, "/bin/sh", "-c", command}}, nil
	case KindWSL:
		args := []string{}
		if c.Target != "" {
			args = append(args, "--distribution", c.Target)
		}
		return Command{"wsl.exe", append(args, "--exec", "/bin/sh", "-c", command)}, nil
	}
	return Command{}, errors.New("未知的连接方式")
}

// CoreCommand is the command that starts the core on the host.
func (c Connection) CoreCommand() (Command, error) {
	if err := c.Validate(); err != nil {
		return Command{}, err
	}
	switch c.Kind {
	case KindSSH:
		args := append([]string{"-T"}, sshArgs()...)
		if c.Port > 0 {
			args = append(args, "-p", fmt.Sprintf("%d", c.Port))
		}
		return Command{"ssh", append(args, c.Target, shellPath(c.corePath())+" --stdio")}, nil
	case KindDocker:
		// exec runs no shell: the core is started by the shell of the
		// container, so that ~ and $HOME in its path expand there.
		return Command{"docker", []string{"exec", "-i", "--", c.Target, "/bin/sh", "-c", shellPath(c.corePath()) + " --stdio"}}, nil
	case KindWSL:
		args := []string{}
		if c.Target != "" {
			args = append(args, "--distribution", c.Target)
		}
		return Command{"wsl.exe", append(args, "--exec", "/bin/sh", "-c", shellPath(c.corePath())+" --stdio")}, nil
	}
	return Command{}, errors.New("未知的连接方式")
}

// TerminalCommand is the command that runs a shell on the host, in the
// project.
func (c Connection) TerminalCommand() (Command, error) {
	if err := c.Validate(); err != nil {
		return Command{}, err
	}
	switch c.Kind {
	case KindSSH:
		args := append([]string{"-tt"}, sshArgs()...)
		if c.Port > 0 {
			args = append(args, "-p", fmt.Sprintf("%d", c.Port))
		}
		shell := `cd ` + QuoteShell(c.Root) + ` && exec "${SHELL:-/bin/sh}" -l`
		return Command{"ssh", append(args, c.Target, shell)}, nil
	case KindDocker:
		return Command{"docker", []string{"exec", "-it", "--workdir", c.Root, "--", c.Target, "/bin/sh", "-l"}}, nil
	case KindWSL:
		args := []string{}
		if c.Target != "" {
			args = append(args, "--distribution", c.Target)
		}
		return Command{"wsl.exe", append(args, "--cd", c.Root, "--exec", "/bin/sh", "-l")}, nil
	}
	return Command{}, errors.New("未知的连接方式")
}

// AgentCommand runs an ACP agent in the connected project's environment while
// keeping its stdio attached to the local editor process.
func (c Connection) AgentCommand(command string, env map[string]string) (Command, error) {
	if err := c.Validate(); err != nil {
		return Command{}, err
	}
	if strings.TrimSpace(command) == "" {
		return Command{}, errors.New("Agent 启动命令为空")
	}
	keys := make([]string, 0, len(env))
	for key := range env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var script strings.Builder
	script.WriteString("cd " + QuoteShell(c.Root) + " && ")
	for _, key := range keys {
		if key == "" || strings.ContainsAny(key, "=\x00\r\n") {
			return Command{}, fmt.Errorf("Agent 环境变量名称无效: %q", key)
		}
		script.WriteString("export " + key + "=" + QuoteShell(env[key]) + " && ")
	}
	script.WriteString("exec " + command)
	shell := script.String()
	switch c.Kind {
	case KindSSH:
		args := append([]string{"-T"}, sshArgs()...)
		if c.Port > 0 {
			args = append(args, "-p", fmt.Sprintf("%d", c.Port))
		}
		return Command{"ssh", append(args, c.Target, "exec /bin/sh -lc "+QuoteShell(shell))}, nil
	case KindDocker:
		return Command{"docker", []string{"exec", "-i", "--workdir", c.Root, "--", c.Target, "/bin/sh", "-lc", shell}}, nil
	case KindWSL:
		args := []string{}
		if c.Target != "" {
			args = append(args, "--distribution", c.Target)
		}
		return Command{"wsl.exe", append(args, "--cd", c.Root, "--exec", "/bin/sh", "-lc", script.String())}, nil
	default:
		return Command{}, errors.New("未知的连接方式")
	}
}

// HostInfo is what the host is: its system and its processor.
type HostInfo struct {
	Platform string
	Arch     string
}

func (h HostInfo) Validate() error {
	switch h.Platform {
	case "linux", "darwin":
	default:
		return fmt.Errorf("暂不支持在 %q 系统安装 vael-core", h.Platform)
	}
	switch h.Arch {
	case "amd64", "arm64":
	default:
		return fmt.Errorf("暂不支持在 %q 架构安装 vael-core", h.Arch)
	}
	return nil
}

// Probe asks the host what it is, as Lapce does before it chooses the
// program to send it.
func (c Connection) Probe(ctx context.Context) (HostInfo, error) {
	if c.Kind == KindDocker {
		out, err := c.runDocker(ctx, "uname -s; uname -m", nil)
		if err != nil {
			return HostInfo{}, err
		}
		lines := strings.Split(strings.TrimSpace(out), "\n")
		info := HostInfo{}
		if len(lines) > 0 {
			info.Platform = normalizePlatform(strings.TrimSpace(lines[0]))
		}
		if len(lines) > 1 {
			info.Arch = normalizeArch(strings.TrimSpace(lines[1]))
		}
		return info, nil
	}
	if c.Kind == KindSSH && c.Auth != "" {
		out, err := c.runSSH(ctx, "uname -s; uname -m", nil)
		if err != nil {
			return HostInfo{}, err
		}
		lines := strings.Split(strings.TrimSpace(out), "\n")
		info := HostInfo{}
		if len(lines) > 0 {
			info.Platform = normalizePlatform(strings.TrimSpace(lines[0]))
		}
		if len(lines) > 1 {
			info.Arch = normalizeArch(strings.TrimSpace(lines[1]))
		}
		return info, nil
	}
	command, err := c.hostCommand("uname -s; uname -m")
	if err != nil {
		return HostInfo{}, err
	}
	out, err := runCommand(ctx, command)
	if err != nil {
		return HostInfo{}, err
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	info := HostInfo{}
	if len(lines) > 0 {
		info.Platform = normalizePlatform(strings.TrimSpace(lines[0]))
	}
	if len(lines) > 1 {
		info.Arch = normalizeArch(strings.TrimSpace(lines[1]))
	}
	return info, nil
}

func normalizePlatform(platform string) string {
	return strings.ToLower(platform)
}

func normalizeArch(arch string) string {
	switch strings.ToLower(arch) {
	case "x86_64", "x64":
		return "amd64"
	case "aarch64":
		return "arm64"
	default:
		return strings.ToLower(arch)
	}
}

// CorePath is where the core lives on the host.
func (c Connection) CorePath() string { return c.corePath() }

// EnsureCore makes sure the host has a core of this version, choosing a
// binary for the operating system and architecture the host reports.
func (c Connection) EnsureCore(ctx context.Context, local string) (string, error) {
	path := c.CorePath()
	info, err := c.Probe(ctx)
	if err != nil {
		return path, fmt.Errorf("无法识别目标环境的系统和架构：%w", err)
	}
	if err := info.Validate(); err != nil {
		return path, err
	}
	if out, err := c.runHost(ctx, shellPath(path)+" --version", nil); err == nil && strings.TrimSpace(out) == "vael-core "+Version {
		return path, nil
	}
	binary, err := coreBinary(ctx, local, info)
	if err != nil {
		return path, fmt.Errorf("无法取得 %s/%s 的 vael-core：%w", info.Platform, info.Arch, err)
	}
	if err := c.installCore(ctx, path, binary); err != nil {
		return path, fmt.Errorf("安装目标环境的 vael-core 失败：%w", err)
	}
	out, err := c.runHost(ctx, shellPath(path)+" --version", nil)
	if err != nil || strings.TrimSpace(out) != "vael-core "+Version {
		return path, fmt.Errorf("目标核心已安装，但无法运行：%v %s", err, strings.TrimSpace(out))
	}
	return path, nil
}

func (c Connection) runHost(ctx context.Context, command string, input io.Reader) (string, error) {
	if c.Kind == KindDocker {
		return c.runDocker(ctx, command, input)
	}
	if c.Kind == KindSSH && c.Auth != "" {
		return c.runSSH(ctx, command, input)
	}
	cmd, err := c.hostCommand(command)
	if err != nil {
		return "", err
	}
	process := exec.CommandContext(ctx, cmd.Program, cmd.Args...)
	process.Stdin = input
	output, err := process.CombinedOutput()
	if err != nil {
		return string(output), fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return string(output), nil
}

func (c Connection) installCore(ctx context.Context, remote string, binary []byte) error {
	if c.Kind == KindDocker {
		home, err := c.runDocker(ctx, `printf '%s' "$HOME"`, nil)
		if err != nil {
			return err
		}
		remote = strings.Replace(remote, "$HOME", strings.TrimSpace(home), 1)
		_, err = c.installDockerCore(ctx, remote, binary)
		return err
	}
	command := fmt.Sprintf("mkdir -p %s && cat > %s && chmod +x %s",
		shellPath(filepath.Dir(remote)), shellPath(remote), shellPath(remote))
	_, err := c.runHost(ctx, command, bytes.NewReader(binary))
	if err != nil {
		return fmt.Errorf("上传核心失败：%w", err)
	}
	return nil
}

const coreReleaseRepository = "tk103331/vael"

func coreBinary(ctx context.Context, local string, host HostInfo) ([]byte, error) {
	if runtime.GOOS == host.Platform && runtime.GOARCH == host.Arch && local != "" {
		if binary, err := os.ReadFile(local); err == nil {
			return binary, nil
		}
	}
	asset := fmt.Sprintf("vael-core-%s-%s", host.Platform, host.Arch)
	url := fmt.Sprintf("https://github.com/%s/releases/download/v%s/%s", coreReleaseRepository, Version, asset)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "Vael")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("下载核心失败：HTTP %s（%s）", response.Status, asset)
	}
	const maxCoreSize = 128 << 20
	binary, err := io.ReadAll(io.LimitReader(response.Body, maxCoreSize+1))
	if err != nil {
		return nil, err
	}
	if len(binary) == 0 || len(binary) > maxCoreSize {
		return nil, fmt.Errorf("核心文件大小无效：%d 字节", len(binary))
	}
	return binary, nil
}

// Connect starts the core on the host and talks with it.
func Connect(ctx context.Context, c Connection) (*Client, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	var stream *Stream
	var err error
	stderr := &tailBuffer{}
	if c.Kind == KindDocker {
		stream, err = c.dockerCoreStream(ctx)
		if err != nil {
			return nil, err
		}
	} else if c.Kind == KindSSH && c.Auth != "" {
		stream, stderr, err = c.sshCoreStream(ctx)
		if err != nil {
			return nil, err
		}
	} else {
		command, commandErr := c.CoreCommand()
		if commandErr != nil {
			return nil, commandErr
		}
		cmd := exec.Command(command.Program, command.Args...)
		cmd.Stderr = stderr
		input, err := cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
		output, err := cmd.StdoutPipe()
		if err != nil {
			input.Close()
			return nil, err
		}
		if err = cmd.Start(); err != nil {
			input.Close()
			output.Close()
			return nil, err
		}
		stream = NewStream(input, output, func() error {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return nil
		})
	}
	client := NewClient(stream)
	handshake, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	info, err := client.Info(handshake)
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("%s 核心连接失败: %w\n%s", c.Kind, err, stderr.String())
	}
	if info.Protocol != ProtocolVersion {
		client.Close()
		return nil, fmt.Errorf("核心协议不兼容: UI=%d, core=%d", ProtocolVersion, info.Protocol)
	}
	// A core without a feature of ours is older than this app: it is said
	// plainly, for the next connect to upload the new core.
	missing := []string{}
	have := map[string]bool{}
	for _, f := range info.Features {
		have[f] = true
	}
	for _, f := range RequiredFeatures {
		if !have[f] {
			missing = append(missing, f)
		}
	}
	if len(missing) > 0 {
		client.Close()
		return nil, fmt.Errorf("远端核心过旧（缺少 %s）：重新连接会自动上传新核心", strings.Join(missing, ", "))
	}
	return client, nil
}

// TerminalConn opens an interactive shell through the configured Go transport.
func (c Connection) TerminalConn(ctx context.Context) (io.ReadWriteCloser, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if c.Kind == KindDocker {
		return c.dockerTerminal(ctx)
	}
	if c.Kind == KindSSH && c.Auth != "" {
		return c.sshTerminal(ctx)
	}
	return nil, fmt.Errorf("当前连接方式暂不支持内嵌远程终端")
}

// LocalCorePath is the core that sits beside the editor, if there is one.
func LocalCorePath() string {
	executable, err := os.Executable()
	if err != nil {
		return ""
	}
	name := "vael-core"
	if runtime.GOOS == "windows" {
		name = "vael-core.exe"
	}
	dir := filepath.Dir(executable)
	candidate := filepath.Join(dir, name)
	if _, err := os.Stat(candidate); err == nil {
		return candidate
	}
	// A macOS bundle keeps the resources mygo build ships, such as the
	// core, in Contents/Resources, one directory over from Contents/MacOS.
	if runtime.GOOS == "darwin" {
		candidate := filepath.Join(dir, "..", "Resources", name)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

// runCommand runs a command and returns what it printed.
func runCommand(ctx context.Context, command Command) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, command.Program, command.Args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return string(output), fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return string(output), nil
}

type tailBuffer struct {
	mu   sync.Mutex
	data []byte
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.data = append(b.data, p...)
	if len(b.data) > 8192 {
		b.data = b.data[len(b.data)-8192:]
	}
	return len(p), nil
}
func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.TrimSpace(string(b.data))
}

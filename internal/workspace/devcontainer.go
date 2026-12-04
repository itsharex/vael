package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Devcontainer is what a devcontainer.json asks for: the image or the
// build of the container, its workspace, and the ports to forward.
type Devcontainer struct {
	Path            string
	Root            string
	Name            string
	Image           string
	Dockerfile      string
	Context         string
	ComposeFiles    []string
	Service         string
	WorkspaceFolder string
	RemoteUser      string
	ForwardPorts    []int
	ContainerEnv    map[string]string
	RunArgs         []string
}

// FindDevcontainer reads the devcontainer of a project, if it has one.
func FindDevcontainer(root string) (*Devcontainer, error) {
	for _, name := range []string{
		filepath.Join(".devcontainer", "devcontainer.json"),
		".devcontainer.json",
	} {
		path := filepath.Join(root, name)
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		config, err := ParseDevcontainer(path, data)
		if err != nil {
			return nil, err
		}
		config.Root = root
		return config, nil
	}
	return nil, os.ErrNotExist
}

// ParseDevcontainer reads a devcontainer.json, which may carry comments and
// trailing commas as the format allows.
func ParseDevcontainer(path string, data []byte) (*Devcontainer, error) {
	var raw struct {
		Name              string            `json:"name"`
		Image             string            `json:"image"`
		Build             json.RawMessage   `json:"build"`
		DockerComposeFile json.RawMessage   `json:"dockerComposeFile"`
		Service           string            `json:"service"`
		WorkspaceFolder   string            `json:"workspaceFolder"`
		RemoteUser        string            `json:"remoteUser"`
		ForwardPorts      []json.RawMessage `json:"forwardPorts"`
		AppPort           json.RawMessage   `json:"appPort"`
		ContainerEnv      map[string]string `json:"containerEnv"`
		RunArgs           []string          `json:"runArgs"`
	}
	if err := json.Unmarshal(stripJSONComments(data), &raw); err != nil {
		return nil, fmt.Errorf("devcontainer.json 无法解析：%w", err)
	}
	config := &Devcontainer{
		Path: path, Name: raw.Name, Image: strings.TrimSpace(raw.Image),
		Service: strings.TrimSpace(raw.Service), WorkspaceFolder: strings.TrimSpace(raw.WorkspaceFolder),
		RemoteUser: strings.TrimSpace(raw.RemoteUser), ContainerEnv: raw.ContainerEnv, RunArgs: raw.RunArgs,
	}
	if len(raw.Build) > 0 {
		var object struct {
			Dockerfile string `json:"dockerfile"`
			Context    string `json:"context"`
		}
		var text string
		if json.Unmarshal(raw.Build, &object) == nil && (object.Dockerfile != "" || object.Context != "") {
			config.Dockerfile = strings.TrimSpace(object.Dockerfile)
			config.Context = strings.TrimSpace(object.Context)
		} else if json.Unmarshal(raw.Build, &text) == nil {
			config.Dockerfile = strings.TrimSpace(text)
		}
	}
	if len(raw.DockerComposeFile) > 0 {
		var one string
		var many []string
		if json.Unmarshal(raw.DockerComposeFile, &one) == nil {
			config.ComposeFiles = []string{one}
		} else if json.Unmarshal(raw.DockerComposeFile, &many) == nil {
			config.ComposeFiles = many
		}
	}
	config.ForwardPorts = parseDevcontainerPorts(raw.ForwardPorts)
	if len(raw.AppPort) > 0 {
		var port int
		var text string
		if json.Unmarshal(raw.AppPort, &port) == nil && port > 0 {
			config.ForwardPorts = append(config.ForwardPorts, port)
		} else if json.Unmarshal(raw.AppPort, &text) == nil {
			if number := portOfMapping(text); number > 0 {
				config.ForwardPorts = append(config.ForwardPorts, number)
			}
		}
	}
	config.ForwardPorts = uniquePorts(config.ForwardPorts)
	if config.Image == "" && config.Dockerfile == "" && len(config.ComposeFiles) == 0 {
		return nil, errors.New("devcontainer.json 需要 image、build 或 dockerComposeFile")
	}
	return config, nil
}

// DefaultWorkspaceFolder is where the project is mounted when the config
// does not say.
func (d *Devcontainer) DefaultWorkspaceFolder() string {
	if d.WorkspaceFolder != "" {
		return d.WorkspaceFolder
	}
	root := d.Root
	if root == "" {
		root = filepath.Dir(filepath.Dir(d.Path))
	}
	return "/workspaces/" + filepath.Base(root)
}

func parseDevcontainerPorts(values []json.RawMessage) []int {
	var ports []int
	for _, value := range values {
		var number int
		var text string
		if json.Unmarshal(value, &number) == nil && number > 0 {
			ports = append(ports, number)
			continue
		}
		if json.Unmarshal(value, &text) == nil {
			if number := portOfMapping(text); number > 0 {
				ports = append(ports, number)
			}
		}
	}
	return ports
}

// portOfMapping reads the container port of "8080", "host:container", or
// "host:ip:container".
func portOfMapping(value string) int {
	parts := strings.Split(strings.TrimSpace(value), ":")
	if len(parts) == 0 {
		return 0
	}
	number, err := strconv.Atoi(strings.TrimSpace(parts[len(parts)-1]))
	if err != nil || number <= 0 || number > 65535 {
		return 0
	}
	return number
}

func uniquePorts(ports []int) []int {
	seen := map[int]bool{}
	result := make([]int, 0, len(ports))
	for _, port := range ports {
		if port <= 0 || port > 65535 || seen[port] {
			continue
		}
		seen[port] = true
		result = append(result, port)
	}
	return result
}

// stripJSONComments removes // and /* */ comments and trailing commas, which
// devcontainer.json allows and encoding/json does not.
func stripJSONComments(data []byte) []byte {
	result := make([]byte, 0, len(data))
	inString, escaped := false, false
	for i := 0; i < len(data); i++ {
		ch := data[i]
		if inString {
			result = append(result, ch)
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}
		switch {
		case ch == '"':
			inString = true
			result = append(result, ch)
		case ch == '/' && i+1 < len(data) && data[i+1] == '/':
			for i < len(data) && data[i] != '\n' {
				i++
			}
			if i < len(data) {
				result = append(result, '\n')
			}
		case ch == '/' && i+1 < len(data) && data[i+1] == '*':
			i += 2
			for i+1 < len(data) && !(data[i] == '*' && data[i+1] == '/') {
				i++
			}
			i++
		default:
			result = append(result, ch)
		}
	}
	return removeTrailingCommas(result)
}

func removeTrailingCommas(data []byte) []byte {
	result := make([]byte, 0, len(data))
	inString, escaped := false, false
	for i := 0; i < len(data); i++ {
		ch := data[i]
		if inString {
			result = append(result, ch)
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			result = append(result, ch)
			continue
		}
		if ch == ',' {
			j := i + 1
			for j < len(data) && (data[j] == ' ' || data[j] == '\t' || data[j] == '\r' || data[j] == '\n') {
				j++
			}
			if j < len(data) && (data[j] == '}' || data[j] == ']') {
				continue
			}
		}
		result = append(result, ch)
	}
	return result
}

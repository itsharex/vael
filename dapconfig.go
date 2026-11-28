package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// Debugging: a project keeps its debug configurations as VS Code does, in
// .vscode/launch.json, and the editor runs one of them against the debug adapter
// of its language, which speaks DAP on the port the adapter listens on. Vael does
// not install adapters: one that is not there is said so, with the command that
// installs it.

// launchJSON is the file a project keeps its debug configurations in.
const launchJSON = ".vscode/launch.json"

// dapConfig is a debug configuration as the project wrote it.
type dapConfig struct {
	Name    string
	Type    string
	Request string // "launch" or "attach"
	Program string
	// Body is the configuration as written, which the adapter is sent.
	Body map[string]any
}

// dapAdapter is a debug adapter Vael knows: what it debugs, and how it listens.
type dapAdapter struct {
	Language string
	Type     string
	Name     string
	Command  string
	// Args are what the adapter starts with, where %d is the port it listens
	// on.
	Args []string
	// Install is how the adapter is installed where it is not.
	Install string
}

// debugAdapters are the adapters Vael knows.
var debugAdapters = []dapAdapter{
	{
		Language: "go", Type: "go", Name: "Delve",
		Command: "dlv", Args: []string{"dap", "--listen=127.0.0.1:%d"},
		Install: "go install github.com/go-delve/delve/cmd/dlv@latest",
	},
}

// dapAdapterOf is the adapter of a type of debug configurations.
func dapAdapterOf(kind string) (dapAdapter, bool) {
	for _, adapter := range debugAdapters {
		if adapter.Type == kind {
			return adapter, true
		}
	}
	return dapAdapter{}, false
}

// dapConfigs reads the debug configurations a project brings.
func (a *app) dapConfigs() []dapConfig {
	if a.root == "" {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(a.root, filepath.FromSlash(launchJSON)))
	if err != nil {
		return nil
	}
	return dapConfigsJSON(string(data))
}

// dapConfigsJSON is the configurations of a launch.json, in VS Code's shape: the
// ones of the file, or the one of a file that holds it alone.
func dapConfigsJSON(text string) []dapConfig {
	clean := launchJSONText(text)
	var file struct {
		Configurations []map[string]any `json:"configurations"`
	}
	if json.Unmarshal([]byte(clean), &file) != nil || len(file.Configurations) == 0 {
		var one map[string]any
		if json.Unmarshal([]byte(clean), &one) != nil {
			return nil
		}
		file.Configurations = []map[string]any{one}
	}
	var configs []dapConfig
	for _, body := range file.Configurations {
		text := func(key string) string {
			value, _ := body[key].(string)
			return value
		}
		config := dapConfig{Type: text("type"), Name: text("name"), Request: text("request"), Program: text("program"), Body: body}
		if config.Type == "" {
			continue
		}
		if config.Request == "" {
			config.Request = "launch"
		}
		if config.Name == "" {
			config.Name = config.Type + " · " + config.Request
			if config.Program != "" {
				config.Name = filepath.Base(config.Program)
			}
		}
		configs = append(configs, config)
	}
	return configs
}

// launchJSONText takes from the text of a launch.json what encoding/json reads: the
// comments, and the commas before a bracket or a brace.
func launchJSONText(text string) string {
	var out strings.Builder
	inString, escaped := false, false
	for i := 0; i < len(text); i++ {
		b := text[i]
		if inString {
			out.WriteByte(b)
			if escaped {
				escaped = false
			} else if b == '\\' {
				escaped = true
			} else if b == '"' {
				inString = false
			}
			continue
		}
		if b == '"' {
			inString = true
			out.WriteByte(b)
			continue
		}
		if b == '/' && i+1 < len(text) && text[i+1] == '/' {
			for i+1 < len(text) && text[i+1] != '\n' {
				i++
			}
			continue
		}
		if b == '/' && i+1 < len(text) && text[i+1] == '*' {
			if end := strings.Index(text[i+2:], "*/"); end >= 0 {
				i += end + 3
				continue
			}
			break
		}
		out.WriteByte(b)
	}
	return dropCommas(out.String())
}

// dropCommas removes the commas a bracket or a brace closes.
func dropCommas(text string) string {
	var out strings.Builder
	inString, escaped := false, false
	for i := 0; i < len(text); i++ {
		b := text[i]
		if inString {
			out.WriteByte(b)
			if escaped {
				escaped = false
			} else if b == '\\' {
				escaped = true
			} else if b == '"' {
				inString = false
			}
			continue
		}
		if b == '"' {
			inString = true
			out.WriteByte(b)
			continue
		}
		if b == ',' {
			j := i + 1
			for j < len(text) && (text[j] == ' ' || text[j] == '\t' || text[j] == '\r' || text[j] == '\n') {
				j++
			}
			if j < len(text) && (text[j] == '}' || text[j] == ']') {
				continue
			}
		}
		out.WriteByte(b)
	}
	return out.String()
}

// dapFreePort is a port on this machine nothing listens on.
func dapFreePort() int {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	return port
}

// dapGoConfig is the configuration of a Go project that brings none: the package
// of the project, as `dlv dap` launches it.
func (a *app) dapGoConfig() dapConfig {
	program := a.root
	if a.active() != nil && strings.HasSuffix(a.active().path, ".go") {
		program = filepath.Dir(a.active().path)
	}
	return dapConfig{
		Name: "Go · 当前包", Type: "go", Request: "launch", Program: program,
		Body: map[string]any{
			"name": "Go · 当前包", "type": "go", "request": "launch", "mode": "debug", "program": program,
		},
	}
}

// dapConfigLabel is what the palette and the panel call a configuration.
func dapConfigLabel(config dapConfig) string {
	return fmt.Sprintf("%s（%s）", config.Name, config.Request)
}

// dapExpand replaces the variables VS Code puts in a debug configuration: the
// project, the file that is open, and the environment.
func (a *app) dapExpand(value string) string {
	active := a.active()
	file, dir := "", ""
	if active != nil {
		file = active.path
		dir = filepath.Dir(active.path)
	}
	replacements := []string{
		"${workspaceFolder}", a.root,
		"${workspaceRoot}", a.root,
		"${file}", file,
		"${fileDirname}", dir,
	}
	for i := 0; i+1 < len(replacements); i += 2 {
		value = strings.ReplaceAll(value, replacements[i], replacements[i+1])
	}
	for {
		at := strings.Index(value, "${env:")
		if at < 0 {
			break
		}
		end := strings.Index(value[at:], "}")
		if end < 0 {
			break
		}
		name := value[at+len("${env:") : at+end]
		value = value[:at] + os.Getenv(name) + value[at+end+1:]
	}
	return value
}

// dapExpandBody is a configuration with its variables replaced, as the adapter
// reads it.
func (a *app) dapExpandBody(body map[string]any) map[string]any {
	expanded := make(map[string]any, len(body))
	for key, value := range body {
		switch typed := value.(type) {
		case string:
			expanded[key] = a.dapExpand(typed)
		case []any:
			items := make([]any, len(typed))
			for i, item := range typed {
				if text, ok := item.(string); ok {
					items[i] = a.dapExpand(text)
				} else {
					items[i] = item
				}
			}
			expanded[key] = items
		case map[string]any:
			nested := make(map[string]any, len(typed))
			for name, inner := range typed {
				if text, ok := inner.(string); ok {
					nested[name] = a.dapExpand(text)
				} else {
					nested[name] = inner
				}
			}
			expanded[key] = nested
		default:
			expanded[key] = value
		}
	}
	return expanded
}

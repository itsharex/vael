package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"vael/internal/workspace"
)

// Debugging: a project keeps its debug configurations as VS Code does, in
// .vscode/launch.json, and the editor runs one of them against the debug adapter
// of its language, which speaks DAP on the port the adapter listens on.
//
// Which debuggers there are, and how their tools are installed, is the editor's
// and its plugins': a plugin brings a debugger as it brings a theme, and the
// debugger of a type a plugin contributes takes its place.

// launchJSON is the file a project keeps its debug configurations in.
const launchJSON = ".vscode/launch.json"

// dapConfig is a debug configuration as the project, or an adapter of it, says.
type dapConfig struct {
	Name    string
	Type    string
	Request string // "launch" or "attach"
	Program string
	// Body is the configuration as written, which the adapter is sent.
	Body map[string]any
	// plugin is the plugin whose debugger offers it, if one does.
	plugin string
}

// dapAdapter is a debugger Vael offers: what it debugs, and how it starts.
type dapAdapter struct {
	Language   string
	Extensions []string
	Type       string
	Name       string
	Command    string
	// Args are what the adapter starts with, where %d is the port it listens
	// on.
	Args []string
	// Install is how the tool of the adapter is installed where it is not.
	Install *dapInstall
	// Configurations are the launch.json configurations it offers as defaults.
	Configurations []map[string]any
	// plugin is the plugin that brings it.
	plugin string
}

// dapInstall is how the tool of an adapter is installed: a command the shell runs,
// or a package downloaded and unpacked under the tools directory.
type dapInstall struct {
	Label    string
	Command  string
	Download *workspace.PluginDebuggerDownload
}

// dapConfigs reads the debug configurations a project brings.
func (a *app) dapConfigs() []dapConfig {
	if a.root == "" || a.dapConfigRoot != a.root {
		return nil
	}
	out := make([]dapConfig, 0, len(a.dapConfigCache))
	for _, config := range a.dapConfigCache {
		config.Body = a.dapExpandBody(config.Body)
		if value, ok := config.Body["program"].(string); ok {
			config.Program = value
		}
		out = append(out, config)
	}
	return out
}

// loadDAPConfigs reads project debug configuration through the active core.
func (a *app) loadDAPConfigs() {
	if a.root == "" || a.backend == nil {
		return
	}
	root, generation, backend, ctx := a.root, a.generation, a.backend, a.projectCtx
	a.dapConfigRoot = root
	a.dapConfigCache = nil
	a.dapConfigLoading = true
	path := a.joinPath(root, filepath.FromSlash(launchJSON))
	go func() {
		text, err := backend.Read(ctx, path)
		a.update(func() {
			if generation != a.generation || root != a.root {
				return
			}
			a.dapConfigLoading = false
			if err == nil {
				a.dapConfigCache = dapConfigsJSON(text)
			}
		})
	}()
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

// dapAdapterOf finds the plugin-contributed adapter for a configuration type.
func (a *app) dapAdapterOf(kind string) (dapAdapter, bool) {
	for _, adapter := range a.dapAdapters() {
		if adapter.Type == kind {
			return adapter, true
		}
	}
	return dapAdapter{}, false
}

// dapAdapters are the adapters contributed by enabled plugins, sorted by name.
func (a *app) dapAdapters() []dapAdapter {
	var adapters []dapAdapter
	for _, item := range a.plugins {
		if item == nil || item.disabled || item.err != "" || item.manifest.Name == "" {
			continue
		}
		for _, spec := range item.manifest.Debuggers() {
			goos, _ := a.registryPlatform()
			adapter := dapAdapterFromPlugin(item.manifest.Name, spec, goos)
			replaced := false
			for i, known := range adapters {
				if known.Type == adapter.Type {
					adapters[i] = adapter
					replaced = true
					break
				}
			}
			if !replaced {
				adapters = append(adapters, adapter)
			}
		}
	}
	sort.SliceStable(adapters, func(i, j int) bool { return adapters[i].Name < adapters[j].Name })
	return adapters
}

// dapAdapterFromPlugin reads the adapter of a plugin's debugger.
func dapAdapterFromPlugin(plugin string, spec workspace.PluginDebugger, goos string) dapAdapter {
	if goos == "" {
		goos = runtime.GOOS
	}
	adapter := dapAdapter{
		Language:       firstOf(spec.Languages),
		Extensions:     append([]string(nil), spec.Extensions...),
		Type:           spec.Type,
		Name:           spec.Label,
		Command:        spec.Command,
		Args:           append([]string(nil), spec.Args...),
		plugin:         plugin,
		Configurations: spec.Configurations,
	}
	if install := spec.Install; install != nil {
		adapter.Install = &dapInstall{Label: install.Label, Download: install.Download}
		if install.Command != "" {
			adapter.Install.Command = install.Command
		} else {
			for _, entry := range install.Commands {
				if entry.OS == "" || entry.OS == goos {
					adapter.Install.Command = entry.Command
					break
				}
			}
		}
		if adapter.Install.Label == "" {
			adapter.Install.Label = adapter.Install.Command
		}
	}
	return adapter
}

// firstOf is the first of the values, or "".
func firstOf(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

// dapToolPath is where the tool of an adapter is when the editor downloaded it.
func (a *app) dapToolPath(adapter dapAdapter) string {
	return a.dapToolPathFor(a.environmentInfo, adapter)
}

// dapAdapterCommand is the program of an adapter: the tool the editor downloaded
// when it did, else the one the system finds.
func (a *app) dapAdapterCommand(adapter dapAdapter) string {
	if a.dapToolInstalled[adapter.Type] {
		if path := a.dapToolPath(adapter); path != "" {
			return path
		}
	}
	return adapter.Command
}

// dapTemplateConfigs are the configurations the adapters offer as the defaults of
// a project that brings none, with their variables replaced. A language keeps the
// adapters that debug it; none keeps every adapter.
func (a *app) dapTemplateConfigs(language string) []dapConfig {
	var configs []dapConfig
	seen := map[string]bool{}
	for _, adapter := range a.dapAdapters() {
		if language != "" && adapter.Language != "" && adapter.Language != language {
			continue
		}
		for _, body := range adapter.Configurations {
			name, _ := body["name"].(string)
			if name == "" {
				name = adapter.Name
			}
			if seen[adapter.Type+"\x00"+name] {
				continue
			}
			seen[adapter.Type+"\x00"+name] = true
			filled := map[string]any{}
			for key, value := range body {
				filled[key] = value
			}
			filled["type"] = adapter.Type
			if _, ok := filled["name"]; !ok {
				filled["name"] = name
			}
			if _, ok := filled["request"]; !ok {
				filled["request"] = "launch"
			}
			expanded := a.dapExpandBody(filled)
			request, _ := expanded["request"].(string)
			program, _ := expanded["program"].(string)
			configs = append(configs, dapConfig{
				Name: name, Type: adapter.Type, Request: request, Program: program,
				Body: expanded, plugin: adapter.plugin,
			})
		}
	}
	return configs
}

// dapGoConfig is the configuration of a project that brings none: the package of
// the file that is open, as the adapter of Go launches it.
func (a *app) dapGoConfig() dapConfig {
	program := a.root
	if active := a.active(); active != nil && strings.HasSuffix(active.path, ".go") {
		program = filepath.Dir(active.path)
	}
	body := map[string]any{
		"name": "当前包", "type": "go", "request": "launch", "mode": "debug", "program": program,
	}
	if adapter, ok := a.dapAdapterOf("go"); ok {
		for _, template := range adapter.Configurations {
			if mode, ok := template["mode"].(string); ok && mode != "" {
				body["mode"] = mode
			}
		}
	}
	return dapConfig{Name: "当前包", Type: "go", Request: "launch", Program: program, Body: a.dapExpandBody(body)}
}

// dapLaunchJSON is the launch.json the adapters make for a project that brings
// none: a configuration of each adapter that serves a language of it.
func (a *app) dapLaunchJSON() []byte {
	configs := a.dapTemplateConfigs("")
	if len(configs) == 0 {
		configs = []dapConfig{a.dapGoConfig()}
	}
	list := make([]map[string]any, 0, len(configs))
	for _, config := range configs {
		body := map[string]any{}
		for key, value := range config.Body {
			body[key] = value
		}
		body["name"] = config.Name
		body["type"] = config.Type
		if _, ok := body["request"]; !ok {
			body["request"] = "launch"
		}
		list = append(list, body)
	}
	file := map[string]any{"version": "0.2.0", "configurations": list}
	data, _ := json.MarshalIndent(file, "", "  ")
	return append(data, '\n')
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

// dapConfigLabel is what the palette and the panel call a configuration.
func dapConfigLabel(config dapConfig) string {
	label := fmt.Sprintf("%s（%s）", config.Name, config.Request)
	if config.plugin != "" {
		label += " · " + config.plugin
	}
	return label
}

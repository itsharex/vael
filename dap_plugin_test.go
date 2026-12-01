package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"vael/internal/core"
	"vael/internal/workspace"
)

// pluginWithDebugger is an app with a plugin of the debuggers the test writes, in
// a directory of its own.
func pluginWithDebugger(t *testing.T, manifest string) (*app, chan func()) {
	t.Helper()
	a, queue := testDispatchApp(t)
	dir := t.TempDir()
	a.pluginsDir = dir
	folder := filepath.Join(dir, "godebug")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	a.loadPlugins()
	var found bool
	for _, item := range a.plugins {
		if item.manifest.Name == "Go 调试" {
			found = item.err == ""
		}
	}
	if !found {
		t.Fatalf("plugin was not loaded: %+v", a.plugins)
	}
	return a, queue
}

func TestPluginDebuggerIsAManifestOfData(t *testing.T) {
	manifest := `{
		"name": "Go 调试",
		"version": "1.0.0",
		"api": 1,
		"contributes": {
			"debuggers": [{
				"type": "go",
				"label": "Go (Delve，插件)",
				"languages": ["go"],
				"command": "dlv",
				"args": ["dap", "--listen=127.0.0.1:%d"],
				"install": {"label": "go install github.com/go-delve/delve/cmd/dlv@latest",
					"command": "go install github.com/go-delve/delve/cmd/dlv@latest"},
				"configurations": [
					{"name": "当前包", "request": "launch", "mode": "debug", "program": "${workspaceFolder}"}
				]
			}]
		}
	}`
	a, _ := pluginWithDebugger(t, manifest)
	var manifestOf workspace.PluginManifest
	if err := json.Unmarshal([]byte(manifest), &manifestOf); err != nil {
		t.Fatal(err)
	}
	if err := manifestOf.Check(); err != nil {
		t.Fatalf("a plugin of a debugger alone is not a plugin: %v", err)
	}
	adapter, ok := a.dapAdapterOf("go")
	if !ok {
		t.Fatal("the debugger of the plugin is not known")
	}
	if adapter.Name != "Go (Delve，插件)" || adapter.plugin != "Go 调试" {
		t.Fatalf("adapter: %+v", adapter)
	}
	if adapter.Install == nil || !strings.Contains(adapter.Install.Command, "go install") {
		t.Fatalf("install: %+v", adapter.Install)
	}
}

func TestPluginDebuggerNeedsWhatStartsIt(t *testing.T) {
	for _, test := range []struct {
		name     string
		manifest string
		want     string
	}{
		{"no command", `{"name":"x","api":1,"contributes":{"debuggers":[{"type":"go","label":"Go"}]}}`, "command"},
		{"no download sum", `{"name":"x","api":1,"contributes":{"debuggers":[{"type":"go","label":"Go","command":"dlv","install":{"download":{"url":"https://x"}}}]}}`, "sha256"},
		{"no type", `{"name":"x","api":1,"contributes":{"debuggers":[{"label":"Go","command":"dlv"}]}}`, "type"},
	} {
		var manifest workspace.PluginManifest
		if err := json.Unmarshal([]byte(test.manifest), &manifest); err != nil {
			t.Fatal(err)
		}
		err := manifest.Check()
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Fatalf("%s: %v", test.name, err)
		}
	}
}

func TestDisabledPluginLeavesNoDebugger(t *testing.T) {
	manifest := `{"name":"Go 调试","api":1,"contributes":{"debuggers":[
		{"type":"fakedap","label":"Fake","command":"fake"}]}}`
	a, _ := pluginWithDebugger(t, manifest)
	if _, ok := a.dapAdapterOf("fakedap"); !ok {
		t.Fatal("the debugger is not known")
	}
	a.setPluginDisabled("Go 调试", true)
	a.loadPlugins()
	if _, ok := a.dapAdapterOf("fakedap"); ok {
		t.Fatal("a disabled plugin still brings its debugger")
	}
}

func TestPluginConfigurationsAreTheDefaults(t *testing.T) {
	manifest := `{"name":"Go 调试","api":1,"contributes":{"debuggers":[{
		"type":"godap","label":"Go","command":"dlv","args":["dap"],
		"configurations":[
			{"name":"插件默认","request":"launch","mode":"test","program":"${workspaceFolder}"}
		]}]}}`
	a, _ := pluginWithDebugger(t, manifest)
	a.root = "/proj"
	configs := a.debugConfigsForMenu()
	var found *dapConfig
	for i := range configs {
		if configs[i].Name == "插件默认" {
			found = &configs[i]
		}
	}
	if found == nil {
		t.Fatalf("configs: %+v", configs)
	}
	config := *found
	if config.Type != "godap" || config.Request != "launch" {
		t.Fatalf("config: %+v", config)
	}
	if config.Program != "/proj" || config.Body["program"] != "/proj" {
		t.Fatalf("variables: %+v", config.Body)
	}
	if config.plugin != "Go 调试" {
		t.Fatalf("plugin: %q", config.plugin)
	}
}

func TestLaunchJSONIsWrittenFromTheAdapters(t *testing.T) {
	manifest := `{"name":"Go 调试","api":1,"contributes":{"debuggers":[{
		"type":"godap","label":"Go","command":"dlv",
		"configurations":[{"name":"插件默认","request":"launch","program":"${workspaceFolder}"}]}]}}`
	a, queue := pluginWithDebugger(t, manifest)
	root := t.TempDir()
	a.useProject(core.NewLocal(), nil, root)
	pumpUntil(t, queue, func() bool { return a.entries[a.root] != nil })
	a.dapWriteLaunchJSON()
	path := filepath.Join(root, ".vscode", "launch.json")
	pumpUntil(t, queue, func() bool { _, err := os.Stat(path); return err == nil })
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// The file of the test is the one encoding/json reads, comments aside.
	configs := dapConfigsJSON(string(data))
	if len(configs) == 0 || configs[0].Type != "godap" || configs[0].Program != root {
		t.Fatalf("written: %s", data)
	}
	// A project that brings one keeps it.
	before := string(data)
	a.dapWriteLaunchJSON()
	after, _ := os.ReadFile(path)
	if string(after) != before {
		t.Fatal("an existing launch.json was overwritten")
	}
}

func TestInstallRunsTheCommandOfTheAdapter(t *testing.T) {
	a, queue := testDispatchApp(t)
	root := t.TempDir()
	a.useProject(core.NewLocal(), nil, root)
	pumpUntil(t, queue, func() bool { return a.entries[a.root] != nil })
	adapter := dapAdapter{Type: "go", Name: "Delve", Command: "dlv",
		Install: &dapInstall{Label: "echo installed", Command: "echo installed"}}
	a.dapInstall(adapter)
	pumpUntil(t, queue, func() bool { return a.debugInstallBusy == "" && a.message != "" })
	if !strings.Contains(a.message, "已安装") {
		t.Fatalf("message: %q log %v", a.message, a.debugLog)
	}
	found := false
	for _, line := range a.debugLog {
		if strings.Contains(line, "installed") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the output of the install is not in the panel: %v", a.debugLog)
	}
}

// toolArchive is a zip of the tool the test serves, and the SHA-256 of it.
func toolArchive(t *testing.T, bin, content string) ([]byte, string) {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	file, err := writer.Create(bin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(file, content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buffer.Bytes())
	return buffer.Bytes(), hex.EncodeToString(sum[:])
}

func TestInstallDownloadsTheToolOfTheAdapter(t *testing.T) {
	data, sum := toolArchive(t, "dlv", "#!/bin/sh\necho dlv\n")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data)
	}))
	defer server.Close()

	a, queue := testDispatchApp(t)
	a.toolsDir = t.TempDir()
	a.useProject(core.NewLocal(), nil, t.TempDir())
	pumpUntil(t, queue, func() bool { return a.entries[a.root] != nil })
	adapter := dapAdapter{Type: "go", Name: "Delve", Command: "dlv",
		Install: &dapInstall{Label: "下载", Download: &workspace.PluginDebuggerDownload{
			URL: server.URL + "/${os}-${arch}.zip", SHA256: sum, Bin: "dlv",
		}}}
	a.dapInstall(adapter)
	pumpUntil(t, queue, func() bool { return a.debugInstallBusy == "" && a.message != "" })
	if !strings.Contains(a.message, "已安装") {
		t.Fatalf("message: %q log %v", a.message, a.debugLog)
	}
	tool := filepath.Join(a.toolsDir, "go", "dlv")
	info, err := os.Stat(tool)
	if err != nil {
		t.Fatalf("tool: %v %v", err, a.debugLog)
	}
	if info.Mode()&0o111 == 0 {
		t.Fatal("the downloaded tool is not executable")
	}
	if !strings.HasSuffix(a.dapAdapterCommand(adapter), tool) {
		t.Fatalf("the adapter starts from %q", a.dapAdapterCommand(adapter))
	}

	// A package whose SHA-256 is not the one the debugger says is refused.
	bad := dapAdapter{Type: "go", Name: "Delve", Command: "dlv",
		Install: &dapInstall{Download: &workspace.PluginDebuggerDownload{
			URL: server.URL + "/dlv.zip", SHA256: strings.Repeat("0", 64), Bin: "dlv",
		}}}
	a.dapInstall(bad)
	pumpUntil(t, queue, func() bool { return a.debugInstallBusy == "" && strings.Contains(a.message, "失败") })
	if !strings.Contains(a.message, "校验失败") {
		t.Fatalf("message: %q", a.message)
	}
	_ = time.Now
}

func TestTheExampleDebuggerPluginLoads(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("examples", "plugins", "godebug", "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest workspace.PluginManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if err := manifest.Check(); err != nil {
		t.Fatalf("example: %v", err)
	}
	debuggers := manifest.Debuggers()
	if len(debuggers) != 1 || debuggers[0].Type != "go" || len(debuggers[0].Configurations) < 3 {
		t.Fatalf("debuggers: %+v", debuggers)
	}
	if debuggers[0].Install == nil || !strings.Contains(debuggers[0].Install.Command, "go install") {
		t.Fatalf("install: %+v", debuggers[0].Install)
	}
}

func TestTemplatesFollowTheLanguageOfTheFile(t *testing.T) {
	manifest := `{"name":"Go 调试","api":1,"contributes":{"debuggers":[{
		"type":"godap","label":"Go","command":"dlv","languages":["go"],"extensions":[".go"],
		"configurations":[{"name":"插件默认","request":"launch","program":"${workspaceFolder}"}]},
		{"type":"pydap","label":"Python","command":"debugpy","languages":["python"],"extensions":[".py"],
		"configurations":[{"name":"Python 默认","request":"launch","program":"${file}"}]}]}}`
	a, _ := pluginWithDebugger(t, manifest)
	a.root = "/proj"
	a.tabs = []*fileTab{{path: "/proj/main.py", state: &editor.State{Buffer: editor.NewBuffer("print(1)\n")}}}
	a.selected = 0
	for _, config := range a.debugConfigsForMenu() {
		if config.Type == "godap" {
			t.Fatalf("a Go configuration for a Python file: %+v", config)
		}
	}
	found := false
	for _, config := range a.debugConfigsForMenu() {
		if config.Type == "pydap" {
			found = true
		}
	}
	if !found {
		t.Fatal("the Python debugger is not offered for a Python file")
	}
}

func TestThePanelShowsTheInstalls(t *testing.T) {
	a, _ := pluginWithDebugger(t, `{"name":"Go 调试","api":1,"contributes":{"debuggers":[{"type":"go","label":"Go (Delve)","languages":["go"],"command":"dlv","install":{"command":"go install github.com/go-delve/delve/cmd/dlv@latest"}}]}}`)
	a.root = t.TempDir()
	a.showBottom, a.bottomTab = true, "debug"
	a.debugInstallOpen = true
	tt := ui.NewTester(a.view, 1280, 840)
	tt.Frame()
	shown := tt.Texts()
	want := map[string]bool{"调试工具": false, "Go (Delve)": false}
	for _, text := range shown {
		if _, ok := want[text]; ok {
			want[text] = true
		}
	}
	for text, found := range want {
		if !found {
			t.Fatalf("%q is not drawn: %v", text, shown)
		}
	}
}

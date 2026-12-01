package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"vael/internal/core"
	"vael/internal/workspace"
)

// TestLSPHelper is the language server the test in lsp_test.go starts: a
// process that speaks LSP on its standard input and output, and answers
// what the editor asks of it. It does nothing unless the test asked for it
// by name.
func TestLSPHelper(t *testing.T) {
	if os.Getenv("VAEL_LSP_SERVER") == "" {
		return
	}
	in := bufio.NewReader(os.Stdin)
	out := os.Stdout
	root := ""
	write := func(value any) {
		data, _ := json.Marshal(value)
		fmt.Fprintf(out, "Content-Length: %d\r\n\r\n%s", len(data), data)
	}
	answer := func(id *int, result any) {
		if id == nil {
			return
		}
		write(map[string]any{"jsonrpc": "2.0", "id": *id, "result": result})
	}
	for {
		// A message is framed by a header holding its length.
		length := 0
		for {
			line, err := in.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimSpace(line)
			if line == "" {
				break
			}
			if key, value, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(key), "content-length") {
				length, _ = strconv.Atoi(strings.TrimSpace(value))
			}
		}
		body := make([]byte, length)
		if _, err := io.ReadFull(in, body); err != nil {
			return
		}
		var message struct {
			ID     *int            `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(body, &message) != nil {
			continue
		}
		switch message.Method {
		case "initialize":
			var params struct {
				RootURI string `json:"rootUri"`
			}
			json.Unmarshal(message.Params, &params)
			if strings.HasPrefix(params.RootURI, "file://") {
				root = params.RootURI[len("file://"):]
			}
			answer(message.ID, map[string]any{
				"capabilities": map[string]any{
					"positionEncoding":           "utf-16",
					"hoverProvider":              true,
					"completionProvider":         map[string]any{},
					"definitionProvider":         true,
					"documentFormattingProvider": true,
				},
				"serverInfo": map[string]any{"name": "Fake", "version": "1"},
			})
		case "textDocument/didOpen":
			var params struct {
				TextDocument struct {
					URI string `json:"uri"`
				} `json:"textDocument"`
			}
			json.Unmarshal(message.Params, &params)
			write(map[string]any{
				"jsonrpc": "2.0", "method": "textDocument/publishDiagnostics",
				"params": map[string]any{
					"uri":     params.TextDocument.URI,
					"version": 1,
					"diagnostics": []any{map[string]any{
						"range":    map[string]any{"start": map[string]int{"line": 0, "character": 0}, "end": map[string]int{"line": 0, "character": 7}},
						"severity": 1,
						"message":  "假的错误",
						"source":   "fake",
					}},
				},
			})
		case "textDocument/completion":
			answer(message.ID, map[string]any{"items": []any{
				map[string]any{"label": "println", "kind": 3, "detail": "func(a ...any)"},
				map[string]any{"label": "print", "kind": 3, "detail": "func(a ...any)"},
			}})
		case "textDocument/hover":
			answer(message.ID, map[string]any{
				"contents": map[string]any{"kind": "markdown", "value": "`println(a ...any)`"},
			})
		case "textDocument/formatting":
			answer(message.ID, []any{map[string]any{
				"range":   map[string]any{"start": map[string]int{"line": 0, "character": 0}, "end": map[string]int{"line": 0, "character": 0}},
				"newText": "// 已格式化\n",
			}})
		case "textDocument/codeAction":
			var params struct {
				TextDocument struct {
					URI string `json:"uri"`
				} `json:"textDocument"`
			}
			json.Unmarshal(message.Params, &params)
			answer(message.ID, []any{
				map[string]any{
					"title": "改成 println",
					"kind":  "quickfix",
					"edit": map[string]any{"changes": map[string]any{
						params.TextDocument.URI: []any{map[string]any{
							"range":   map[string]any{"start": map[string]int{"line": 2, "character": 5}, "end": map[string]int{"line": 2, "character": 9}},
							"newText": "println",
						}},
					}},
				},
				map[string]any{"title": "来一条命令", "command": map[string]any{"command": "fake.run", "arguments": []any{1}}},
				nil,
			})
		case "textDocument/references":
			var params struct {
				TextDocument struct {
					URI string `json:"uri"`
				} `json:"textDocument"`
			}
			json.Unmarshal(message.Params, &params)
			answer(message.ID, []any{
				map[string]any{
					"uri":   params.TextDocument.URI,
					"range": map[string]any{"start": map[string]int{"line": 2, "character": 5}, "end": map[string]int{"line": 2, "character": 9}},
				},
			})
		case "workspace/executeCommand":
			answer(message.ID, nil)
		case "textDocument/definition":
			answer(message.ID, map[string]any{
				"uri":   "file://" + root + "/other.go",
				"range": map[string]any{"start": map[string]int{"line": 2, "character": 4}},
			})
		case "shutdown":
			answer(message.ID, nil)
		case "exit":
			return
		}
	}
}

// lspTestApp is an app with the fake language server turned on for Go.
func lspTestApp(t *testing.T, root string) (*app, chan func()) {
	t.Helper()
	a, queue := testDispatchApp(t)
	command := "VAEL_LSP_SERVER=1 " + os.Args[0] + " -test.run=TestLSPHelper"
	var goPlugin workspace.PluginManifest
	if err := json.Unmarshal([]byte(`{"name":"test-go","api":1,"contributes":{"languageServers":[{"language":"go","name":"gopls","command":"gopls","extensions":[".go"]}]}}`), &goPlugin); err != nil {
		t.Fatal(err)
	}
	a.plugins = append(a.plugins, &plugin{manifest: goPlugin})
	a.lspSet = lspSettings{Languages: map[string]lspSetting{
		"go":         {Enabled: true, Command: command},
		"typescript": {Enabled: false, Command: "typescript-language-server --stdio"},
	}}
	a.lspOn = map[string]bool{"go": true}
	a.lspCmd = map[string]*string{}
	a.section = "files"
	a.useProject(core.NewLocal(), nil, root)
	pumpUntil(t, queue, func() bool { return len(a.entries[a.root]) > 0 })
	return a, queue
}

func pumpLSPDiagnostics(t *testing.T, queue chan func(), a *app, tab *fileTab) {
	t.Helper()
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	for len(tab.state.Diagnostics()) == 0 {
		select {
		case fn := <-queue:
			fn()
		case <-timeout.C:
			if session := a.lsps["go"]; session != nil {
				status, err, problems := session.state()
				t.Fatalf("LSP diagnostics did not arrive: status=%q error=%q problems=%d command=%q", status, err, problems, a.lspSet.Languages["go"].Command)
			}
			t.Fatalf("LSP diagnostics did not arrive: no Go session; command=%q", a.lspSet.Languages["go"].Command)
		}
	}
}

// pumpTexts runs the editor and the work it queued until the window shows
// the text, which the answers of a server arrive asynchronously as.
func pumpTexts(t *testing.T, queue chan func(), tt *ui.Tester, text string) bool {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for drained := false; !drained; {
			select {
			case fn := <-queue:
				fn()
			default:
				drained = true
			}
		}
		tt.Frame()
		for _, shown := range tt.Texts() {
			if shown == text {
				return true
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

func TestTheLanguageServerAnswersTheEditor(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(root+"/main.go", []byte("package main\n\nfunc main() {\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/other.go", []byte("package main\n\nvar target = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a, queue := lspTestApp(t, root)
	a.openFile(root + "/main.go")
	pumpUntil(t, queue, func() bool { return a.tabOf(root+"/main.go") != nil })
	tab := a.tabOf(root + "/main.go")

	// The server starts with the file, and tells of what it found.
	pumpLSPDiagnostics(t, queue, a, tab)
	diagnostics := tab.state.Diagnostics()
	if diagnostics[0].Message != "假的错误" || diagnostics[0].Source != "fake" {
		t.Fatalf("diagnostics: %+v", diagnostics)
	}
	if session := a.lspCurrent(); session == nil || a.lspStatus() == "" {
		t.Fatalf("no server: %+v", session)
	}

	// Completions come to the editor's list, from what the server said.
	a.lspComplete(tab, editor.CompletionRequest{Offset: 4, Version: tab.state.Buffer.Version()})
	tt := ui.NewTester(a.view, 1280, 840)
	if !pumpTexts(t, queue, tt, "println") {
		t.Fatalf("the completions are not drawn: %v", tt.Texts())
	}

	// Formatting puts what the server said in the buffer, in one change.
	before := tab.state.Buffer.String()
	a.lspFormat()
	pumpUntil(t, queue, func() bool {
		return strings.HasPrefix(tab.state.Buffer.String(), "// 已格式化")
	})
	if tab.state.Buffer.String() == before {
		t.Fatal("the document was not formatted")
	}

	// A definition opens the file the server names, at the place.
	a.defineAt(tab, 4)
	pumpUntil(t, queue, func() bool { return a.tabOf(root+"/other.go") != nil })
	target := a.tabOf(root + "/other.go")
	if target == nil || target.state == nil {
		t.Fatal("the definition did not open")
	}
	if pos := target.state.CursorPos(); pos.Line != 2 || pos.Col != 4 {
		t.Fatalf("the caret is at %+v", pos)
	}
}

func TestPluginLanguageServerAnswersTheEditor(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(root+"/main.zig", []byte("const std = @import(\"std\");\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a, queue := lspTestApp(t, root)
	var manifest workspace.PluginManifest
	if err := json.Unmarshal([]byte(`{"name":"zig-lsp","api":1,"contributes":{"languageServers":[{"language":"zig","name":"zls","command":"VAEL_LSP_SERVER=1 `+os.Args[0]+` -test.run=TestLSPHelper","extensions":[".zig"]}]}}`), &manifest); err != nil {
		t.Fatal(err)
	}
	a.plugins = append(a.plugins, &plugin{manifest: manifest})
	a.lspSet.Languages["zig"] = lspSetting{Enabled: true, Command: manifest.Contributes.LanguageServers[0].Command}
	a.bindLSPSettings()
	a.openFile(root + "/main.zig")
	pumpUntil(t, queue, func() bool {
		tab := a.tabOf(root + "/main.zig")
		return tab != nil && len(tab.state.Diagnostics()) > 0
	})
	tab := a.tabOf(root + "/main.zig")
	if tab == nil || len(tab.state.Diagnostics()) == 0 || tab.state.Diagnostics()[0].Message != "假的错误" {
		t.Fatalf("plugin language server diagnostics: %+v", tab)
	}
	if server := a.lspServerFor(tab.path); server == nil || server.Name != "zls" {
		t.Fatalf("plugin language server was not selected: %+v", server)
	}
}

func TestTheLanguageServersOpenFromTheBar(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(root+"/main.go", []byte("package main\n\nfunc main() {\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a, queue := lspTestApp(t, root)
	a.sidebar = true
	a.openFile(root + "/main.go")
	pumpUntil(t, queue, func() bool { return a.tabOf(root+"/main.go") != nil })
	tab := a.tabOf(root + "/main.go")
	pumpLSPDiagnostics(t, queue, a, tab)

	tt := ui.NewTester(a.view, 1280, 840)
	tt.Frame()
	if err := tt.Click("语言服务器"); err != nil {
		t.Fatal(err)
	}
	if !a.lspMenuOpen {
		t.Fatal("the panel of the language servers did not open")
	}
	tt.Frame()
	for _, text := range []string{"语言服务器", "1 个在运行 · 1 问题", "go · 就绪 · 1 问题"} {
		found := false
		for _, shown := range tt.Texts() {
			if shown == text {
				found = true
			}
		}
		if !found {
			t.Fatalf("%q is not drawn: %v", text, tt.Texts())
		}
	}
	// A row goes to the settings of the servers.
	if err := tt.Click("gopls"); err != nil {
		t.Fatal(err)
	}
	if !a.settingsOpen || a.settingsSection != settingsLSP {
		t.Fatalf("the settings did not open: %v %q", a.settingsOpen, a.settingsSection)
	}
}

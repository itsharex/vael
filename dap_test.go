package main

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"vael/internal/core"
	"vael/internal/workspace"
)

// TestDAPHelper is the debug adapter the test in dap_test.go starts: it speaks DAP
// on the port the editor asks it for, as DLV does, and shows a program that stops on
// a breakpoint.
func TestDAPHelper(t *testing.T) {
	if os.Getenv("VAEL_DAP_TEST") == "" {
		return
	}
	// The port is the last of the arguments, after "--".
	port := 0
	for i, arg := range os.Args {
		if arg == "--" && i+1 < len(os.Args) {
			port, _ = strconv.Atoi(os.Args[i+1])
		}
	}
	if port == 0 {
		return
	}
	listener, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return
	}
	defer listener.Close()
	conn, err := listener.Accept()
	if err != nil {
		return
	}
	defer conn.Close()
	file := os.Getenv("VAEL_DAP_FILE")
	in := bufio.NewReader(conn)
	write := func(value any) {
		data, err := json.Marshal(value)
		if err != nil {
			return
		}
		head := "Content-Length: " + strconv.Itoa(len(data)) + "\r\n\r\n"
		_, _ = conn.Write(append([]byte(head), data...))
	}
	for {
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
			key, value, _ := strings.Cut(line, ":")
			if strings.EqualFold(key, "Content-Length") {
				length, _ = strconv.Atoi(strings.TrimSpace(value))
			}
		}
		body := make([]byte, length)
		if _, err := io.ReadFull(in, body); err != nil {
			return
		}
		var request struct {
			Seq     int    `json:"seq"`
			Command string `json:"command"`
		}
		if json.Unmarshal(body, &request) != nil {
			continue
		}
		answer := func(result map[string]any) {
			message := map[string]any{"type": "response", "seq": 1, "request_seq": request.Seq, "command": request.Command, "success": true}
			if result != nil {
				message["body"] = result
			}
			write(message)
		}
		switch request.Command {
		case "initialize":
			answer(map[string]any{"supportsConfigurationDoneRequest": true})
		case "launch":
			answer(nil)
			write(map[string]any{"type": "event", "seq": 2, "event": "initialized"})
		case "setBreakpoints":
			answer(map[string]any{"breakpoints": []any{map[string]any{"verified": true, "line": 4}}})
		case "configurationDone":
			answer(nil)
			write(map[string]any{"type": "event", "seq": 3, "event": "stopped",
				"body": map[string]any{"reason": "breakpoint", "threadId": 1}})
		case "threads":
			answer(map[string]any{"threads": []any{map[string]any{"id": 1, "name": "main"}}})
		case "stackTrace":
			answer(map[string]any{"totalFrames": 1, "stackFrames": []any{map[string]any{
				"id": 7, "name": "main.main", "line": 4, "source": map[string]any{"path": file, "name": "main.go"},
			}}})
		case "scopes":
			answer(map[string]any{"scopes": []any{map[string]any{"name": "Locals", "variablesReference": 9}}})
		case "variables":
			answer(map[string]any{"variables": []any{
				map[string]any{"name": "n", "value": "42", "type": "int"},
			}})
		case "continue":
			answer(nil)
			write(map[string]any{"type": "event", "seq": 4, "event": "terminated"})
		case "disconnect":
			answer(nil)
			return
		default:
			answer(nil)
		}
	}
}

func TestLaunchJSONReadsConfigurations(t *testing.T) {
	text := `{
		// 注释
		"version": "0.2.0",
		"configurations": [
			{
				"name": "调试 main",
				"type": "go",
				"request": "launch",
				"mode": "debug",
				"program": "${workspaceFolder}",
			},
		],
	}`
	configs := dapConfigsJSON(text)
	if len(configs) != 1 {
		t.Fatalf("configs: %+v", configs)
	}
	config := configs[0]
	if config.Name != "调试 main" || config.Type != "go" || config.Request != "launch" {
		t.Fatalf("config: %+v", config)
	}
	if config.Program != "${workspaceFolder}" {
		t.Fatalf("program: %q", config.Program)
	}
}

func TestDAPHeadReadsFrames(t *testing.T) {
	body := []byte(`{"type":"event"}`)
	frame := "Content-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n" + string(body)
	length, rest, whole := dapHead([]byte(frame))
	if !whole || length != len(body) || string(rest) != string(body) {
		t.Fatalf("frame: %d %q %v", length, rest, whole)
	}
	// DLV writes the blank line of a header with \n alone.
	loose := "Content-Length: " + strconv.Itoa(len(body)) + "\n\n" + string(body)
	length, rest, whole = dapHead([]byte(loose))
	if !whole || length != len(body) || string(rest) != string(body) {
		t.Fatalf("loose frame: %d %q %v", length, rest, whole)
	}
	if _, _, whole := dapHead([]byte("Content-Length: 90\r\n")); whole {
		t.Fatal("an incomplete header is whole")
	}
}

func TestDebugSessionStopsAtBreakpoint(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "main.go")
	source := "package main\n\nfunc main() {\n\tn := 1\n\t_ = n\n}\n"
	if err := os.WriteFile(file, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	os.Setenv("VAEL_DAP_TEST", "1")
	os.Setenv("VAEL_DAP_FILE", file)
	defer os.Unsetenv("VAEL_DAP_TEST")

	// The adapter of the test is the test binary itself, which starts a session on
	// the port the editor chose.
	a, queue := testDispatchApp(t)
	var manifest workspace.PluginManifest
	manifestJSON := `{"name":"test-fake-dap","api":1,"contributes":{"debuggers":[{"type":"fakedap","label":"Fake","languages":["go"],"extensions":[".go"],"command":` + strconv.Quote(os.Args[0]) + `,"args":["-test.run=TestDAPHelper","--","%d"]}]}}`
	if err := json.Unmarshal([]byte(manifestJSON), &manifest); err != nil {
		t.Fatal(err)
	}
	a.plugins = append(a.plugins, &plugin{manifest: manifest, app: a})
	a.useProject(core.NewLocal(), nil, root)
	pumpUntil(t, queue, func() bool { return len(a.entries[a.root]) > 0 })

	a.toggleBreakpoint(file, 3)
	a.dapStart(dapConfig{Name: "Fake", Type: "fakedap", Request: "launch",
		Body: map[string]any{"name": "Fake", "type": "fakedap", "request": "launch"}})

	pumpUntil(t, queue, func() bool {
		return a.debug != nil && a.debug.stopped && len(a.debug.frames) > 0 && len(a.debug.variables) > 0
	})
	session := a.debug
	if session.reason != "breakpoint" {
		t.Fatalf("reason: %q", session.reason)
	}
	if frame := session.frames[0]; frame.Source.Path != file || frame.Line != 4 {
		t.Fatalf("frame: %+v", frame)
	}
	if variable := session.variables[0]; variable.Name != "n" || variable.Value != "42" {
		t.Fatalf("variable: %+v", variable)
	}
	// The editor shows the line the program stopped at.
	if a.debugPath != file || a.debugLine != 3 {
		t.Fatalf("stopped at %q:%d", a.debugPath, a.debugLine)
	}
	pumpUntil(t, queue, func() bool { return a.tabOf(file) != nil })
	tab := a.tabOf(file)
	if tab == nil || len(tab.state.GutterMarks) != 1 || tab.state.GutterMarks[0].Line != 3 {
		t.Fatalf("gutter marks: %+v", tab)
	}
	if len(tab.state.LineBackgrounds) != 1 || tab.state.LineBackgrounds[0].First != 3 {
		t.Fatalf("stopped line: %+v", tab.state.LineBackgrounds)
	}

	// Continue ends the program, and the session with it.
	session.resume()
	pumpUntil(t, queue, func() bool { return a.debug == nil })
}

func TestBreakpointsAreKeptByFile(t *testing.T) {
	a, _ := testDispatchApp(t)
	file := "/proj/main.go"
	a.toggleBreakpoint(file, 4)
	a.toggleBreakpoint(file, 8)
	a.toggleBreakpoint(file, 4)
	lines := a.debugBreakLines(file)
	if len(lines) != 1 || lines[0] != 8 {
		t.Fatalf("lines: %v", lines)
	}
	if len(a.debugBreaks[file]) != 1 {
		t.Fatalf("breaks: %v", a.debugBreaks)
	}
}

func TestDebugPanelShowsTheStoppedProgram(t *testing.T) {
	a := newApp()
	defer a.shutdown()
	a.root = t.TempDir()
	file := filepath.Join(a.root, "main.go")
	a.tabs = []*fileTab{{path: file, state: &editor.State{Buffer: editor.NewBuffer("package main\n\nfunc main() {\n}\n")}}}
	a.selected = 0
	a.showBottom, a.bottomTab = true, "debug"
	a.debugPath, a.debugLine = file, 2
	a.debug = &dapSession{
		app: a, config: dapConfig{Name: "Go", Type: "go"}, name: "Go",
		stopped: true, reason: "breakpoint", threadID: 1,
		frames: []dapFrame{{ID: 7, Name: "main.main", Line: 4,
			Source: struct {
				Name string `json:"name"`
				Path string `json:"path"`
			}{Name: "main.go", Path: file}}},
		scopes:    []dapScope{{Name: "Locals", Reference: 9}},
		variables: []dapVariable{{Name: "n", Value: "42", Type: "int"}},
	}
	tt := ui.NewTester(a.view, 1280, 840)
	tt.Frame()
	shown := tt.Texts()
	for _, want := range []string{"main.main", "n", "42", "已暂停 · breakpoint"} {
		found := false
		for _, text := range shown {
			if text == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("%q is not drawn: %v", want, shown)
		}
	}
}

func TestDebugConfigExpandsVariables(t *testing.T) {
	a := newApp()
	a.root = "/proj"
	a.tabs = []*fileTab{{path: "/proj/cmd/app/main.go", state: &editor.State{Buffer: editor.NewBuffer("package main\n")}}}
	a.selected = 0
	os.Setenv("VAEL_DAP_TEST_ENV", "from-env")
	defer os.Unsetenv("VAEL_DAP_TEST_ENV")
	body := a.dapExpandBody(map[string]any{
		"program": "${workspaceFolder}",
		"cwd":     "${fileDirname}",
		"args":    []any{"${file}", "plain"},
		"env":     map[string]any{"TOKEN": "${env:VAEL_DAP_TEST_ENV}"},
	})
	if body["program"] != "/proj" || body["cwd"] != "/proj/cmd/app" {
		t.Fatalf("body: %+v", body)
	}
	args := body["args"].([]any)
	if args[0] != "/proj/cmd/app/main.go" || args[1] != "plain" {
		t.Fatalf("args: %v", args)
	}
	if env := body["env"].(map[string]any); env["TOKEN"] != "from-env" {
		t.Fatalf("env: %v", env)
	}
}

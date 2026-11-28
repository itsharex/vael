package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"vael/internal/core"
)

// TestDebugLiveWithDelve debugs a Go program with the dlv on the machine, as VS
// Code's Go extension would: it is skipped unless VAEL_DAP_LIVE is set, as it needs
// dlv (go install github.com/go-delve/delve/cmd/dlv@latest).
func TestDebugLiveWithDelve(t *testing.T) {
	if os.Getenv("VAEL_DAP_LIVE") == "" {
		t.Skip("set VAEL_DAP_LIVE=1 to debug with dlv")
	}
	root := t.TempDir()
	files := map[string]string{
		"go.mod": "module demo\n\ngo 1.21\n",
		"main.go": `package main

func add(a, b int) int {
	sum := a + b
	return sum
}

func main() {
	total := add(2, 3)
	println(total)
}
`,
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, queue := testDispatchApp(t)
	a.useProject(core.NewLocal(), nil, root)
	pumpUntil(t, queue, func() bool { return len(a.entries[a.root]) > 0 })

	// The breakpoint of the sum, which the program reaches after it starts.
	a.toggleBreakpoint(filepath.Join(root, "main.go"), 3)
	a.dapStart(a.dapGoConfig())

	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		for drained := false; !drained; {
			select {
			case fn := <-queue:
				fn()
			default:
				drained = true
			}
		}
		session := a.debug
		if session == nil {
			break
		}
		if session.stopped && len(session.frames) > 0 && len(session.variables) > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	session := a.debug
	if session == nil {
		t.Fatalf("the session ended: %v %q", a.debugLog, a.message)
	}
	if !session.stopped || len(session.frames) == 0 {
		t.Fatalf("the program did not stop: %v %q", a.debugLog, a.message)
	}
	frame := session.frames[0]
	if filepath.Base(frame.Source.Path) != "main.go" {
		t.Fatalf("frame: %+v", frame)
	}
	found := false
	for _, variable := range session.variables {
		if variable.Name == "sum" || variable.Name == "a" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no argument of add in the scope: %+v", session.variables)
	}
	t.Logf("stopped at %s:%d · %v", frame.Source.Path, frame.Line, a.debugLog)

	// A step over runs the line the program stopped at.
	session.step("next")
	time.Sleep(2 * time.Second)
	for drained := false; !drained; {
		select {
		case fn := <-queue:
			fn()
		default:
			drained = true
		}
	}
	a.debugStop()
}

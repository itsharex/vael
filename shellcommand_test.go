package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestShellCommandText covers the launcher of each system: a script that
// runs the editor with --new-window, and a macOS app started through open.
func TestShellCommandText(t *testing.T) {
	linux := shellCommandText("/opt/Vael/vael", "linux", "")
	for _, want := range []string{shellCommandMarker, "exec '/opt/Vael/vael' --new-window \"$@\""} {
		if !strings.Contains(linux, want) {
			t.Fatalf("the Linux launcher lacks %q:\n%s", want, linux)
		}
	}
	mac := shellCommandText("/Applications/Vael.app/Contents/MacOS/Vael", "darwin", "/Applications/Vael.app")
	if !strings.Contains(mac, `open -n '/Applications/Vael.app' --args --new-window --cwd "$PWD" "$@"`) {
		t.Fatalf("the macOS launcher:\n%s", mac)
	}
	win := shellCommandText(`C:\Vael\Vael.exe`, "windows", "")
	if !strings.Contains(win, `start "" "C:\Vael\Vael.exe" --new-window %*`) {
		t.Fatalf("the Windows launcher:\n%s", win)
	}
}

// TestShellCommandInstallsAndUninstalls writes the launcher under a
// temporary home, and refuses to take over a command of another program.
func TestShellCommandInstallsAndUninstalls(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	a := newApp()
	defer a.shutdown()

	path, err := shellCommandPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n# another program\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	a.installShellCommand()
	data, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(data), shellCommandMarker) {
		t.Fatalf("a foreign command was taken over: %q %v", data, err)
	}
	a.uninstallShellCommand()
	if _, err := os.Stat(path); err != nil {
		t.Fatal("a foreign command was removed")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	a.installShellCommand()
	if !a.shellCommandInstalled() {
		t.Fatal("the command was not installed")
	}
	data, err = os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "--new-window") {
		t.Fatalf("the installed command: %q %v", data, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("the command is not executable: %v %v", info, err)
	}
	a.uninstallShellCommand()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the command stayed: %v", err)
	}
}

package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

// TestDevcontainerIsReadAsTheFormatAllows covers the comments, the trailing
// commas, the ports and the workspace folder of a devcontainer.json.
func TestDevcontainerIsReadAsTheFormatAllows(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".devcontainer")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	text := `{
		// The name the editor shows.
		"name": "Demo",
		"image": "golang:1.24",
		"forwardPorts": [8080, "127.0.0.1:5432", 8080,],
		"containerEnv": {"APP_ENV": "dev"},
	}`
	if err := os.WriteFile(filepath.Join(dir, "devcontainer.json"), []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
	config, err := FindDevcontainer(root)
	if err != nil {
		t.Fatal(err)
	}
	if config.Name != "Demo" || config.Image != "golang:1.24" {
		t.Fatalf("config: %+v", config)
	}
	if len(config.ForwardPorts) != 2 || config.ForwardPorts[0] != 8080 || config.ForwardPorts[1] != 5432 {
		t.Fatalf("ports: %+v", config.ForwardPorts)
	}
	if config.ContainerEnv["APP_ENV"] != "dev" {
		t.Fatalf("env: %+v", config.ContainerEnv)
	}
	if got := config.DefaultWorkspaceFolder(); got != "/workspaces/"+filepath.Base(root) {
		t.Fatalf("workspace folder %q", got)
	}
}

// TestDevcontainerReadsABuild covers a build of a Dockerfile, whose paths are
// relative to the context of the devcontainer.
func TestDevcontainerReadsABuild(t *testing.T) {
	config, err := ParseDevcontainer("/project/.devcontainer/devcontainer.json", []byte(`{
		"build": {"dockerfile": "Dockerfile", "context": ".."},
		"workspaceFolder": "/src",
		"appPort": 3000
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if config.Dockerfile != "Dockerfile" || config.Context != ".." {
		t.Fatalf("build: %+v", config)
	}
	if config.DefaultWorkspaceFolder() != "/src" {
		t.Fatalf("workspace folder %q", config.DefaultWorkspaceFolder())
	}
	if len(config.ForwardPorts) != 1 || config.ForwardPorts[0] != 3000 {
		t.Fatalf("ports: %+v", config.ForwardPorts)
	}
}

func TestDevcontainerNeedsASource(t *testing.T) {
	if _, err := ParseDevcontainer("/p/devcontainer.json", []byte(`{"name": "Nothing"}`)); err == nil {
		t.Fatal("a devcontainer without image, build or compose was accepted")
	}
}

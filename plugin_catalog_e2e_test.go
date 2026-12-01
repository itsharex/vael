package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui/editor"
	"vael/internal/workspace"
)

// TestRepositoryPluginCatalogInstallsAndLoads exercises every market plugin
// through archive extraction, manifest validation and the normal plugin loader.
func TestRepositoryPluginCatalogInstallsAndLoads(t *testing.T) {
	manifests, err := filepath.Glob(filepath.Join("plugins", "*", "*", "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(manifests) == 0 {
		t.Fatal("no repository plugin manifests found")
	}

	a := newApp()
	defer a.shutdown()
	a.pluginsDir = t.TempDir()

	seen := make(map[string]bool)
	for _, manifestPath := range manifests {
		data, err := os.ReadFile(manifestPath)
		if err != nil {
			t.Fatal(err)
		}
		var manifest workspace.PluginManifest
		if err := json.Unmarshal(data, &manifest); err != nil {
			t.Fatalf("%s: %v", manifestPath, err)
		}
		if seen[manifest.Name] {
			t.Fatalf("duplicate plugin ID %q", manifest.Name)
		}
		seen[manifest.Name] = true

		archive := pluginCatalogArchive(t, filepath.Dir(manifestPath))
		if err := a.installPluginPackageExpected(archive, manifestPath, manifest.Name, manifest.Version); err != nil {
			t.Fatalf("install %s (%s): %v", manifest.Name, manifestPath, err)
		}
	}

	if len(a.plugins) != len(manifests) {
		t.Fatalf("loaded %d plugins; catalog has %d", len(a.plugins), len(manifests))
	}
	for _, item := range a.plugins {
		if item.err != "" {
			t.Errorf("plugin %s failed to load: %s", item.manifest.Name, item.err)
		}
	}
	if got := len(a.lspServers()); got == 0 {
		t.Error("no language server contributions were loaded")
	}
	if got := len(a.dapAdapters()); got == 0 {
		t.Error("no debugger contributions were loaded")
	}
	if a.pluginTheme("github-dark") == nil && a.pluginTheme("github-plugin-dark") == nil {
		t.Error("the color theme contribution was not loaded")
	}
	if len(a.pluginIconThemes) == 0 {
		t.Error("no file icon themes were loaded")
	}
	if language := a.languageForFile(".env"); language == nil || language.Name != "Dotenv" {
		t.Fatalf("Dotenv grammar was not selected: %+v", language)
	} else {
		tokens, _ := language.Tokenizer.Tokenize("API_KEY='secret' # local", 0, nil)
		kinds := make(map[editor.TokenKind]bool)
		for _, token := range tokens {
			kinds[token.Kind] = true
		}
		for _, kind := range []editor.TokenKind{editor.TokenProperty, editor.TokenString, editor.TokenComment} {
			if !kinds[kind] {
				t.Errorf("Dotenv tokenizer did not produce token kind %d: %+v", kind, tokens)
			}
		}
	}
	if commands := a.pluginCommands(); len(commands) == 0 {
		t.Error("no command plugin was loaded")
	}
}

func pluginCatalogArchive(t *testing.T, dir string) []byte {
	t.Helper()
	var out bytes.Buffer
	archive := zip.NewWriter(&out)
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		file, err := archive.Create(filepath.ToSlash(name))
		if err != nil {
			return err
		}
		input, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(file, input)
		closeErr := input.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

package main

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

// DAP adapters and their file types are contributed by plugins.

// dapLanguageOf resolves a file to a DAP language without consulting the LSP
// registry. DAP adapters describe languages they debug; this map describes the
// file extensions Vael associates with those languages.
func (a *app) dapLanguageOf(path string) string {
	extension := strings.ToLower(filepath.Ext(path))
	for _, adapter := range a.dapAdapters() {
		for _, ext := range adapter.Extensions {
			if strings.EqualFold(ext, extension) {
				return adapter.Language
			}
		}
	}
	for _, server := range a.lspServers() {
		for _, ext := range server.Extensions {
			if strings.EqualFold(ext, extension) {
				return server.Language
			}
		}
	}
	if language := editor.LanguageFor(path); language != nil {
		name := strings.ToLower(language.Name)
		switch name {
		case "c++":
			name = "cpp"
		case "c#":
			name = "csharp"
		case "javascript":
			name = "javascript"
		}
		for _, adapter := range a.dapAdapters() {
			if strings.EqualFold(adapter.Language, name) {
				return adapter.Language
			}
		}
	}
	return ""
}

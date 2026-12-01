package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// PluginAPI is the version of the plugin interface this editor speaks.
// A plugin that asks for another one is not loaded.
// https://github.com/dstrml/wu
const PluginAPI = 1

// PluginManifest is what a plugin says of itself in its plugin.json: what
// it is, which runtime it needs, what it may do, and the commands it
// brings to the command palette.
type PluginManifest struct {
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	Description  string   `json:"description,omitempty"`
	API          int      `json:"api"`
	Runtime      string   `json:"runtime"`
	Main         string   `json:"main"`
	Capabilities []string `json:"capabilities,omitempty"`
	Contributes  struct {
		Commands        []PluginCommand        `json:"commands,omitempty"`
		Themes          []PluginTheme          `json:"themes,omitempty"`
		IconThemes      []PluginIconTheme      `json:"iconThemes,omitempty"`
		Languages       []PluginLanguage       `json:"languages,omitempty"`
		Debuggers       []PluginDebugger       `json:"debuggers,omitempty"`
		LanguageServers []PluginLanguageServer `json:"languageServers,omitempty"`
	} `json:"contributes"`
}

// PluginLanguageServer registers an LSP server for files with the listed extensions.
type PluginLanguageServer struct {
	Language   string                 `json:"language"`
	Name       string                 `json:"name"`
	Command    string                 `json:"command"`
	Extensions []string               `json:"extensions"`
	Install    *PluginDebuggerInstall `json:"install,omitempty"`
}

// PluginTheme is a theme of the window a plugin brings: a family of dark
// and light palettes, and the colours of each part.
type PluginTheme struct {
	ID     string            `json:"id"`
	Name   string            `json:"name"`
	Family string            `json:"family,omitempty"`
	Dark   bool              `json:"dark"`
	Colors map[string]string `json:"colors"`
}

// PluginIconTheme is a way of marking files a plugin brings: by name or
// by one of the editor's icons, in a colour of the current theme.
type PluginIconTheme struct {
	ID    string                    `json:"id"`
	Name  string                    `json:"name"`
	Marks map[string]PluginIconMark `json:"marks,omitempty"`
}

// PluginIconMark is how one kind of file is marked.
type PluginIconMark struct {
	Text string `json:"text,omitempty"`
	Icon string `json:"icon,omitempty"`
	Tone string `json:"tone,omitempty"`
}

// PluginLanguage describes a syntax grammar the editor can tokenize without
// running plugin code. It uses common lexical classes and ordered regex rules.
type PluginLanguage struct {
	Name         string               `json:"name"`
	Extensions   []string             `json:"extensions,omitempty"`
	Filenames    []string             `json:"filenames,omitempty"`
	LineComment  string               `json:"lineComment,omitempty"`
	BlockComment [2]string            `json:"blockComment,omitempty"`
	Keywords     []string             `json:"keywords,omitempty"`
	Types        []string             `json:"types,omitempty"`
	Constants    []string             `json:"constants,omitempty"`
	Strings      []PluginSyntaxString `json:"strings,omitempty"`
	Rules        []PluginSyntaxRule   `json:"rules,omitempty"`
	TabSize      int                  `json:"tabSize,omitempty"`
	HardTabs     bool                 `json:"hardTabs,omitempty"`
}

type PluginSyntaxString struct {
	Open      string `json:"open"`
	Close     string `json:"close,omitempty"`
	Escape    string `json:"escape,omitempty"`
	Multiline bool   `json:"multiline,omitempty"`
}

type PluginSyntaxRule struct {
	Scope   string `json:"scope"`
	Pattern string `json:"pattern"`
}

// PluginDebugger is a debugger a plugin brings: the adapter of a language, how
// it is started, how its tool is installed, and the launch.json configurations it
// offers. Its tool is a program the adapter runs, as dlv dap is for Go; Vael runs
// it where the files are, on the port the editor chooses.
type PluginDebugger struct {
	// Type is what launch.json calls the adapter, as "go" for Delve.
	Type string `json:"type"`
	// Label is what the debug panel calls it.
	Label string `json:"label"`
	// Languages are the languages it debugs, for the files of the project.
	Languages []string `json:"languages,omitempty"`
	// Extensions name files this debugger can run, for language detection.
	Extensions []string `json:"extensions,omitempty"`
	// Command is the program of the adapter, and Args are its arguments,
	// where %d is the port it listens on.
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
	// Install says how the tool of the adapter is installed where it is not.
	Install *PluginDebuggerInstall `json:"install,omitempty"`
	// Configurations are launch.json configurations the plugin offers as the
	// defaults of the adapter, and writes to a launch.json on request.
	Configurations []map[string]any `json:"configurations,omitempty"`
}

// PluginDebuggerInstall is how the tool of an adapter is installed: a command
// the shell runs, commands for each system, or a package downloaded and unpacked
// into the editor's tools directory.
type PluginDebuggerInstall struct {
	// Label says what is run, as "go install …".
	Label   string `json:"label,omitempty"`
	Command string `json:"command,omitempty"`
	// Commands are for one system each: "darwin", "linux" or "windows".
	Commands []PluginDebuggerCommand `json:"commands,omitempty"`
	Download *PluginDebuggerDownload `json:"download,omitempty"`
}

// PluginDebuggerCommand is a command for one system; an empty OS is every system.
type PluginDebuggerCommand struct {
	OS      string `json:"os,omitempty"`
	Command string `json:"command"`
}

// PluginDebuggerDownload is a package of the tool: an archive its SHA-256 says,
// whose file Bin is the adapter. The URL may say ${os}, ${arch} and ${version}.
type PluginDebuggerDownload struct {
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
	Bin     string `json:"bin,omitempty"`
	Archive string `json:"archive,omitempty"` // zip, tar.gz, tar, else from the URL
}

// PluginCommand is one command a plugin adds to the palette.
type PluginCommand struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Hint  string `json:"hint,omitempty"`
}

// Check says whether the editor can run this plugin: the interface
// version, the runtime, and the commands must all be ones it knows.
func (m PluginManifest) Check() error {
	name := strings.TrimSpace(m.Name)
	if name == "" {
		return fmt.Errorf("插件清单缺少 name")
	}
	if name != m.Name || name == "." || name == ".." || strings.ContainsAny(name, `/\\`) || strings.ContainsRune(name, 0) {
		return fmt.Errorf("插件 name 必须是单个目录名")
	}
	if m.API != PluginAPI {
		return fmt.Errorf("插件要求接口版本 %d，Vael 只支持 %d", m.API, PluginAPI)
	}
	if m.Runtime != "" && m.Runtime != "js" && m.Runtime != "wasm" {
		return fmt.Errorf("插件的运行时 %q 还不支持", m.Runtime)
	}
	// A plugin may be only data: a theme or an icon theme needs no program.
	hasContribution := len(m.Contributes.Themes) > 0 || len(m.Contributes.IconThemes) > 0 || len(m.Contributes.Languages) > 0 ||
		len(m.Contributes.Debuggers) > 0 || len(m.Contributes.LanguageServers) > 0
	if strings.TrimSpace(m.Main) == "" && !hasContribution {
		return fmt.Errorf("插件清单缺少 main")
	}
	if m.Main != "" {
		main := strings.TrimSpace(m.Main)
		if main != m.Main || strings.ContainsRune(main, 0) || strings.ContainsRune(main, '\\') || filepath.IsAbs(main) || main == ".." || strings.HasPrefix(filepath.Clean(main), ".."+string(filepath.Separator)) {
			return fmt.Errorf("插件 main 必须指向插件目录内的文件")
		}
	}
	for _, theme := range m.Contributes.Themes {
		if strings.TrimSpace(theme.ID) == "" || strings.TrimSpace(theme.Name) == "" {
			return fmt.Errorf("主题缺少 id 或 name")
		}
		if len(theme.Colors) == 0 {
			return fmt.Errorf("主题 %s 没有颜色", theme.ID)
		}
	}
	for _, icons := range m.Contributes.IconThemes {
		if strings.TrimSpace(icons.ID) == "" || strings.TrimSpace(icons.Name) == "" {
			return fmt.Errorf("图标主题缺少 id 或 name")
		}
	}
	for _, language := range m.Contributes.Languages {
		if strings.TrimSpace(language.Name) == "" || len(language.Extensions)+len(language.Filenames) == 0 {
			return fmt.Errorf("语法贡献缺少 name 或文件匹配规则")
		}
		for _, ext := range language.Extensions {
			if !strings.HasPrefix(ext, ".") || strings.ContainsAny(ext, `/\\`) {
				return fmt.Errorf("语法 %s 的扩展名无效：%s", language.Name, ext)
			}
		}
		for _, syntaxString := range language.Strings {
			if syntaxString.Open == "" {
				return fmt.Errorf("语法 %s 的字符串定界符不能为空", language.Name)
			}
		}
		if (language.BlockComment[0] == "") != (language.BlockComment[1] == "") {
			return fmt.Errorf("语法 %s 的块注释必须同时声明起始和结束定界符", language.Name)
		}
		for _, rule := range language.Rules {
			if !validPluginSyntaxScope(rule.Scope) {
				return fmt.Errorf("语法 %s 使用了未知的 scope：%s", language.Name, rule.Scope)
			}
			pattern, err := regexp.Compile("^(?:" + rule.Pattern + ")")
			if err != nil || pattern.MatchString("") {
				return fmt.Errorf("语法 %s 的规则无效：%s", language.Name, rule.Pattern)
			}
		}
	}
	for _, debugger := range m.Contributes.Debuggers {
		if strings.TrimSpace(debugger.Type) == "" || strings.TrimSpace(debugger.Label) == "" {
			return fmt.Errorf("调试器缺少 type 或 label")
		}
		if strings.TrimSpace(debugger.Command) == "" {
			return fmt.Errorf("调试器 %s 没有 command", debugger.Type)
		}
		if install := debugger.Install; install != nil && install.Download != nil {
			if strings.TrimSpace(install.Download.URL) == "" {
				return fmt.Errorf("调试器 %s 的下载地址是空的", debugger.Type)
			}
			if strings.TrimSpace(install.Download.SHA256) == "" {
				return fmt.Errorf("调试器 %s 的下载没有 sha256", debugger.Type)
			}
		}
	}
	for _, server := range m.Contributes.LanguageServers {
		if strings.TrimSpace(server.Language) == "" || strings.TrimSpace(server.Name) == "" || strings.TrimSpace(server.Command) == "" || len(server.Extensions) == 0 {
			return fmt.Errorf("插件的语言服务器缺少 language、name、command 或 extensions")
		}
		if server.Install != nil {
			if server.Install.Command == "" && len(server.Install.Commands) == 0 && server.Install.Download == nil {
				return fmt.Errorf("语言服务器 %s 没有可执行的安装步骤", server.Name)
			}
			if download := server.Install.Download; download != nil && (strings.TrimSpace(download.URL) == "" || strings.TrimSpace(download.SHA256) == "") {
				return fmt.Errorf("语言服务器 %s 的下载缺少 URL 或 SHA-256", server.Name)
			}
		}
	}
	for _, command := range m.Contributes.Commands {
		if strings.TrimSpace(command.ID) == "" || strings.TrimSpace(command.Title) == "" {
			return fmt.Errorf("插件的命令缺少 id 或 title")
		}
	}
	return nil
}

func validPluginSyntaxScope(scope string) bool {
	switch scope {
	case "keyword", "type", "function", "variable", "property", "constant", "number", "string", "escape", "regexp", "comment", "operator", "punctuation", "tag", "attribute", "meta":
		return true
	default:
		return false
	}
}

// IconTheme is the named part of an icon theme, for the settings.
func (m PluginManifest) IconThemes() []PluginIconTheme { return m.Contributes.IconThemes }

// Debuggers is the debuggers a plugin brings.
func (m PluginManifest) Debuggers() []PluginDebugger { return m.Contributes.Debuggers }

// Themes is the named part of a theme plugin, for the settings.
func (m PluginManifest) Themes() []PluginTheme { return m.Contributes.Themes }

// Has tells whether the plugin asked for a capability.
func (m PluginManifest) Has(capability string) bool {
	for _, name := range m.Capabilities {
		if strings.EqualFold(strings.TrimSpace(name), capability) {
			return true
		}
	}
	return false
}

// PluginStates are the plugins the user turned off, by name.
type PluginStates map[string]bool

func LoadPluginStates(file string) (PluginStates, error) {
	states := PluginStates{}
	data, err := os.ReadFile(file)
	if err != nil {
		return states, err
	}
	err = json.Unmarshal(data, &states)
	return states, err
}

func SavePluginStates(file string, states PluginStates) error { return saveJSON(file, states) }

// PluginStorage is what the plugins keep of their own, by plugin and key.
type PluginStorage map[string]map[string]string

func LoadPluginStorage(file string) (PluginStorage, error) {
	storage := PluginStorage{}
	data, err := os.ReadFile(file)
	if err != nil {
		return storage, err
	}
	err = json.Unmarshal(data, &storage)
	return storage, err
}

func SavePluginStorage(file string, storage PluginStorage) error { return saveJSON(file, storage) }

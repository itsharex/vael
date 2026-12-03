package main

import (
	"path"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Themes: the colours of the window, and how files are marked in it. A
// theme is a value the settings choose, so that the editor can look like
// an IDE's dark theme, a light one, or a palette of its own.

// uiTheme is a theme of the window: its name, the family it belongs to and
// whether it is dark, the colours of its parts, and how files are marked
// in it.
type uiTheme struct {
	ID       string
	Name     string
	Family   string
	Dark     bool
	Palette  palette
	Icons    string
	IconName string
}

// uiThemes are the themes the settings offer.
var uiThemes = []uiTheme{
	{
		ID: "vael-dark", Name: "Vael 深色", Family: "vael", Dark: true,
		Palette: paletteOf("#141418", "#232328", "#ececf0", "#a9a9b4", "#34343d", "#6b93ff", "#30394f", "#f0a33a", "#4fd17a", "#ff6961"),
	},
	{
		ID: "vael-light", Name: "Vael 浅色", Family: "vael", Dark: false,
		Palette: paletteOf("#eceef4", "#ffffff", "#1d1d1f", "#6e6e78", "#e1e3eb", "#3b6cf6", "#e7edff", "#c27b0f", "#2fa84f", "#d93a35"),
	},
	{
		ID: "one-dark", Name: "One Dark", Family: "one", Dark: true,
		Palette: paletteOf("#21252b", "#282c34", "#abb2bf", "#7f848e", "#3b4048", "#61afef", "#31445c", "#e5c07b", "#98c379", "#e06c75"),
	},
	{
		ID: "nord", Name: "Nord", Family: "nord", Dark: true,
		Palette: paletteOf("#2e3440", "#3b4252", "#eceff4", "#a3aab8", "#434c5e", "#88c0d0", "#4c566a", "#ebcb8b", "#a3be8c", "#bf616a"),
	},
	{
		ID: "solarized-dark", Name: "Solarized 深色", Family: "solarized", Dark: true,
		Palette: paletteOf("#002b36", "#073642", "#93a1a1", "#657b83", "#0e4b59", "#268bd2", "#12505f", "#b58900", "#859900", "#dc322f"),
	},
	{
		ID: "solarized-light", Name: "Solarized 浅色", Family: "solarized", Dark: false,
		Palette: paletteOf("#fdf6e3", "#f7f1df", "#586e75", "#93a1a1", "#e4dcc8", "#268bd2", "#ece6d2", "#b58900", "#859900", "#dc322f"),
	},
	{
		ID: "github-dark", Name: "GitHub 深色", Family: "github", Dark: true,
		Palette: paletteOf("#0d1117", "#161b22", "#c9d1d9", "#8b949e", "#30363d", "#58a6ff", "#1f3352", "#d29922", "#3fb950", "#f85149"),
	},
	{
		ID: "github-light", Name: "GitHub 浅色", Family: "github", Dark: false,
		Palette: paletteOf("#f6f8fa", "#ffffff", "#1f2328", "#656d76", "#d0d7de", "#0969da", "#ddf0ff", "#9a6700", "#1a7f37", "#cf222e"),
	},
}

var (
	typeScriptFileIcon = lineIcon(`<path d="M5 2h9l5 5v15H5z"/><path d="M14 2v5h5M8 13h7M8 17h5"/><path d="M8 10h2"/>`)
	javaScriptFileIcon = lineIcon(`<path d="M5 2h9l5 5v15H5z"/><path d="M14 2v5h5M8 12h7M8 16h7M8 19h4"/>`)
	pythonFileIcon     = lineIcon(`<path d="M12 3c-4 0-4 2-4 4v3h7v2H5a3 3 0 0 0-3 3v2c0 3 3 4 6 4"/><path d="M12 21c4 0 4-2 4-4v-3H9v-2h10a3 3 0 0 0 3-3V7c0-3-3-4-6-4"/><circle cx="11" cy="6" r=".7"/><circle cx="13" cy="18" r=".7"/>`)
	rustFileIcon       = lineIcon(`<path d="m12 2 2.3 2 3-.2.9 2.9 2.5 1.7-1 2.8 1 2.8-2.5 1.7-.9 2.9-3-.2L12 22l-2.3-2-3 .2-.9-2.9-2.5-1.7 1-2.8-1-2.8 2.5-1.7.9-2.9 3 .2z"/><circle cx="12" cy="12" r="3"/>`)
	markdownFileIcon   = lineIcon(`<path d="M4 3h12l4 4v14H4z"/><path d="M16 3v4h4M7 16v-5l2.5 3 2.5-3v5M15 13h3m-1.5-1.5L18 13l-1.5 1.5"/>`)
	mediaFileIcon      = lineIcon(`<rect x="3" y="3" width="18" height="18" rx="3"/><path d="m10 8 6 4-6 4z"/>`)
	archiveFileIcon    = lineIcon(`<path d="M4 3h16v18H4zM4 7h16M10 7v3h4V7m-2 3v2m-1 2h2m-2 2h2"/>`)
	lockFileIcon       = lineIcon(`<rect x="4" y="10" width="16" height="11" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3m-4 5v2"/>`)
	containerFileIcon  = lineIcon(`<path d="M3 8h18v11H3zM7 4h3v4H7zm7 0h3v4h-3zM3 12h18M7 12v3m5-3v3m5-3v3"/>`)
)

// paletteOf builds the colours of a theme from the colours of its parts:
// the surfaces, the words, the lines, the accent, and what means what.
func paletteOf(wash, card, text, muted, edge, accent, selected, warn, success, danger string) palette {
	return palette{
		wash: ui.Hex(wash), card: ui.Hex(card), text: ui.Hex(text), muted: ui.Hex(muted),
		edge: ui.Hex(edge), accent: ui.Hex(accent), selected: ui.Hex(selected),
		warn: ui.Hex(warn), warnSoft: ui.Hex(warn).Alpha(0.14),
		success: ui.Hex(success), danger: ui.Hex(danger),
	}
}

// themeByID is a theme, or the default one when the ID is unknown.
func themeByID(id string) uiTheme {
	for _, theme := range uiThemes {
		if theme.ID == id {
			return theme
		}
	}
	return uiThemes[0]
}

// themeFor is the theme of the app, whose colours every part draws with.
// A theme a plugin brought is used the same way as a built-in one.
func (a *app) theme() uiTheme {
	if theme := a.pluginTheme(a.themeID); theme != nil {
		return *theme
	}
	return themeByID(a.themeID)
}

// themeOfDark is the theme of a family that is dark, or light: what the
// theme does, and its other side. It finds the other side of a theme a
// plugin brought too.
func (a *app) themeOfDark(id string, dark bool) string {
	var want uiTheme
	if plugin := a.pluginTheme(id); plugin != nil {
		want = *plugin
	} else {
		want = themeByID(id)
	}
	for _, theme := range a.pluginThemes {
		if theme.Family == want.Family && theme.Dark == dark {
			return theme.ID
		}
	}
	for _, theme := range uiThemes {
		if theme.Family == want.Family && theme.Dark == dark {
			return theme.ID
		}
	}
	for _, theme := range uiThemes {
		if theme.Family == "vael" && theme.Dark == dark {
			return theme.ID
		}
	}
	return uiThemes[0].ID
}

// setTheme changes the theme of the window, and says whether the editor is
// dark now, which its own theme follows.
func (a *app) setTheme(id string) {
	if a.pluginTheme(id) == nil {
		id = themeByID(id).ID
	}
	a.themeID = id
	a.dark = a.theme().Dark
}

// toggleDark switches between the dark and light side of the same family,
// as Cmd+Shift+L does.
func (a *app) toggleDark() { a.setTheme(a.themeOfDark(a.themeID, !a.dark)) }

// editorTheme is the theme the editor, the differences and the terminal
// draw with: the palettes of the window, on the editor's own theme.
func (a *app) editorTheme() *ui.Theme {
	theme := ui.LightTheme()
	if a.dark {
		theme = ui.DarkTheme()
	}
	p := a.colors()
	theme.Background, theme.Surface, theme.Accent, theme.Text = p.card, p.card, p.accent, p.text
	return theme
}

// iconThemes are the ways the tree and the tabs mark a file: its badges,
// and their colours.
var iconThemes = []struct {
	ID   string
	Name string
}{
	{"badges", "文字徽标"},
	{"glyphs", "内置文件图标"},
	{"builtin", "Vael 文件图标"},
}

// mark is how a file is marked: its words in a badge, or an icon.
type mark struct {
	text  string
	icon  *ui.SVG
	color func(p palette) ui.Color
}

// iconThemeFor is the icon theme of the app.
func (a *app) iconThemeFor() string {
	if a.pluginIconTheme() != nil {
		return a.iconID
	}
	for _, theme := range iconThemes {
		if theme.ID == a.iconID {
			return theme.ID
		}
	}
	return iconThemes[0].ID
}

// markFor is the mark of a file, by its name, in the icon theme of the
// app.
func (a *app) markFor(name string) mark {
	// A plugin's icon theme says how its kinds of files are marked.
	if item, ok := a.pluginMark(name); ok {
		return item
	}
	switch a.iconThemeFor() {
	case "builtin":
		if icon, color, ok := builtinFileIcon(name); ok {
			return mark{icon: icon, color: color}
		}
		icon, color := builtinGlyphIcon(filepathExt(name))
		return mark{icon: icon, color: color}
	case "glyphs":
		badge := glyphFor(name)
		icon, color := glyphIcon(strings.ToLower(filepathExt(name)))
		if icon == nil {
			return mark{text: badge.text, color: badge.color}
		}
		return mark{icon: icon, color: color}
	default:
		badge := glyphFor(name)
		return mark{text: badge.text, color: badge.color}
	}
}

// glyphIcon is the icon of a kind of file, for the theme that draws icons:
// what it is, not what it is called.
func glyphIcon(ext string) (*ui.SVG, func(p palette) ui.Color) {
	switch ext {
	case ".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".rs", ".c", ".h", ".cc", ".cpp",
		".java", ".rb", ".php", ".swift", ".kt", ".scala", ".lua":
		return codeIcon, func(p palette) ui.Color { return p.accent }
	case ".json", ".yaml", ".yml", ".toml", ".sql", ".csv":
		return dataIcon, func(p palette) ui.Color { return p.success }
	case ".md", ".txt", ".rst", ".adoc":
		return docIcon, func(p palette) ui.Color { return p.muted }
	case ".sh", ".bash", ".zsh", ".fish", ".ps1":
		return terminalIcon, func(p palette) ui.Color { return p.muted }
	case ".css", ".scss", ".less":
		return styleIcon, func(p palette) ui.Color { return p.warn }
	case ".html", ".htm", ".vue", ".svelte", ".xml":
		return markupIcon, func(p palette) ui.Color { return p.warn }
	case ".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".ico":
		return imageIcon, func(p palette) ui.Color { return p.accent }
	}
	return nil, nil
}

func builtinGlyphIcon(ext string) (*ui.SVG, func(p palette) ui.Color) {
	switch ext {
	case ".go", ".mod", ".sum":
		return codeIcon, func(p palette) ui.Color { return p.accent }
	case ".ts", ".tsx", ".mts", ".cts":
		return typeScriptFileIcon, func(p palette) ui.Color { return p.accent }
	case ".js", ".jsx", ".mjs", ".cjs":
		return javaScriptFileIcon, func(p palette) ui.Color { return p.warn }
	case ".py", ".pyi", ".pyw":
		return pythonFileIcon, func(p palette) ui.Color { return p.accent }
	case ".rs":
		return rustFileIcon, func(p palette) ui.Color { return p.warn }
	case ".c", ".h", ".cc", ".hh", ".cpp", ".hpp", ".cxx", ".hxx", ".cs", ".m", ".mm":
		return codeIcon, func(p palette) ui.Color { return p.accent }
	case ".java", ".kt", ".kts", ".scala", ".sc", ".rb", ".php", ".swift", ".lua", ".dart", ".ex", ".exs", ".erl", ".hrl", ".clj", ".cljs", ".hs", ".lhs", ".elm", ".groovy", ".pl", ".pm":
		return codeIcon, func(p palette) ui.Color { return p.warn }
	case ".json", ".jsonc", ".json5", ".yaml", ".yml", ".toml", ".ini", ".conf", ".properties", ".env", ".xml", ".csv", ".tsv", ".sql":
		return dataIcon, func(p palette) ui.Color { return p.success }
	case ".md", ".markdown", ".mdown", ".mkd", ".mdx", ".rst", ".adoc":
		return markdownFileIcon, func(p palette) ui.Color { return p.accent }
	case ".txt", ".text", ".log", ".license":
		return docIcon, func(p palette) ui.Color { return p.muted }
	case ".sh", ".bash", ".zsh", ".fish", ".ps1", ".bat", ".cmd":
		return terminalIcon, func(p palette) ui.Color { return p.muted }
	case ".css", ".scss", ".sass", ".less", ".styl":
		return styleIcon, func(p palette) ui.Color { return p.warn }
	case ".html", ".htm", ".xhtml", ".vue", ".svelte", ".astro":
		return markupIcon, func(p palette) ui.Color { return p.warn }
	case ".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".ico", ".bmp", ".tif", ".tiff", ".avif":
		return imageIcon, func(p palette) ui.Color { return p.accent }
	case ".mp3", ".wav", ".flac", ".ogg", ".m4a", ".aac", ".mp4", ".mov", ".mkv", ".webm":
		return mediaFileIcon, func(p palette) ui.Color { return p.accent }
	case ".zip", ".tar", ".gz", ".bz2", ".xz", ".7z", ".rar":
		return archiveFileIcon, func(p palette) ui.Color { return p.warn }
	case ".lock":
		return lockFileIcon, func(p palette) ui.Color { return p.muted }
	}
	return fileIcon, func(p palette) ui.Color { return p.muted }
}

func builtinFileIcon(name string) (*ui.SVG, func(p palette) ui.Color, bool) {
	switch strings.ToLower(path.Base(name)) {
	case ".gitignore", ".gitattributes", ".gitmodules", ".gitconfig":
		return gitIcon, func(p palette) ui.Color { return p.warn }, true
	case "dockerfile", "containerfile", "docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml":
		return containerFileIcon, func(p palette) ui.Color { return p.accent }, true
	case "makefile", "justfile", "taskfile.yml", "taskfile.yaml":
		return terminalIcon, func(p palette) ui.Color { return p.warn }, true
	case "readme", "readme.md", "license", "copying", "notice":
		return markdownFileIcon, func(p palette) ui.Color { return p.accent }, true
	case "package.json", "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lockb":
		return dataIcon, func(p palette) ui.Color { return p.success }, true
	case "go.mod", "go.sum", "cargo.toml", "cargo.lock":
		return codeIcon, func(p palette) ui.Color { return p.accent }, true
	}
	return nil, nil, false
}

// filepathExt is the extension of a name, in lower case.
func filepathExt(name string) string { return strings.ToLower(path.Ext(name)) }

// markView draws the mark of a file in the room a badge has: its words, or
// its icon.
func (a *app) markView(c *ui.Context, p palette, item mark) {
	if item.icon != nil {
		ui.Icon(c, item.icon).Size(13, 13).TextColor(item.color(p))
		return
	}
	ui.Text(c, item.text).FontSize(8.5).FontWeight(700).TextColor(item.color(p)).
		FontFeatures("tnum")
}

// themeSwatch is a theme of the settings: its own colours, as a chip that
// chooses it.
func (a *app) themeSwatch(c *ui.Context, p palette, theme uiTheme) {
	chosen := a.themeID == theme.ID
	chip := ui.ButtonBase(c).Height(30).Padding(0, 8).Radius(6).Gap(6).
		AlignItems(ui.Center).Label("主题：" + theme.Name)
	if chosen {
		chip.Border(1, p.accent)
	} else if chip.Hovered() {
		chip.Background(p.edge)
	}
	chip.Children(func() {
		// A dot of the theme's accent on its own surface, so that a theme
		// looks like itself before it is chosen.
		ui.Box(c).Size(12, 12).Radius(6).Background(theme.Palette.card).
			Border(2, theme.Palette.accent)
		ui.Text(c, theme.Name).FontSize(11).TextColor(p.text).
			SingleLine().Ellipsis("…")
	})
	chip.Tooltip(theme.Name)
	if chip.Clicked() {
		a.setTheme(theme.ID)
	}
}

func (a *app) themeName() string {
	for _, theme := range append(append([]uiTheme(nil), uiThemes...), a.pluginThemes...) {
		if theme.ID == a.themeID {
			return theme.Name
		}
	}
	return "默认"
}

func (a *app) themeMenu(c *ui.Context, p palette) {
	ui.Modal(c, &a.themeMenuOpen, func() {
		ui.Column(c).Width(600).Padding(8).Gap(6).Border(1, p.edge).Children(func() {
			input := ui.TextInput(c, &a.themeQuery).FillWidth().Height(36).Padding(5, 9).
				Placeholder("选择主题…").Label("选择主题").AutoFocus()
			if a.themeQuery != a.themeChoiceShown {
				a.themeChoiceShown = a.themeQuery
				a.themeChoiceSelected = 0
				a.themeChoiceList = ui.ListState{}
			}
			ui.Box(c).FillWidth().Height(1).Background(p.edge)
			query := strings.ToLower(strings.TrimSpace(a.themeQuery))
			var matches []uiTheme
			for _, theme := range append(append([]uiTheme(nil), uiThemes...), a.pluginThemes...) {
				if query == "" || strings.Contains(strings.ToLower(theme.Name), query) {
					matches = append(matches, theme)
				}
			}
			if len(matches) == 0 {
				ui.Text(c, "没有匹配的主题").FontSize(12).TextColor(p.muted).Padding(8, 6)
			} else {
				state := &a.themeChoiceList
				state.Selected = &a.themeChoiceSelected
				state.Key = func(i int) any { return matches[i].ID }
				state.Label = func(i int) string { return matches[i].Name }
				list := ui.List(c, state, len(matches), func(i int) { a.themeMenuOption(c, p, matches[i]) }).MaxHeight(360)
				if list.Submitted() || input.Submitted() {
					if a.themeChoiceSelected >= 0 && a.themeChoiceSelected < len(matches) {
						a.setTheme(matches[a.themeChoiceSelected].ID)
						a.themeMenuOpen = false
					}
				}
			}
			ui.Box(c).FillWidth().Height(1).Background(p.edge)
			ui.Text(c, "↑↓ 选择 · Enter 应用 · Esc 关闭").FontSize(10).TextColor(p.muted).Padding(4, 4)
		})
	})
}

func (a *app) themeMenuOption(c *ui.Context, p palette, theme uiTheme) {
	chosen := a.themeID == theme.ID
	b := ui.ButtonBase(c).FillWidth().Height(32).Padding(0, 8).Gap(8).Radius(5).
		AlignItems(ui.Center).Label("主题：" + theme.Name)
	if chosen {
		b.Background(p.selected)
	} else if b.Hovered() {
		b.Background(p.edge)
	}
	b.Children(func() {
		ui.Box(c).Size(12, 12).Radius(6).Background(theme.Palette.card).Border(2, theme.Palette.accent)
		ui.Text(c, theme.Name).FontSize(12).TextColor(p.text).Grow(1).SingleLine().Ellipsis("…")
		if chosen {
			ui.Icon(c, checkIcon).Size(12, 12).TextColor(p.accent)
		}
	})
	if b.Clicked() {
		a.themeChoiceSelected = -1
		for i, item := range append(append([]uiTheme(nil), uiThemes...), a.pluginThemes...) {
			if item.ID == theme.ID {
				a.themeChoiceSelected = i
				break
			}
		}
		a.setTheme(theme.ID)
		a.themeMenuOpen = false
	}
}

func (a *app) iconThemeName() string {
	for _, theme := range pluginIconChoices(a) {
		if theme.ID == a.iconThemeFor() {
			return theme.Name
		}
	}
	return "默认"
}

func (a *app) iconThemeMenu(c *ui.Context, p palette) {
	ui.Modal(c, &a.iconThemeMenuOpen, func() {
		ui.Column(c).Width(600).Padding(8).Gap(6).Border(1, p.edge).Children(func() {
			input := ui.TextInput(c, &a.iconThemeQuery).FillWidth().Height(36).Padding(5, 9).
				Placeholder("选择图标主题…").Label("选择图标主题").AutoFocus()
			if a.iconThemeQuery != a.iconThemeChoiceShown {
				a.iconThemeChoiceShown = a.iconThemeQuery
				a.iconThemeChoiceSelected = 0
				a.iconThemeChoiceList = ui.ListState{}
			}
			ui.Box(c).FillWidth().Height(1).Background(p.edge)
			query := strings.ToLower(strings.TrimSpace(a.iconThemeQuery))
			var matches []struct{ ID, Name string }
			for _, theme := range pluginIconChoices(a) {
				if query == "" || strings.Contains(strings.ToLower(theme.Name), query) {
					matches = append(matches, theme)
				}
			}
			if len(matches) == 0 {
				ui.Text(c, "没有匹配的图标主题").FontSize(12).TextColor(p.muted).Padding(8, 6)
			} else {
				state := &a.iconThemeChoiceList
				state.Selected = &a.iconThemeChoiceSelected
				state.Key = func(i int) any { return matches[i].ID }
				state.Label = func(i int) string { return matches[i].Name }
				list := ui.List(c, state, len(matches), func(i int) {
					theme := matches[i]
					chosen := a.iconThemeFor() == theme.ID
					b := ui.ButtonBase(c).FillWidth().Height(36).Padding(0, 8).Radius(5).
						AlignItems(ui.Center).Label("图标主题：" + theme.Name)
					if chosen {
						b.Background(p.selected)
					} else if b.Hovered() {
						b.Background(p.edge)
					}
					b.Children(func() {
						ui.Text(c, theme.Name).FontSize(12.5).TextColor(p.text).Grow(1).SingleLine().Ellipsis("…")
						if chosen {
							ui.Icon(c, checkIcon).Size(12, 12).TextColor(p.accent)
						}
					})
					if b.Clicked() {
						a.iconID = theme.ID
						a.iconThemeMenuOpen = false
					}
				}).MaxHeight(320)
				if list.Submitted() || input.Submitted() {
					if a.iconThemeChoiceSelected >= 0 && a.iconThemeChoiceSelected < len(matches) {
						a.iconID = matches[a.iconThemeChoiceSelected].ID
						a.iconThemeMenuOpen = false
					}
				}
			}
			ui.Box(c).FillWidth().Height(1).Background(p.edge)
			ui.Text(c, "↑↓ 选择 · Enter 应用 · Esc 关闭").FontSize(10).TextColor(p.muted).Padding(4, 4)
		})
	})
}

package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type OpenFile struct {
	Path   string
	Cursor int
}

// SavedSearch is a project search kept by name: its text, its path filter
// and whether it matches case.
type SavedSearch struct {
	Query, Path          string
	MatchCase, WholeWord bool
	Regex                bool
}

type DebugBreakpoint struct {
	Path, Condition, HitCondition, LogMessage string
	Line                                      int
	Disabled                                  bool
}

type Session struct {
	ConnectionKind, Target, Binary string
	ConnectionAuth, KeyPath        string
	DockerHost                     string
	Port                           int
	Root                           string
	Files                          []OpenFile
	Active                         string
	SideWidth, EditorShare         float32
	CommitShare                    float32
	LogBranchShare                 float32
	CompactFolders                 bool
	DiffUnified                    bool
	Sidebar, Terminal, Dark, Wrap  bool
	RightPanel                     bool
	Section                        string
	FontSize                       float32
	Recent                         []string
	// SearchPath is the path filter of the last project search, and
	// SavedSearches the queries kept from it.
	SearchPath    string
	SavedSearches []SavedSearch
	// The editor's own settings: what a zero says is the default of the
	// language, or of the editor.
	TabSize     int
	Indent      int
	Whitespace  int
	LineHeight  float32
	NoGuides    bool
	NoAutoClose bool
	NoNumbers   bool
	// PageGuide is the column of the page guide, 0 for none.
	PageGuide int
	// Theme is the theme of the window, and Icons the theme of the marks
	// of files; Dark is what a session from before them has.
	Theme string
	Icons string
	// FontFamily is the family of the editor's text; the system's
	// monospaced one when empty.
	FontFamily string
	// ActivitySize is how big the icons of the activity bars are, in
	// DIPs; zero means the default.
	ActivitySize float32
	// Minimap is whether the editor shows the minimap beside it; nil for
	// the default, which is to show it.
	Minimap *bool
	// AutoSave is when a file saves itself: never, as it is left, or a
	// moment after its text stops changing.
	AutoSave     int
	TrimOnSave   bool
	FinalNewline bool
	FormatOnSave bool
	// NoNotify turns off the desktop notification that says an agent
	// finished a turn while the window was not in front.
	NoNotify              bool
	AgentIsolatedWorktree bool
	DebugBreakpoints      []DebugBreakpoint
	DebugWatches          []string
	DebugExceptionState   map[string]bool
	ShowDebugValues       *bool
}

func SessionPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "vael", "session.json"), nil
}
func LoadSession(path string) (Session, error) {
	var s Session
	data, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(data, &s)
	return s, err
}
func SaveSession(path string, s Session) error {
	return saveJSON(path, s)
}
func saveJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".session-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

package main

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"vael/internal/core"
	"vael/internal/workspace"
)

const editorFind = editor.Find

type fileTab struct {
	path, original string
	state          *editor.State
	diff           *editor.DiffState
	commitDiff     *commitDiff
	saving         bool
	// view says how the tab shows its file: the editable text, a
	// Markdown preview of it, a picture, or the file's bytes. A picture
	// and a byte view have no editor state.
	view          tabView
	inlinePreview bool
	htmlPreview   *mygo.WebView
	htmlVersion   uint64
	image         ui.ImageSource
	svg           *ui.SVG
	svgVersion    uint64
	svgErr        string
	bytes         []byte
	video         *ui.VideoPlayer
	// hex is the dump of bytes, made once when the byte view first
	// shows.
	hex     string
	hexDone bool
	// The conflicts read from the buffer, kept for its version.
	conflictKnown   bool
	conflictVersion uint64
	conflictBlocks  []conflictBlock
	// preview says the tab is the one a single click opened: the next
	// preview takes its place until the file is edited or opened for
	// good.
	preview bool
	// The indentation of the text, cached for the buffer version it was
	// read from.
	indentTabs    bool
	indentWidth   int
	indentVersion uint64
	indentDone    bool
	// autoSaveAt is the version of the text the automatic save is waiting
	// on: a newer one waits for a save of its own.
	autoSaveAt uint64
	// The minimap's ink, read once for the version of the text and the
	// rows it was read for, and the height it was last drawn at, so that a
	// click can tell which line it was at.
	miniBuffer  *editor.Buffer
	miniVersion uint64
	miniRows    int
	miniInk     []miniLineInk
	miniHeight  float32
	miniContent float32
}
type shellTab struct {
	term *terminal.Terminal
	name string
}
type remoteProjectPicker struct {
	path    string
	entries []workspace.Entry
	loading bool
	err     string
}
type namePrompt struct {
	name      string
	directory bool
}
type confirmation struct {
	title, message string
	action         func()
}
type chatRenamePrompt struct {
	tab     *chatTab
	session string
	agent   string
	value   string
}
type pluginURLPrompt struct {
	url, sum string
}
type app struct {
	closed                           atomic.Bool
	dispatch                         func(func())
	projectCtx                       context.Context
	projectCancel                    context.CancelFunc
	connectionCancel                 context.CancelFunc
	connectionVersion                int
	disconnected                     bool
	connectionError                  string
	environments                     workspace.Environments
	environmentsPath                 string
	profileName                      string
	backend                          *core.Client
	connection                       *core.Connection
	connectionPrompt                 *core.Connection
	connecting                       bool
	connectionPort                   string
	dockerContainers                 []core.DockerContainer
	dockerContainersHost             string
	dockerContainersLoading          bool
	dockerContainersError            string
	dockerContainersVersion          int
	reconnectTimer                   *time.Timer
	forwards                         []*portForward
	forwardLocal, forwardRemote      string
	forwardHost                      string
	pendingForwardPorts              []int
	devcontainerPrompt               *devcontainerPrompt
	reconnectAttempt                 int
	reconnectOff                     bool
	connectForReconnect              func(context.Context, core.Connection) (*core.Client, error)
	fontSize                         float32
	pendingSession                   *workspace.Session
	pendingLaunchFiles               []launchFile
	pendingNewFiles                  []string
	watchMu                          sync.Mutex
	watchPaths                       []string
	watchBefore                      map[string]workspace.Stamp
	stamps                           map[string]workspace.Stamp
	stale                            map[string]string
	watchVersion                     int
	settingsOpen                     bool
	projectMenuOpen                  bool
	projectPrompt                    *projectPrompt
	projectOpenPrompt                *projectOpenPrompt
	remoteProjectPicker              *remoteProjectPicker
	clonePrompt                      *clonePrompt
	branchMenuOpen                   bool
	branchLocalOpen                  bool
	branchRemoteOpen                 bool
	branchQuery                      string
	branchActionKey                  string
	remoteBranches                   []string
	upstream                         string
	branchAhead, branchBehind        int
	recentBranches                   []string
	branchPrompt                     *branchPrompt
	branchRenamePrompt               *branchRenamePrompt
	revisionPrompt                   *revisionPrompt
	compareOpen                      bool
	compareQuery                     string
	compareSelected                  int
	compareShown                     string
	recentFiles                      []string
	recentOpen                       bool
	recentQuery                      string
	recentSelected                   int
	recentShown                      string
	zen                              bool
	paletteOpen                      bool
	paletteQuery                     string
	paletteIndex                     int
	paletteList                      ui.ListState
	renameTarget                     string
	renameValue                      string
	deleteTarget                     string
	task                             task
	taskCommand                      string
	taskConfigName                   string
	detectedRunConfigs               []workspace.RunConfiguration
	runConfigurations                workspace.RunConfigurationStore
	gitOperation                     string
	gitOperationRequest              int
	taskHistory                      []string
	taskCancel                       context.CancelFunc
	taskDetectCancel                 context.CancelFunc
	symbols                          []workspace.Symbol
	symbolsLoading                   bool
	symbolCancel                     context.CancelFunc
	symbolQuery                      string
	index                            workspace.FileIndex
	indexing                         bool
	indexCancel                      context.CancelFunc
	indexVersion                     int
	quickOpen                        bool
	quickQuery                       string
	quickShown                       string
	quickSelected                    int
	quickFileList                    ui.ListState
	quickSymbolList                  ui.ListState
	paletteSelected                  int
	paletteShown                     string
	commandUses                      map[string]int
	searchQuery                      string
	searchPath                       string
	savedSearches                    []workspace.SavedSearch
	searchCase, searchWholeWord      bool
	searchRegex, searching           bool
	replaceWith                      string
	searchResults                    workspace.SearchResults
	searchCancel                     context.CancelFunc
	searchVersion                    int
	sideWidth, editorShare           float32
	win                              *mygo.Window
	root                             string
	compactFolders                   bool
	entries                          map[string][]workspace.Entry
	expanded                         map[string]bool
	loading                          map[string]bool
	tabs                             []*fileTab
	selected                         int
	leftTabs                         []*fileTab
	leftSelected                     int
	rightTabs                        []*fileTab
	rightSelected                    int
	terms                            []*shellTab
	termSelected                     int
	sidebar, showBottom, dark, wrap  bool
	tabSize                          int
	indent, whitespace               int
	lineHeight                       float32
	guides, autoClose, numbers       bool
	pageGuide                        int
	rightPanel                       bool
	rightShare, logShare             float32
	logBranchShare                   float32
	commitShare                      float32
	diffLayout                       editor.DiffLayout
	rightSection                     string
	bottomTab                        string
	section, filter, message, commit string
	repo                             *workspace.Repository
	worktrees                        []workspace.Worktree
	worktreesLoading                 bool
	worktreesError                   string
	worktreeBranchInput              string
	gitError                         string
	branches                         []string
	branchesLoading                  bool
	branchCancel                     context.CancelFunc
	branchOpen                       bool
	commits                          []string
	commitsLoading                   bool
	commitMore                       bool
	commitQuery                      string
	commitCancel                     context.CancelFunc
	logCommits                       []logCommit
	logShown                         []logCommit
	logShownKey                      string
	logCols                          int
	logSelected                      int
	logLoading, logLoaded            bool
	logCancel                        context.CancelFunc
	logDetail                        *logDetail
	logDetailLoading                 bool
	logDetailCancel                  context.CancelFunc
	logDetailHash                    string
	logQuery, logAuthor, logBranch   string
	logSince, logPath, logPathInput  string
	logBranchOpen, logAuthorOpen     bool
	logSinceOpen, logPathOpen        bool
	logBranchQuery                   string
	logLocalOpen, logRemoteOpen      bool
	logRemoteClosed                  map[string]bool
	logRegex, logCase                bool
	logGraphOn, logDetailOn          bool
	logFileFolded                    map[string]bool
	logBranchHidden                  bool
	agents                           workspace.Agents
	agentsPath                       string
	runConfigurationsPath            string
	chats                            workspace.Chats
	chatsPath                        string
	plugins                          []*plugin
	pluginsDir                       string
	pluginThemes                     []uiTheme
	pluginIconThemes                 []workspace.PluginIconTheme
	pluginSyntax                     []*pluginSyntax
	pluginViews                      map[string][]pluginNode
	pluginPanelPlugin                string
	pluginPanelDemo                  bool
	pluginStates                     workspace.PluginStates
	pluginStatesPath                 string
	pluginStorage                    workspace.PluginStorage
	pluginStoragePath                string
	pluginErr                        string
	pluginStore                      workspace.PluginStore
	pluginStorePath                  string
	pluginStoreLoading               bool
	pluginStoreErr                   string
	pluginStoreQuery                 string
	pluginSettingsTab                string
	lspInstallBusy                   string
	agentChosen                      string
	agentSettingsSelected            string
	agentMenuOpen                    bool
	agentConn                        *acpConn
	agentCancel                      context.CancelFunc
	agentSession                     string
	agentStatus                      string
	agentBusy                        bool
	agentPending                     []acpPending
	agentAllowed                     map[string]string
	agentPlan                        []acpPlanEntry
	agentPlanOpen                    bool
	agentRun                         int
	agentLines                       []agentLine
	agentInput                       string
	pluginDemoClick                  string
	themeID                          string
	iconID                           string
	fontFamily                       string
	activitySize                     int
	fontMenuOpen                     bool
	fontQuery                        string
	themeMenuOpen                    bool
	themeQuery                       string
	themeChoiceSelected              int
	themeChoiceShown                 string
	themeChoiceList                  ui.ListState
	iconThemeMenuOpen                bool
	iconThemeQuery                   string
	iconThemeChoiceSelected          int
	iconThemeChoiceShown             string
	iconThemeChoiceList              ui.ListState
	fontFamilies                     []ui.FontFamily
	minimap                          bool
	autoSave                         int
	trimOnSave, finalNewline         bool
	formatOnSave                     bool
	lastActive                       string
	lastActiveTab                    *fileTab
	previewTarget                    string
	navBack, navForward              []location
	navGoing                         bool
	symbolPrompt                     *symbolRename
	actions                          *actionList
	refs                             *referenceList
	lspSet                           lspSettings
	lspPath                          string
	lsps                             map[string]*lspSession
	pendingCaret                     map[string]editor.Pos
	pendingSymbol                    string
	split                            bool
	splitPath                        string
	splitPreviewPath                 string
	splitPreviewPane                 int
	splitShare                       float32
	inlinePreviewShare               float32
	focusPane                        int
	workspaceSymbolsOpen             bool
	workspaceSymbolQuery             string
	workspaceSymbolSelected          int
	workspaceSymbolShown             string
	lspOn                            map[string]bool
	lspMenuOpen                      bool
	lspCmd                           map[string]*string
	debug                            *dapSession
	debugLog                         []string
	todoMatches                      []workspace.SearchMatch
	todoLoading                      bool
	todoError                        string
	todoCancel                       context.CancelFunc
	todoRequest                      int
	httpResponse                     string
	httpStatus                       string
	httpRequestURL                   string
	httpDuration                     int64
	httpLoading                      bool
	httpError                        string
	httpCancel                       context.CancelFunc
	httpRequestID                    int
	gitStashes                       []gitStash
	gitStashMessage                  string
	gitStashLoading                  bool
	gitStashError                    string
	gitStashCancel                   context.CancelFunc
	gitStashRequest                  int
	gitBlamePath                     string
	gitBlameLines                    []gitBlameLine
	gitBlameLoading                  bool
	gitBlameError                    string
	gitBlameCancel                   context.CancelFunc
	gitBlameRequest                  int
	debugBreaks                      dapBreaks
	debugBreakpointOptions           map[string]map[int]workspace.DebugBreakpoint
	debugBreakpointEditorOpen        bool
	debugBreakpointEdit              workspace.DebugBreakpoint
	debugWatches                     []string
	debugExceptionEnabled            map[string]bool
	debugWatchInput                  string
	debugEvalInput                   string
	debugEvalResult                  string
	debugInlineValues                bool
	debugConfigIndex                 int
	debugMenuOpen                    bool
	debugExceptionMenuOpen           bool
	debugShare                       float32
	debugPath                        string
	debugLine                        int
	toolsDir                         string
	debugInstallOpen                 bool
	debugInstallBusy                 string
	environmentInfo                  core.Info
	dapToolInstalled                 map[string]bool
	dapConfigRoot                    string
	dapConfigCache                   []dapConfig
	dapConfigLoading                 bool
	settingsSection                  string
	settingsQuery                    string
	settingsShown                    int
	agentAddOpen                     bool
	agentAddName, agentAddCommand    string
	agentAddIcon                     string
	agentEditName                    string
	agentEditValueName               string
	agentEditCommand                 string
	agentRegistryOpen                bool
	agentSettingsTab                 string
	agentConfig                      []acpConfigOption
	agentCanLoad                     bool
	agentCanList                     bool
	agentCanFork                     bool
	forkPending                      string
	forkUpdates                      []acpUpdate
	agentSessions                    []acpSessionInfo
	agentAvailableSessions           []acpSessionInfo
	agentActiveName                  string
	agentSessionsLoaded              bool
	agentHistoryOpen                 bool
	agentHistoryLoading              bool
	agentHistoryErr                  string
	agentImportOpen                  bool
	agentImportName                  string
	agentImportAgentMenu             bool
	agentPendingHistory              *acpSessionInfo
	agentLoading                     bool
	agentModes                       []acpMode
	agentIcons                       map[string]*ui.SVG
	agentImages                      map[string]ui.ImageSource
	agentIconBusy                    map[string]bool
	messageKind                      string
	agentModeID                      string
	agentOptionOpen                  string
	agentDenied                      map[string]string
	agentStarting                    bool
	agentPanelActive                 bool
	agentNewOpen                     bool
	agentIsolatedWorktree            bool
	chatTabs                         []*chatTab
	chatSel, chatSeq                 int
	chatListQuery                    string
	agentCommands                    []acpAvailableCommand
	agentRefs                        []agentRef
	agentQueue                       []agentQueued
	agentUsed, agentSize             int64
	agentCost                        float64
	agentCostCurrency                string
	agentUsageWarned                 bool
	notifyAgent                      bool
	agentCommand                     string
	agentMentionOpen                 bool
	agentMentionQuery                string
	agentMentionDir                  bool
	agentMentionDismissed            string
	agentMentionKind                 byte
	agentTokenStart, agentTokenEnd   int
	agentMentionSelected             int
	agentCompletionQuery             string
	agentCompletionList              ui.ListState
	agentCaret, agentCaretPending    int
	agentScroll                      ui.ScrollState
	registry                         []acpRegistryAgent
	registryErr                      string
	registryLoading                  bool
	registryQuery                    string
	registryStatus                   map[string]string
	registryHas                      map[string]bool
	registryChecking                 bool
	registryRun                      int
	treeScroll                       ui.ScrollState
	branchFrom, branchName           string
	logPattern                       *regexp.Regexp
	logPatternKey                    string
	termMenuOpen                     bool
	envMenuOpen                      bool
	refreshing, gitBusy              bool
	generation                       int
	prompt                           *namePrompt
	chatRename                       *chatRenamePrompt
	pluginURL                        *pluginURLPrompt
	confirm                          *confirmation
	updater                          updater
}

func newApp() *app {
	ctx, cancel := context.WithCancel(context.Background())
	return &app{projectCtx: ctx, projectCancel: cancel, backend: core.NewLocal(), chats: workspace.Chats{}, notifyAgent: true, pluginStates: workspace.PluginStates{}, pluginStorage: workspace.PluginStorage{}, activitySize: 28, lsps: map[string]*lspSession{}, debugBreaks: dapBreaks{}, debugBreakpointOptions: map[string]map[int]workspace.DebugBreakpoint{}, debugExceptionEnabled: map[string]bool{}, debugInlineValues: true, debugShare: 62, pendingCaret: map[string]editor.Pos{}, sideWidth: 248, rightShare: 72, logShare: 74, logBranchShare: 20, rightSection: "outline", bottomTab: "terminal", editorShare: 62, splitShare: 50, inlinePreviewShare: 50, stamps: map[string]workspace.Stamp{}, stale: map[string]string{}, commandUses: map[string]int{}, entries: map[string][]workspace.Entry{}, expanded: map[string]bool{}, loading: map[string]bool{}, themeID: "vael-dark", iconID: "badges", fontFamily: "monospace", minimap: true, sidebar: true, section: "files", guides: true, autoClose: true, numbers: true, selected: -1, termSelected: -1, registryStatus: map[string]string{}, registryHas: map[string]bool{}, agentIcons: map[string]*ui.SVG{}, agentImages: map[string]ui.ImageSource{}, agentIconBusy: map[string]bool{}, agentCaretPending: -1, logLocalOpen: true, logRemoteOpen: true, logRemoteClosed: map[string]bool{}, logGraphOn: true, logDetailOn: true}
}
func (a *app) active() *fileTab {
	if a.split && a.focusPane == 1 {
		if tab := a.paneTab(1); tab != nil {
			return tab
		}
	}
	return a.selectedTab()
}
func (a *app) dirty() bool {
	for _, f := range a.tabs {
		if f.state != nil && f.state.Buffer.Modified() {
			return true
		}
	}
	return false
}
func (a *app) report(err error) {
	if err != nil {
		a.message = err.Error()
		a.messageKind = "error"
	}
}

// toastKind is the kind of the notice a.message holds, for the toast
// that shows it.
func (a *app) toastKind() string {
	if a.messageKind != "" {
		return a.messageKind
	}
	text := a.message
	switch {
	case strings.HasPrefix(text, "已"), strings.Contains(text, "成功"),
		strings.HasPrefix(text, "替换了"), strings.HasPrefix(text, "重命名 "):
		return "success"
	case strings.HasPrefix(text, "失败"), strings.Contains(text, "失败："):
		return "error"
	}
	return "info"
}
func (a *app) requireProject() bool {
	if a.root == "" {
		a.message = "请先打开项目或连接工作环境。"
		return false
	}
	if a.disconnected {
		a.message = "核心连接已断开，请重新连接后重试。当前编辑内容仍保留在窗口中。"
		return false
	}
	return true
}
func (a *app) chooseProject() {
	a.chooseProjectInEnvironment(a.connection)
}

func (a *app) chooseProjectInEnvironment(connection *core.Connection) {
	if connection != nil {
		a.openRemoteProjectPicker()
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "打开项目", Directory: true})
		a.update(func() {
			a.report(err)
			if len(paths) == 0 {
				return
			}
			a.chooseProjectWindow(paths[0], nil)
		})
	}()
}
func (a *app) openProject(root string, discard ...bool) {
	a.openProjectInEnvironment(root, a.connection != nil, discard...)
}

func (a *app) openProjectLocal(root string, discard ...bool) {
	a.openProjectInEnvironment(root, false, discard...)
}

func (a *app) openProjectInEnvironment(root string, remote bool, discard ...bool) {
	if remote && a.connection != nil {
		connection := *a.connection
		connection.Root = root
		a.connectEnvironment(connection, discard...)
		return
	}
	if a.dirty() && len(discard) == 0 {
		a.confirm = &confirmation{"切换项目？", "切换项目将关闭所有文件并丢弃未保存的修改。", func() { a.openProjectInEnvironment(root, remote, true) }}
		return
	}
	version, ctx := a.beginConnection()
	edits := a.captureEdits()
	backend := core.NewLocal()
	go func() {
		info, err := backend.Stat(ctx, root)
		a.update(func() {
			if version != a.connectionVersion {
				_ = backend.Close()
				return
			}
			a.finishConnection()
			a.report(err)
			if err != nil {
				return
			}
			if !info.Directory {
				a.report(fmt.Errorf("请选择文件夹"))
				return
			}
			if a.newEditsSince(edits) {
				_ = backend.Close()
				a.confirm = &confirmation{"切换项目？", "打开过程中有新的编辑，继续切换将丢弃这些修改。", func() { a.openProjectInEnvironment(root, remote, true) }}
				return
			}
			a.useProject(backend, nil, info.Path)
		})
	}()
}
func (a *app) useProject(backend *core.Client, connection *core.Connection, root string) {
	if a.debug != nil {
		a.debug.stop()
	}
	a.resetProjectRequests()
	if a.backend != nil {
		_ = a.backend.Close()
	}
	a.backend, a.connection = backend, connection
	a.environmentInfo = core.Info{}
	a.dapToolInstalled = map[string]bool{}
	a.registryHas = map[string]bool{}
	a.registryChecking = true
	a.disconnected, a.connectionError = false, ""
	if a.indexCancel != nil {
		a.indexCancel()
	}
	if a.searchCancel != nil {
		a.searchCancel()
	}
	a.index = workspace.FileIndex{}
	a.quickOpen, a.indexing, a.searching = false, false, false
	a.quickQuery, a.searchQuery = "", ""
	a.searchResults = workspace.SearchResults{}
	for _, t := range a.terms {
		t.term.Close()
	}
	a.generation++
	for _, tab := range a.tabs {
		a.stopVideo(tab)
		a.closeHTMLPreview(tab)
	}
	a.root, a.tabs, a.terms = root, nil, nil
	a.closeAllForwards()
	a.detectedRunConfigs = nil
	a.loadDetectedRunConfigurations()
	a.splitPreviewPath = ""
	a.selected, a.termSelected = -1, -1
	a.clearHistory()
	a.entries, a.expanded, a.loading = map[string][]workspace.Entry{}, map[string]bool{root: true}, map[string]bool{}
	a.forgetFileStamps()
	a.repo, a.refreshing, a.gitBusy = nil, false, false
	a.worktrees, a.worktreesLoading, a.worktreesError = nil, false, ""
	a.cancelReconnectTimer()
	a.branches, a.commits, a.branchOpen = nil, nil, false
	a.commitMore, a.commitQuery = false, ""
	a.branchesLoading, a.commitsLoading = false, false
	if a.logCancel != nil {
		a.logCancel()
	}
	if a.logDetailCancel != nil {
		a.logDetailCancel()
	}
	a.logCommits, a.logSelected, a.logDetail = nil, -1, nil
	a.logLoading, a.logLoaded, a.logDetailLoading = false, false, false
	a.logQuery, a.logAuthor, a.logBranch = "", "", ""
	a.logSince, a.logPath, a.logPathInput = "", "", ""
	a.logBranchOpen, a.logAuthorOpen, a.logSinceOpen, a.logPathOpen = false, false, false, false
	a.logBranchQuery, a.logLocalOpen, a.logRemoteOpen = "", true, true
	a.logRemoteClosed = map[string]bool{}
	a.filter, a.message, a.commit = "", "", ""
	if a.win != nil {
		a.win.SetTitle(filepath.Base(root) + " — Vael")
	}
	a.loadDir(root)
	a.loadDAPConfigs()
	a.refreshDAPToolStates()
	a.refreshRegistryTools()
	a.refreshGit()
	a.refreshIndex()
	a.rememberEnvironment()
	a.applyPendingForwards()
	a.watchBackend(backend)
	go a.watchFiles(a.projectCtx, backend)
	if a.pendingSession != nil {
		session := *a.pendingSession
		a.pendingSession = nil
		a.restoreFiles(session)
	}
	files := a.pendingLaunchFiles
	a.pendingLaunchFiles = nil
	for _, file := range files {
		if file.line > 0 {
			a.pendingCaret[file.path] = editor.Pos{Line: file.line - 1, Col: max(0, file.col-1)}
		}
		a.openFile(file.path)
	}
	newFiles := a.pendingNewFiles
	a.pendingNewFiles = nil
	for _, name := range newFiles {
		a.createLaunchFile(name)
	}
}
func (a *app) loadDir(path string) {
	if a.root == "" || a.disconnected {
		return
	}
	if a.loading[path] {
		return
	}
	a.loading[path] = true
	generation := a.generation
	backend := a.backend
	ctx := a.projectCtx
	go func() {
		entries, err := backend.List(ctx, path)
		a.update(func() {
			if generation != a.generation {
				return
			}
			delete(a.loading, path)
			a.report(err)
			if err == nil {
				a.entries[path] = entries
			}
		})
	}()
}

// noteRecent puts path first in the files opened lately, keeping the list
// short, as an IDE's recent files.
func (a *app) noteRecent(path string) {
	kept := make([]string, 0, len(a.recentFiles)+1)
	for _, p := range a.recentFiles {
		if p != path {
			kept = append(kept, p)
		}
	}
	a.recentFiles = append([]string{path}, kept...)
	if len(a.recentFiles) > 20 {
		a.recentFiles = a.recentFiles[:20]
	}
}

func (a *app) openFile(path string) {
	a.openFileAt(path, -1, -1)
}

// openPreview opens a file as a preview, the way a single click in the
// tree does: the next preview takes its place, until the file is changed
// or opened for good.
func (a *app) openPreview(path string) {
	a.previewTarget = path
	a.openFileMode(path, -1, -1, true)
}

func (a *app) openFileAt(path string, start, end int) {
	a.openFileMode(path, start, end, false)
}

func (a *app) openFileMode(path string, start, end int, preview bool) {
	for i, f := range a.tabs {
		if f.path == path && f.diff == nil {
			a.rememberNavigation(path, start)
			if !preview {
				f.preview = false
			}
			a.focusTab(i)
			a.noteRecent(path)
			if start >= 0 && f.state != nil {
				f.state.Select(start, end)
			}
			a.takeCaret(path, f)
			a.takeSymbol(path, f)
			return
		}
	}
	if !a.requireProject() {
		return
	}
	a.rememberNavigation(path, start)
	switch previewKindOf(path) {
	case viewImage:
		a.openPreviewBinary(path, preview, true)
		return
	case viewVideo:
		a.openPreviewVideo(path, preview)
		return
	case viewBytes:
		a.openPreviewBinary(path, preview, false)
		return
	}
	generation := a.generation
	backend := a.backend
	ctx := a.projectCtx
	go func() {
		text, stamp, err := backend.ReadFile(ctx, path)
		a.update(func() {
			if generation != a.generation {
				return
			}
			if preview && a.previewTarget != path {
				// Another preview was asked for after this one: this read
				// is stale, and would take its place.
				return
			}
			if err != nil {
				if isBinaryReadError(err) {
					// Not text, or too large to edit: the bytes still show.
					a.openPreviewBinary(path, preview, false)
					return
				}
				a.report(err)
				return
			}
			for i, f := range a.tabs {
				if f.path == path && f.diff == nil {
					a.focusTab(i)
					a.noteRecent(path)
					a.stamps[path] = stamp
					a.updateWatchTargets()
					if start >= 0 && f.state != nil {
						f.state.Select(start, end)
					}
					return
				}
			}
			b := editor.NewBuffer(text)
			b.SetLanguage(a.languageForFile(path))
			font := a.editorFont()
			tab := &fileTab{path: path, original: text, preview: preview,
				state: &editor.State{Buffer: b, KeepScrollbars: true, Font: font}}
			tab.state.OnDefinition = func(offset int) { a.defineAt(tab, offset) }
			tab.state.ContextMenu = func(m *ui.Menu) {
				if m.Item("复制路径").Chosen() {
					mygo.Clipboard.WriteText(tab.path)
				}
				linkMenu(m, a, tab)
				if m.Item("在文件树中显示").Chosen() {
					a.revealInTree(tab.path)
					a.sidebar = true
					a.section = "files"
				}
				m.Separator()
				if m.Item("重命名…").Chosen() {
					a.renameTarget, a.renameValue = tab.path, filepath.Base(tab.path)
				}
				m.Separator()
				if m.Item("添加到对话").Chosen() {
					a.addSelectionToAgent(tab)
				}
				if isHTTPFile(tab.path) && m.Item("运行当前 HTTP 请求").Chosen() {
					a.runHTTPAtCursor()
				}
			}
			a.placeTab(tab, preview)
			a.noteRecent(path)
			a.stamps[path] = stamp
			a.watchVersion++
			a.updateWatchTargets()
			a.refreshDiffBase(tab)
			a.lspDidOpen(tab)
			a.debugMarks(tab)
			if start >= 0 {
				tab.state.Select(start, end)
			}
			a.takeCaret(path, tab)
			a.takeSymbol(path, tab)
		})
	}()
}

// placeTab puts a new tab in the editor, or in the place of the preview it
// replaces, and gives it the keyboard.
func (a *app) placeTab(tab *fileTab, preview bool) {
	if preview {
		if i := a.previewIndex(); i >= 0 {
			old := a.tabs[i]
			a.stopVideo(old)
			a.closeHTMLPreview(old)
			a.lspDidClose(old)
			delete(a.stamps, old.path)
			if a.lastActiveTab == old {
				a.lastActiveTab = tab
			}
			a.tabs[i] = tab
			for leftIndex, leftTab := range a.leftTabs {
				if leftTab == old {
					a.leftTabs[leftIndex] = tab
				}
			}
			for rightIndex, rightTab := range a.rightTabs {
				if rightTab == old {
					a.rightTabs[rightIndex] = tab
				}
			}
			if a.split && a.splitPath == old.path {
				a.splitPath = tab.path
			}
			a.focusTab(i)
			return
		}
	}
	a.tabs = append(a.tabs, tab)
	a.focusTab(len(a.tabs) - 1)
}

// previewIndex is the tab another preview replaces, in the pane that has
// the keyboard: the one that is a preview still, and holds no change of
// the user's. A preview that was edited is pinned where it is, so that
// its text is not lost.
func (a *app) previewIndex() int {
	right := a.split && a.focusPane == 1
	tabs := a.tabs
	if right {
		tabs = a.rightTabs
	} else if a.leftTabs != nil {
		tabs = a.leftTabs
	}
	for _, f := range tabs {
		if !f.preview || f.diff != nil || f.commitDiff != nil {
			continue
		}
		if f.state != nil && f.state.Buffer.Modified() {
			f.preview = false
			continue
		}
		return a.globalTabIndex(f.path)
	}
	return -1
}

// pinPreviews turns the previews whose text the user changed into tabs of
// their own, as an edit of a preview does in an IDE.
func (a *app) pinPreviews() {
	for _, f := range a.tabs {
		if f.preview && f.state != nil && f.state.Buffer.Modified() {
			f.preview = false
		}
	}
}
func (a *app) save() {
	if !a.requireProject() {
		return
	}
	a.saveTab(a.active())
}
func (a *app) closeTab(index int) {
	if index < 0 || index >= len(a.tabs) {
		return
	}
	f := a.tabs[index]
	close := func() {
		for i, tab := range a.tabs {
			if tab == f {
				if a.splitPreviewPath == f.path {
					a.splitPreviewPath = ""
				}
				a.stopVideo(f)
				a.closeHTMLPreview(f)
				if f.commitDiff != nil && f.commitDiff.cancel != nil {
					f.commitDiff.cancel()
				}
				a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
				if i < a.selected {
					a.selected--
				}
				if a.selected >= len(a.tabs) {
					a.selected = len(a.tabs) - 1
				}
				a.removePaneTabs(map[*fileTab]bool{f: true})
				delete(a.stamps, f.path)
				a.lspDidClose(f)
				a.updateWatchTargets()
				return
			}
		}
	}
	if f.state != nil && f.state.Buffer.Modified() {
		a.confirm = &confirmation{"关闭文件？", "“" + filepath.Base(f.path) + "”的修改尚未保存。", close}
	} else {
		close()
	}
}
func (a *app) refreshGit() {
	if a.refreshing || a.root == "" || a.disconnected {
		return
	}
	a.refreshing = true
	root, generation := a.root, a.generation
	backend := a.backend
	ctx := a.projectCtx
	go func() {
		repo, err := backend.Status(ctx, root)
		a.update(func() {
			if generation != a.generation {
				return
			}
			a.refreshing = false
			a.repo = repo
			a.gitError = ""
			a.refreshGitOperation()
			if err != nil {
				a.gitError = err.Error()
			}
			// A file that was opened before the repository was known has
			// no base yet: it is given one.
			if a.repo != nil {
				for _, tab := range a.tabs {
					if tab.state != nil && tab.state.DiffBase == nil {
						a.refreshDiffBase(tab)
					}
				}
			}
		})
	}()
}
func (a *app) gitAction(fn func() error) {
	if !a.requireProject() {
		return
	}
	if a.gitBusy {
		return
	}
	a.gitBusy = true
	generation := a.generation
	go func() {
		err := fn()
		a.update(func() {
			if generation != a.generation {
				return
			}
			a.gitBusy = false
			a.report(err)
			a.refreshGit()
			a.refreshGitOperation()
			if a.bottomTab == "worktrees" {
				a.worktreesLoading = false
				a.loadWorktrees()
			}
			if a.bottomTab == "git" {
				a.logLoaded = false
				a.loadLog()
			}
			if a.bottomTab == "stashes" {
				if a.gitStashCancel != nil {
					a.gitStashCancel()
					a.gitStashCancel = nil
				}
				a.gitStashLoading = false
				a.loadGitStashes()
			}
		})
	}()
}
func (a *app) openDiff(change workspace.Change, staged bool) {
	if !a.requireProject() {
		return
	}
	if a.repo == nil {
		return
	}
	root, generation := a.repo.Root, a.generation
	backend := a.backend
	workingPath := a.joinPath(root, change.Path)
	ctx := a.projectCtx
	go func() {
		oldPath := change.Path
		if change.Original != "" {
			oldPath = change.Original
		}
		var old, next string
		var err error
		if staged {
			if change.Code[0] != 'A' {
				old, err = backend.Git(ctx, root, "show", "HEAD:"+oldPath)
			}
			if err == nil && change.Code[0] != 'D' {
				next, err = backend.Git(ctx, root, "show", ":"+change.Path)
			}
		} else {
			if change.Code != "??" {
				old, err = backend.Git(ctx, root, "show", ":"+change.Path)
			}
			if err == nil && change.Code[1] != 'D' {
				next, err = backend.Read(ctx, workingPath)
			}
		}
		a.update(func() {
			if generation != a.generation {
				return
			}
			a.report(err)
			if err != nil {
				return
			}
			before, after := editor.NewBuffer(old), editor.NewBuffer(next)
			before.SetLanguage(a.languageForFile(change.Path))
			after.SetLanguage(a.languageForFile(change.Path))
			label := "工作区"
			if staged {
				label = "已暂存"
			}
			a.tabs = append(a.tabs, &fileTab{path: change.Path + " · " + label, diff: &editor.DiffState{Old: before, New: after, Layout: editor.DiffSplit, KeepScrollbars: true, Font: a.editorFont(), LineHeight: a.editorLineHeight()}})
			a.selected = len(a.tabs) - 1
		})
	}()
}
func (a *app) newTerminal() {
	root, generation := a.root, a.generation
	if root == "" {
		return
	}
	a.showBottom = true
	opts := terminal.Options{Dir: root, ShellIntegration: true, Padding: terminal.Padding{X: 12, Y: 8}, Font: terminal.Font{Size: a.fontSize}, CopyOnSelect: terminal.CopyOnSelectClipboard}
	var remote core.Connection
	connected := a.connection != nil && (a.connection.Kind == core.KindDocker || (a.connection.Kind == core.KindSSH && a.connection.Auth != ""))
	if a.connection != nil {
		remote = *a.connection
		opts.Dir = ""
		opts.ShellIntegration = false
		if !connected {
			command, err := a.connection.TerminalCommand()
			if err != nil {
				a.report(err)
				return
			}
			opts.Command = append([]string{command.Program}, command.Args...)
		}
	}
	go func() {
		if connected {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			conn, err := remote.TerminalConn(ctx)
			cancel()
			if err != nil {
				a.update(func() {
					if generation == a.generation {
						a.report(err)
					}
				})
				return
			}
			opts.Conn = conn
		}
		t, err := terminal.New(opts)
		a.update(func() {
			if generation != a.generation {
				if t != nil {
					t.Close()
				}
				return
			}
			a.report(err)
			if err != nil {
				return
			}
			a.terms = append(a.terms, &shellTab{term: t, name: fmt.Sprintf("shell %d", len(a.terms)+1)})
			a.termSelected = len(a.terms) - 1
		}, func() {
			if t != nil {
				t.Close()
			}
		})
	}()
}
func (a *app) create() {
	if !a.requireProject() {
		return
	}
	p := a.prompt
	if p == nil {
		return
	}
	root, generation := a.root, a.generation
	name, directory := strings.TrimSpace(p.name), p.directory
	backend := a.backend
	ctx := a.projectCtx
	go func() {
		err := backend.Create(ctx, root, name, directory)
		a.update(func() {
			if generation != a.generation {
				return
			}
			a.report(err)
			if err == nil {
				a.prompt = nil
				a.loadDir(root)
				a.refreshIndex()
				if !directory {
					a.openFile(a.joinPath(root, name))
				}
			}
		})
	}()
}

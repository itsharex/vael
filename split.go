package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"vael/internal/workspace"
)

// Splitting the editor: two panes, each showing a file of its own, as an
// IDE's editor does.

// splitEditor splits the editor in two, or puts it back as one.
func (a *app) splitEditor() {
	if a.split {
		a.split = false
		a.splitPath = ""
		a.splitPreviewPath = ""
		a.rightTabs = nil
		a.rightSelected = -1
		a.leftTabs = nil
		a.leftSelected = -1
		a.focusPane = 0
		return
	}
	if len(a.tabs) == 0 {
		return
	}
	a.split = true
	a.leftTabs = append([]*fileTab(nil), a.tabs...)
	a.leftSelected = a.selected
	a.rightTabs = nil
	a.rightSelected = -1
	if a.splitShare <= 0 || a.splitShare >= 100 {
		a.splitShare = 50
	}
	// The right pane takes the file that was open before, if it still is,
	// or the next tab, so that the two panes show different files.
	a.splitPath = ""
	if a.lastActiveTab != nil && a.lastActiveTab.state != nil && a.lastActiveTab.path != a.tabs[a.selected].path {
		for _, f := range a.tabs {
			if f.path == a.lastActiveTab.path && f.diff == nil {
				a.splitPath = f.path
				break
			}
		}
	}
	if a.splitPath == "" && len(a.tabs) > 1 {
		for _, f := range a.tabs {
			if f.state != nil && f.diff == nil && f.path != a.tabs[a.selected].path {
				a.splitPath = f.path
				break
			}
		}
	}
	if a.splitPath == "" && a.tabs[a.selected].state != nil {
		a.splitPath = a.tabs[a.selected].path
	}
	if a.splitPath != "" {
		if i := a.globalTabIndex(a.splitPath); i >= 0 {
			a.rightTabs = append(a.rightTabs, a.tabs[i])
			a.rightSelected = 0
		}
	}
	a.focusPane = 0
}

func (a *app) globalTabIndex(path string) int {
	for i, tab := range a.tabs {
		if tab.path == path {
			return i
		}
	}
	return -1
}

func (a *app) addRightTab(tab *fileTab) int {
	for i, existing := range a.rightTabs {
		if existing == tab || existing.path == tab.path {
			a.rightSelected = i
			a.splitPath = existing.path
			return i
		}
	}
	a.rightTabs = append(a.rightTabs, tab)
	a.rightSelected = len(a.rightTabs) - 1
	a.splitPath = tab.path
	return a.rightSelected
}

func (a *app) addLeftTab(tab *fileTab) int {
	for i, existing := range a.leftTabs {
		if existing == tab || existing.path == tab.path {
			a.leftSelected = i
			a.selected = a.globalTabIndex(existing.path)
			return i
		}
	}
	a.leftTabs = append(a.leftTabs, tab)
	a.leftSelected = len(a.leftTabs) - 1
	a.selected = a.globalTabIndex(tab.path)
	return a.leftSelected
}

func (a *app) removeRightTabs(dropping map[*fileTab]bool) {
	var selected *fileTab
	if a.rightSelected >= 0 && a.rightSelected < len(a.rightTabs) {
		selected = a.rightTabs[a.rightSelected]
	}
	kept := a.rightTabs[:0]
	for _, tab := range a.rightTabs {
		if !dropping[tab] {
			kept = append(kept, tab)
		}
	}
	a.rightTabs = kept
	if len(kept) == 0 {
		a.rightSelected, a.splitPath = -1, ""
		return
	}
	a.rightSelected = -1
	for i, tab := range kept {
		if tab == selected {
			a.rightSelected = i
			break
		}
	}
	if a.rightSelected < 0 {
		a.rightSelected = min(max(0, a.rightSelected), len(kept)-1)
	}
	a.splitPath = kept[a.rightSelected].path
}

func (a *app) removePaneTabs(dropping map[*fileTab]bool) {
	if a.leftTabs != nil {
		var selected *fileTab
		if a.leftSelected >= 0 && a.leftSelected < len(a.leftTabs) {
			selected = a.leftTabs[a.leftSelected]
		}
		kept := a.leftTabs[:0]
		for _, tab := range a.leftTabs {
			if !dropping[tab] {
				kept = append(kept, tab)
			}
		}
		a.leftTabs = kept
		if len(kept) == 0 {
			a.leftSelected, a.selected = -1, -1
		} else {
			a.leftSelected = -1
			for i, tab := range kept {
				if tab == selected {
					a.leftSelected = i
					break
				}
			}
			if a.leftSelected < 0 {
				a.leftSelected = 0
			}
			a.selected = a.globalTabIndex(kept[a.leftSelected].path)
		}
	}
	a.removeRightTabs(dropping)
}

// selectedTab is the file the left pane shows.
func (a *app) selectedTab() *fileTab {
	if a.leftTabs != nil {
		if a.leftSelected < 0 || a.leftSelected >= len(a.leftTabs) {
			return nil
		}
		return a.leftTabs[a.leftSelected]
	}
	if a.selected < 0 || a.selected >= len(a.tabs) {
		return nil
	}
	return a.tabs[a.selected]
}

// splitIndex is the tab the right pane shows, -1 when it shows none.
func (a *app) splitIndex() int {
	if !a.split || a.splitPath == "" {
		return -1
	}
	if a.rightSelected >= 0 && a.rightSelected < len(a.rightTabs) {
		return a.globalTabIndex(a.rightTabs[a.rightSelected].path)
	}
	return -1
}

// paneTab is the file a pane shows.
func (a *app) paneTab(pane int) *fileTab {
	if pane == 1 {
		if i := a.splitIndex(); i >= 0 {
			return a.rightTabs[a.rightSelected]
		}
		return nil
	}
	return a.selectedTab()
}

// paneIndex is the tab a pane shows among the tabs, -1 when none.
func (a *app) paneIndex(pane int) int {
	if pane == 1 {
		return a.rightSelected
	}
	if a.leftTabs != nil {
		return a.leftSelected
	}
	return a.selected
}

// activeIndex is the tab the pane with the keyboard shows, -1 for none.
func (a *app) activeIndex() int {
	if a.split && a.focusPane == 1 {
		if tab := a.paneTab(1); tab != nil {
			return a.globalTabIndex(tab.path)
		}
	}
	if a.selected >= 0 && a.selected < len(a.tabs) {
		return a.selected
	}
	return -1
}

// focusTab chooses a tab in the pane that has the keyboard, as a click on
// its strip does: the left pane's choice, or the file the right pane shows.
func (a *app) focusTab(index int) {
	if index < 0 || index >= len(a.tabs) {
		return
	}
	if a.split && a.focusPane == 1 {
		a.addRightTab(a.tabs[index])
		return
	}
	if a.leftTabs != nil {
		a.addLeftTab(a.tabs[index])
		return
	}
	a.selected = index
}

func (a *app) focusPaneTab(pane, index int) {
	if pane == 1 {
		if index >= 0 && index < len(a.rightTabs) {
			a.rightSelected = index
			a.splitPath = a.rightTabs[index].path
			a.focusPane = 1
		}
		return
	}
	if a.leftTabs != nil {
		if index >= 0 && index < len(a.leftTabs) {
			a.focusPane = 0
			a.leftSelected = index
			a.selected = a.globalTabIndex(a.leftTabs[index].path)
		}
		return
	}
	if index >= 0 && index < len(a.tabs) {
		a.focusPane = 0
		a.focusTab(index)
	}
}

func (a *app) closePaneTab(pane, index int) {
	var tabs []*fileTab
	if pane == 1 {
		tabs = a.rightTabs
	} else if a.leftTabs != nil {
		tabs = a.leftTabs
	} else {
		global := a.paneIndex(0)
		a.closeTab(global)
		return
	}
	if index < 0 || index >= len(tabs) {
		return
	}
	tab := tabs[index]
	if a.splitPreviewPath == tab.path {
		a.splitPreviewPath = ""
	}
	otherHas := false
	other := a.leftTabs
	if pane == 0 {
		other = a.rightTabs
	}
	for _, candidate := range other {
		if candidate == tab {
			otherHas = true
			break
		}
	}
	if !otherHas {
		if global := a.globalTabIndex(tab.path); global >= 0 {
			a.closeTab(global)
		}
		return
	}
	if pane == 1 {
		a.rightTabs = append(a.rightTabs[:index], a.rightTabs[index+1:]...)
		if len(a.rightTabs) == 0 {
			a.rightSelected, a.splitPath = -1, ""
		} else {
			if index < a.rightSelected {
				a.rightSelected--
			} else if a.rightSelected >= len(a.rightTabs) {
				a.rightSelected = len(a.rightTabs) - 1
			}
			a.splitPath = a.rightTabs[a.rightSelected].path
		}
		return
	}
	a.leftTabs = append(a.leftTabs[:index], a.leftTabs[index+1:]...)
	if len(a.leftTabs) == 0 {
		a.leftSelected, a.selected = -1, -1
	} else {
		if index < a.leftSelected {
			a.leftSelected--
		} else if a.leftSelected >= len(a.leftTabs) {
			a.leftSelected = len(a.leftTabs) - 1
		}
		a.selected = a.globalTabIndex(a.leftTabs[a.leftSelected].path)
	}
}

// updateFocusPane follows the keyboard: the pane whose editor has it is the
// pane the app acts on.
func (a *app) updateFocusPane() {
	if !a.split {
		a.focusPane = 0
		return
	}
	for pane := 0; pane <= 1; pane++ {
		f := a.paneTab(pane)
		if f != nil && f.state != nil && f.state.Focused() {
			a.focusPane = pane
			return
		}
	}
}

// takeSymbol puts the caret on a declaration a quick open named, once the
// file of it is open.
func (a *app) takeSymbol(path string, tab *fileTab) {
	if a.pendingSymbol == "" || tab == nil || tab.state == nil {
		return
	}
	at := strings.Index(a.pendingSymbol, "|")
	if at < 0 {
		a.pendingSymbol = ""
		return
	}
	if a.pendingSymbol[:at] != path {
		return
	}
	name := a.pendingSymbol[at+1:]
	a.pendingSymbol = ""
	for _, symbol := range workspace.SymbolsInFile(tab.path, tab.state.Buffer.String()) {
		if strings.EqualFold(symbol.Name, name) {
			tab.state.GoTo(editor.Pos{Line: symbol.Line - 1, Col: symbol.Column - 1})
			return
		}
	}
}

// emptyPaneView is what a split pane shows without a file.
func (a *app) emptyPaneView(c *ui.Context, p palette) {
	ui.Column(c).FillWidth().Grow(1).Center().Gap(10).Children(func() {
		ui.Text(c, "这一栏还没有文件").FontSize(13).TextColor(p.muted)
		if ui.Button(c, "在右栏打开…").Clicked() {
			a.focusPaneOn(1)
			a.quickQuery = ""
			a.quickOpen = true
		}
	})
}

// focusPaneOn gives the keyboard to a pane, so that what opens next opens
// there.
func (a *app) focusPaneOn(pane int) {
	a.focusPane = pane
}

// splitIcon is two panes side by side.
var splitIcon = lineIcon(`<rect x="3" y="4" width="18" height="16" rx="2"/><line x1="12" y1="4" x2="12" y2="20"/>`)

// focusTabNumber gives the keyboard to a tab by its place, as Cmd+1 to
// Cmd+9 do; 9 is the last tab, as a browser's.
func (a *app) focusTabNumber(number int) {
	if a.split && a.focusPane == 1 {
		if len(a.rightTabs) == 0 || number <= 0 {
			return
		}
		if number >= 9 {
			a.focusPaneTab(1, len(a.rightTabs)-1)
		} else if number <= len(a.rightTabs) {
			a.focusPaneTab(1, number-1)
		}
		return
	}
	if a.split && a.focusPane == 0 && a.leftTabs != nil {
		if len(a.leftTabs) == 0 || number <= 0 {
			return
		}
		if number >= 9 {
			a.focusPaneTab(0, len(a.leftTabs)-1)
		} else if number <= len(a.leftTabs) {
			a.focusPaneTab(0, number-1)
		}
		return
	}
	if a.split && a.focusPane == 0 && a.leftTabs != nil {
		if number <= 0 || len(a.leftTabs) == 0 {
			return
		}
		if number >= 9 {
			a.focusPaneTab(0, len(a.leftTabs)-1)
		} else if number <= len(a.leftTabs) {
			a.focusPaneTab(0, number-1)
		}
		return
	}
	if len(a.tabs) == 0 || number <= 0 {
		return
	}
	if number >= 9 {
		a.focusTab(len(a.tabs) - 1)
		return
	}
	if number <= len(a.tabs) {
		a.focusTab(number - 1)
	}
}

// moveTabToNextPane shows the tab that is open in the other editor pane,
// opening the split when there is none, as See's Move Tab to Next Editor
// does.
func (a *app) moveTabToNextPane() {
	index := a.activeIndex()
	if index < 0 || index >= len(a.tabs) {
		return
	}
	if !a.split {
		a.splitEditor()
		if !a.split {
			return
		}
	}
	if a.focusPane == 0 {
		a.addRightTab(a.tabs[index])
		a.focusPane = 1
		return
	}
	tab := a.tabs[index]
	for i, right := range a.rightTabs {
		if right == tab {
			a.rightTabs = append(a.rightTabs[:i], a.rightTabs[i+1:]...)
			break
		}
	}
	if len(a.rightTabs) == 0 {
		a.rightSelected, a.splitPath = -1, ""
	} else {
		a.rightSelected = min(a.rightSelected, len(a.rightTabs)-1)
		a.splitPath = a.rightTabs[a.rightSelected].path
	}
	a.addLeftTab(tab)
	a.focusPane = 0
}

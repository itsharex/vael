package main

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"vael/internal/workspace"
)

// Merge conflicts: the markers Git leaves in a file, the two sides they
// hold, and a way to keep one, the other, or both, as See resolves a
// conflict.

// conflictBlock is one conflict of a file: where it is, and what each side
// says.
type conflictBlock struct {
	start, end             int
	ours, base, theirs     string
	oursLabel, theirsLabel string
}

// conflictChoice is what to keep of a conflict.
type conflictChoice uint8

const (
	keepOurs conflictChoice = iota
	keepTheirs
	keepBothOursFirst
	keepBothTheirsFirst
)

// conflictMarkers are the starts of the lines Git writes at a conflict.
const (
	conflictOurs   = "<<<<<<<"
	conflictBase   = "|||||||"
	conflictSplit  = "======="
	conflictTheirs = ">>>>>>>"
)

// textLine is a line of a file and where it starts and ends, the end after
// its newline.
type textLine struct {
	text       string
	start, end int
}

// linesOf splits text into lines, keeping the newline with the line.
func linesOf(text string) []textLine {
	var lines []textLine
	for offset := 0; offset < len(text); {
		end := len(text)
		if i := strings.IndexByte(text[offset:], '\n'); i >= 0 {
			end = offset + i + 1
		}
		lines = append(lines, textLine{text: text[offset:end], start: offset, end: end})
		offset = end
	}
	return lines
}

// lineBody is a line without its newline.
func lineBody(line string) string { return strings.TrimRight(line, "\r\n") }

// markerLabel is what a marker line names after its markers.
func markerLabel(line, marker string) string {
	return strings.TrimSpace(strings.TrimPrefix(lineBody(line), marker))
}

// conflictBlocks reads the conflicts of a file. A conflict starts at a
// line of <<<<<<<, has ours until ======= (with an optional base between
// ||||||| and =======), theirs until >>>>>>>, and ends after that line.
// A conflict that is not closed is left alone.
func conflictBlocks(text string) []conflictBlock {
	lines := linesOf(text)
	var blocks []conflictBlock
	for i := 0; i < len(lines); i++ {
		if !strings.HasPrefix(lineBody(lines[i].text), conflictOurs) {
			continue
		}
		block := conflictBlock{
			start:     lines[i].start,
			oursLabel: markerLabel(lines[i].text, conflictOurs),
		}
		var ours, base, theirs strings.Builder
		side := 0 // 0 ours, 1 base, 2 theirs
		closed := false
		j := i + 1
		for ; j < len(lines); j++ {
			body := lineBody(lines[j].text)
			switch {
			case strings.HasPrefix(body, conflictBase) && side == 0:
				side = 1
			case strings.HasPrefix(body, conflictSplit) && side < 2:
				side = 2
			case strings.HasPrefix(body, conflictTheirs) && side == 2:
				block.end = lines[j].end
				block.ours, block.base, block.theirs = ours.String(), base.String(), theirs.String()
				block.theirsLabel = markerLabel(lines[j].text, conflictTheirs)
				closed = true
			default:
				switch side {
				case 0:
					ours.WriteString(lines[j].text)
				case 1:
					base.WriteString(lines[j].text)
				case 2:
					theirs.WriteString(lines[j].text)
				}
			}
			if closed {
				break
			}
		}
		if !closed {
			continue
		}
		blocks = append(blocks, block)
		i = j
	}
	return blocks
}

// conflictText is what a choice writes in place of a conflict.
func conflictText(block conflictBlock, choice conflictChoice) string {
	switch choice {
	case keepTheirs:
		return block.theirs
	case keepBothOursFirst:
		return joinSides(block.ours, block.theirs)
	case keepBothTheirsFirst:
		return joinSides(block.theirs, block.ours)
	default:
		return block.ours
	}
}

// joinSides puts one side after the other, with a newline between when the
// first does not end with one.
func joinSides(first, second string) string {
	if first == "" {
		return second
	}
	if second == "" {
		return first
	}
	if !strings.HasSuffix(first, "\n") {
		first += "\n"
	}
	return first + second
}

// conflictOf is the conflicts of a tab, read again when its text changed.
func (a *app) conflictOf(tab *fileTab) []conflictBlock {
	if tab == nil || tab.state == nil {
		return nil
	}
	version := tab.state.Buffer.Version()
	if !tab.conflictKnown || tab.conflictVersion != version {
		tab.conflictBlocks = conflictBlocks(tab.state.Buffer.String())
		tab.conflictVersion, tab.conflictKnown = version, true
	}
	return tab.conflictBlocks
}

// conflictChange is the unmerged change of a file, when Git reports one.
func (a *app) conflictChange(path string) *workspace.Change {
	if a.repo == nil {
		return nil
	}
	// Most of the time there is no merge at all: do not ask the file
	// system about every tab in every frame. A direct path answers the
	// usual case; a repository opened through a symbolic link falls back
	// to the relative path.
	slash := filepathSlash(path)
	suffix := false
	for i := range a.repo.Changes {
		change := &a.repo.Changes[i]
		if !change.Conflicted() {
			continue
		}
		if a.joinPath(a.repo.Root, change.Path) == path {
			return change
		}
		if strings.HasSuffix(slash, "/"+change.Path) {
			suffix = true
		}
	}
	if !suffix {
		return nil
	}
	rel, err := a.gitRel(a.repo.Root, path)
	if err != nil {
		return nil
	}
	for i := range a.repo.Changes {
		change := &a.repo.Changes[i]
		if change.Path == rel && change.Conflicted() {
			return change
		}
	}
	return nil
}

// conflictAt is the conflict at or after the caret, and its place among
// the conflicts.
func conflictAt(tab *fileTab, blocks []conflictBlock) (int, *conflictBlock) {
	if len(blocks) == 0 {
		return -1, nil
	}
	cursor := 0
	if tab != nil && tab.state != nil {
		cursor = tab.state.Cursor()
	}
	for i := range blocks {
		if cursor >= blocks[i].start && cursor <= blocks[i].end {
			return i, &blocks[i]
		}
	}
	for i := range blocks {
		if blocks[i].start > cursor {
			return i, &blocks[i]
		}
	}
	return len(blocks) - 1, &blocks[len(blocks)-1]
}

// resolveConflict keeps one side of a conflict, as a button of the toolbar
// asks: the text of the file is edited, so Undo takes the resolution back.
func (a *app) resolveConflict(tab *fileTab, index int, choice conflictChoice) {
	if tab == nil || tab.state == nil {
		return
	}
	blocks := a.conflictOf(tab)
	if index < 0 || index >= len(blocks) {
		return
	}
	block := blocks[index]
	tab.state.Buffer.Edit(editor.Edit{Start: block.start, End: block.end, Text: conflictText(block, choice)})
	tab.preview = false
	tab.conflictKnown = false
}

// focusConflict puts the next or previous conflict in view, wrapping at
// either end.
func (a *app) focusConflict(tab *fileTab, delta int) {
	if tab == nil || tab.state == nil {
		return
	}
	blocks := a.conflictOf(tab)
	if len(blocks) == 0 {
		return
	}
	index, _ := conflictAt(tab, blocks)
	index = (index + delta) % len(blocks)
	if index < 0 {
		index += len(blocks)
	}
	block := blocks[index]
	tab.state.Select(block.start, block.end)
}

// conflictToolbar draws the sides of the conflict at the caret, with what
// to keep of it, above the file. Every file with markers gets it, whether
// Git still lists it as unmerged or not.
func (a *app) conflictToolbar(c *ui.Context, p palette, tab *fileTab, pane int) {
	if tab == nil || tab.state == nil || tab.diff != nil || tab.commitDiff != nil {
		return
	}
	blocks := a.conflictOf(tab)
	change := a.conflictChange(tab.path)
	if len(blocks) == 0 && change == nil {
		return
	}
	index, block := conflictAt(tab, blocks)
	ui.Column(c).FillWidth().Shrink(0).Padding(6, 10).Gap(4).
		Background(p.warnSoft).BorderWidth(0, 0, 1, 0).BorderColor(p.warn).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, alertIcon).Size(12, 12).TextColor(p.warn)
			title := "合并冲突"
			if len(blocks) > 0 {
				title += " · " + itoa(index+1) + " / " + itoa(len(blocks))
			} else {
				title += " · 冲突标记已解决"
			}
			ui.Text(c, title).FontSize(11.5).FontWeight(650).TextColor(p.text)
			if block != nil {
				labels := "当前 " + block.oursLabel + " · 传入 " + block.theirsLabel
				ui.Text(c, labels).FontSize(10).TextColor(p.muted).Grow(1).MinWidth(0).
					SingleLine().Ellipsis("…").Tooltip(labels)
				if quiet(c, "上一个", false, p) {
					a.focusConflict(tab, -1)
				}
				if quiet(c, "下一个", false, p) {
					a.focusConflict(tab, 1)
				}
			} else {
				ui.Spacer(c)
			}
			if change != nil {
				canSave := !tab.saving && len(blocks) == 0
				save := ui.ButtonBase(c).Height(22).Padding(0, 8).Radius(4).Label("保存并暂存").
					Disabled(!canSave)
				save.Children(func() { ui.Text(c, "保存并暂存").FontSize(10.5).TextColor(p.text) })
				if save.Hovered() && canSave {
					save.Background(p.edge)
				}
				save.Tooltip("解决所有冲突后保存，并把文件加入暂存区")
				if save.Clicked() {
					a.saveAndStage(tab)
				}
			}
		})
		if block == nil {
			return
		}
		ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "保留").FontSize(10.5).TextColor(p.muted).Padding(0, 2)
			for _, choice := range []struct {
				label string
				value conflictChoice
			}{
				{"当前", keepOurs},
				{"传入", keepTheirs},
				{"当前 + 传入", keepBothOursFirst},
				{"传入 + 当前", keepBothTheirsFirst},
			} {
				choice := choice
				if quiet(c, choice.label, false, p) {
					a.focusPaneOn(pane)
					a.resolveConflict(tab, index, choice.value)
				}
			}
		})
	})
}

// saveAndStage writes the resolved file and stages it, as See's Save and
// Stage does: the commit is the user's to make.
func (a *app) saveAndStage(tab *fileTab) {
	if tab == nil || tab.state == nil || tab.saving {
		return
	}
	a.prepareSave(tab)
	tab.preview = false
	tab.saving = true
	text, original := tab.state.Buffer.String(), tab.original
	path := tab.path
	generation, backend, ctx := a.generation, a.backend, a.projectCtx
	root := a.root
	if a.repo != nil {
		root = a.repo.Root
	}
	var change *workspace.Change
	if current := a.conflictChange(path); current != nil {
		copied := *current
		change = &copied
	}
	go func() {
		stamp, err := backend.Save(ctx, path, original, text)
		var stageErr error
		if err == nil && change != nil {
			stageErr = backend.Stage(ctx, root, *change)
		}
		a.update(func() {
			if generation != a.generation {
				return
			}
			tab.saving = false
			if err != nil {
				a.report(err)
				return
			}
			tab.original = text
			a.stamps[path] = stamp
			delete(a.stale, path)
			a.lspDidSave(tab, text)
			if text == tab.state.Buffer.String() {
				tab.state.Buffer.MarkSaved()
			}
			a.refreshGit()
			if stageErr != nil {
				a.message, a.messageKind = "已保存，但暂存失败："+stageErr.Error(), "error"
				return
			}
			a.message, a.messageKind = "已保存并暂存 "+filepath.Base(path)+"。", "success"
		})
	}()
}

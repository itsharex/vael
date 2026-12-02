package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

var inlineDiffIcon = lineIcon(`<path d="M5 4h14v16H5z"/><path d="M8 8h2m4 0h4M8 12h2m4 0h4M8 16h2m4 0h4"/><path d="M10 7v2m0 2v2m0 2v2"/>`)
var splitDiffIcon = lineIcon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M12 4v16M6 8h3m-3 4h3m6-4h3m-3 4h3"/>`)

// All file and commit diffs share the last chosen layout, including files
// that arrive after a commit's toolbar has been used while loading.
func (a *app) diffLayoutControls(c *ui.Context, p palette) {
	if iconButton(c, inlineDiffIcon, "行内对比", a.diffLayout == editor.DiffUnified, p) {
		a.diffLayout = editor.DiffUnified
	}
	if iconButton(c, splitDiffIcon, "分栏对比", a.diffLayout == editor.DiffSplit, p) {
		a.diffLayout = editor.DiffSplit
	}
}

func (a *app) fileDiffToolbar(c *ui.Context, p palette) {
	ui.Row(c).FillWidth().Height(32).Shrink(0).Padding(0, 6).Gap(4).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "文件差异").FontSize(11).TextColor(p.muted).Grow(1)
		a.diffLayoutControls(c, p)
	})
	ui.Divider(c)
}

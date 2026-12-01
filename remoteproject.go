package main

import (
	"path"

	"github.com/egoist/mygo/ui"
)

func (a *app) openRemoteProjectPicker() {
	if a.backend == nil || a.connection == nil {
		return
	}
	root := a.root
	if root == "" {
		root = a.connection.Root
	}
	a.remoteProjectPicker = &remoteProjectPicker{path: root}
	a.loadRemoteProjectEntries(a.remoteProjectPicker)
}

func (a *app) loadRemoteProjectEntries(picker *remoteProjectPicker) {
	if picker == nil || a.backend == nil {
		return
	}
	picker.loading, picker.err = true, ""
	backend, target, generation := a.backend, picker.path, a.generation
	ctx := a.projectCtx
	go func() {
		entries, err := backend.List(ctx, target)
		a.update(func() {
			if picker != a.remoteProjectPicker || generation != a.generation || picker.path != target {
				return
			}
			picker.loading = false
			picker.err = errorString(err)
			picker.entries = entries
		})
	}()
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (a *app) remoteProjectPickerView(c *ui.Context, p palette) {
	picker := a.remoteProjectPicker
	if picker == nil {
		return
	}
	open := true
	ui.Modal(c, &open, func() {
		ui.Column(c).Width(520).Padding(18).Gap(10).Children(func() {
			ui.Text(c, "打开环境中的项目").FontSize(17).FontWeight(650)
			ui.Text(c, picker.path).FontSize(11).TextColor(p.muted).SingleLine().Ellipsis("…")
			ui.Row(c).Gap(8).Children(func() {
				if ui.Button(c, "上级目录").Disabled(picker.loading || path.Dir(picker.path) == picker.path).Clicked() {
					picker.path = path.Dir(picker.path)
					a.loadRemoteProjectEntries(picker)
				}
				if ui.Button(c, "刷新").Disabled(picker.loading).Clicked() {
					a.loadRemoteProjectEntries(picker)
				}
				ui.Spacer(c)
				if ui.PrimaryButton(c, "打开此文件夹").Disabled(picker.loading).Clicked() {
					root := picker.path
					open = false
					a.remoteProjectPicker = nil
					a.openProject(root)
				}
			})
			if picker.loading {
				ui.Text(c, "正在读取目录…").FontSize(11).TextColor(p.muted)
			} else if picker.err != "" {
				ui.Text(c, picker.err).FontSize(11).TextColor(p.danger)
			} else {
				ui.Scroll(c).FillWidth().MaxHeight(340).Children(func() {
					for _, entry := range picker.entries {
						if !entry.Dir {
							continue
						}
						entry := entry
						if ui.Button(c, "📁  "+entry.Name).FillWidth().Clicked() {
							picker.path = entry.Path
							a.loadRemoteProjectEntries(picker)
						}
					}
				})
			}
			ui.Row(c).FillWidth().Children(func() {
				ui.Spacer(c)
				if ui.Button(c, "取消").Clicked() {
					open = false
				}
			})
		})
	})
	if !open {
		a.remoteProjectPicker = nil
	}
}

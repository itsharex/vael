package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

// Videos: a file played with the system's media engine, as See plays one,
// with its own controls and no copy through memory when the file is local.

// openPreviewVideo opens a video in a tab, playing it with the system's
// media engine. A local file streams from disk; a remote project reads its
// bytes first, and a file that does not play shows its bytes instead, so
// that it still opens.
func (a *app) openPreviewVideo(path string, preview bool) {
	if !a.requireProject() {
		return
	}
	// The system's player is made on the UI thread: its engine belongs to
	// the thread that made it.
	if a.connection == nil {
		player, err := video.Open(path)
		if preview && a.previewTarget != path {
			if player != nil {
				player.Close()
			}
			return
		}
		a.placeVideo(path, preview, player, nil, err)
		return
	}
	generation, backend, ctx := a.generation, a.backend, a.projectCtx
	go func() {
		data, _, err := backend.ReadBytes(ctx, path)
		a.update(func() {
			if generation != a.generation || (preview && a.previewTarget != path) {
				return
			}
			if err != nil {
				a.message, a.messageKind = "无法读取这个视频："+err.Error(), "error"
				return
			}
			player, playErr := video.OpenData(data)
			a.placeVideo(path, preview, player, data, playErr)
		})
	}()
}

// placeVideo puts a player in the tab of its file, or in the place of the
// preview before it.
func (a *app) placeVideo(path string, preview bool, player *ui.VideoPlayer, data []byte, err error) {
	if err != nil {
		a.message, a.messageKind = "无法播放这个视频："+err.Error()+"，改为显示字节。", "info"
		a.openPreviewBinary(path, preview, false)
		return
	}
	for i, f := range a.tabs {
		if f.path == path && f.diff == nil && f.commitDiff == nil {
			if !preview {
				f.preview = false
			}
			a.stopVideo(f)
			f.video, f.bytes, f.view = player, data, viewVideo
			a.focusTab(i)
			a.noteRecent(path)
			return
		}
	}
	tab := &fileTab{path: path, video: player, bytes: data, view: viewVideo, preview: preview}
	a.placeTab(tab, preview)
	a.noteRecent(path)
}

// stopVideo closes the player of a tab, releasing its media framework
// resources. It is called when the tab, or the project, goes.
func (a *app) stopVideo(tab *fileTab) {
	if tab != nil && tab.video != nil {
		tab.video.Close()
		tab.video = nil
	}
}

// syncVideoPlayback pauses the videos whose tabs are not on screen, as See
// pauses one when another tab replaces it. Coming back does not start it
// again: Play does.
func (a *app) syncVideoPlayback() {
	visible := map[*fileTab]bool{}
	if tab := a.paneTab(0); tab != nil {
		visible[tab] = true
	}
	if a.split && !a.zen {
		if tab := a.paneTab(1); tab != nil {
			visible[tab] = true
		}
	}
	for _, tab := range a.tabs {
		if tab.video != nil && !visible[tab] && tab.video.Playing() {
			tab.video.Pause()
		}
	}
}

// mediaTime writes a position or length of a video, as 1:02 or 1:02:03.
func mediaTime(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d / time.Second)
	hours, minutes, seconds := total/3600, total/60%60, total%60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}
	return fmt.Sprintf("%d:%02d", minutes, seconds)
}

// videoPreviewView draws the video with play, seek, mute and loop, and a
// way to its bytes or a picture.
func (a *app) videoPreviewView(c *ui.Context, p palette, f *fileTab, pane int) {
	// One player cannot show in two editor panes: the right one says where
	// the video is.
	if pane == 1 && a.paneTab(0) == f {
		ui.Column(c).FillWidth().Grow(1).Center().Gap(6).Children(func() {
			ui.Text(c, "视频在左侧播放").FontSize(12).TextColor(p.muted)
		})
		return
	}
	player := f.video
	rel := f.path
	if r, err := a.relativePath(a.root, f.path); err == nil {
		rel = r
	}
	ui.Row(c).FillWidth().Height(34).Shrink(0).Padding(0, 10).Gap(6).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(p.edge).Children(func() {
		if player == nil {
			ui.Text(c, "视频不可用").FontSize(12).TextColor(p.text).Grow(1)
			return
		}
		playIconNow := playIcon
		tip := "播放"
		if player.Playing() {
			playIconNow, tip = pauseIcon, "暂停"
		}
		if iconButton(c, playIconNow, tip, false, p) {
			if player.Playing() {
				player.Pause()
			} else {
				player.Play()
			}
		}
		if quiet(c, "« 10 秒", false, p) {
			player.Seek(max(0, player.Position()-10*time.Second))
		}
		if quiet(c, "10 秒 »", false, p) {
			player.Seek(player.Position() + 10*time.Second)
		}
		ui.Textf(c, "%s / %s", mediaTime(player.Position()), mediaTime(player.Duration())).
			Font("monospace").FontSize(10.5).TextColor(p.muted).FontFeatures("tnum")
		ui.Text(c, rel).FontSize(11).TextColor(p.muted).Grow(1).MinWidth(0).
			SingleLine().Ellipsis("…").Tooltip(rel)
		mute := "静音"
		if player.Muted() {
			mute = "取消静音"
		}
		if quiet(c, mute, false, p) {
			player.SetMuted(!player.Muted())
		}
		loop := "循环"
		if player.Loop() {
			loop = "循环中"
		}
		if quiet(c, loop, player.Loop(), p) {
			player.SetLoop(!player.Loop())
		}
		if quiet(c, "显示字节", false, p) {
			f.view = viewBytes
			if len(f.bytes) == 0 {
				a.showBytesOf(f)
			}
		}
	})
	ui.Column(c).FillWidth().Grow(1).MinHeight(0).Padding(12).Children(func() {
		// The element is built even before the first frame and after an
		// error: the system's engine decodes while it shows, and builds a
		// frame of the window when the picture comes.
		if player == nil {
			ui.Text(c, "视频不可用").FontSize(12).TextColor(p.muted)
			return
		}
		if err := player.Err(); err != nil {
			ui.Text(c, "无法播放这个视频："+err.Error()).FontSize(12).TextColor(p.danger)
			if ui.Button(c, "显示字节").Clicked() {
				f.view = viewBytes
				if len(f.bytes) == 0 {
					a.showBytesOf(f)
				}
			}
		} else if !player.Ready() {
			ui.Text(c, "正在打开视频…").FontSize(11).TextColor(p.muted)
		}
		ui.Video(c, player).FillWidth().Grow(1).MinWidth(0).Fit(ui.Contain)
	})
}

// showBytesOf reads a file's bytes for the hexadecimal view, for a picture
// or a video whose bytes were not read when it opened.
func (a *app) showBytesOf(tab *fileTab) {
	if tab == nil || !a.requireProject() {
		return
	}
	path, generation, backend, ctx := tab.path, a.generation, a.backend, a.projectCtx
	go func() {
		data, _, err := backend.ReadBytes(ctx, path)
		a.update(func() {
			if generation != a.generation {
				return
			}
			a.report(err)
			if err != nil {
				return
			}
			tab.bytes = data
			tab.hexDone = false
			tab.view = viewBytes
		})
	}()
}

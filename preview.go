package main

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// Previews: a file shown as what it is rather than as text, as See shows a
// picture, a Markdown page or the bytes of a binary file.

// tabView says how a tab shows its file.
type tabView uint8

const (
	// viewText is the editor's text, the view of a file that can be
	// edited.
	viewText tabView = iota
	// viewMarkdown renders the buffer as Markdown.
	viewMarkdown
	// viewSVG renders an SVG document from its source buffer.
	viewSVG
	// viewHTML renders an HTML document in the system web view.
	viewHTML
	// viewImage shows a picture decoded from the file.
	viewImage
	// viewBytes shows the file in hexadecimal, with its printable text.
	viewBytes
	// viewVideo plays a video with the system's media engine.
	viewVideo
)

// imageExts are the kinds of file the editor opens as a picture.
var imageExts = map[string]bool{
	".png":  true,
	".jpg":  true,
	".jpeg": true,
	".gif":  true,
	".webp": true,
	".bmp":  true,
	".ico":  true,
	".icns": true,
}

// binaryExts are the kinds of file that are not text, and open as bytes.
var binaryExts = map[string]bool{
	".pdf": true, ".zip": true, ".gz": true, ".tgz": true, ".bz2": true, ".xz": true,
	".tar": true, ".jar": true, ".wasm": true, ".exe": true, ".dll": true, ".so": true,
	".dylib": true, ".bin": true, ".class": true, ".o": true, ".a": true, ".lib": true,
	".ttf": true, ".otf": true, ".woff": true, ".woff2": true, ".eot": true,
	".mp3": true, ".wav": true, ".flac": true, ".ogg": true,
	".db": true, ".sqlite": true, ".sqlite3": true, ".dmg": true, ".iso": true,
}

// videoExts are the kinds of file the editor plays.
var videoExts = map[string]bool{
	".mp4": true, ".m4v": true, ".mov": true, ".webm": true, ".mkv": true,
	".avi": true, ".wmv": true,
}

// markdownExt reports whether a file is Markdown.
func markdownExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown", ".mdown", ".mkd":
		return true
	}
	return false
}

func svgExt(path string) bool { return strings.EqualFold(filepath.Ext(path), ".svg") }

func htmlExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm", ".xhtml":
		return true
	}
	return false
}

// previewKindOf says how a file opens: a picture, its bytes, or its text.
func previewKindOf(path string) tabView {
	ext := strings.ToLower(filepath.Ext(path))
	if imageExts[ext] {
		return viewImage
	}
	if videoExts[ext] {
		return viewVideo
	}
	if binaryExts[ext] {
		return viewBytes
	}
	return viewText
}

// isBinaryReadError reports whether reading a file as text failed because
// the file is not text, or is too large to edit: both have a preview.
func isBinaryReadError(err error) bool {
	if err == nil {
		return false
	}
	text := err.Error()
	return strings.Contains(text, "UTF-8") || strings.Contains(text, "MiB")
}

// openPreviewBinary opens a picture, or the bytes of a binary file. A
// picture that cannot be decoded falls back to its bytes, so that the file
// still shows something.
func (a *app) openPreviewBinary(path string, preview bool, asImage bool) {
	if !a.requireProject() {
		return
	}
	generation, backend, ctx := a.generation, a.backend, a.projectCtx
	go func() {
		data, stamp, err := backend.ReadBytes(ctx, path)
		// Pictures are decoded where the read happened, so that the
		// window does not wait for a big one.
		var image ui.ImageSource
		if err == nil && asImage {
			image, _ = ui.DecodeImage(data)
		}
		a.update(func() {
			if generation != a.generation {
				return
			}
			if preview && a.previewTarget != path {
				return
			}
			delete(a.pendingCaret, path)
			a.report(err)
			if err != nil {
				return
			}
			for i, f := range a.tabs {
				if f.path == path && f.diff == nil && f.commitDiff == nil {
					if !preview {
						f.preview = false
					}
					a.stopVideo(f)
					f.bytes = data
					f.image = image
					f.hexDone = false
					f.view = viewBytes
					if image != nil {
						f.view = viewImage
					}
					a.stamps[path] = stamp
					a.watchVersion++
					a.updateWatchTargets()
					a.focusTab(i)
					a.noteRecent(path)
					return
				}
			}
			tab := &fileTab{path: path, bytes: data, image: image, view: viewBytes, preview: preview}
			if image != nil {
				tab.view = viewImage
			}
			a.placeTab(tab, preview)
			a.stamps[path] = stamp
			a.watchVersion++
			a.updateWatchTargets()
			a.noteRecent(path)
		})
	}()
}

// toggleMarkdownPreview toggles source and rendered document views.
func (a *app) toggleMarkdownPreview() {
	f := a.active()
	if f == nil || f.state == nil || f.diff != nil || f.commitDiff != nil {
		return
	}
	if a.splitPreviewPath == f.path {
		a.closeSplitDocumentPreview(f.path)
		return
	}
	if f.view == viewMarkdown || f.view == viewSVG || f.view == viewHTML {
		a.showDocumentSource(f, a.focusPane)
		return
	}
	a.showDocumentPreview(f)
}

func (a *app) showDocumentSource(f *fileTab, pane int) {
	if f == nil || f.state == nil {
		return
	}
	if a.splitPreviewPath == f.path {
		a.closeSplitDocumentPreview(f.path)
		a.focusPane = pane
	}
	f.inlinePreview = false
	f.view = viewText
}

func (a *app) showDocumentPreview(f *fileTab) {
	if f == nil || f.state == nil || f.diff != nil || f.commitDiff != nil {
		return
	}
	if a.splitPreviewPath == f.path {
		a.closeSplitDocumentPreview(f.path)
	}
	f.inlinePreview = false
	switch {
	case markdownExt(f.path):
		f.view = viewMarkdown
	case svgExt(f.path):
		if err := a.parseSVGBuffer(f); err != nil {
			a.message, a.messageKind = "SVG 无法预览："+err.Error(), "error"
			return
		}
		f.view = viewSVG
	case htmlExt(f.path):
		f.view = viewHTML
	default:
		a.message, a.messageKind = "请先打开 Markdown、SVG 或 HTML 文件。", "info"
	}
}

func (a *app) parseSVGBuffer(f *fileTab) error {
	if f == nil || f.state == nil {
		return fmt.Errorf("SVG 源码不可用")
	}
	svg, err := ui.ParseSVG([]byte(f.state.Buffer.String()))
	f.svg, f.svgVersion, f.svgErr = svg, f.state.Buffer.Version(), ""
	if err != nil {
		f.svgErr = err.Error()
	}
	return err
}

// toggleMarkdownAnywhere is the command of the palette: it works on the
// file that is open, and says so when there is none.
func (a *app) toggleMarkdownAnywhere() {
	if a.active() == nil {
		a.message, a.messageKind = "请先打开 Markdown、SVG 或 HTML 文件。", "info"
		return
	}
	a.toggleMarkdownPreview()
}

func (a *app) showDocumentPreviewBeside() {
	a.showDocumentPreviewInline(a.active())
}

func (a *app) showDocumentPreviewInline(f *fileTab) {
	if f == nil || f.state == nil || (!markdownExt(f.path) && !svgExt(f.path) && !htmlExt(f.path)) {
		a.message, a.messageKind = "请先打开 Markdown、SVG 或 HTML 源码。", "info"
		return
	}
	if f.inlinePreview {
		f.inlinePreview = false
		f.view = viewText
		return
	}
	if a.splitPreviewPath == f.path {
		a.closeSplitDocumentPreview(f.path)
	}
	if svgExt(f.path) {
		if err := a.parseSVGBuffer(f); err != nil {
			a.message, a.messageKind = "SVG 无法预览："+err.Error(), "error"
			return
		}
	}
	f.view = viewText
	f.inlinePreview = true
}

func (a *app) isSplitDocumentPreview(pane int, f *fileTab) bool {
	return a.split && f != nil && a.splitPreviewPath == f.path && a.splitPreviewPane == pane
}

func (a *app) closeSplitDocumentPreview(path string) {
	if a.splitPreviewPath != path {
		return
	}
	pane := a.splitPreviewPane
	tabs := a.leftTabs
	if pane == 1 {
		tabs = a.rightTabs
	}
	for i, tab := range tabs {
		if tab.path == path {
			a.closePaneTab(pane, i)
			break
		}
	}
	a.splitPreviewPath = ""
}

func (a *app) inlineDocumentPreviewView(c *ui.Context, p palette, f *fileTab, pane int) {
	if a.inlinePreviewShare <= 0 || a.inlinePreviewShare >= 100 {
		a.inlinePreviewShare = 50
	}
	ui.SplitPercent(c, &a.inlinePreviewShare,
		func() { a.documentSourceView(c, p, f, pane) },
		func() {
			if markdownExt(f.path) {
				a.markdownPreviewView(c, p, f, true)
			} else if svgExt(f.path) {
				a.svgPreviewView(c, p, f, true)
			} else if htmlExt(f.path) {
				a.htmlPreviewView(c, p, f, true)
			}
		}).Fill()
}

func (a *app) loadHTMLPreview(f *fileTab) error {
	if f == nil || f.state == nil {
		return fmt.Errorf("HTML 源码不可用")
	}
	if f.htmlPreview == nil || f.htmlPreview.IsDestroyed() {
		if a.win == nil || !mygo.WebViewAvailable() {
			return fmt.Errorf("此平台没有可用的系统网页视图")
		}
		web, err := a.win.NewWebView(mygo.WebViewOptions{Page: mygo.PageOptions{Untrusted: true}, BackgroundColor: "#ffffff"})
		if err != nil {
			return err
		}
		f.htmlPreview = web
		f.htmlVersion = 0
	}
	version := f.state.Buffer.Version()
	if f.htmlVersion != version {
		basePath, err := filepath.Abs(filepath.Dir(f.path))
		if err != nil {
			return err
		}
		baseURL := (&url.URL{Scheme: "file", Path: filepath.ToSlash(basePath) + "/"}).String()
		f.htmlPreview.Page().LoadHTML(f.state.Buffer.String(), baseURL)
		f.htmlVersion = version
	}
	return nil
}

func (a *app) closeHTMLPreview(f *fileTab) {
	if f != nil && f.htmlPreview != nil {
		f.htmlPreview.Destroy()
		f.htmlPreview = nil
		f.htmlVersion = 0
	}
}

func (a *app) htmlPreviewView(c *ui.Context, p palette, f *fileTab, split bool) {
	if !split {
		ui.Row(c).FillWidth().Height(30).Shrink(0).Padding(0, 10).Gap(6).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(p.edge).Children(func() {
			ui.Icon(c, docIcon).Size(13, 13).TextColor(p.muted)
			ui.Text(c, "HTML 预览").FontSize(11.5).TextColor(p.muted).Grow(1)
			if quiet(c, "显示源码", false, p) {
				f.view = viewText
			}
		})
	}
	if err := a.loadHTMLPreview(f); err != nil {
		ui.Column(c).FillWidth().Grow(1).Center().Padding(20).Children(func() {
			ui.Text(c, "HTML 预览不可用："+err.Error()).FontSize(12).TextColor(p.muted)
		})
		return
	}
	ui.WebView(c, f.htmlPreview).FillWidth().Grow(1).MinHeight(0)
}

func (a *app) svgPreviewView(c *ui.Context, p palette, f *fileTab, split bool) {
	if f.state != nil && f.svgVersion != f.state.Buffer.Version() {
		_ = a.parseSVGBuffer(f)
	}
	rel := f.path
	if r, err := a.relativePath(a.root, f.path); err == nil {
		rel = r
	}
	if !split {
		ui.Row(c).FillWidth().Height(30).Shrink(0).Padding(0, 10).Gap(6).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(p.edge).Children(func() {
			ui.Icon(c, imageIcon).Size(13, 13).TextColor(p.muted)
			ui.Text(c, rel+" · SVG 预览").FontSize(11.5).TextColor(p.muted).Grow(1).SingleLine().Ellipsis("…")
			if quiet(c, "显示源码", false, p) {
				f.view = viewText
			}
		})
	}
	ui.Column(c).FillWidth().Grow(1).MinHeight(0).Center().Padding(16).Children(func() {
		if f.svg == nil {
			message := "SVG 无法预览，请检查源码。"
			if f.svgErr != "" {
				message = "SVG 无法预览：" + f.svgErr
			}
			ui.Text(c, message).FontSize(12).TextColor(p.muted)
			return
		}
		ui.Image(c, f.svg).FillWidth().FillHeight().Fit(ui.Contain)
	})
}

// toggleBytesView shows the file that is open in hexadecimal, or puts back
// the view it had.
func (a *app) toggleBytesView() {
	f := a.active()
	if f == nil || f.diff != nil || f.commitDiff != nil {
		return
	}
	if f.view == viewBytes {
		switch {
		case f.video != nil:
			f.view = viewVideo
		case f.image != nil:
			f.view = viewImage
		case f.state != nil:
			f.view = viewText
		}
		return
	}
	if f.video != nil {
		// A video already has a player; its bytes are read only when the
		// hexadecimal view asks for them.
		f.video.Pause()
		f.view = viewBytes
		if len(f.bytes) == 0 {
			a.showBytesOf(f)
		}
		return
	}
	if f.image != nil {
		// A picture already has its bytes: no read is needed to show them.
		f.view = viewBytes
		return
	}
	if f.state == nil {
		return
	}
	// The bytes are read from disk, so that a file too large or too
	// binary for the editor can still be looked at.
	path, generation := f.path, a.generation
	backend, ctx := a.backend, a.projectCtx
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
			for _, tab := range a.tabs {
				if tab.path == path && tab.diff == nil && tab.commitDiff == nil {
					tab.bytes = data
					tab.hexDone = false
					tab.view = viewBytes
					return
				}
			}
		})
	}()
}

// markdownPreviewView draws the buffer as Markdown, with the source it is
// rendered from. It reads the buffer every frame, so unsaved edits show.
func (a *app) markdownPreviewView(c *ui.Context, p palette, f *fileTab, split bool) {
	text := ""
	if f.state != nil {
		text = f.state.Buffer.String()
	}
	if !split {
		ui.Row(c).FillWidth().Height(30).Shrink(0).Padding(0, 10).Gap(6).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(p.edge).Children(func() {
			ui.Icon(c, docIcon).Size(13, 13).TextColor(p.muted)
			ui.Text(c, "Markdown 预览").FontSize(11.5).TextColor(p.muted).Grow(1)
			if quiet(c, "显示源码", false, p) {
				f.view = viewText
			}
		})
	}
	ui.Scroll(c).FillWidth().Grow(1).Children(func() {
		ui.Column(c).FillWidth().Padding(20, 32).Children(func() {
			markdown.View(c, text, nil)
		})
	})
}

// imagePreviewView draws a picture at its size, within the window, with how
// big it is and a way to its bytes.
func (a *app) imagePreviewView(c *ui.Context, p palette, f *fileTab) {
	rel := f.path
	if r, err := a.relativePath(a.root, f.path); err == nil {
		rel = r
	}
	ui.Row(c).FillWidth().Height(30).Shrink(0).Padding(0, 10).Gap(6).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(p.edge).Children(func() {
		ui.Icon(c, imageIcon).Size(13, 13).TextColor(p.muted)
		ui.Text(c, rel).FontSize(11.5).TextColor(p.muted).Grow(1).SingleLine().Ellipsis("…")
		if f.image != nil {
			w, h := ui.ImageSize(f.image)
			ui.Textf(c, "%d × %d", int(w), int(h)).FontSize(10.5).TextColor(p.muted).FontFeatures("tnum")
		}
		if quiet(c, "显示字节", false, p) {
			f.view = viewBytes
		}
		if quiet(c, "重新加载", false, p) {
			a.reloadPreview(f)
		}
	})
	if f.image == nil {
		ui.Column(c).FillWidth().Grow(1).Center().Gap(6).Children(func() {
			ui.Text(c, "无法解码这张图片").FontSize(13).TextColor(p.text)
			ui.Text(c, "可以在“显示字节”里查看它的内容。").FontSize(11).TextColor(p.muted)
			if ui.Button(c, "显示字节").Clicked() {
				f.view = viewBytes
			}
		})
		return
	}
	ui.Column(c).FillWidth().Grow(1).MinHeight(0).Center().Padding(16).Children(func() {
		ui.Image(c, f.image).FillWidth().Grow(1).MinWidth(0).Fit(ui.Contain)
	})
}

// reloadPreview reads a picture or a file's bytes again, as its toolbar
// asks.
func (a *app) reloadPreview(f *fileTab) {
	if f == nil || f.view == viewText || f.view == viewMarkdown {
		return
	}
	path, generation := f.path, a.generation
	backend, ctx := a.backend, a.projectCtx
	asImage := f.view == viewImage
	go func() {
		data, stamp, err := backend.ReadBytes(ctx, path)
		var image ui.ImageSource
		if err == nil && asImage {
			image, _ = ui.DecodeImage(data)
		}
		a.update(func() {
			if generation != a.generation {
				return
			}
			a.report(err)
			if err != nil {
				return
			}
			f.bytes = data
			f.image = image
			f.hexDone = false
			if asImage && image == nil {
				f.view = viewBytes
			}
			a.stamps[f.path] = stamp
			a.updateWatchTargets()
		})
	}()
}

// bytesView draws a file in hexadecimal, with its printable text, as See
// and an editor's hex view do. Saving is not offered: this is a read-only
// look at the bytes on disk.
func (a *app) bytesView(c *ui.Context, p palette, f *fileTab) {
	rel := f.path
	if r, err := a.relativePath(a.root, f.path); err == nil {
		rel = r
	}
	ui.Row(c).FillWidth().Height(30).Shrink(0).Padding(0, 10).Gap(6).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(p.edge).Children(func() {
		ui.Icon(c, dataIcon).Size(13, 13).TextColor(p.muted)
		ui.Text(c, rel).FontSize(11.5).TextColor(p.muted).Grow(1).SingleLine().Ellipsis("…")
		ui.Textf(c, "%d 字节", len(f.bytes)).FontSize(10.5).TextColor(p.muted).FontFeatures("tnum")
		if quiet(c, "复制十六进制", false, p) {
			mygo.Clipboard.WriteText(hexDump(f.bytes, 1<<20))
			a.message, a.messageKind = "已复制十六进制内容。", "success"
		}
		if f.video != nil {
			if quiet(c, "显示视频", false, p) {
				f.view = viewVideo
			}
		} else if f.image != nil {
			if quiet(c, "显示图片", false, p) {
				f.view = viewImage
			}
		} else if f.state != nil {
			if quiet(c, "显示文本", false, p) {
				f.view = viewText
			}
		}
		if quiet(c, "重新加载", false, p) {
			a.reloadPreview(f)
		}
	})
	if len(f.bytes) > hexPreviewLimit {
		ui.Textf(c, "只显示前 %d KiB，共 %d 字节。", hexPreviewLimit>>10, len(f.bytes)).
			FontSize(10.5).TextColor(p.muted).Padding(8, 12)
	}
	if !f.hexDone {
		f.hex, f.hexDone = hexDump(f.bytes, hexPreviewLimit), true
	}
	ui.Scroll(c).FillWidth().Grow(1).Children(func() {
		ui.Text(c, f.hex).Font("monospace").
			FontSize(11.5).TextColor(p.text).LineHeight(1.35).Padding(8, 12)
	})
}

// hexPreviewLimit is as much of a file as the hexadecimal view draws.
const hexPreviewLimit = 256 << 10

// hexDump writes bytes as hexadecimal: the offset, sixteen bytes with a
// gap after the eighth, and their printable text. Bytes beyond limit are
// left out.
func hexDump(data []byte, limit int) string {
	if limit > 0 && len(data) > limit {
		data = data[:limit]
	}
	var b strings.Builder
	for offset := 0; offset < len(data); offset += 16 {
		row := data[offset:min(offset+16, len(data))]
		fmt.Fprintf(&b, "%08x  ", offset)
		for i := 0; i < 16; i++ {
			if i == 8 {
				b.WriteByte(' ')
			}
			if i < len(row) {
				fmt.Fprintf(&b, "%02x ", row[i])
			} else {
				b.WriteString("   ")
			}
		}
		b.WriteString(" |")
		for _, c := range row {
			if c >= 0x20 && c < 0x7f {
				b.WriteByte(c)
			} else {
				b.WriteByte('.')
			}
		}
		b.WriteString("|\n")
	}
	return b.String()
}

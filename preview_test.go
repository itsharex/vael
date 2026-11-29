package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"vael/internal/core"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// TestAPreviewIsReplacedAndPinned covers the tabs a single click opens: a
// second single click replaces the preview, opening the file for good
// pins it, and a preview the user edited is pinned rather than replaced.
func TestAPreviewIsReplacedAndPinned(t *testing.T) {
	a, queue := testDispatchApp(t)
	root := t.TempDir()
	first, second, third := filepath.Join(root, "first.go"), filepath.Join(root, "second.go"), filepath.Join(root, "third.go")
	for _, path := range []string{first, second, third} {
		if err := os.WriteFile(path, []byte("package demo\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.root = root

	a.openPreview(first)
	pumpUntil(t, queue, func() bool { return len(a.tabs) == 1 && a.tabs[0].path == first })
	if !a.tabs[0].preview {
		t.Fatal("the first file did not open as a preview")
	}

	// The next preview takes its place instead of adding a tab.
	a.openPreview(second)
	pumpUntil(t, queue, func() bool { return len(a.tabs) == 1 && a.tabs[0].path == second })
	if !a.tabs[0].preview {
		t.Fatal("the second file is not a preview")
	}
	if _, err := os.Stat(first); err != nil {
		t.Fatal(err)
	}

	// Opening it for good pins it, and the next preview gets a tab of its
	// own.
	a.openFile(second)
	if a.tabs[0].preview {
		t.Fatal("opening the preview for good did not pin it")
	}
	a.openPreview(third)
	pumpUntil(t, queue, func() bool { return len(a.tabs) == 2 && a.tabs[1].path == third })
	if !a.tabs[1].preview || a.tabs[0].preview {
		t.Fatalf("the tabs: %+v", a.tabs)
	}

	// An edited preview is pinned, so that its text cannot be replaced.
	a.openPreview(first)
	pumpUntil(t, queue, func() bool { return len(a.tabs) == 2 && a.tabs[1].path == first })
	a.tabs[1].state.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "// edited\n"})
	if !a.tabs[1].state.Buffer.Modified() {
		t.Fatal("the edit did not change the buffer")
	}
	a.openPreview(third)
	pumpUntil(t, queue, func() bool { return len(a.tabs) == 3 && a.tabs[2].path == third })
	if a.tabs[1].preview || a.tabs[1].path != first {
		t.Fatalf("the edited preview was replaced: %+v", a.tabs[1])
	}
	if !a.tabs[2].preview || a.tabs[2].path != third {
		t.Fatalf("the new preview: %+v", a.tabs[2])
	}
}

// TestMarkdownPreviewRendersTheBuffer covers the preview of a Markdown
// file: the buffer renders as Markdown, unsaved edits show in it, and the
// text comes back when the preview is turned off.
func TestMarkdownPreviewRendersTheBuffer(t *testing.T) {
	a, queue := testDispatchApp(t)
	root := t.TempDir()
	path := filepath.Join(root, "README.md")
	if err := os.WriteFile(path, []byte("# 标题\n\n正文 **加粗**\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.useProject(core.NewLocal(), nil, root)
	a.openFile(path)
	pumpUntil(t, queue, func() bool { return a.tabForPath(path) != nil })
	a.toggleMarkdownPreview()
	tab := a.tabForPath(path)
	if tab.view != viewMarkdown {
		t.Fatalf("the view: %v", tab.view)
	}
	tt := ui.NewTester(a.view, 1280, 840)
	tt.Frame()
	if !tt.HasText("标题") || !tt.HasText("加粗") {
		t.Fatalf("the Markdown was not rendered: %v", tt.Texts())
	}

	// The preview reads the buffer, so an unsaved edit shows.
	tab.state.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "\n未保存的一段\n"})
	tt.Frame()
	if !tt.HasText("未保存的一段") {
		t.Fatalf("an unsaved edit is not in the preview: %v", tt.Texts())
	}

	a.toggleMarkdownPreview()
	if tab.view != viewText {
		t.Fatalf("the text did not come back: %v", tab.view)
	}
}

// TestPicturesAndBytesOpenAsPreviews checks the files the editor does not
// open as text: a picture is decoded, a binary file shows its bytes, and
// neither gets an editor.
func TestPicturesAndBytesOpenAsPreviews(t *testing.T) {
	a, queue := testDispatchApp(t)
	root := t.TempDir()
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	picture := filepath.Join(root, "shot.png")
	if err := os.WriteFile(picture, data.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	blob := filepath.Join(root, "blob.bin")
	if err := os.WriteFile(blob, []byte{0x00, 'G', 'o', 0x01, 0xff}, 0o644); err != nil {
		t.Fatal(err)
	}
	a.useProject(core.NewLocal(), nil, root)

	a.openFile(picture)
	pumpUntil(t, queue, func() bool {
		tab := a.tabForPath(picture)
		return tab != nil && tab.view == viewImage && tab.image != nil
	})
	tab := a.tabForPath(picture)
	if tab.state != nil {
		t.Fatal("a picture got an editor")
	}
	if w, h := ui.ImageSize(tab.image); int(w) != 4 || int(h) != 3 {
		t.Fatalf("the picture is %v×%v", w, h)
	}
	tt := ui.NewTester(a.view, 1280, 840)
	tt.Frame()
	if !tt.HasText("4 × 3") {
		t.Fatalf("the size is not shown: %v", tt.Texts())
	}

	a.openFile(blob)
	pumpUntil(t, queue, func() bool {
		tab := a.tabForPath(blob)
		return tab != nil && tab.view == viewBytes
	})
	tab = a.tabForPath(blob)
	if string(tab.bytes) != string([]byte{0x00, 'G', 'o', 0x01, 0xff}) {
		t.Fatalf("the bytes: %v", tab.bytes)
	}
	tt.Frame()
	if !tt.HasText("00000000") || !tt.HasText("|.Go..|") {
		t.Fatalf("the bytes are not in hexadecimal: %v", tt.Texts())
	}
}

// TestTheHexDumpLayout checks the offsets, the gap after eight bytes, and
// the printable text of the hexadecimal view.
func TestTheHexDumpLayout(t *testing.T) {
	data := []byte("hello, world! and more")
	got := hexDump(data, 0)
	want := "00000000  68 65 6c 6c 6f 2c 20 77  6f 72 6c 64 21 20 61 6e  |hello, world! an|\n" +
		"00000010  64 20 6d 6f 72 65                                 |d more|\n"
	if got != want {
		t.Fatalf("the dump:\n%s\nwant:\n%s", got, want)
	}
	if short := hexDump(data, 5); short != "00000000  68 65 6c 6c 6f                                    |hello|\n" {
		t.Fatalf("the limited dump: %q", short)
	}
}

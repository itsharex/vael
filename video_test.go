package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestVideoFilesChooseTheVideoView covers the extensions that play.
func TestVideoFilesChooseTheVideoView(t *testing.T) {
	for _, name := range []string{"clip.mp4", "clip.m4v", "clip.mov", "clip.webm", "clip.mkv", "clip.avi", "clip.wmv"} {
		if got := previewKindOf(name); got != viewVideo {
			t.Fatalf("%s opens as %v", name, got)
		}
	}
	if previewKindOf("clip.png") != viewImage || previewKindOf("clip.bin") != viewBytes || previewKindOf("main.go") != viewText {
		t.Fatal("the other views changed")
	}
}

// TestMediaTime writes a position in the shape of a player's clock.
func TestMediaTime(t *testing.T) {
	cases := map[time.Duration]string{
		0:                                    "0:00",
		9*time.Second + 900*time.Millisecond: "0:09",
		time.Minute + 2*time.Second:          "1:02",
		time.Hour + 3*time.Minute + 4*time.Second: "1:03:04",
		-3 * time.Second: "0:00",
	}
	for in, want := range cases {
		if got := mediaTime(in); got != want {
			t.Fatalf("%v: %q", in, got)
		}
	}
}

// TestHiddenVideosPause pauses a video whose tab another one replaced, as
// switching tabs does, and leaves a visible one playing.
func TestHiddenVideosPause(t *testing.T) {
	g := &gif.GIF{Config: image.Config{Width: 2, Height: 2}}
	g.Image = []*image.Paletted{image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.Black})}
	g.Delay = []int{10}
	var data bytes.Buffer
	if err := gif.EncodeAll(&data, g); err != nil {
		t.Fatal(err)
	}
	d, err := ui.NewGIFDecoder(data.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	player, err := ui.NewVideoPlayer(d)
	if err != nil {
		t.Fatal(err)
	}
	defer player.Close()
	player.Play()

	video := &fileTab{path: "/p/clip.mp4", video: player, view: viewVideo}
	other := &fileTab{path: "/p/main.go"}
	a := newApp()
	defer a.shutdown()
	a.tabs = []*fileTab{video, other}
	a.selected = 1
	a.syncVideoPlayback()
	if player.Playing() {
		t.Fatal("a hidden video kept playing")
	}
	a.selected = 0
	player.Play()
	a.syncVideoPlayback()
	if !player.Playing() {
		t.Fatal("a visible video was paused")
	}
}

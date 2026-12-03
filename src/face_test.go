package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A face gets the device's frames as whole picture files while it asks, and
// nothing once it has gone: a frame is written only for a face that asked
// within faceHold, its wait wakes at the next frame, and a wait with nothing
// new ends after faceWait with the frame it had.
func TestAFaceGetsWholeFramesWhileItAsks(t *testing.T) {
	file := filepath.Join(t.TempDir(), "face", "3.png")
	w := &winView{}
	img := image.NewNRGBA(image.Rect(0, 0, scrW, scrH))
	img.Pix[0], img.Pix[3] = 200, 255

	w.faceFrame(img) // nobody asked
	if _, err := os.Stat(file); err == nil {
		t.Fatal("a frame was written with no face asking")
	}
	w.face.mu.Lock()
	w.face.asked, w.face.file, w.face.wake = time.Now(), file, make(chan struct{})
	w.face.mu.Unlock()

	got := make(chan uint64, 1)
	go func() { _, s := w.faceNext(0); got <- s }()
	time.Sleep(50 * time.Millisecond)
	w.faceFrame(img)
	select {
	case s := <-got:
		if s != 1 {
			t.Fatalf("the wait woke at seq %d, want 1", s)
		}
	case <-time.After(time.Second):
		t.Fatal("the wait did not wake at the frame")
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	pic, err := png.Decode(f)
	f.Close()
	if err != nil || pic.Bounds().Dx() != scrW || pic.Bounds().Dy() != scrH {
		t.Fatalf("the frame on disk: %v, %v", err, pic.Bounds())
	}
	if r, _, _, a := pic.At(0, 0).RGBA(); r>>8 != 200 || a>>8 != 255 {
		t.Fatalf("the frame's first pixel is not the frame's")
	}
	if b, err := os.ReadFile(file + ".seq"); err != nil || string(b) != "1" {
		t.Fatalf("the frame's number beside it: %q %v", b, err)
	}
	// a seq already behind answers at once
	if _, s := w.faceNext(0); s != 1 {
		t.Fatalf("an old seq waited: %d", s)
	}
	// a face gone: nothing more is written
	w.face.mu.Lock()
	w.face.asked = time.Now().Add(-faceHold - time.Second)
	w.face.mu.Unlock()
	w.faceFrame(img)
	if _, s := w.faceNext(1); s != 1 {
		t.Fatalf("a frame was written for a face that had gone: seq %d", s)
	}
}

// The frame squeezed into the rows above Live's tracks keeps everything of it: a line in the last row of
// the frame is in the last row used, the rows below are black, and a flat colour stays that colour.
func TestAFrameIsSqueezedAboveTheTracksRow(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, scrW, scrH))
	for y := 0; y < scrH; y++ {
		for x := 0; x < scrW; x++ {
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = 40, 80, 120, 255
			if y == scrH-1 {
				img.Pix[o], img.Pix[o+1], img.Pix[o+2] = 255, 255, 255
			}
		}
	}
	out := squeezeRows(img, 140)
	if out.Bounds().Dx() != scrW || out.Bounds().Dy() != scrH {
		t.Fatalf("the squeezed frame is %v", out.Bounds())
	}
	at := func(x, y int) [3]uint8 {
		o := out.PixOffset(x, y)
		return [3]uint8{out.Pix[o], out.Pix[o+1], out.Pix[o+2]}
	}
	if c := at(100, 50); c != [3]uint8{40, 80, 120} {
		t.Errorf("a flat colour came out as %v", c)
	}
	if c := at(100, 139); c[0] < 200 {
		t.Errorf("the frame's last row is not in the last row used: %v", c)
	}
	if c := at(100, 150); c != [3]uint8{0, 0, 0} {
		t.Errorf("below the rows used: %v, want black", c)
	}
}

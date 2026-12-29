package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"math"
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
	f, err := os.Open(facePicture(file, 1))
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
	if b, err := os.ReadFile(file + ".seq"); err != nil || string(b) != "1 3-1.png" {
		t.Fatalf("the frame's number and picture beside it: %q %v", b, err)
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

// A frame lands while its face holds the files open for a moment, as Max does: it reads the frame number
// 60 times a second and takes about 20 ms to load a picture. On Windows a file cannot be renamed over
// while another program has it open, and every such frame was lost without a word: a turn showed on the
// Push only with a later frame, 80 to 970 ms after it (a PC, 2026-12-04). Run without the ring of pictures
// (every frame into one file) and without the retry, it fails with Windows' "Access is denied".
func TestAFrameLandsWhileTheFaceHoldsItsFiles(t *testing.T) {
	file := filepath.Join(t.TempDir(), "face", "0.png")
	w := &winView{}
	w.face.mu.Lock()
	w.face.asked, w.face.file, w.face.wake = time.Now(), file, make(chan struct{})
	w.face.mu.Unlock()
	img := image.NewNRGBA(image.Rect(0, 0, scrW, scrH))
	img.Pix[3] = 255
	if err := w.faceFrame(img); err != nil {
		t.Fatal(err)
	}
	// held as a reader holds it: open, read, closed 15 ms later
	hold := func(p string) func() {
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		return func() { f.Close() }
	}
	first := facePicture(file, 1)
	if onWindows { // (the reason for all this: here a plain rename over a held file is refused)
		release := hold(first)
		os.WriteFile(file+".probe", []byte("x"), 0o644) //nolint:errcheck
		err := os.Rename(file+".probe", first)
		release()
		if err == nil {
			t.Fatal("Windows renamed over a file held open: the test no longer holds the case it was written for")
		}
	}
	// the picture the face loaded last, held far longer than a refused rename is tried again: the next
	// frames land all the same, at once
	release := hold(first)
	for i := 0; i < 2; i++ {
		img.Pix[0]++
		t0 := time.Now()
		if err := w.faceFrame(img); err != nil {
			t.Fatalf("frame %d was refused while the face held the last picture: %v", i+2, err)
		}
		if d := time.Since(t0); d > faceReplaceWait/2 {
			t.Errorf("frame %d waited %v for the picture the face holds", i+2, d)
		}
	}
	release() // (the face has loaded a newer picture since)
	// the frame number, held for a moment as the face reads it 60 times a second: written once it is let go
	rel := hold(file + ".seq")
	time.AfterFunc(15*time.Millisecond, rel)
	img.Pix[0]++
	if err := w.faceFrame(img); err != nil {
		t.Fatalf("a frame was refused while its number was held for 15 ms: %v", err)
	}
	if b, _ := os.ReadFile(file + ".seq"); string(b) != "4 0-1.png" {
		t.Fatalf("the frame number on disk is %q, want \"4 0-1.png\"", b)
	}
	f, _ := os.Open(facePicture(file, 4))
	pic, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if r, _, _, _ := pic.At(0, 0).RGBA(); r>>8 != 3 {
		t.Fatalf("the picture on disk is not the last frame's (first pixel %d)", r>>8)
	}
}

// oscMessage: an OSC message as Max's [udpsend] makes it of a message whose selector is an address
func oscMessage(addr string, args ...any) []byte {
	pad := func(s string) []byte {
		b := append([]byte(s), 0)
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
		return b
	}
	tags := ","
	var body []byte
	for _, a := range args {
		var v uint32
		switch x := a.(type) {
		case int:
			tags += "i"
			v = uint32(int32(x))
		case float32:
			tags += "f"
			v = math.Float32bits(x)
		}
		body = binary.BigEndian.AppendUint32(body, v)
	}
	return append(append(pad(addr), pad(tags)...), body...)
}

// A face's turns arrive as datagrams: "/pung/face", the device's number, then three numbers for each MIDI
// message, as ints or as floats (a Max atom is either); anything else is not taken for a turn.
func TestAFacesTurnsArriveAsDatagrams(t *testing.T) {
	n, msgs, ok := faceOSC(oscMessage("/pung/face", 2, 176, 72, 1))
	if !ok || n != 2 || len(msgs) != 1 || msgs[0][0] != 176 || msgs[0][1] != 72 || msgs[0][2] != 1 {
		t.Fatalf("one turn: %v %v %v", n, msgs, ok)
	}
	n, msgs, ok = faceOSC(oscMessage("/pung/face", float32(0), float32(144), float32(3), float32(127), float32(176), float32(74), float32(127)))
	if !ok || n != 0 || len(msgs) != 2 || msgs[0][0] != 144 || msgs[1][1] != 74 || msgs[1][2] != 127 {
		t.Fatalf("a touch and a turn as floats: %v %v %v", n, msgs, ok)
	}
	for name, p := range map[string][]byte{
		"another address":   oscMessage("/pung/other", 0, 176, 72, 1),
		"half a message":    oscMessage("/pung/face", 0, 176, 72),
		"no device":         oscMessage("/pung/face", -1, 176, 72, 1),
		"a data byte > 127": oscMessage("/pung/face", 0, 176, 200, 1),
		"not a status":      oscMessage("/pung/face", 0, 76, 72, 1),
		"cut short":         oscMessage("/pung/face", 0, 176, 72, 1)[:20],
		"nothing":           {},
	} {
		if _, _, ok := faceOSC(p); ok {
			t.Errorf("%s was taken for a turn", name)
		}
	}
}

// Over Live's track names a picture is sharp: what a Push by itself shows, to the pixel, a row higher and without its bar; the bar
// stands over the values while the wheel is turned, and for a moment after; a list, ASSIGN and the earlier look are squeezed.
func TestAFaceIsSharpOverLivesTracks(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, scrW, scrH))
	for i := range src.Pix {
		src.Pix[i] = uint8(i*7 + i/scrW)
	}
	row := func(m *image.NRGBA, y int) []byte { return m.Pix[y*m.Stride : y*m.Stride+4*scrW] }
	sharp, wheel, whole := faceRows(src, 140, cutBar), faceRows(src, 140, cutRow), faceRows(src, 140, cutNot)
	black := make([]byte, 4*scrW)
	for i := 3; i < len(black); i += 4 {
		black[i] = 255
	}
	for y := 0; y < scrH; y++ {
		if y >= 140 {
			if !bytes.Equal(row(sharp, y), black) || !bytes.Equal(row(wheel, y), black) {
				t.Fatalf("row %d is Live's, and something is drawn in it", y)
			}
			continue
		}
		if !bytes.Equal(row(sharp, y), row(src, y+1)) {
			t.Fatalf("row %d is not the picture's own", y)
		}
		if want := y + 1; y < 122 && !bytes.Equal(row(wheel, y), row(src, want)) || y >= 122 && !bytes.Equal(row(wheel, y), row(src, y+20)) {
			t.Fatalf("while the wheel turns, row %d", y)
		}
	}
	if !bytes.Equal(whole.Pix, squeezeRows(src, 140).Pix) {
		t.Error("what needs its foot is not squeezed as before")
	}
	was := plainPush
	plainPush = false
	defer func() { plainPush = was }()
	stripEach(t, func(id string, w *winView, u *surface, cm *compMeta) {
		if id != "braids" && id != "vivace" {
			return
		}
		dir := t.TempDir()
		u.h = &Host{modulesDir: u.h.modulesDir, settings: loadSettings(dir)}
		u.mu.Lock()
		defer u.mu.Unlock()
		u.hw, u.face, u.look, u.rec = hwUI{}, true, lookPush, true
		u.sink = func(*image.NRGBA, *opGroup) error { return nil }
		u.pick, u.toast, u.rowsUntil = nil, "", time.Time{}
		u.leaveSegments()
		if u.render(-12); u.hw.cut != cutBar {
			t.Errorf("%s at rest: %d", id, u.hw.cut)
		}
		if u.jog(1); true {
			if u.render(-12); u.hw.cut != cutRow {
				t.Errorf("%s, the wheel turned: %d", id, u.hw.cut)
			}
		}
		u.rowsUntil = time.Now().Add(-time.Millisecond)
		if u.render(-12); u.hw.cut != cutBar {
			t.Errorf("%s, a moment later: %d", id, u.hw.cut)
		}
		u.setBank(len(cm.Banks) - 1)
		u.rowsUntil = time.Time{}
		if u.jog(1); true { // (at the end nothing changes, and the bar says where one is)
			if u.render(-12); u.hw.cut != cutRow {
				t.Errorf("%s, the wheel at its end: %d", id, u.hw.cut)
			}
		}
		u.sink = nil
	})
}

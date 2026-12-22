package main

import (
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"strings"
	"testing"
)

// The look is the deployment's: an iPad's windows are drawn in the strip look, every other deployment's in the
// Push's until it has been checked there; PUNG_LOOK decides it for a trial.
func TestTheLookIsTheDeployments(t *testing.T) {
	keep := here
	defer func() { here = keep }()
	t.Setenv("PUNG_LOOK", "")
	os.Unsetenv("PUNG_LOOK")
	for goos, want := range map[string]string{"ios": lookStrip, "darwin": lookStrip, "windows": lookStrip, "linux": lookPush} {
		here = kindOf(goos)
		if got := windowLook(); got != want {
			t.Errorf("%s: windows drawn in the %q look, want %q", goos, got, want)
		}
	}
	if !kindLinux.Strip || kindPush.Strip { // (Go calls both linux: a computer is the build's word, deployment_desktop.go)
		t.Error("a Linux computer's windows have the strip look, a Push's not yet")
	}
	here = kindPush
	t.Setenv("PUNG_LOOK", "strip")
	if windowLook() != lookStrip {
		t.Error("PUNG_LOOK=strip did not draw a Push's windows in the strip look")
	}
	here = kindOf("ios")
	t.Setenv("PUNG_LOOK", "push")
	if windowLook() != lookPush {
		t.Error("PUNG_LOOK=push did not draw an iPad's windows in the Push's look")
	}
}

// A Max for Live device's face is a Push's screen (face.go): where the windows are drawn as strips, which are steps and no
// pixels, it has a view of its own in the Push's look; where they have the Push's, it is the window's view, as it was.
func TestAFaceKeepsThePushsLook(t *testing.T) {
	h, d, _ := stripsRig(t, "amino")
	t.Setenv("PUNG_LOOK", "strip")
	w := h.faceViewFor(d)
	if w == h.winViewFor(d) || w.u.look != lookPush || w.u.only != "" {
		t.Fatalf("the face's view: look %q, only %q, the window's own view: %v", w.u.look, w.u.only, w == h.winViewFor(d))
	}
	if h.faceViewFor(d) != w {
		t.Error("each look at the face makes another view")
	}
	t.Setenv("PUNG_LOOK", "push")
	if h.faceViewFor(d) != h.winViewFor(d) {
		t.Error("in the Push's look the face has a view beside its window's")
	}
}

// A name is measured as the window draws it (Plus Jakarta Sans 600 at 12 px, look_metrics.go), and cut to fit. The
// widths are a browser's (testdata/look-names.json: 400 names of the instruments' own, measured in Chrome from the face
// Pung serves; scripts/look-metrics.html): Go's is never narrower than what the window draws by more than a rounding,
// and never more than two pixels wider.
func TestANameIsMeasuredAsTheWindowDrawsIt(t *testing.T) {
	path := os.Getenv("PUNG_LOOK_NAMES") // (all of them: a browser's measure of every name, for a new face)
	if path == "" {
		path = "testdata/look-names.json"
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var names [][2]any
	if err := json.Unmarshal(raw, &names); err != nil {
		t.Fatal(err)
	}
	worst := 0.0
	for _, nw := range names {
		s, drawn := nw[0].(string), nw[1].(float64)
		got := float64(nameWidth(s))
		if got < drawn-1 || got > drawn+2 {
			t.Errorf("nameWidth(%q) = %v, the window draws it %.2f wide", s, got, drawn)
		}
		worst = math.Max(worst, math.Abs(got-drawn))
	}
	t.Logf("%d names, at most %.2f px apart", len(names), worst)
	for _, w := range []int{0, 8, 30, 60, 110} {
		got := fitName("Velocity to Wave Position", w)
		if nameWidth(got) > w {
			t.Errorf("fitName(.., %d) = %q, %d wide", w, got, nameWidth(got))
		}
		if got != "" && got != "Velocity to Wave Position" && !strings.HasSuffix(got, ".") {
			t.Errorf("fitName(.., %d) = %q: a cut name must end in a dot", w, got)
		}
	}
}

// A name in a section does not repeat it, and keeps whatever else it says.
func TestANameDoesNotRepeatItsSection(t *testing.T) {
	for _, c := range []struct{ name, sec, want string }{
		{"Filter Env Amount", "Filter", "Env Amount"},
		{"Osc 1 Level", "Osc 1", "Level"},
		{"Oscillator Mix", "Osc", "Oscillator Mix"}, // not a whole word
		{"Filter", "Filter", "Filter"},              // nothing would be left
		{"Filter Q", "Filter", "Filter Q"},          // one letter left says too little
		{"filter cutoff", "FILTER", "Cutoff"},       // any case
		{"Amp Env Attack", "Amp Env", "Attack"},     // several words
		{"Cutoff", "Filter", "Cutoff"},
	} {
		if got := withoutSection(c.name, c.sec); got != c.want {
			t.Errorf("withoutSection(%q, %q) = %q, want %q", c.name, c.sec, got, c.want)
		}
	}
	m := &paramMeta{Key: "fenv", Name: "Filter Env Amount"}
	if got := nameFor(m, 110, "Filter"); got != "Env Amount" {
		t.Errorf("nameFor in Filter = %q", got)
	}
	m = &paramMeta{Key: "x", Name: "A Name Far Too Long For Its Column", Short: "Short"}
	if got := nameFor(m, 60); got != "Short" {
		t.Errorf("a name too long gives way to its short one: %q", got)
	}
}

// Nothing of the strip look reaches the Push: its frames are never recorded, so every routine draws them as before.
// The same view, drawn as for the Push in either look, gives the same pixels.
func TestTheStripLookNeverReachesThePush(t *testing.T) {
	img1, img2 := image.NewNRGBA(image.Rect(0, 0, scrW, scrH)), image.NewNRGBA(image.Rect(0, 0, scrW, scrH))
	draw := func(img *image.NRGBA) {
		cm := &compMeta{Banks: []bank{{Name: "Main"}, {Name: "Filter"}, {Name: "Amp"}}}
		drawPageRow(img, botY+3, scrH-botY-6, cm, [8]int{0, 1, 2, -1, -1, -1, -1, -1}, 1, colInst)
		drawSegmentRow(img, segRowY+1, 15, []*ovSegment{{label: "Osc"}, {label: "Filter"}}, 0, colInst)
		drawSegmentsButton(img, segSegment, colInst)
		segTag(img, [4]int{10, 30, 200, 60}, "1 OSC", colInst)
		label(img, 100, 60, "A \u00b1 B", cFg, 0)
		drawName(img, 480, 90, "Filter Env Amount", cFg, 0)
	}
	draw(img1)
	r := recBegin(img2)
	r.strip = false
	draw(img2)
	recEnd(img2)
	if string(img1.Pix) != string(img2.Pix) {
		t.Fatal("a recorded frame in the Push's look is not the Push's frame")
	}
	// and a strip frame's own pixels differ only where it says (they are no window's: the window draws its steps)
	img3 := image.NewNRGBA(image.Rect(0, 0, scrW, scrH))
	r = recBegin(img3)
	r.strip = true
	draw(img3)
	recEnd(img3)
	if string(img1.Pix) == string(img3.Pix) {
		t.Fatal("the strip look drew nothing of its own")
	}
}

// What a window in the strip look is told: a value's alignment and box, a name as a name, a code's "±" as itself.
func TestTheStripLooksSteps(t *testing.T) {
	initFaces()
	img := image.NewNRGBA(image.Rect(0, 0, scrW, scrH))
	r := recBegin(img)
	r.strip = true
	label(img, 100, 20, "Q \u00b1 1", cFg, -1)
	styled(img, 480, 60, "147 Hz", cFg, faceValue, 0)
	drawName(img, 480, 90, "Wave Position", color.NRGBA{1, 2, 3, 255}, 0)
	g := recEnd(img).seal()
	got := string(g.raw)
	for _, want := range []string{
		"[\"t\",100,20,\"Q \x7f 1\",", // the character, not a space and three strokes
		`,16,0,`,                      // the value face, centred, and its width after
		`"Wave Position",16909311,"n",`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the steps do not hold %s:\n%s", want, got)
		}
	}
	if strings.Count(got, `["r"`) != 0 {
		t.Errorf("a code's \u00b1 was drawn as strokes, or a name's Push pixels were recorded:\n%s", got)
	}
}

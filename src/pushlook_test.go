package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/push3"
)

// hwRigs: every instrument Pung draws, its device open on a Push that shows the new look
func hwRigs(t *testing.T, each func(id string, g *galleryRig)) {
	was := plainPush
	plainPush = false
	defer func() { plainPush = was }()
	probes := cardShotProbes(t)
	screenMu.Lock()
	screenResults = probes
	screenMu.Unlock()
	initFaces()
	kinds, custom := cardShotKinds(), map[string]bool{}
	for _, id := range cardShotModules() {
		custom[id] = true
	}
	var ids []string
	for id := range probes {
		if custom[id] || !cardShotEmulators[id] {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	empty, _ := filepath.Abs(t.TempDir())
	for _, id := range ids {
		v := probes[id]
		if v.Probe == nil || v.Probe.Meta["chain_params"] == "" && v.Probe.Meta["ui_hierarchy"] == "" {
			continue
		}
		dir := empty
		if _, err := os.Stat(filepath.Join("../overrides", id, "push_ui.js")); err == nil {
			dir, _ = filepath.Abs("../overrides")
		} else if custom[id] {
			dir, _ = filepath.Abs("../native")
		} else {
			galleryKinds[id], galleryNames[id] = kinds[id].Kind, kinds[id].Name
		}
		g := openGallery(t, dir, id, v.Probe, cardShotValues(id, v.Probe))
		if g == nil || len(g.cm.Banks) == 0 {
			continue
		}
		g.put()
		g.u.focused.Store(true)
		g.u.render(-12)
		each(id, g)
	}
}

// TestPushLook goes through every instrument in the new look as hands do: the wheel along the compartments, Page through the pages of each,
// SEGMENTS through a panel's segments. The bar names one kind of thing at a time and never two; each name stands in its button's
// column, the one shown is lit bright and leads there when it is pressed. PUNG_PUSH_LOOK=<dir> keeps the pictures.
func TestPushLook(t *testing.T) {
	out := os.Getenv("PUNG_PUSH_LOOK")
	pages, slowest, slow, total := 0, time.Duration(0), "", time.Duration(0)
	hwRigs(t, func(id string, g *galleryRig) {
		u := g.u
		if out != "" {
			os.MkdirAll(filepath.Join(out, id), 0o755)
		}
		p, cm, _ := u.currentBank()
		comps := stripComps(cm, p.Name)
		foot := map[int]string{}
		// one frame: what the bar says, a button's column each
		frame := func(at string) {
			g.put()
			u.rowsUntil = time.Time{}
			clear(foot)
			textSpy = func(r image.Rectangle, s string) {
				if r.Min.Y <= 140 {
					return
				}
				mid := (r.Min.X + r.Max.X) / 2 / colW
				if r.Min.X < mid*colW || r.Max.X > (mid+1)*colW {
					t.Errorf("%s %s: %q leaves its button's column", id, at, s)
				}
				foot[mid] += s + "|"
			}
			u.render(-12)
			textSpy = nil
			t0 := time.Now()
			img := u.render(-12)
			d := time.Since(t0)
			total += d
			pages++
			if d > slowest {
				slowest, slow = d, id+" "+at
			}
			u.paintLEDs()
			if out != "" {
				f, _ := os.Create(filepath.Join(out, id, at+".png"))
				png.Encode(f, img) //nolint:errcheck
				f.Close()
			}
		}
		// the bar holds exactly these names (as far as eight buttons go), on at button lit
		bar := func(at string, names []string, on int) {
			white := -1
			for i := 0; i < 8; i++ {
				v := u.leds[uint16(push3.CCScreenBot1+uint8(i))]
				if v == ledChosen {
					white = i
				}
				word, _, _ := strings.Cut(foot[i], "|")
				if word == "" {
					continue
				}
				if v == 0 {
					t.Errorf("%s %s: %q stands over a dark button", id, at, word)
				}
				found := false
				for _, n := range names {
					found = found || strings.HasPrefix(strings.ToUpper(asciiOnly(n)), strings.TrimSuffix(word, "."))
				}
				if !found {
					t.Errorf("%s %s: the bar names %q, which is none of %v", id, at, word, names)
				}
			}
			if word, _, _ := strings.Cut(foot[max(0, white)], "|"); white < 0 || !strings.HasPrefix(strings.ToUpper(asciiOnly(names[on])), strings.TrimSuffix(word, ".")) {
				t.Errorf("%s %s: lit is %q, shown %q", id, at, word, names[on])
			}
		}
		if len(comps) < 2 { // its pages stand in the bar, and the wheel goes along them
			var names []string
			for i := range cm.Banks {
				names = append(names, cm.Banks[i].Name)
			}
			u.setBank(0)
			for i := range names {
				at := fmt.Sprintf("0-%02d", i)
				if frame(at); u.bank != i {
					t.Fatalf("%s: the wheel is on page %d, not %d", id, u.bank, i)
				}
				if u.segMode == "" {
					bar(at, names, i)
				}
				u.jog(1)
			}
			if u.bank != len(names)-1 || !u.open { // it stops there
				t.Errorf("%s: past its last page the wheel is on page %d, open %v", id, u.bank, u.open)
			}
			u.setBank(0)
			if u.jog(-1); u.bank != 0 || !u.open {
				t.Errorf("%s: before its first page the wheel is on page %d, open %v", id, u.bank, u.open)
			}
		} else {
			var names []string
			for _, c := range comps {
				names = append(names, c.label)
			}
			u.setBank(comps[0].banks[0])
			for i, c := range comps {
				for k := range c.banks {
					at := fmt.Sprintf("%d-%02d", i, k)
					frame(at)
					if u.bank != c.banks[k] {
						t.Fatalf("%s: at %s the view is on page %d, not %d", id, at, u.bank, c.banks[k])
					}
					bar(at, names, i)
					if l, r := u.pageSteps(); l != (k > 0) || r != (k < len(c.banks)-1) {
						t.Errorf("%s %s: Page's lights are %v %v", id, at, l, r)
					}
					press(u, push3.CCPageRight) // (stays on the last)
				}
				if u.bank != c.banks[len(c.banks)-1] {
					t.Errorf("%s: Page leaves the compartment %s", id, c.label)
				}
				if i < len(comps)-1 {
					u.jog(1)
				}
			}
			end := u.bank
			if u.jog(1); u.bank != end || !u.open { // it stops at the ends
				t.Errorf("%s: past the last compartment the wheel is on page %d", id, u.bank)
			}
			u.setBank(comps[0].banks[0])
			if u.jog(-1); u.bank != comps[0].banks[0] || !u.open {
				t.Errorf("%s: before the first compartment the wheel is on page %d", id, u.bank)
			}
			u.setBank(comps[len(comps)-1].banks[0])
			for i := len(comps) - 1; i >= 0; i-- { // and back, by the buttons
				for n := 0; n < 30; n++ {
					cs, at := u.hwBar()
					slots := u.hwSlots(cs, at)
					if b := hwAt(slots, i); b >= 0 {
						u.bottom(b)
						break
					}
					u.bottom(hwAt(slots, slotLeft))
				}
				if u.bank != comps[i].banks[0] && !slices.Contains(comps[i].banks, u.bank) {
					t.Errorf("%s: %s's button leads to page %d", id, comps[i].label, u.bank)
				}
			}
		}
		// a panel's segments: the bar is theirs until one leaves, and then the compartments' again
		for i, c := range comps {
			u.setBank(c.banks[0])
			pn := u.segPanel()
			if pn == nil {
				continue
			}
			var names []string
			for _, s := range pn.segments {
				names = append(names, s.label)
			}
			u.top(segmentsButton)
			frame(fmt.Sprintf("%d-segments", i))
			u.bottom(0)
			for k := range pn.segments {
				at := fmt.Sprintf("%d-seg-%02d", i, k)
				if frame(at); u.segCur(pn) != k {
					t.Fatalf("%s: the wheel is on segment %d, not %d", id, u.segCur(pn), k)
				}
				bar(at, names, k)
				u.jog(1)
			}
			u.top(segmentsButton)
			if u.segMode != "" || u.bank != c.banks[0] {
				t.Errorf("%s: EXIT leaves %q, page %d", id, u.segMode, u.bank)
			}
		}
	})
	t.Logf("%d frames, %v on average, slowest %v (%s)", pages, total/time.Duration(max(1, pages)), slowest, slow)
}

func hwAt(row [8]int, v int) int {
	for i, x := range row {
		if x == v {
			return i
		}
	}
	return -1
}

// PUNG_HW=1 runs the tests of the sound browser, the files and ASSIGN in the Push's new look: what they hold of texts and places holds
// there too, and PUNG_GALLERY gets their pictures as the display would show them.
var hwTests = os.Getenv("PUNG_HW") != ""

func init() {
	plainPush = !hwTests
	if plain := newFrame; hwTests {
		newFrame = func() *image.NRGBA {
			img := plain()
			recBegin(img).strip = true
			recOf(img).plate(0, 0, scrW, scrH, 0, csTop, csBot, csNone)
			return img
		}
	}
}

func hwTest(u *surface) {
	if hwTests {
		u.hw = hwUI{on: true, ras: newStripRaster()}
		u.look = lookStrip
	}
}

func hwShown(img *image.NRGBA) image.Image {
	if r := recOf(img); hwTests && r != nil {
		return newStripRaster().draw(r.seal(), scrW, scrH)
	}
	return img
}

// TestTheOtherViewsInTheNewLook: this program again, for those tests, in the new look
func TestTheOtherViewsInTheNewLook(t *testing.T) {
	if hwTests {
		t.Skip("in it already")
	}
	c := exec.Command(os.Args[0], "-test.run", "^("+
		"TestSoundBrowserKeepsItsText|TestSoundBrowserUnknownNames|TestSoundBrowserCursor|TestNameEditor|"+
		"TestBankIndexByContainedName|TestSoundBrowserHierarchy|TestNameEditorJog|TestTheBrowserWalksTheUsersOwnBanks|"+
		"TestTheBankLevelKeepsItsText|TestTheSoundListSaysWhatStaysWithItsPlayer|TestTheFilterOnThePushIsAbletons|TestASoundsTagsOnThePush|"+
		"TestTheSearchOnThePush|TestCollectionsOnThePush|TestFileBrowserKeepsItsText|TestFileBrowserWalksFolders|"+
		"TestFileCellOnAPage|TestFileBrowserHands|TestCollectingSamplesOnThePush|TestModMap|"+
		"TestAssignSourcePages|TestModRoute|TestAssignMoreAndRoutes|TestModMapSourceDests|"+
		"TestAssignSegmentListsAndKnobless|TestAssignNoticeGoesWithItsColumns)$")
	c.Env = append(os.Environ(), "PUNG_HW=1")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// TestPushLookStates: what a page looks like in the hand (PUNG_PUSH_LOOK=<dir>/states-*.png): the track's devices, a control touched, the
// head over a panel, a device switched off, ASSIGN. Its lights: white for a device and dim for "+", the tracks in Live's colours.
func TestPushLookStates(t *testing.T) {
	out := os.Getenv("PUNG_PUSH_LOOK")
	hwRigs(t, func(id string, g *galleryRig) {
		if id != "braids" && id != "tinypro5" && id != "sextant" && id != "cloudseed" {
			return
		}
		u := g.u
		shot := func(name string) {
			g.put()
			img := u.render(-12)
			if out != "" {
				os.MkdirAll(out, 0o755)
				f, _ := os.Create(filepath.Join(out, "states-"+id+"-"+name+".png"))
				png.Encode(f, img) //nolint:errcheck
				f.Close()
			}
		}
		u.rowsUntil = time.Now().Add(time.Hour)
		shot("head")
		u.rowsUntil = time.Time{}
		for _, enc := range []int{0, 1, 5} {
			u.touched = enc
			shot(fmt.Sprintf("touched-%d", enc))
		}
		u.touched = -1
		s := u.live.state()
		s.mu.Lock()
		s.trackDevs = append([]liveDevSummary{{I: 1, Name: "Arpeggiator Track", Active: true}}, s.trackDevs...)
		s.trackDevs = append(s.trackDevs, liveDevSummary{I: 2, Name: "Freeverb"})
		s.tracks = append(s.tracks, liveTrack{Ref: s.tracks[0].Ref, Name: "A track with a long name", Color: 0x33aaff}, liveTrack{Ref: s.tracks[0].Ref, Name: "Bass", Color: 0xff5544})
		s.mu.Unlock()
		u.top(0)
		if u.open {
			t.Fatalf("%s: upper button 1 does not lead back", id)
		}
		shot("chain")
		u.paintLEDs()
		if v := u.leds[uint16(push3.CCScreenTop1)]; v != ledDim {
			t.Errorf("%s: the first device's light is %d", id, v)
		}
		if v := u.leds[uint16(push3.CCScreenTop1+1)]; v != ledChosen {
			t.Errorf("%s: the shown device's light is %d", id, v)
		}
		u.openDevice()
		m := &modMap{Dests: []string{}, dests: map[string]bool{}}
		m.Sources = append(m.Sources, pmodSources...)
		u.asg = assignState{m: m, readAt: time.Now().Add(time.Hour), pm: newPungMod(&Slot{}, false)}
		if !u.assignEnter() && u.segPanel() == nil { // (from a panel's own page the first nudge goes into a section)
			t.Errorf("%s: ASSIGN does not open", id)
		}
		shot("assign")
		if u.assignActive() && id == "cloudseed" {
			_, cm, b := u.currentBank()
			yes := true
			m.Routes = []modRoute{{Src: "p_lfo_a", Dst: b.Keys[1], Amount: 0.4}, {Src: "p_lfo_a", Dst: b.Keys[4], Amount: -0.25, Bipolar: &yes}, {Src: "p_wheel", Dst: b.Keys[1], Amount: 0.05}}
			_ = cm
			for _, k := range b.Keys {
				m.dests[k] = true
			}
			u.touched = 1
			shot("assign-routes")
			u.touched = -1
			u.asg.view = asRoutes
			shot("assign-all-routes")
			u.asg.view = asLFO
			shot("assign-lfo")
			u.asg.view = ""
		}
		u.assignLeave()
		// the switch acts at once, both ways, and leaves nothing of itself behind
		u.h.settings.update([]byte(`{"old_push_look":true}`)) //nolint:errcheck
		u.render(-12)
		if u.hw.on || u.rec || u.look != "" || u.lastOps != nil {
			t.Errorf("%s: switched off, the view is still in the new look", id)
		}
	})
}

// TestPushLookSays: what stands there when there is nothing to play, each sentence inside the display (PUNG_PUSH_LOOK=<dir>/says-*.png)
func TestPushLookSays(t *testing.T) {
	initFaces()
	out := os.Getenv("PUNG_PUSH_LOOK")
	u := &surface{touched: -1, vals: map[string]string{}, hw: hwUI{on: true, ras: newStripRaster()}, look: lookStrip}
	say := func(name string, draw func(img *image.NRGBA, r *opRec)) {
		img := image.NewNRGBA(image.Rect(0, 0, scrW, scrH))
		r := recBegin(img)
		r.strip = true
		boxes := spy(func() { u.hwGround(img); draw(img, r) })
		recEnd(img)
		within(t, name, boxes, image.Rect(0, 0, scrW, scrH))
		apart(t, name, boxes)
		if out != "" {
			os.MkdirAll(out, 0o755)
			f, _ := os.Create(filepath.Join(out, "says-"+name+".png"))
			png.Encode(f, u.hw.ras.draw(r.seal(), scrW, scrH)) //nolint:errcheck
			f.Close()
		}
	}
	say("claim", func(img *image.NRGBA, r *opRec) {
		u.hwClaim(img, &claim{Account: "abcdefgh12", Nick: "A player with a name", At: time.Now()})
	})
	say("other", func(img *image.NRGBA, r *opRec) { u.hwNothing(r, position{Kind: "other", Name: "Wavetable"}, nil) })
	say("add", func(img *image.NRGBA, r *opRec) { u.hwNothing(r, position{Kind: "add"}, nil) })
	say("empty", func(img *image.NRGBA, r *opRec) { u.hwNothing(r, position{Kind: "synth"}, nil) })
	say("pairing", func(img *image.NRGBA, r *opRec) {
		r.hwSay("Put an instrument here", "Press Add, or a button under a plus.", sentenceOf("PUNG'S PAGE: 192.168.1.20:7720"), sentenceOf("ON PUNG.LIVE, ADD THIS PUSH WITH THE CODE KDMWQT"))
	})
	say("notice", func(img *image.NRGBA, r *opRec) {
		u.hwToast(r, "SAVED AS "+u.asIs("Dust Pad")+"|THE NETWORK KEEPS A COPY ON YOUR OTHER PUNGS")
	})
	say("notice-long", func(img *image.NRGBA, r *opRec) {
		u.hwToast(r, "LIVE DID NOT ANSWER, SO THE DEVICE COULD NOT BE ADDED TO THIS TRACK: PRESS ADD AGAIN IN A MOMENT, OR LOOK AT PUNG'S PAGE ON YOUR COMPUTER")
	})
	say("track", func(img *image.NRGBA, r *opRec) {
		if said := spy(func() { u.hwNothing(r, position{}, nil) }); len(said) == 0 || said[0].s != "Put an instrument here" {
			t.Errorf("an empty track says %v", said)
		}
	})
	// the display's sixteen bits: a dark grey stays a grey, a colour stays itself
	for v := 0; v < 90; v++ {
		p := []uint8{uint8(v), uint8(v + 2), uint8(v + 5), 0}
		hwDisplay(p)
		if r, g, b := p[0]>>3, p[1]>>2, p[2]>>3; r != b || g>>1 != r || p[3] != 255 {
			t.Errorf("the grey %d is %d %d %d on the display", v, r, g, b)
		}
	}
	if p := []uint8{255, 138, 31, 255}; true {
		if hwDisplay(p); p[0] != 255 || p[1] != 138 || p[2] != 31 {
			t.Errorf("orange is %v", p)
		}
	}
	for in, want := range map[string]string{"LIVE'S SETTINGS": "Live's settings", "PUSH THE LFO": "Push the LFO", "NOTHING HERE: PUNG WAITS": "Nothing here: Pung waits", "Dust Pad": "Dust Pad", "DELETED DUST PAD": "Deleted Dust Pad", "ROUTES OF LFO A": "Routes of LFO A"} {
		if got := u.asSaid(in); got != want {
			t.Errorf("%q becomes %q, not %q", in, got, want)
		}
	}
}

// TestNudgeAndModulation: in every compartment of every instrument a nudge right goes into a segment or says there is none, never into
// ASSIGN; the bar's mark is there exactly where the nudge goes in; Modulation opens on a page and in a segment, and pressed again the view
// is where it was. PUNG_PUSH_LOOK=<dir>/nudge-*.png
func TestNudgeAndModulation(t *testing.T) {
	out := os.Getenv("PUNG_PUSH_LOOK")
	with, without, inner := 0, 0, 0
	hwRigs(t, func(id string, g *galleryRig) {
		u := g.u
		p, cm, _ := u.currentBank()
		arm := func() {
			m := &modMap{Dests: []string{}, dests: map[string]bool{}}
			m.Sources = append(m.Sources, pmodSources...)
			u.asg = assignState{m: m, readAt: time.Now().Add(time.Hour), pm: newPungMod(&Slot{}, false)}
		}
		for i, c := range stripComps(cm, p.Name) {
			at := id + ", " + c.label
			for _, b := range c.banks {
				u.setBank(b)
				u.leaveSegments()
				u.inner, u.toast = false, ""
				arm()
				g.put()
				u.render(-12)
				has := u.hwHasSegs(p.Module, c.id)
				press(u, push3.CCJogClickRight)
				switch {
				case u.asg.on:
					t.Fatalf("%s: the nudge opens modulation", at)
				case has:
					with++
					if u.segMode != segSegment {
						t.Fatalf("%s: marked, and the nudge goes nowhere (%q)", at, u.segMode)
					}
				case u.inner:
					inner++
				default:
					without++
					if u.segMode != "" || !strings.Contains(u.toast, "NO SEGMENTS") || u.bank != b {
						t.Fatalf("%s: no mark, and the nudge does something (%q, %q)", at, u.segMode, u.toast)
					}
				}
				for _, seg := range []bool{true, false} { // in the segment, then on the page
					if seg && !has {
						continue
					}
					if !seg {
						u.leaveSegments()
						u.inner = false
					}
					_, _, bk := u.currentBank()
					if len(named(u.encKeys(bk))) == 0 {
						continue
					}
					was := u.segID
					arm()
					u.top(modButton)
					if !u.assignActive() {
						t.Fatalf("%s: Modulation does not open (segment %q)", at, was)
					}
					u.render(-12)
					u.top(modButton)
					if u.asg.on || u.segID != was || u.bank != b || !u.open {
						t.Fatalf("%s: Modulation leaves the view elsewhere (segment %q, was %q, page %d, was %d)", at, u.segID, was, u.bank, b)
					}
				}
			}
			_ = i
		}
		if out == "" || id != "braids" && id != "dexed" && id != "sextant" {
			return
		}
		// pictures, as if a device were behind them
		u.hw.as = true
		shot := func(name string) {
			g.put()
			f, _ := os.Create(filepath.Join(out, "nudge-"+id+"-"+name+".png"))
			png.Encode(f, u.render(-12)) //nolint:errcheck
			f.Close()
		}
		comps := stripComps(cm, p.Name)
		go1 := func(i, k int) {
			u.setBank(comps[i].banks[k])
			u.leaveSegments()
			u.toast, u.rowsUntil = "", time.Time{}
			arm()
		}
		go1(0, 0)
		shot("panel")
		u.showRows()
		shot("head")
		last := len(comps) - 1
		go1(last, 0)
		shot("last")
		u.hwNudge()
		shot("none")
		go1(last, len(comps[last].banks)-1)
		shot("last-page")
		go1(0, 0)
		u.hwNudge()
		u.rowsUntil = time.Time{}
		shot("segment")
		u.hwModulation()
		shot("modulation")
	})
	t.Logf("a nudge goes into segments on %d pages, into a page's own wheel on %d, and says so on %d", with, inner, without)
}

// TestTheWheelGoesInAndOut: the wheel pressed on a compartment of several pages puts them in the bar, turns through them and round, and
// nudged left has the compartments back; on one of a single page it says so; it never opens the presets. PUNG_PUSH_LOOK=<dir>/pages-*.png
func TestTheWheelGoesInAndOut(t *testing.T) {
	out := os.Getenv("PUNG_PUSH_LOOK")
	many, one := 0, 0
	hwRigs(t, func(id string, g *galleryRig) {
		u := g.u
		p, cm, _ := u.currentBank()
		comps := stripComps(cm, p.Name)
		words := func() map[int]string {
			g.put()
			u.toast, u.rowsUntil = "", time.Time{}
			foot := map[int]string{}
			textSpy = func(r image.Rectangle, s string) {
				if r.Min.Y > 140 {
					mid := (r.Min.X + r.Max.X) / 2 / colW
					if r.Min.X < mid*colW || r.Max.X > (mid+1)*colW {
						t.Errorf("%s: %q leaves its button's column", id, s)
					}
					foot[mid] = s
				}
			}
			u.render(-12)
			textSpy = nil
			u.paintLEDs()
			return foot
		}
		for _, c := range comps {
			at := id + ", " + c.label
			u.setBank(c.banks[0])
			u.toast = ""
			press(u, push3.CCJogPress)
			if u.view != "chain" || u.sb != nil {
				t.Fatalf("%s: the wheel's press opens the presets", at)
			}
			if len(comps) < 2 { // (its pages are the bar: nothing further in)
				if u.hw.in != "" {
					t.Fatalf("%s: a level that is not there", at)
				}
				continue
			}
			if len(c.banks) < 2 {
				one++
				if u.hw.in != "" || u.toast != "" || u.bank != c.banks[0] {
					t.Fatalf("%s: one page, and the press does something (%q)", at, u.toast)
				}
				continue
			}
			many++
			for k := range c.banks {
				if u.bank != c.banks[k] {
					t.Fatalf("%s: turn %d is on page %d, not %d", at, k, u.bank, c.banks[k])
				}
				foot, white := words(), -1
				for i := 0; i < 8; i++ {
					if u.leds[uint16(push3.CCScreenBot1+uint8(i))] == ledChosen {
						white = i
					}
					if foot[i] == "" {
						continue
					}
					found := false
					for _, b := range c.banks {
						found = found || strings.HasPrefix(strings.ToUpper(asciiOnly(cm.Banks[b].Name)), strings.TrimSuffix(foot[i], "."))
					}
					if !found {
						t.Errorf("%s: among its pages the bar names %q", at, foot[i])
					}
				}
				if white < 0 || !strings.HasPrefix(strings.ToUpper(asciiOnly(cm.Banks[u.bank].Name)), strings.TrimSuffix(foot[white], ".")) {
					t.Errorf("%s: page %d is shown, lit is %q", at, u.bank, foot[max(0, white)])
				}
				if out != "" && (id == "vivace" && c.label == "Filters" || id == "dexed" && c.label == "Operator 1") {
					f, _ := os.Create(filepath.Join(out, fmt.Sprintf("pages-%s-%d.png", id, k)))
					png.Encode(f, u.render(-12)) //nolint:errcheck
					f.Close()
				}
				u.jog(1)
			}
			if u.bank != c.banks[len(c.banks)-1] {
				t.Fatalf("%s: past its last page the wheel is on %d", at, u.bank)
			}
			u.setBank(c.banks[0])
			if u.jog(-1); u.bank != c.banks[0] || u.hw.in == "" {
				t.Fatalf("%s: before its first page the wheel is on %d", at, u.bank)
			}
			if b := hwAt(u.hwPageSlots(c), 0); b >= 0 { // and by a button
				if u.bottom(b); u.bank != c.banks[0] || u.hw.in == "" {
					t.Fatalf("%s: the button of its first page leads to %d", at, u.bank)
				}
			}
			was := u.bank
			press(u, push3.CCJogClickLeft)
			if u.hw.in != "" || !u.open || u.bank != was {
				t.Fatalf("%s: nudged left: in %q, open %v, page %d (was %d)", at, u.hw.in, u.open, u.bank, was)
			}
			if foot := words(); len(foot) > 0 {
				found := false
				for _, s := range foot {
					for _, o := range comps {
						found = found || o.id != c.id && strings.HasPrefix(strings.ToUpper(asciiOnly(o.label)), strings.TrimSuffix(s, "."))
					}
				}
				if !found {
					t.Errorf("%s: nudged left, the bar is %v", at, foot)
				}
			}
			u.setBank(comps[0].banks[0])
			if cs, i := u.hwBar(); u.hwInPages(cs, i) {
				t.Errorf("%s: another compartment, and still among its pages", at)
			}
		}
		if press(u, push3.CCJogClickLeft); u.open {
			t.Errorf("%s: from the compartments a nudge left does not lead to the track's devices", id)
		}
	})
	t.Logf("%d compartments of several pages, %d of one", many, one)
}

// TestTheNewLookIsThePushsOwn: a Pung whose player has chosen nothing draws the new look, one that chose the earlier one keeps it, and a
// device's window is neither's
func TestTheNewLookIsThePushsOwn(t *testing.T) {
	was := plainPush
	plainPush = false
	defer func() { plainPush = was }()
	dir := t.TempDir()
	u := &surface{h: &Host{settings: loadSettings(dir)}, touched: -1}
	if u.hwSync(); !u.hw.on {
		t.Fatal("a new Pung draws the earlier look")
	}
	if _, err := u.h.settings.update([]byte(`{"old_push_look":true}`)); err != nil {
		t.Fatal(err)
	}
	if u.hwSync(); u.hw.on {
		t.Fatal("the player's choice of the earlier look is not kept")
	}
	if v := (&surface{h: &Host{settings: loadSettings(dir)}, touched: -1}); true {
		if v.hwSync(); v.hw.on {
			t.Fatal("after a restart the choice is gone")
		}
	}
	w := &surface{h: &Host{settings: loadSettings(t.TempDir())}, touched: -1, win: &device{}}
	if w.hwSync(); w.hw.on {
		t.Fatal("a device's window draws the Push's display")
	}
}

// TestTheCardsAreOnThePush: where a compartment is in cards (docs/overrides.md) the Push draws them as the windows do, on every page and in every
// segment of it: the maker's old picture is not there, one card at most is lit, and SEGMENTS' rings are where the cards are
func TestTheCardsAreOnThePush(t *testing.T) {
	n := map[string]int{}
	hwRigs(t, func(id string, g *galleryRig) {
		u := g.u
		p, cm, _ := u.currentBank()
		for _, c := range stripComps(cm, p.Name) {
			comp := u.ov.get(u.h.modulesDir, p.Module).compartment(c.id)
			if comp == nil || !comp.cards {
				continue
			}
			for _, b := range c.banks {
				u.setBank(b)
				u.leaveSegments()
				g.put()
				u.render(-12)
				if len(u.strip.hits) == 0 {
					t.Errorf("%s, %s: page %d is not in cards", id, c.label, b)
					continue
				}
				n[id]++
			}
			pn := u.segPanel()
			if pn == nil {
				continue
			}
			u.setBank(c.banks[0])
			for k, s := range pn.segments {
				u.segMode, u.segComp, u.segID = segSegment, pn.id, s.id
				g.put()
				u.render(-12)
				q, ok := u.segAt[s.id]
				if !ok || q[2] < 40 || q[3] < 12 || q[1] > 90 {
					t.Errorf("%s, %s: segment %d has no card (%v)", id, c.label, k, q)
				}
				if u.strip.tab >= len(u.strip.tabs) || u.strip.tabs[u.strip.tab].seg != s.id {
					t.Errorf("%s, %s: segment %s is played and another card is lit", id, c.label, s.id)
				}
				n[id]++
			}
			u.leaveSegments()
		}
	})
	t.Logf("in cards: %v", n)
	if n["amino"] == 0 || n["mono-voice"] == 0 {
		t.Errorf("Amino and Mono Voice are not in cards: %v", n)
	}
}

// TestAnEnvelopeWithAFixedLevelRuns: an envelope whose level is a number (it always falls to nothing, or stays up while the key is held)
// is watched as any other, with real times; one its screen calls still is not
func TestAnEnvelopeWithAFixedLevelRuns(t *testing.T) {
	want := map[string]bool{"mono-voice": false, "aphex": false, "chordism": false, "essaim": false, "quark": false}
	hwRigs(t, func(id string, g *galleryRig) {
		if _, ok := want[id]; !ok && id != "plaits" && id != "freak" {
			return
		}
		u := g.u
		_, cm, _ := u.currentBank()
		for b := range cm.Banks {
			u.setBank(b)
			ls := &liveSession{pics: map[string]*livePic{}, subs: map[chan []byte]bool{}}
			u.sess = ls
			g.put()
			u.renderSteps(-12)
			u.sess = nil
			for _, p := range ls.pics {
				if p.g.kind != "env" {
					continue
				}
				fixed := false
				for role, k := range p.g.keys {
					if strings.HasPrefix(k, "#") {
						if fixed = true; role != "sustain" {
							t.Errorf("%s: an envelope with a fixed %s is run", id, role)
						}
					}
				}
				if fixed {
					if id == "plaits" || id == "freak" {
						t.Errorf("%s: an envelope its screen calls still is run", id)
					}
					want[id] = true
				}
			}
		}
	})
	for id, ok := range want {
		if !ok {
			t.Errorf("%s: its envelope stands still", id)
		}
	}
}

// TestAFaceIsThePushsDisplay: a Max for Live device's face, a Push in Control mode, shows what a Push by itself shows, to the pixel, and is moved
// through the same way; the player's word for the earlier look holds there too. PUNG_PUSH_LOOK=<dir>/face-*.png: whole, and over the tracks' row
func TestAFaceIsThePushsDisplay(t *testing.T) {
	out := os.Getenv("PUNG_PUSH_LOOK")
	hwRigs(t, func(id string, g *galleryRig) {
		u := g.u
		p, cm, _ := u.currentBank()
		comps := stripComps(cm, p.Name)
		var alone []*image.NRGBA
		show := func() []*image.NRGBA {
			var l []*image.NRGBA
			for _, c := range comps {
				u.setBank(c.banks[0])
				u.leaveSegments()
				u.hw.in, u.rowsUntil, u.toast = "", time.Time{}, ""
				g.put()
				l = append(l, u.render(-12))
			}
			return l
		}
		alone = show()
		// the same view as a device's face has it (winSurface): one device, a sink, its own switch
		u.hw, u.face, u.look, u.rec = hwUI{}, true, lookPush, true
		u.sink = func(*image.NRGBA, *opGroup) error { return nil }
		faced := show()
		if !u.hw.on {
			t.Fatalf("%s: a face draws the earlier look", id)
		}
		for i := range alone {
			if !bytes.Equal(alone[i].Pix, faced[i].Pix) {
				t.Errorf("%s, %s: the face is not what the Push shows", id, comps[i].label)
			}
		}
		// the wheel stops at the ends: Live's selection stays where it is
		u.pastEnd = 0
		u.setBank(comps[0].banks[0])
		if u.jog(-1); u.pastEnd != 0 || u.bank != comps[0].banks[0] {
			t.Errorf("%s: before the first the wheel leaves the device (%d)", id, u.pastEnd)
		}
		if out != "" && (id == "braids" || id == "amino" || id == "tinypro5" || id == "9w9") {
			for name, img := range map[string]*image.NRGBA{"whole": faced[0], "tracks": faceRows(faced[0], 140, cutBar), "wheel": faceRows(faced[0], 140, cutRow)} {
				f, _ := os.Create(filepath.Join(out, "face-"+id+"-"+name+".png"))
				png.Encode(f, img) //nolint:errcheck
				f.Close()
			}
		}
		u.h.settings.update([]byte(`{"old_push_look":true}`)) //nolint:errcheck
		if u.render(-12); u.hw.on || u.look != lookPush || !u.rec {
			t.Errorf("%s: the earlier look asked for: new %v, look %q, recorded %v", id, u.hw.on, u.look, u.rec)
		}
		u.sink = nil
	})
}

// TestFilteredNumbersStayInTheirColumn: a filtered list is not in the order of its numbers, and the widest still has its room
func TestFilteredNumbersStayInTheirColumn(t *testing.T) {
	initFaces()
	u, sb := testBrowser()
	u.hw, u.look = hwUI{on: true, ras: newStripRaster()}, lookStrip
	img := image.NewNRGBA(image.Rect(0, 0, scrW, scrH))
	recBegin(img).strip = true
	defer recEnd(img)
	rows := []sbRow{{num: 4023, name: "LEAD SNYTH"}, {num: 11, name: "SYN-LEAD 1"}, {num: 2, name: "----LEAD--"}}
	for _, b := range spy(func() { u.hwPresets(recOf(img), rows, 0, 482, 474) }) {
		if b.s == "4023" && b.r.Min.X < 482+3+6 {
			t.Errorf("the number %s begins at %d, over the row's edge", b.s, b.r.Min.X)
		}
	}
	_ = sb
}

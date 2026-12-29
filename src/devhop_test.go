package main

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/push3"
)

// hopView: the view in the new look on the middle one of three devices, open; asked: what Live is asked to select
func hopView(t *testing.T) (u *surface, asked chan int) {
	t.Helper()
	u = pungView(t)
	u.hw.on = true
	asked = make(chan int, 8)
	was := hopSelect
	hopSelect = func(_ json.RawMessage, device int) { asked <- device }
	t.Cleanup(func() { hopSelect = was })
	u.openDevice()
	if !u.open {
		t.Fatal("the test's device did not open")
	}
	return u, asked
}

func nothingAsked(t *testing.T, asked chan int, when string) {
	t.Helper()
	select {
	case d := <-asked:
		t.Fatalf("%s: Live is asked for device %d", when, d)
	case <-time.After(30 * time.Millisecond):
	}
}

// Shift + the wheel goes along the track's devices, never onto "+", and Shift let go asks Live once, for the one it stands on; that
// one opens as it arrives.
func TestShiftAndTheWheelLeadToTheNextDevice(t *testing.T) {
	u, asked := hopView(t)
	bank := u.bank
	u.cc(push3.CCShift, 127)
	u.cc(push3.CCJogWheel, 1)
	u.cc(push3.CCJogWheel, 1)
	u.cc(push3.CCJogWheel, 1)
	if u.open || u.focus != 2 || u.bank != bank {
		t.Fatalf("Shift + the wheel: open %v, focus %d, page %d; want the last device's name marked", u.open, u.focus, u.bank)
	}
	nothingAsked(t, asked, "Shift still held")
	u.cc(push3.CCShift, 0)
	select {
	case d := <-asked:
		if d != 2 {
			t.Fatalf("Live is asked for device %d, want 2", d)
		}
	case <-time.After(time.Second):
		t.Fatal("Shift let go, and Live is asked for nothing")
	}
	nothingAsked(t, asked, "once is enough")

	// Live has selected it, and it is one of Pung's
	st := u.live.state()
	st.mu.Lock()
	st.dev.Device, st.path, st.selTop = 2, []int{2}, 2
	st.devs = []liveDevSummary{{I: 0, Name: "Arp", Active: true}, {I: 1, Name: "Syn", Active: true}, {I: 2, Name: "Syn", Active: true}}
	st.trackDevs = st.devs
	st.resolved, st.paramsKey = st.selID(), st.selID()
	st.mu.Unlock()
	u.refreshLive()
	if !u.open || u.pos != 2 {
		t.Fatalf("the device it leads to: open %v, position %d", u.open, u.pos)
	}

	// one selected in any other way does not open by itself
	st.mu.Lock()
	st.dev.Device, st.path, st.selTop = 1, []int{1}, 1
	st.resolved, st.paramsKey = st.selID(), st.selID()
	st.mu.Unlock()
	u.refreshLive()
	if u.open {
		t.Fatal("a device selected without Shift + the wheel opened")
	}
}

// Back on the device it began on, Shift let go: as it was, and Live is asked for nothing. A button on the way ends it.
func TestShiftAndTheWheelAndBack(t *testing.T) {
	u, asked := hopView(t)
	u.setBank(3)
	u.cc(push3.CCShift, 127)
	u.cc(push3.CCJogWheel, 127)
	u.cc(push3.CCJogWheel, 1)
	u.cc(push3.CCShift, 0)
	if !u.open || u.bank != 3 || u.hop != nil {
		t.Fatalf("back on the same device: open %v, page %d", u.open, u.bank)
	}
	u.cc(push3.CCShift, 127)
	u.cc(push3.CCJogWheel, 1)
	press(u, push3.CCJogClickLeft)
	u.cc(push3.CCShift, 0)
	if u.open || u.hop != nil {
		t.Fatalf("a nudge left on the way: open %v (it goes out, and Shift let go does nothing more)", u.open)
	}
	nothingAsked(t, asked, "no other device")

	// in the earlier look the gesture is not there
	u.hw.on = false
	u.openDevice()
	u.cc(push3.CCShift, 127)
	u.cc(push3.CCJogWheel, 1)
	if !u.open || u.hop != nil {
		t.Fatal("the earlier look has the new look's gesture")
	}
}

// A segment is still played after Shift + the wheel and back; a nudge right in one stays, and the wheel goes on to the next.
func TestASegmentHasOneWayOn(t *testing.T) {
	u := segView(t, segScreen)
	u.hw.on = true
	press(u, push3.CCJogClickRight)
	if u.segMode != segSegment || u.segID != "osc" {
		t.Fatalf("a nudge right: mode %q, segment %q", u.segMode, u.segID)
	}
	press(u, push3.CCJogClickRight)
	if u.segID != "osc" || u.asg.on || u.toast != "" {
		t.Fatalf("a nudge right in a segment: segment %q, modulation %v, %q", u.segID, u.asg.on, u.toast)
	}
	u.cc(push3.CCJogWheel, 1)
	if u.segID != "flt" {
		t.Fatalf("the wheel in a segment: %q, want flt", u.segID)
	}
	u.cc(push3.CCShift, 127)
	u.cc(push3.CCJogWheel, 127)
	u.cc(push3.CCJogWheel, 1)
	u.segSync() // (a frame drawn on the way asks for it)
	u.cc(push3.CCShift, 0)
	if !u.open || u.segMode != segSegment || u.segID != "flt" {
		t.Fatalf("Shift + the wheel and back: open %v, mode %q, segment %q", u.open, u.segMode, u.segID)
	}
}

// A face on a Push in Control mode says which way the wheel went, and stays.
func TestAFaceSaysShiftAndTheWheel(t *testing.T) {
	u, asked := hopView(t)
	u.win = &device{}
	u.cc(push3.CCShift, 127)
	u.cc(push3.CCJogWheel, 127)
	if u.pastEnd != -1 || !u.open || u.hop != nil {
		t.Fatalf("a face: pastEnd %d, open %v", u.pastEnd, u.open)
	}
	nothingAsked(t, asked, "a face")
}

// Every compartment of every instrument opens on the page it was left on, by the wheel and by its button, another device's on its own.
func TestACompartmentKeepsItsPage(t *testing.T) {
	n := 0
	hwRigs(t, func(id string, g *galleryRig) {
		u := g.u
		p, cm, _ := u.currentBank()
		comps := stripComps(cm, p.Name)
		for i, c := range comps {
			if len(comps) < 2 || len(c.banks) < 2 {
				continue
			}
			n++
			d := 1 // to a neighbour and back
			if i == len(comps)-1 {
				d = -1
			}
			last := c.banks[len(c.banks)-1]
			u.setBank(last)
			u.jog(d)
			if slicesHas(c.banks, u.bank) {
				t.Fatalf("%s, %s: the wheel did not leave it", id, c.label)
			}
			if u.jog(-d); u.bank != last {
				t.Errorf("%s, %s: by the wheel it opens on page %d, left on %d", id, c.label, u.bank, last)
			}
			u.jog(d)
			b := hwAt(u.hwSlots(comps, i+d), i)
			if b < 0 {
				t.Fatalf("%s, %s: no button beside its neighbour", id, c.label)
			}
			if u.bottom(b); u.bank != last {
				t.Errorf("%s, %s: by its button it opens on page %d, left on %d", id, c.label, u.bank, last)
			}
			was := u.liveKey
			u.liveKey = "another"
			if got := u.hwPageOf(c); got != c.banks[0] {
				t.Errorf("%s, %s: another device opens it on page %d", id, c.label, got)
			}
			u.liveKey = was
		}
	})
	if n == 0 {
		t.Fatal("no compartment of several pages")
	}
	t.Logf("%d compartments of several pages", n)
}

func slicesHas(l []int, v int) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

// In Control mode Shift does not stay down on the device the wheel led away from, and is down on the one it led to.
func TestShiftGoesAlongInControlMode(t *testing.T) {
	vm := wrapRun(t)
	got := wrapEval(t, vm, `var said = []; send = function (m) { said.push(m.join(",")); };
		__objs[3].props.view_device = ["id", 2]; __fire(3, "view_device", ["id", 2]); __advance(500);
		var s = controlSaid("Shift_Button", GRAB); s(["value", 127]); s(["value", 0]);
		var p = controlSaid("Jogwheel_Press", GRAB); p(["value", 127]);
		said.join(" ")`).String()
	if want := "176,49,0 176,49,127 176,49,0"; strings.TrimSpace(got) != want {
		t.Fatalf("sent %q, want %q", got, want)
	}
}

// Upper button 1 leads to the track's level with the instrument as it was on the display: between the two rows not a pixel changes, on
// every page of every instrument; the rows are the devices and the tracks. PUNG_PUSH_LOOK=<dir>/track-*.png
func TestTheTracksComeUnderTheSamePicture(t *testing.T) {
	out := os.Getenv("PUNG_PUSH_LOOK")
	panels, others := 0, 0
	hwRigs(t, func(id string, g *galleryRig) {
		u := g.u
		p, cm, _ := u.currentBank()
		for b := range cm.Banks {
			u.openDevice()
			u.setBank(b)
			u.leaveSegments()
			u.toast, u.rowsUntil = "", time.Time{}
			g.put()
			open := append([]uint8(nil), u.render(-12).Pix...)
			u.top(0)
			if u.open || u.bank != b {
				t.Fatalf("%s, page %d: upper button 1: open %v, page %d", id, b, u.open, u.bank)
			}
			g.put()
			img := u.render(-12)
			_, _, bk := u.currentBank()
			if u.takeoverComp(p, bk) == nil {
				others++
				continue // (Pung's own page: its head and its controls are drawn as before)
			}
			panels++
			from, to := 22*img.Stride, int(hwFootY)*img.Stride
			if string(open[from:to]) != string(img.Pix[from:to]) {
				t.Errorf("%s, page %d (%s): the picture changes with the rows", id, b, bk.Name)
			}
			if out != "" && b == 0 && (id == "braids" || id == "xenia" || id == "vivace" || id == "amino" || id == "dexed") {
				f, _ := os.Create(filepath.Join(out, "track-"+id+".png"))
				png.Encode(f, img) //nolint:errcheck
				f.Close()
			}
			if u.top(selectedSlot(u)); !u.open || u.bank != b {
				t.Fatalf("%s, page %d: its button goes back in: open %v, page %d", id, b, u.open, u.bank)
			}
		}
	})
	if panels == 0 {
		t.Fatal("no front panel was looked at")
	}
	t.Logf("%d pages of front panels, %d others", panels, others)
}

// selectedSlot: the upper button of the selected device
func selectedSlot(u *surface) int {
	devs, sel := u.live.state().deviceRow()
	for i, s := range u.deviceSlots() {
		if s >= 0 && s < len(devs) && devs[s].I == sel {
			return i
		}
	}
	return 7
}

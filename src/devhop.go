package main

import (
	"encoding/json"
	"time"
)

// devhop.go: Shift + the jog wheel in an open device: the next or the previous device (the new look, pushlook.go).
//
// The wheel turned goes along the bar and stops at its ends (the owner, 2026-12-26), so nothing led from one device to the next without
// going out of it first. With Shift held the wheel is about the device as a whole: the track's devices come up, the wheel goes along
// them, and Shift let go opens the one it stands on (the owner's yes to the table of gestures, 2026-12-28). Live is asked once, for that
// one, not for every device on the way: a selection takes it 300 ms. A device that is not Pung's gives the screen to Push, as always.
//
// A device's face on a Push in Control mode knows no other device: it says which way the wheel went (pastEnd), and the Max for Live
// device moves Live's selection (pungwrap.js, neighbour).

// devHop: where the view was as Shift + the wheel left it: Shift let go on the same device puts it back
type devHop struct {
	segMode, segID, segComp string
	assign, inner           bool
}

// hopWait: a device asked for opens if it arrives within this
const hopWait = 3 * time.Second

// hopTurn: one step along the devices. false: not this gesture's. Caller holds u.mu.
func (u *surface) hopTurn(d int) bool {
	if !u.hw.on || !u.shift || !u.open && u.hop == nil {
		return false
	}
	if u.win != nil || u.face {
		u.pastEnd = d
		return true
	}
	devs, sel := u.live.state().deviceRow()
	at := selectedDeviceIndex(devs, sel)
	if at < 0 {
		return true
	}
	if u.hop == nil {
		u.hop = &devHop{segMode: u.segMode, segID: u.segID, segComp: u.segComp, assign: u.asg.on, inner: u.inner}
		u.open, u.focus = false, at
	}
	u.focus = max(0, min(len(devs)-1, u.focus+d)) // (never "+": letting Shift go adds nothing)
	u.devOff = rowShow(u.devOff, len(devs)+1, u.focus)
	return true
}

// hopLand: Shift let go: the device the wheel stands on. Caller holds u.mu.
func (u *surface) hopLand() {
	if u.hop == nil {
		return
	}
	st := u.live.state()
	devs, sel := st.deviceRow()
	if u.focus < 0 || u.focus >= len(devs) || devs[u.focus].I == sel {
		u.hopBack()
		return
	}
	u.hop = nil
	u.hopTo, u.hopAt = devs[u.focus].I, time.Now()
	track, to := st.view().dev.Track, u.hopTo
	go hopSelect(track, to)
}

// hopSelect: the device selected in Live (a test has its own)
var hopSelect = func(track json.RawMessage, device int) {
	liveCall("device", "select", map[string]any{"track": track, "path": []int{device}}) //nolint:errcheck
}

// hopBack: the same device again, as it was. Caller holds u.mu.
func (u *surface) hopBack() {
	h := u.hop
	if h == nil {
		return
	}
	u.hop = nil
	u.open, u.focus = true, -1
	u.segMode, u.segID, u.segComp = h.segMode, h.segID, h.segComp
	u.asg.on, u.inner = h.assign, h.inner
	u.showRows()
}

// hopArrived: the device now selected is the one Shift + the wheel asked for. Once. Caller holds u.mu.
func (u *surface) hopArrived(device int) bool {
	ok := !u.hopAt.IsZero() && time.Since(u.hopAt) < hopWait && device == u.hopTo
	u.hopAt = time.Time{}
	return ok
}

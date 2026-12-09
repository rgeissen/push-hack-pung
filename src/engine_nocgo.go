//go:build !cgo

package main

// engine_nocgo.go: Pung without its engine. A build with cgo off has no
// chain host, no realtime loop and no rack: Go leaves every file that
// imports "C" out of it (engine.go, rtloop.go, rack_rt.go, ratebridge.go
// and the Mac's), and this file answers for them with "there is no engine
// here". Such a Pung is a deployment that synchronizes and plays nothing: an
// Ableton Move beside Schwung (docs/PUNG-MOVE.md), where the modules, their firmware and the player's presets are
// Schwung's to play and Pung's to keep in step with the Push and the Mac.
//
// Nothing here is reached in such a Pung's ordinary life: main returns to
// the sync alone before any device, slot or rack is made (onMove, main.go).
// What is reached by a stray call answers as an engine with no slots would.

import (
	"errors"
	"time"
	"unsafe"
)

var errNoEngine = errors.New("this Pung has no engine: it synchronizes and plays nothing")

func engineInit(chainDir string) error         { return nil }
func cSlotCreate(i int) error                  { return errNoEngine }
func cSlotDestroy(i int)                       {}
func cCloseInChildren(fd int)                  {}
func cLockDir(dir string)                      {}
func cWarm(i, blocks int)                      {}
func cSetRealtime(prio int) int                { return 1 }
func cSet(i int, key, val string)              {}
func cGet(i int, key string) (string, bool)    { return "", false }
func cMidi(i int, msg []byte, source int)      {}
func cRender(i int, out, in []float32) float32 { return 0 }
func cSlotBusy(i int, on bool)                 {}
func cChainMaxNs(i int) int64                  { return 0 }
func cTakeMidiOut(i int, buf []byte) int       { return 0 }
func setTempo(bpm float64)                     {}
func setClock(status int, beat float64)        {}
func cCallSince(slot int) slotCall             { return slotCall{} }

func cGetAround(i int, key string, keys, before, after []string) (string, bool) { return "", false }

// runEngine: nothing to render; it waits for stop as the real one does.
func runEngine(h *Host, stop <-chan struct{}) { <-stop }

// ---- rtloop.go: a device's blocks on a thread of their own ------------------

type rtState struct{}

// rtStats mirrors rt_stats_t (rtloop.h) field for field, as devices.go reads it.
type rtStats struct {
	blocks, notes_in, notes_out, skipped, held_sent, rekeyed, preview_frames uint64
	proc_max_ns, gap_max_ns, acquire_max_ns, render_max_ns                   int64
	out_peak, in_peak                                                        float32
}

// Loop is livedevice.Looper: no thread serves blocks here, so the host's own loop would.
func (d *device) Loop(mem unsafe.Pointer, size int, version uint32, priority int) bool { return false }
func (d *device) StopLoop()                                                            {}
func (d *device) SetRate(hz int) {
	d.loopMu.Lock()
	d.hostRate = hz
	d.loopMu.Unlock()
}
func (d *device) loopStats() (rtStats, bool) { return rtStats{}, false }
func (d *device) loopUsage() (cpu, render time.Duration, blocks uint64, peak float32, ok bool) {
	return
}
func (d *device) setHostRest(ms int64)        {}
func (d *device) hostResting() (bool, uint32) { return false, 0 }
func touchSlot(i int)                         {}

// ---- rack_rt.go: the rack's realtime half -----------------------------------

func rtEditBegin() {}
func rtEditChain(i int, slots, kinds, bypass []int32, src, ch, lo, hi, vlo, vhi, transpose int,
	gain, pan float64, mute, solo bool) {
}
func rtEditMaster(slots, bypass []int32, gain float64, limiter bool) {}
func rtEditCount(n int)                                              {}
func rtCommit()                                                      {}
func rtPanic()                                                       {}
func rtResting(on bool)                                              {}
func rtMidi(src int, msg []byte)                                     {}
func rtMidiTo(src int, msg []byte, to int)                           {}
func rtRender(outL, outR []float32, frames, rate int)                {}
func rtRecord(on bool)                                               {}
func rtTakeAudio(buf []float32) int                                  { return 0 }
func rtRecLost() uint64                                              { return 0 }
func rtWatch(slot int) bool                                          { return false }
func rtUnwatch(slot int)                                             {}
func rtTakeMidiFor(slot int, buf []byte) int                         { return 0 }
func rtTakeAudioFor(slot int, buf []float32) int                     { return 0 }
func rtPeakFor(slot int) float32                                     { return 0 }
func rtMeter(chain int) float64                                      { return 0 }
func rtNotes(chain int) int                                          { return 0 }
func rtBlocks() uint64                                               { return 0 }
func rtLate() uint64                                                 { return 0 }
func rtSkipped() uint64                                              { return 0 }
func rtLoad() float64                                                { return 0 }
func rtWorstUs() int64                                               { return 0 }
func rtVoices() int                                                  { return 0 }
func rtHeld(chain int) []int                                         { return nil }

// cHoldMax: no lock is held where there is no engine
func cHoldMax(slot int) (time.Duration, string) { return 0, "" }

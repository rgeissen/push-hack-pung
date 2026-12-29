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

func engineInit(chainDir string) error            { return nil }
func cSlotCreate(i int) error                     { return errNoEngine }
func cSlotDestroy(i int)                          {}
func cCloseInChildren(fd int)                     {}
func cLockDir(dir string)                         {}
func cWarm(i, blocks int)                         {}
func cSetRealtime(prio int) int                   { return 1 }
func cSet(i int, key, val string)                 {}
func cGet(i int, key string) (string, bool)       { return "", false }
func cGetBeside(i int, key string) (string, bool) { return "", false }
func cMidi(i int, msg []byte, source int)         {}
func cRender(i int, out, in []float32) float32    { return 0 }
func cSlotBusy(i int, on bool)                    {}
func cChainMaxNs(i int) int64                     { return 0 }
func cTakeMidiOut(i int, buf []byte) int          { return 0 }
func setTempo(bpm float64)                        {}
func setClock(status int, beat float64)           {}
func cCallSince(slot int) slotCall                { return slotCall{} }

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
func (d *device) wakePump()                   {}
func touchSlot(i int)                         {}

// ---- rack_rt.go: the rack's realtime half -----------------------------------

type rackRT struct{}

var defaultRT rackRT

func newRackRT() rackRT                   { return rackRT{} }
func (rackRT) free()                      {}
func (rackRT) ptr() unsafe.Pointer        { return nil }
func (rackRT) editBegin()                 {}
func (rackRT) setRest(int, int)           {}
func (rackRT) tone(int, float64, float64) {}
func (rackRT) rested() uint32             { return 0 }
func (rackRT) editChain(i int, slots, kinds, bypass []int32, src, ch, lo, hi, vlo, vhi, transpose int,
	gain, pan float64, mute, solo bool) {
}
func (rackRT) editMaster(slots, bypass []int32, gain float64, limiter bool) {}
func (rackRT) editCount(n int)                                              {}
func (rackRT) editChainID(int, int)                                         {}
func (rackRT) commit()                                                      {}
func (rackRT) panic()                                                       {}
func (rackRT) resting(on bool)                                              {}
func (rackRT) midiTo(src int, msg []byte, to int)                           {}
func (rackRT) render(outL, outR []float32, frames, rate int)                {}
func (rackRT) record(on bool)                                               {}
func (rackRT) takeAudio(buf []float32) int                                  { return 0 }
func (rackRT) recLost() uint64                                              { return 0 }
func (rackRT) watch(slot int) bool                                          { return false }
func (rackRT) unwatch(slot int)                                             {}
func (rackRT) takeMidiFor(slot int, buf []byte) int                         { return 0 }
func (rackRT) takeAudioFor(slot int, buf []float32) int                     { return 0 }
func (rackRT) peakFor(slot int) float32                                     { return 0 }
func (rackRT) meter(chain int) float64                                      { return 0 }
func (rackRT) notes(chain int) int                                          { return 0 }
func (rackRT) blocks() uint64                                               { return 0 }
func (rackRT) late() uint64                                                 { return 0 }
func (rackRT) skipped() uint64                                              { return 0 }
func (rackRT) over() uint64                                                 { return 0 }
func (rackRT) top() float64                                                 { return 0 }
func (rackRT) load() float64                                                { return 0 }
func (rackRT) worstUs() int64                                               { return 0 }
func (rackRT) voices() int                                                  { return 0 }
func (rackRT) held(chain int) []int                                         { return nil }
func (rackRT) played() []playedKey                                          { return nil }
func rtMidiBytes(int, []byte)                                               {}
func rtPanic()                                                              {}
func rtMidi(src int, msg []byte)                                            {}
func rtMidiTo(src int, msg []byte, to int)                                  {}
func rtRender(outL, outR []float32, frames, rate int)                       {}

// cHoldMax: no lock is held where there is no engine
func cHoldMax(slot int) (time.Duration, string) { return 0, "" }

// midiFold (mpefold.go) without the C it is made of: no module here listens on any channel
type midiFold struct{}

func newMidiFold() *midiFold                        { return &midiFold{} }
func (m *midiFold) say(msg []byte, to int) [][]byte { return [][]byte{msg} }

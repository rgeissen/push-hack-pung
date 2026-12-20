package main

// racks.go: racks for Audio Unit instances (an iPad's Pung Rack; docs/PUNG-IOS.md, "The design", 1). A host opens the
// Pung Rack three times, or once per track: each instance is a rack of its own, played by its own render calls (its
// realtime half, rack_rt.c: rack_rt_render_in), its state the host's to keep in its project as the stack a rack
// already is (stackNow, takeStack), so a project copied to another iPad or opened a year later sounds as it did. Pung
// holds them by number; their routes are /api/racks/{rack}/... beside the default rack's /api/rack/... (rackweb.go,
// rackstack.go). The default rack (the Mac's, the PC's, Linux's) is not one of these and is untouched by them.

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// hostUp: this process's Pung once its handlers are all there (main), for what reaches it from outside Go: an Audio
// Unit instance asking for its rack (pungios.go)
var hostUp atomic.Pointer[Host]

type instRacks struct {
	mu   sync.Mutex
	next int
	m    map[int]*rack
}

// newInstanceRack: a rack for a new Audio Unit instance, one chain ready for an instrument (as a first rack is),
// playing as soon as its host renders it
func (h *Host) newInstanceRack() (int, *rack) {
	r := &rack{h: h, dir: h.dataDir, rt: newRackRT(), instance: true, limiter: true, tempo: 120, nextID: 1, frames: 256}
	r.chains = []*rackChain{{ID: r.take(), Name: "Chain 1", Source: -1, Channel: -1, KeyLo: 0, KeyHi: 127, VelLo: 1, VelHi: 127}}
	r.mu.Lock()
	r.startLocked() //nolint:errcheck // (an instance's start cannot fail: it opens nothing)
	r.mu.Unlock()
	go r.watchDevices()
	h.inst.mu.Lock()
	defer h.inst.mu.Unlock()
	if h.inst.m == nil {
		h.inst.m = map[int]*rack{}
	}
	h.inst.next++
	h.inst.m[h.inst.next] = r
	return h.inst.next, r
}

func (h *Host) instanceRack(id int) *rack {
	h.inst.mu.Lock()
	defer h.inst.mu.Unlock()
	return h.inst.m[id]
}

// instanceRackOf: the rack a /api/racks/{rack}/... route names; nil: none (the route answers that no rack is there)
func (h *Host) instanceRackOf(req *http.Request) *rack {
	id, err := strconv.Atoi(req.PathValue("rack"))
	if err != nil {
		return nil
	}
	return h.instanceRack(id)
}

// freeInstanceRack: the instance went (its host closed it). Its devices go at once; its realtime half is freed by its
// watcher once that has stopped (rackwatch.go), and only after the instance's render resources are gone, which the
// Audio Unit sees to before it calls this: no block and no Go call can touch it then.
func (h *Host) freeInstanceRack(id int) {
	h.inst.mu.Lock()
	r := h.inst.m[id]
	delete(h.inst.m, id)
	h.inst.mu.Unlock()
	if r == nil {
		return
	}
	r.close()
	r.gone.Store(true)
}

// rackState: an instance's rack as the stack it is, for its host's project (the Audio Unit's fullState)
func (h *Host) rackState(id int) ([]byte, error) {
	r := h.instanceRack(id)
	if r == nil {
		return nil, errors.New("no such rack")
	}
	return json.Marshal(r.stackNow())
}

// setRackState: the rack a host's project kept, given back to an instance (an instrument this iPad does not have
// stays in it, said, and travels on with the project: takeStack)
func (h *Host) setRackState(id int, b []byte) error {
	r := h.instanceRack(id)
	if r == nil {
		return errors.New("no such rack")
	}
	var st setStack
	if err := json.Unmarshal(b, &st); err != nil {
		return err
	}
	_, err := r.takeStack(&st)
	return err
}

// instRackFreeDelay: how long after its watcher stops an instance's realtime half is kept, for a Go call already on
// its way (a page's request that read the rack a moment before it went)
const instRackFreeDelay = 2 * time.Second

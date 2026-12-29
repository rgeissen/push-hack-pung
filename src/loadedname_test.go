package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// rackAsked: how often a Remote Script was asked what is in the track's second rack (rackScript)
var rackAsked atomic.Int32

// rackScript: a Remote Script that knows one track's devices and what is in each rack
func rackScript(t *testing.T, top string, inside map[int]string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	was := liveAddr
	liveAddr = l.Addr().String()
	t.Cleanup(func() { liveAddr = was; l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				line, _ := bufio.NewReader(c).ReadBytes('\n')
				var q struct {
					Cmd  string `json:"cmd"`
					Path []int  `json:"path"`
				}
				json.Unmarshal(line, &q) //nolint:errcheck
				if q.Cmd == "list" && len(q.Path) == 1 && q.Path[0] == 1 {
					rackAsked.Add(1)
				}
				data := `{"params":[{"i":0,"name":"Device On","v":1,"min":0,"max":1}]}`
				if q.Cmd == "list" {
					data = `{"devices":[]}`
					if len(q.Path) == 0 {
						data = `{"devices":[` + top + `]}`
					} else if in := inside[q.Path[0]]; len(q.Path) == 1 && in != "" {
						data = `{"devices":[` + in + `]}`
					}
				}
				fmt.Fprintf(c, `{"ok":true,"id":1,"data":%s}`+"\n", data)
			}()
		}
	}()
}

func rackOf(i int, name string, chains int) string {
	return fmt.Sprintf(`{"i":%d,"name":%q,"class":"InstrumentGroupDevice","chains":%d,"active":true}`, i, name, chains)
}
func plugIn(i int, name string) string {
	return fmt.Sprintf(`{"i":%d,"name":%q,"class":"PluginDevice","chains":0,"active":true}`, i, name)
}

// A rack swapped to another instrument is named after the one in it, selected or not; a name of the player's own, a rack that still
// holds its own instrument, and Live's devices keep theirs.
func TestARowNamesTheInstrumentInTheRack(t *testing.T) {
	defer func(was time.Duration) { loadedQuiet = was }(loadedQuiet)
	loadedQuiet = 30 * time.Millisecond
	for _, n := range []string{"Zeno", "Obelisk"} {
		deviceNames[n] = strings.ToLower(n)
		defer delete(deviceNames, n)
	}
	rackScript(t, strings.Join([]string{rackOf(0, "Zeno", 1), rackOf(1, "Zeno", 1), rackOf(2, "My Lead", 1), rackOf(3, "Zeno", 1),
		rackOf(4, "Zeno", 2), `{"i":5,"name":"Reverb","class":"Reverb","chains":0,"active":true}`}, ","),
		map[int]string{0: plugIn(0, "Obelisk"), 1: plugIn(0, "Obelisk"), 2: plugIn(0, "Obelisk"), 3: plugIn(0, "Obelisk") + "," + plugIn(1, "Zeno"), 4: plugIn(0, "Obelisk")})
	names := func(s *liveState) string {
		devs, _ := s.deviceRow()
		var l []string
		for _, d := range devs {
			l = append(l, d.Name)
		}
		return strings.Join(l, ",")
	}
	s := &liveState{pending: map[string]paramWrite{}, kick: make(chan struct{}, 1)}
	s.setDevice(json.RawMessage(`{"track":0,"device":0,"name":"Zeno"}`))
	want := "Obelisk,Obelisk,My Lead,Zeno,Zeno,Reverb"
	for end := time.Now().Add(5 * time.Second); names(s) != want; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the row says %q, want %q", names(s), want)
		}
	}
	s.mu.Lock()
	path := fmt.Sprint(s.path)
	s.mu.Unlock()
	if path != "[0 0 0]" {
		t.Fatalf("the plugin is at %s", path)
	}
	// swapped back: its name is right again
	rackScript(t, rackOf(0, "Zeno", 1)+","+rackOf(1, "Zeno", 1), map[int]string{0: plugIn(0, "Zeno"), 1: plugIn(0, "Zeno")})
	s.resolve(json.RawMessage("0"), "Zeno", 0)
	for end := time.Now().Add(5 * time.Second); names(s) != "Zeno,Zeno"; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("swapped back, the row says %q", names(s))
		}
	}
}

// What is in the other racks is asked once the track was left alone, and once: not while devices come and go.
func TestTheOtherRacksAreAskedForOnceTheTrackIsQuiet(t *testing.T) {
	defer func(was time.Duration) { loadedQuiet = was }(loadedQuiet)
	loadedQuiet = 700 * time.Millisecond
	deviceNames["Zeno"] = "zeno"
	defer delete(deviceNames, "Zeno")
	rackScript(t, rackOf(0, "Zeno", 1)+","+rackOf(1, "Zeno", 1), map[int]string{0: plugIn(0, "Zeno"), 1: plugIn(0, "Zeno")})
	s := &liveState{pending: map[string]paramWrite{}, kick: make(chan struct{}, 1)}
	s.setDevice(json.RawMessage(`{"track":0,"device":0,"name":"Zeno"}`))
	rackAsked.Store(0)
	last := time.Now()
	for i := 0; i < 5; i++ { // a device added, and the four changes of the list that come with it
		s.resolve(json.RawMessage("0"), "Zeno", 0)
		last = time.Now()
		time.Sleep(50 * time.Millisecond)
	}
	if n := rackAsked.Load(); n != 0 && time.Since(last) < loadedQuiet {
		t.Fatalf("asked %d times while the track was changing", n)
	}
	for end := time.Now().Add(10 * time.Second); rackAsked.Load() == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never asked")
		}
	}
	if d := time.Since(last); d < loadedQuiet {
		t.Fatalf("asked after %v of quiet, not %v", d, loadedQuiet)
	}
	time.Sleep(loadedQuiet)
	if n := rackAsked.Load(); n != 1 {
		t.Fatalf("asked %d times, not once", n)
	}
}

// The row over the screen is the selected track's. Until 2026-12-29 an empty track showed the devices of the one before, and a
// track whose last device was taken off went on showing it.
func TestAnEmptyTracksRowIsEmpty(t *testing.T) {
	defer func(was, row time.Duration) { loadedQuiet, rowQuiet = was, row }(loadedQuiet, rowQuiet)
	loadedQuiet, rowQuiet = time.Minute, 20*time.Millisecond
	rackScript(t, rackOf(0, "Braids", 1), map[int]string{0: plugIn(0, "Braids")})
	s := &liveState{pending: map[string]paramWrite{}, kick: make(chan struct{}, 1)}
	row := func() string {
		d, sel := s.deviceRow()
		var n []string
		for _, x := range d {
			n = append(n, x.Name)
		}
		return fmt.Sprint(n, sel)
	}
	s.setDevice(json.RawMessage(`{"track":1,"device":0,"name":"Braids"}`))
	eventually(t, "Braids is in the row", func() bool { return row() == "[Braids] 0" })

	rackScript(t, "", nil) // the last device is taken off
	s.setDevice(json.RawMessage(`{"track":1,"device":-1,"name":""}`))
	if got := row(); got != "[] -1" {
		t.Errorf("the last device was taken off: the row says %s", got)
	}
	s.setDevice(json.RawMessage(`{"track":2,"device":-1,"name":""}`)) // and another empty track
	time.Sleep(5 * rowQuiet)
	if got := row(); got != "[] -1" {
		t.Errorf("an empty track: the row says %s", got)
	}
	// a track that has devices, none of them selected: they are in the row, none marked
	rackScript(t, rackOf(0, "Dexed", 1)+","+rackOf(1, "Freeverb", 1), nil)
	s.setDevice(json.RawMessage(`{"track":3,"device":-1,"name":""}`))
	eventually(t, "the track's devices, none selected", func() bool { return row() == "[Dexed Freeverb] -1" })
	// what was read for a track the player has left is not taken
	s.setDevice(json.RawMessage(`{"track":4,"device":-1,"name":""}`))
	rackScript(t, "", nil)
	time.Sleep(5 * rowQuiet)
	if got := row(); got != "[] -1" {
		t.Errorf("a track left behind filled the row: %s", got)
	}
}

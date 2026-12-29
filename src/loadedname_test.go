package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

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
	if got := names(s); got != "Zeno,Zeno" {
		t.Fatalf("swapped back, the row says %q", got)
	}
}

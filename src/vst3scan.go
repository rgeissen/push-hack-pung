package main

// vst3scan.go: Live's VST3 scanning on a Push, said and turned on.
//
// On a factory-reset Push, Live's switch for VST3 plugins is off (Live's
// Preferences.cfg; bootreq.go's livePrefs and vst3Flag read it). Live then
// never loads Pung.vst3: a Pung device from its rack says "has no
// parameters", stays silent, and this page says "No device" (a player on
// Discord, Tom, 2026-12-06, after a fresh install; reproduced the same day).
// Nothing in Pung or its installer looked at the switch.
//
// So Pung reads it (read only: Live writes the file back when it quits, so a
// change made here while Live runs would be lost), says it in /api/status
// ("vst3_scan"), logs one line at start when it is off, and its page offers
// to turn it on. Turning it on is push-manager's (Push Hack's switch,
// POST :7701/api/vst3): it stops the Push's software, writes the flag, starts
// it again, and Live scans. The Set is saved first (saveSetScript) and Live's
// question whether to recover it is answered Yes (answerLive), as osupdate.go
// does around its own restart of the Push's software.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// pushManagerURL: push-manager on this Push (a var for the tests)
var pushManagerURL = "http://127.0.0.1:7701"

// vst3Scan: "on" | "off" | "unknown" as Live's preferences say; "" where there
// is no Push (a Mac, a PC, a Move: no push-manager, no switch of this kind)
func vst3Scan() string {
	if onComputer || onMove {
		return ""
	}
	p, err := livePrefs()
	if err != nil {
		return "unknown"
	}
	d, err := os.ReadFile(p)
	if err != nil {
		return "unknown"
	}
	if _, on, err := vst3Flag(d); err != nil {
		return "unknown"
	} else if on {
		return "on"
	}
	return "off"
}

// logVst3Scan: said once at start when Live will not load Pung's devices
func logVst3Scan() {
	if vst3Scan() == "off" {
		log.Printf("vst3: Live's VST3 scanning is off: Live does not load Pung's devices (they say \"has no parameters\"); Pung's page, or push-manager's System tab, turns it on")
	}
}

type vst3Switch struct {
	mu   sync.Mutex
	busy bool
	err  string
	live bool // Live answered after the last change
}

var v3 vst3Switch

func (v *vst3Switch) status() map[string]any {
	v.mu.Lock()
	defer v.mu.Unlock()
	return map[string]any{"state": vst3Scan(), "busy": v.busy, "error": v.err, "live": v.live}
}

// vst3Wait: how long push-manager may take to stop and start the Push's software
var vst3Wait = 3 * time.Minute

// turnOn: the Set saved, push-manager asked, its restart waited for, Live's
// question answered. In the background: it takes a minute.
func (v *vst3Switch) turnOn() bool {
	v.mu.Lock()
	if v.busy {
		v.mu.Unlock()
		return false
	}
	release, holder := holdLive("vst3", "Turning on VST3 scanning", 90*time.Second, 8*time.Minute, false)
	if holder != nil {
		v.err = holder.waitsFor()
		v.mu.Unlock()
		return false
	}
	v.busy, v.err, v.live = true, "", false
	v.mu.Unlock()
	go func() {
		defer release()
		said := saveSet() // the Set first, always: Live restarts; nothing restarts where it could not be saved
		log.Printf("vst3: %s", said)
		if !saveOK(said) {
			v.mu.Lock()
			v.busy, v.err = false, "Your Set could not be saved first ("+strings.TrimPrefix(said, "save: ")+"): nothing was changed. Save it on the Push and press again."
			v.mu.Unlock()
			endLive("vst3", v.err, true)
			return
		}
		why, live := "", false
		stepLive("vst3", 1)
		restarting, err := askVst3On()
		switch {
		case err != nil:
			why = err.Error()
		case !restarting: // (on already: nothing restarts)
			live = true
		default:
			if err := waitVst3On(); err != nil {
				why = err.Error()
			} else {
				stepLive("vst3", 2)
				if live = answerLive(); !live {
					why = "Live did not come back by itself: look at the Push's screen"
				}
			}
		}
		v.mu.Lock()
		v.busy, v.err, v.live = false, why, live
		v.mu.Unlock()
		endLive("vst3", map[bool]string{true: "VST3 scanning is on, and Live is back with your Set", false: why}[why == ""], why != "")
		if why != "" {
			log.Printf("vst3: turning VST3 scanning on: %s", why)
		} else {
			log.Printf("vst3: VST3 scanning is on; Live restarted and loads Pung's devices")
		}
	}()
	return true
}

// askVst3On: POST {"enabled": true} to push-manager; whether it restarts the Push's software
func askVst3On() (bool, error) {
	res, err := (&http.Client{Timeout: 10 * time.Second}).Post(pushManagerURL+"/api/vst3", "application/json", bytes.NewReader([]byte(`{"enabled":true}`)))
	if err != nil {
		return false, errors.New("push-manager does not answer: " + err.Error())
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if res.StatusCode != 200 {
		return false, fmt.Errorf("push-manager said %d: %s", res.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out struct {
		Restarting bool `json:"restarting"`
	}
	json.Unmarshal(raw, &out) //nolint:errcheck
	return out.Restarting, nil
}

// waitVst3On: push-manager's change is through (not busy) and the flag says on
func waitVst3On() error {
	end := time.Now().Add(vst3Wait)
	time.Sleep(time.Second) // (it starts half a second after it answers)
	for time.Now().Before(end) {
		res, err := (&http.Client{Timeout: 3 * time.Second}).Get(pushManagerURL + "/api/vst3")
		if err == nil {
			var st struct {
				State string `json:"state"`
				Busy  bool   `json:"busy"`
				Error string `json:"error"`
			}
			json.NewDecoder(res.Body).Decode(&st) //nolint:errcheck
			res.Body.Close()
			if !st.Busy {
				if st.State == "on" {
					return nil
				}
				return fmt.Errorf("push-manager could not turn it on (%s %s)", st.State, st.Error)
			}
		}
		time.Sleep(time.Second)
	}
	return errors.New("push-manager did not finish within three minutes: look at the Push's screen")
}

// GET /api/push/vst3: how it stands; POST: turn it on (Live restarts)
func (h *Host) vst3Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/push/vst3", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, v3.status())
	})
	mux.HandleFunc("POST /api/push/vst3", func(w http.ResponseWriter, r *http.Request) {
		if onComputer || onMove {
			fail(w, 409, "VST3 scanning is switched on a Push only")
			return
		}
		v3.turnOn()
		writeJSON(w, 202, v3.status())
	})
}

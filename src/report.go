package main

// report.go: GET /api/report, the report a player saves on Pung's own page
// (Setup, "Save a report for help") and sends when asking for help: the same
// report the Pung Installer saves (reportkit.go has what both say and leave
// out). Pung reads its own machine here.

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

// devStats: the devices Live holds, as GET /api/devices says them (main.go
// sets it once the device server is up)
var devStats func() []map[string]any

// localReader: the machine Pung runs on
type localReader struct {
	live func() (time.Time, bool) // when the running Live started (liveStarted; a test's own)
}

func (localReader) read(p string) ([]byte, error) { return os.ReadFile(p) }

// lastBytes: a file's last n bytes (a log can be large; its end is what counts)
func lastBytes(p string, n int64) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > n {
		f.Seek(st.Size()-n, io.SeekStart) //nolint:errcheck
		raw, err := io.ReadAll(f)
		if i := bytes.IndexByte(raw, '\n'); i >= 0 {
			raw = raw[i+1:] // (from a whole line on)
		}
		return raw, err
	}
	return io.ReadAll(f)
}

func lastLines(lines []string, n int) string {
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func (localReader) tail(p string, n int) (string, error) {
	raw, err := lastBytes(p, 512<<10)
	if err != nil {
		return "", err
	}
	return lastLines(strings.Split(strings.TrimRight(string(raw), "\n"), "\n"), n), nil
}

func (localReader) match(p, re string, n int) (string, error) {
	rx, err := regexp.Compile("(?i)" + re)
	if err != nil {
		return "", err
	}
	raw, err := lastBytes(p, 8<<20)
	if err != nil {
		return "", err
	}
	var hit []string
	for _, l := range strings.Split(string(raw), "\n") {
		if rx.MatchString(l) {
			hit = append(hit, strings.TrimRight(l, "\r"))
		}
	}
	return lastLines(hit, n), nil
}

func (localReader) modTime(p string) (time.Time, bool) {
	st, err := os.Stat(p)
	if err != nil {
		return time.Time{}, false
	}
	return st.ModTime(), true
}

func (localReader) subdirs(dir string) []string {
	ents, _ := os.ReadDir(dir)
	var out []string
	for _, e := range ents {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

func (localReader) get(url string) ([]byte, error) {
	res, err := (&http.Client{Timeout: 5 * time.Second}).Get(url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, os.ErrNotExist
	}
	return io.ReadAll(io.LimitReader(res.Body, 4<<20))
}

func (r localReader) liveStart() (time.Time, bool) {
	if r.live != nil {
		return r.live()
	}
	return liveStarted()
}

func (localReader) answers(hostport string) bool {
	c, err := net.DialTimeout("tcp", hostport, time.Second)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func (localReader) hostname() string { n, _ := hostName(); return n }

// reportPlacesHere: where things are on this machine
func (h *Host) reportPlacesHere() reportPlaces {
	p := reportPlaces{Kind: here.Kind, PungData: h.dataDir, PungPort: pungPort, PungLog: os.Getenv("PUNG_LOG")}
	home, _ := os.UserHomeDir()
	switch {
	case p.PungLog != "":
	case onMac:
		p.PungLog = filepath.Join(home, "Library", "Logs", "Pung", "pung.log")
	case onWindows:
		p.PungLog = filepath.Join(os.Getenv("LOCALAPPDATA"), "Pung", "Logs", "pung.log")
	case onDesktop:
		p.PungLog = filepath.Join(home, ".local", "state", "Pung", "pung.log") // (agent_desktop.go, where XDG_STATE_HOME is not set)
	case onMove, inApp():
		p.PungLog = filepath.Join(h.dataDir, "pung.log")
		// as a service of Schwung's (Schwung 1.10 on: move/tool/service.sh) the log is Schwung Manager's
		if id := os.Getenv("SCHWUNG_MODULE_ID"); id != "" {
			p.PungLog = filepath.Join(moveServicesLogs, id+".log")
		}
	default:
		p.PungLog = "/data/push-hack/logs/pung.log"
	}
	h.contract.mu.Lock()
	p.ClassFile = h.contract.file
	h.contract.mu.Unlock()
	if p.ClassFile == "" && h.vst3Dir != "" {
		// Pung writes its classes once its modules are probed, minutes after a start: until then
		// the file Live reads is the one in the plugin folder (a report saved right after an
		// install named a present plugin and class file as missing, 2026-12-07)
		p.ClassFile = livedevice.ClassesPath(h.vst3Dir, "Pung")
	}
	if p.ClassFile != "" {
		p.Bundle = filepath.Dir(filepath.Dir(filepath.Dir(p.ClassFile))) // (<Pung.vst3>/Contents/Resources/classes.json)
	}
	switch {
	case onMac:
		p.LiveConf = filepath.Join(home, "Library", "Preferences", "Ableton")
	case onWindows:
		if roaming, err := os.UserConfigDir(); err == nil {
			p.LiveConf, p.LiveSub = filepath.Join(roaming, "Ableton"), "Preferences"
		}
	case onMove, onDesktop, inApp(): // (no Live, no push-manager)
	default:
		p.LiveConf, p.PushManager, p.RemoteScript = liveConfigDir, "127.0.0.1:7701", liveAddr
	}
	return p
}

// reportFactsHere: what Pung knows of itself, before the machine is read
func (h *Host) reportFactsHere() reportFacts {
	f := reportFacts{By: "Pung " + buildVersion, At: time.Now(), PungVersion: buildVersion, PungRunning: "yes", PungUp: time.Since(pungStarted)}
	if devStats != nil {
		f.Devices, f.DevicesKnown = []reportDevice{}, true
		for _, d := range devStats() {
			name, _ := d["name"].(string)
			late := 0
			switch v := d["late"].(type) {
			case uint32:
				late = int(v)
			case int:
				late = v
			case float64:
				late = int(v)
			}
			f.Devices = append(f.Devices, reportDevice{Name: name, Late: late})
		}
	}
	if h.mods != nil {
		f.Instruments, f.InstrumentsKnown = []string{}, true
		for id, m := range h.mods.installed() {
			f.Instruments = append(f.Instruments, id+" "+m.Version)
		}
		sort.Strings(f.Instruments)
		f.ParamsKnown = true // (each instrument against its parameter table: paramtable.go)
		for _, r := range h.paramReports() {
			if r.Table && r.Answered && !r.Same {
				d := r.Differences
				more := ""
				if len(d) > 3 {
					d, more = d[:3], fmt.Sprintf("; %d more", len(r.Differences)-3)
				}
				f.ParamsDiffer = append(f.ParamsDiffer, r.Module+": "+strings.Join(d, "; ")+more)
			}
		}
	}
	return f
}

func (h *Host) report(r reportReader, p reportPlaces) string {
	f := h.reportFactsHere()
	gatherReport(r, p, &f)
	return f.text()
}

func (h *Host) reportRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/report", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="pung-report-`+time.Now().Format("2006-01-02")+`.txt"`)
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, h.report(localReader{}, h.reportPlacesHere())) //nolint:errcheck
	})
}

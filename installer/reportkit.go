package main

// reportkit.go: the report a player sends when asking for help: how Pung,
// Live and the Push stand, and Pung's latest log lines, with nothing private
// in it. Pung's own page saves it (report.go, GET /api/report) and so does the
// Pung Installer (installer/report.go, read over SSH): a player after a fresh
// install had devices in Live saying "has no parameters" and could send us
// nothing that said why (Tom, on Discord, 2026-12-06).
//
// THIS FILE IS THE SAME in src/ and in installer/ (two Go modules: the
// installer has no cgo and none of Pung's code), so both places gather the
// same facts, write them the same way and leave out the same things.
// TestTheReportKitIsTheInstallers fails while the two copies differ: edit one,
// copy it over the other.

import (
	"encoding/json"
	"fmt"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// reportReader: how the report reads the machine it is about. Pung reads its
// own; the installer reads a Push over SSH.
type reportReader interface {
	read(path string) ([]byte, error)                 // a whole file
	tail(path string, lines int) (string, error)      // a file's last lines
	match(path, re string, lines int) (string, error) // a file's last lines matching re (extended, any case)
	modTime(path string) (time.Time, bool)            // false: not there
	subdirs(dir string) []string
	get(url string) ([]byte, error) // HTTP, on the machine itself
	liveStart() (time.Time, bool)   // when the running Live started; false: none runs
	answers(hostport string) bool   // something listens there
	hostname() string
}

// reportPlaces: where things are on the machine the report is about
type reportPlaces struct {
	Kind         string // "push" | "mac" | "pc" | "move"
	PungLog      string
	PungData     string // Pung's data folder: the names its log may hold are read there, to be left out
	PungHack     string // Pung's hack.json ("": Pung reports on itself)
	PungPort     int
	Bundle       string // Pung.vst3
	ClassFile    string // the class file in it, which Live builds Pung's devices from
	LiveConf     string // the folder of Live's "Live <version>" folders
	LiveSub      string // inside one, where Log.txt and Preferences.cfg are ("" or "Preferences")
	PushManager  string // push-manager's address ("": not a Push)
	RemoteScript string // the PushHack Remote Script's address ("": not a Push)
}

type reportDevice struct {
	Name string
	Late int
}

// reportFacts: what the report says. A caller fills what it knows of itself
// first (Pung: its version, its devices); gatherReport leaves that standing.
type reportFacts struct {
	By   string // who made the report: "Pung 0.10.3", "the Pung Installer 0.6.2"
	At   time.Time
	Kind string

	PungVersion      string // "": not installed
	PungRunning      string // "yes" | "no"
	PungUp           time.Duration
	DevicesKnown     bool
	Devices          []reportDevice
	InstrumentsKnown bool
	Instruments      []string // "braids 1.2.0"
	// ParamsKnown: Pung compared its instruments with their parameter tables (paramtable.go); ParamsDiffer: those
	// whose module answers otherwise, each with what differs first
	ParamsKnown  bool
	ParamsDiffer []string

	LiveVersions  []string // its folders, oldest first ("13.0b29")
	LiveRunning   bool
	LiveStarted   time.Time
	Plugin        bool
	Classes       int // -1: no class file
	ClassesErr    string
	ClassesAt     time.Time
	Empty         []string // classes with no parameters ("has no parameters" in Live)
	VST3Scan      string   // "on" | "off" | "": not read (Live's preferences)
	Surface       string   // "yes" | "no" | "": PushHack named in Live's preferences
	ScriptAnswers string   // "yes" | "no" | "": the PushHack Remote Script answers

	PushHackVersion string // "": not read

	LiveLogFile string
	LiveLog     []string
	Log         []string
	LogErr      string
}

// reportJoin: a path on the machine the report is about (a PC's own paths
// keep their backslashes; everything else is a Push's or a Mac's)
func reportJoin(base string, parts ...string) string {
	sep := "/"
	if strings.Contains(base, `\`) {
		sep = `\`
	}
	out := strings.TrimRight(base, `/\`)
	for _, p := range parts {
		if p != "" {
			out += sep + p
		}
	}
	return out
}

var reportLiveDir = regexp.MustCompile(`^Live (\d+)\.(\d+)(?:\.(\d+))?(?:b(\d+))?$`)

// liveVersionsIn: Live's version folders, oldest first (a release above its betas)
func liveVersionsIn(names []string) []string {
	type v struct {
		name string
		n    [4]int
	}
	var vs []v
	for _, name := range names {
		m := reportLiveDir.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		var n [4]int
		for i := 0; i < 4; i++ {
			n[i], _ = strconv.Atoi(m[i+1])
		}
		if m[4] == "" {
			n[3] = 1 << 30
		}
		vs = append(vs, v{name, n})
	}
	sort.Slice(vs, func(i, j int) bool {
		for k := range vs[i].n {
			if vs[i].n[k] != vs[j].n[k] {
				return vs[i].n[k] < vs[j].n[k]
			}
		}
		return false
	})
	out := make([]string, len(vs))
	for i, x := range vs {
		out[i] = strings.TrimPrefix(x.name, "Live ")
	}
	return out
}

// classesIn: how many classes a class file has, and which have no parameter
// at all (placeholders are not parameters)
func classesIn(raw []byte) (n int, empty []string, err error) {
	var doc struct {
		Classes []struct {
			Name   string `json:"name"`
			Params []struct {
				Type string `json:"type"`
			} `json:"params"`
		} `json:"classes"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return 0, nil, err
	}
	for _, c := range doc.Classes {
		real := 0
		for _, p := range c.Params {
			if p.Type != "pad" {
				real++
			}
		}
		if real == 0 {
			empty = append(empty, c.Name)
		}
	}
	return len(doc.Classes), empty, nil
}

// vst3ScanIn: Live's VST3 switch in its Preferences.cfg (push-manager's way of
// finding it, as bootreq.go's vst3Flag)
func vst3ScanIn(d []byte) string {
	marker := "\x0fVst3Preferences\x04\x00\x00\x00"
	i := strings.LastIndex(string(d), marker)
	if i < 0 || i+len(marker) >= len(d) || d[i+len(marker)] > 1 {
		return ""
	}
	if d[i+len(marker)] == 1 {
		return "on"
	}
	return "off"
}

// surfaceIn: whether Live's preferences name the PushHack control surface
// (Live keeps names in one byte or two a character: both are looked for)
func surfaceIn(d []byte) string {
	s := string(d)
	if strings.Contains(s, "PushHack") || strings.Contains(s, "P\x00u\x00s\x00h\x00H\x00a\x00c\x00k\x00") {
		return "yes"
	}
	return "no"
}

// devicesIn: the devices of GET /api/devices
func devicesIn(raw []byte) ([]reportDevice, bool) {
	var doc struct {
		Devices []struct {
			Name string  `json:"name"`
			Late float64 `json:"late"`
		} `json:"devices"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return nil, false
	}
	out := []reportDevice{}
	for _, d := range doc.Devices {
		out = append(out, reportDevice{Name: d.Name, Late: int(d.Late)})
	}
	return out, true
}

// instrumentsIn: what GET /api/catalog says is installed
func instrumentsIn(raw []byte) ([]string, bool) {
	var doc struct {
		Modules []struct {
			ID        string `json:"id"`
			Installed string `json:"installed"`
		} `json:"modules"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return nil, false
	}
	out := []string{}
	for _, m := range doc.Modules {
		if m.Installed != "" {
			out = append(out, m.ID+" "+m.Installed)
		}
	}
	sort.Strings(out)
	return out, true
}

// gatherReport: everything the report says that its caller did not know of itself
func gatherReport(r reportReader, p reportPlaces, f *reportFacts) {
	if f.At.IsZero() {
		f.At = time.Now()
	}
	f.Kind = p.Kind
	private := reportPrivate(r, p)

	// Pung
	if p.PungHack != "" {
		var hj struct {
			Version string `json:"version"`
			Port    int    `json:"port"`
		}
		if raw, err := r.read(p.PungHack); err == nil && json.Unmarshal(raw, &hj) == nil {
			f.PungVersion = hj.Version
			if hj.Port > 0 {
				p.PungPort = hj.Port
			}
		}
	}
	base := fmt.Sprintf("http://127.0.0.1:%d", p.PungPort)
	if f.PungRunning == "" {
		f.PungRunning = "no"
		if raw, err := r.get(base + "/api/status"); err == nil {
			f.PungRunning = "yes"
			var st struct {
				Version string `json:"version"`
			}
			if json.Unmarshal(raw, &st) == nil && st.Version != "" {
				f.PungVersion = st.Version
			}
		}
	}
	if f.PungRunning == "yes" {
		if !f.DevicesKnown {
			if raw, err := r.get(base + "/api/devices"); err == nil {
				f.Devices, f.DevicesKnown = devicesIn(raw)
			}
		}
		if !f.InstrumentsKnown {
			if raw, err := r.get(base + "/api/catalog"); err == nil {
				f.Instruments, f.InstrumentsKnown = instrumentsIn(raw)
			}
		}
	}
	if p.PungLog != "" {
		if s, err := r.tail(p.PungLog, 300); err != nil {
			f.LogErr = "not read"
		} else {
			f.Log = reportLines(redactLog(s, private))
		}
	}

	// Live, and Pung in it
	f.LiveStarted, f.LiveRunning = r.liveStart()
	if p.Kind == "move" {
		return // (a Move plays nothing: no Live, no plugin)
	}
	_, f.Plugin = r.modTime(p.Bundle)
	f.Classes = -1
	if at, ok := r.modTime(p.ClassFile); ok {
		f.ClassesAt = at
		raw, err := r.read(p.ClassFile)
		if err == nil {
			f.Classes, f.Empty, err = classesIn(raw)
		}
		if err != nil {
			f.Classes, f.ClassesErr = 0, "it could not be read: "+reportFirstLine(err.Error())
		}
	}
	if p.LiveConf != "" {
		f.LiveVersions = liveVersionsIn(r.subdirs(p.LiveConf))
	}
	if n := len(f.LiveVersions); n > 0 {
		dir := reportJoin(p.LiveConf, "Live "+f.LiveVersions[n-1], p.LiveSub)
		if raw, err := r.read(reportJoin(dir, "Preferences.cfg")); err == nil {
			f.VST3Scan = vst3ScanIn(raw)
			if p.RemoteScript != "" {
				f.Surface = surfaceIn(raw)
			}
		}
		f.LiveLogFile = "Live " + f.LiveVersions[n-1] + "/Log.txt"
		if s, err := r.match(reportJoin(dir, "Log.txt"), "pung|livedevice|vst3", 80); err == nil {
			f.LiveLog = reportLines(redactLog(s, private))
		}
	}

	// Push Hack (a Push)
	if p.RemoteScript != "" {
		f.ScriptAnswers = map[bool]string{true: "yes", false: "no"}[r.answers(p.RemoteScript)]
	}
	if p.PushManager != "" {
		if raw, err := r.get("http://" + p.PushManager + "/api/update/status"); err == nil {
			var st struct {
				Installed string `json:"installed"`
			}
			if json.Unmarshal(raw, &st) == nil {
				f.PushHackVersion = st.Installed
			}
		}
	}
}

func reportFirstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	if len(s) > 120 {
		s = s[:120] + "…"
	}
	return s
}

func reportLines(s string) []string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// standsOut: what a helper looks at first, worked out from the facts
func (f *reportFacts) standsOut() []string {
	var out []string
	if f.PungVersion == "" && f.PungRunning != "yes" {
		out = append(out, "Pung is not installed.")
	} else if f.PungRunning != "yes" {
		out = append(out, "Pung is not running.")
	}
	if f.Kind == "move" {
		return out
	}
	if !f.Plugin {
		out = append(out, "Pung's plugin (Pung.vst3) is not where Live looks for it.")
	}
	switch {
	case f.Classes < 0:
		out = append(out, "Pung's class file, which Live builds Pung's devices from, is missing.")
	case f.ClassesErr != "":
		out = append(out, "Pung's class file "+f.ClassesErr+".")
	case f.Classes == 0:
		out = append(out, "Pung's class file names no devices.")
	case len(f.Empty) > 0:
		out = append(out, fmt.Sprintf("%d of %d devices have no parameters in the class file: Live shows them with none.", len(f.Empty), f.Classes))
	}
	if f.LiveRunning && !f.ClassesAt.IsZero() && f.LiveStarted.Before(f.ClassesAt) {
		out = append(out, "Live started before Pung last wrote its devices: Live has the devices of the time before, until it is restarted.")
	}
	if f.VST3Scan == "off" {
		out = append(out, "Live's preferences have VST3 plugins switched off: Live does not load Pung's plugin.")
	}
	if f.Surface == "no" {
		out = append(out, "Live's preferences do not name the PushHack control surface.")
	}
	if f.ScriptAnswers == "no" && f.LiveRunning {
		out = append(out, "The PushHack Remote Script does not answer while Live runs.")
	}
	// no device in Live stands out only beside a reason for it: an empty Set has
	// none too, and said alone it sent a helper the wrong way (seen on the
	// owner's Push, 2026-12-06, with an empty Set after a restart)
	if f.LiveRunning && f.DevicesKnown && len(f.Devices) == 0 && f.PungRunning == "yes" &&
		(f.VST3Scan == "off" || len(f.Empty) > 0 || f.Classes <= 0) {
		out = append(out, "Live runs and holds no Pung device that Pung knows of.")
	}
	return out
}

func reportDuration(d time.Duration) string {
	d = d.Round(time.Minute)
	if d < time.Hour {
		return fmt.Sprintf("%d min", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh %02dmin", int(d.Hours()), int(d.Minutes())%60)
}

func reportTime(t time.Time) string { return t.Format("2006-01-02 15:04:05 (-07:00)") }

var reportKinds = map[string]string{"push": "a Push 3", "mac": "a Mac", "pc": "a PC", "move": "a Move"}

// text: the report as a player sends it
func (f *reportFacts) text() string {
	var b strings.Builder
	line := func(k, v string) { fmt.Fprintf(&b, "  %-26s %s\n", k+":", v) }
	fmt.Fprintf(&b, "Pung report, %s\n", reportTime(f.At))
	fmt.Fprintf(&b, "Made by %s, about %s.\n", f.By, reportKinds[f.Kind])
	b.WriteString("Nothing private is in it: no keys, no account, no names; addresses and ids are shortened.\n\n")

	b.WriteString("What stands out\n")
	if so := f.standsOut(); len(so) == 0 {
		b.WriteString("  nothing\n")
	} else {
		for _, s := range so {
			b.WriteString("  - " + s + "\n")
		}
	}

	b.WriteString("\nPung\n")
	line("version", map[bool]string{true: f.PungVersion, false: "not installed"}[f.PungVersion != ""])
	run := f.PungRunning
	if run == "yes" && f.PungUp > 0 {
		run += ", for " + reportDuration(f.PungUp)
	}
	line("running", run)
	if f.DevicesKnown {
		var names []string
		for _, d := range f.Devices {
			n := d.Name
			if d.Late > 0 {
				n += fmt.Sprintf(" (%d late blocks)", d.Late)
			}
			names = append(names, n)
		}
		v := strconv.Itoa(len(f.Devices))
		if len(names) > 0 {
			v += ": " + strings.Join(names, ", ")
		}
		line("devices in Live", v)
	} else {
		line("devices in Live", "not known (Pung does not answer)")
	}
	if f.InstrumentsKnown {
		line("instruments installed", strconv.Itoa(len(f.Instruments)))
		for _, i := range f.Instruments {
			b.WriteString("      " + i + "\n")
		}
	} else {
		line("instruments installed", "not known (Pung does not answer)")
	}
	if f.ParamsKnown {
		if len(f.ParamsDiffer) == 0 {
			line("parameter tables", "every instrument answers as its table says")
		} else {
			line("parameter tables", strconv.Itoa(len(f.ParamsDiffer))+" answer otherwise")
			for _, d := range f.ParamsDiffer {
				b.WriteString("      " + d + "\n")
			}
		}
	}

	if f.Kind != "move" {
		b.WriteString("\nLive\n")
		if len(f.LiveVersions) > 0 {
			line("version", f.LiveVersions[len(f.LiveVersions)-1]+"   (folders: "+strings.Join(f.LiveVersions, ", ")+")")
		} else {
			line("version", "no Live folder found")
		}
		if f.LiveRunning {
			line("running", "yes, since "+reportTime(f.LiveStarted))
		} else {
			line("running", "no")
		}
		line("Pung's plugin", map[bool]string{true: "there", false: "missing"}[f.Plugin])
		switch {
		case f.Classes < 0:
			line("class file", "missing")
		case f.ClassesErr != "":
			line("class file", f.ClassesErr)
		default:
			line("class file", fmt.Sprintf("%d devices, %d with no parameters, written %s", f.Classes, len(f.Empty), reportTime(f.ClassesAt)))
			if len(f.Empty) > 0 {
				shown := f.Empty
				if len(shown) > 20 {
					shown = shown[:20]
				}
				line("  with no parameters", strings.Join(shown, ", ")+map[bool]string{true: ", …", false: ""}[len(f.Empty) > 20])
			}
		}
		if f.LiveRunning && !f.ClassesAt.IsZero() {
			line("Live started", map[bool]string{true: "BEFORE the class file was written", false: "after the class file was written"}[f.LiveStarted.Before(f.ClassesAt)])
		}
		if f.VST3Scan != "" {
			line("VST3 plugins", f.VST3Scan+" (Live's preferences)")
		}
	}

	if f.Kind == "push" {
		b.WriteString("\nPush Hack\n")
		line("version", map[bool]string{true: f.PushHackVersion, false: "not read (push-manager does not answer)"}[f.PushHackVersion != ""])
		if f.Surface != "" {
			line("PushHack control surface", map[bool]string{true: "named in Live's preferences", false: "not named in Live's preferences"}[f.Surface == "yes"])
		}
		if f.ScriptAnswers != "" {
			line("Remote Script answers", f.ScriptAnswers)
		}
	}

	if f.LiveLogFile != "" {
		fmt.Fprintf(&b, "\nPung in Live's log (%s, the last %d lines that name Pung, livedevice or VST3)\n", f.LiveLogFile, len(f.LiveLog))
		for _, l := range f.LiveLog {
			b.WriteString("  " + l + "\n")
		}
	}
	if f.LogErr != "" {
		b.WriteString("\nPung's log: " + f.LogErr + "\n")
	} else if f.Log != nil {
		fmt.Fprintf(&b, "\nPung's log (the last %d lines)\n", len(f.Log))
		for _, l := range f.Log {
			b.WriteString("  " + l + "\n")
		}
	}
	return b.String()
}

// ---- leaving out what is private ------------------------------------------------------

// genericNames: what a deployment or a machine may be called that says
// nothing of anybody (and that the log says for other reasons: left alone)
var genericNames = map[string]bool{"push": true, "push 3": true, "ableton push": true, "mac": true, "pc": true, "move": true,
	"pung": true, "live": true, "localhost": true, "studio": true, "home": true}

var reportHexAccount = regexp.MustCompile(`\b[0-9a-f]{32}\b`)

// reportPrivate: the names and ids that Pung's data holds and its log may
// say: its player's deployments, its own name on the network, the accounts,
// the machine's name. Each with what stands in its place.
func reportPrivate(r reportReader, p reportPlaces) map[string]string {
	out := map[string]string{}
	add := func(s, as string) {
		s = strings.TrimSpace(s)
		if len([]rune(s)) >= 3 && !genericNames[strings.ToLower(s)] {
			out[s] = as
		}
	}
	add(r.hostname(), "this machine")
	if h, _, ok := strings.Cut(r.hostname(), "."); ok {
		add(h, "this machine")
	}
	if p.PungData == "" {
		return out
	}
	peer := reportJoin(p.PungData, "peer")
	if raw, err := r.read(reportJoin(peer, "roster.json")); err == nil {
		var list []struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(raw, &list) == nil {
			for _, e := range list {
				add(e.Name, "a deployment")
			}
		}
	}
	for _, f := range []string{"network.json", "claims.json"} {
		raw, err := r.read(reportJoin(peer, f))
		if err != nil {
			continue
		}
		var nw struct {
			Nick string `json:"nick"`
		}
		if json.Unmarshal(raw, &nw) == nil {
			add(nw.Nick, "a player")
		}
		for _, a := range reportHexAccount.FindAllString(string(raw), -1) {
			out[a], out[a[:8]] = "an account", "an account"
		}
	}
	return out
}

var (
	reEmail    = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
	reSecretKV = regexp.MustCompile(`(?i)\b(token|key|secret|password|passwd|grant|sig|signature|cookie|session|auth)=[^\s&,;"')]+`)
	reSecretJS = regexp.MustCompile(`(?i)"(token|key|secret|password|grant|sig|signature|cookie|session|auth|email|account)"\s*:\s*"[^"]*"`)
	reBearer   = regexp.MustCompile(`(?i)\bbearer\s+\S+`)
	reMAC      = regexp.MustCompile(`\b(?:[0-9A-Fa-f]{2}[:-]){5}[0-9A-Fa-f]{2}\b`)
	reIPv6     = regexp.MustCompile(`[0-9A-Fa-f]{0,4}(?::[0-9A-Fa-f]{0,4}){2,7}(?:\.\d{1,3}\.\d{1,3}\.\d{1,3})?(?:%[\w.-]+)?`)
	reIPv4     = regexp.MustCompile(`(^|[^\w.])(\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3})\b`)
	reLongHex  = regexp.MustCompile(`\b[0-9A-Fa-f]{16,}\b`)
	reToken    = regexp.MustCompile(`\b[A-Za-z0-9_-]{24,}\b`)
	reHomes    = regexp.MustCompile(`(/Users/|/home/|[A-Za-z]:\\Users\\|[A-Za-z]:/Users/)([^/\\\s"']+)`)
	reLocal    = regexp.MustCompile(`\b[A-Za-z0-9][A-Za-z0-9-]*\.local\b`)
	reQuoted   = regexp.MustCompile(`"[^"]*"|'[^']*'`)
	reAccount8 = regexp.MustCompile(`\b[0-9a-f]{8}\b`)
	// the network's lines that name another player's member (netloop.go: who())
	reNetWho  = regexp.MustCompile(`(network: the pack )(.+?)( offered:)`)
	reNetFrom = regexp.MustCompile(`(network: a newer pack \(.*?\) came from )(.+)$`)
	// the peers' lines that name a deployment (peernet.go, peersync.go)
	rePeerAt   = regexp.MustCompile(`(peers: )(.+?)( is at .* now)$`)
	rePeerFrom = regexp.MustCompile(`( from )(.+?)( \(\d+ bytes\))`)
)

func hasDigitAndLetter(s string) bool {
	return strings.ContainsAny(s, "0123456789") && strings.IndexFunc(s, func(r rune) bool { return r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' }) >= 0
}

// ipKind: what stands in a written address's place
func ipKind(ip net.IP) string {
	switch {
	case ip.IsLoopback(), ip.IsUnspecified():
		return ip.String()
	case ip.IsLinkLocalUnicast():
		return "a link-local address"
	case ip.To4() != nil && ip.To4()[0] == 100 && ip.To4()[1]&0xc0 == 64:
		return "a carrier's address" // (100.64/10: a provider's, or a VPN's)
	case ip.IsPrivate():
		if v4 := ip.To4(); v4 != nil {
			return fmt.Sprintf("%d.%d.%d.x", v4[0], v4[1], v4[2])
		}
		return "a home IPv6 address"
	case ip.To4() != nil:
		return "a public address"
	}
	return "a public IPv6 address"
}

// redactLog: log lines with nothing private left in them. private: names and
// ids read from the machine (reportPrivate), each with what stands in its
// place; everything else is recognised by its shape.
func redactLog(text string, private map[string]string) string {
	// the longest names first, so a name inside another is not half replaced
	names := make([]string, 0, len(private))
	for n := range private {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = redactLine(l, names, private)
	}
	return strings.Join(lines, "\n")
}

func redactLine(l string, names []string, private map[string]string) string {
	// (a .local name first: the machine's own name inside one would leave "this machine.local")
	l = reLocal.ReplaceAllStringFunc(l, func(s string) string {
		if strings.EqualFold(s, "push.local") {
			return s
		}
		return "a .local name"
	})
	for _, n := range names {
		l = replaceWord(l, n, private[n])
	}
	l = reEmail.ReplaceAllString(l, "an e-mail address")
	l = reSecretKV.ReplaceAllString(l, "$1=…")
	l = reSecretJS.ReplaceAllString(l, `"$1":"…"`)
	l = reBearer.ReplaceAllString(l, "Bearer …")
	l = reHomes.ReplaceAllString(l, "${1}…")
	l = reMAC.ReplaceAllString(l, "a hardware address")
	l = replaceAddrs(l, reIPv6, func(s string) string {
		host := s
		if i := strings.IndexByte(host, '%'); i >= 0 {
			host = host[:i]
		}
		ip := net.ParseIP(host)
		if ip == nil || !strings.Contains(host, ":") {
			return s
		}
		return ipKind(ip)
	})
	l = reIPv4.ReplaceAllStringFunc(l, func(s string) string {
		m := reIPv4.FindStringSubmatch(s)
		ip := net.ParseIP(m[2])
		if ip == nil || ip.To4()[0] == 0 {
			return s // (not an address, or 0.x: a version number such as a fork's 0.0.4.1)
		}
		return m[1] + ipKind(ip)
	})
	l = reLongHex.ReplaceAllStringFunc(l, func(s string) string { return s[:6] + "…" })
	l = reToken.ReplaceAllStringFunc(l, func(s string) string {
		if !hasDigitAndLetter(s) {
			return s
		}
		return s[:6] + "…"
	})
	// what the peers and the network say of whom: names the data did not hold
	// (another player's member, a deployment no longer in the list)
	if strings.Contains(l, "peers: ") || strings.Contains(l, "network: ") || strings.Contains(l, "claim: ") || strings.Contains(l, "pair: ") {
		l = replaceQuoted(l)
		l = reNetWho.ReplaceAllString(l, "${1}a member${3}")
		l = reNetFrom.ReplaceAllString(l, "${1}a member")
		l = rePeerAt.ReplaceAllStringFunc(l, func(s string) string {
			m := rePeerAt.FindStringSubmatch(s)
			if strings.Contains(m[2], ":") { // ("peers: at home: …" is no name)
				return s
			}
			return m[1] + "a deployment" + m[3]
		})
		l = rePeerFrom.ReplaceAllString(l, "${1}a deployment${3}")
	}
	if strings.Contains(strings.ToLower(l), "account") {
		l = reAccount8.ReplaceAllStringFunc(l, func(s string) string {
			if strings.Trim(s, "0123456789") == "" {
				return s // (a number)
			}
			return "…"
		})
	}
	return l
}

// replaceQuoted: a name a line quotes ("called %q"), replaced. Not a JSON
// key or value (its keys are the patterns' business), not a call's address in
// an error, not what stands in a name's place already.
func replaceQuoted(l string) string {
	var b strings.Builder
	last := 0
	for _, m := range reQuoted.FindAllStringIndex(l, -1) {
		s := l[m[0]:m[1]]
		inJSON := m[0] > 0 && strings.ContainsAny(l[m[0]-1:m[0]], ":{[,") || m[1] < len(l) && l[m[1]] == ':'
		if inJSON || strings.ContainsAny(s, "/\\") || strings.HasPrefix(s[1:], "a ") || strings.HasPrefix(s[1:], "an ") || strings.HasPrefix(s[1:], "this ") {
			continue
		}
		b.WriteString(l[last:m[0]] + s[:1] + "a name" + s[:1])
		last = m[1]
	}
	b.WriteString(l[last:])
	return b.String()
}

// replaceAddrs: what re finds replaced, where it stands on its own (Live's
// log says Steinberg::Vst::IComponent, which is no address)
func replaceAddrs(l string, re *regexp.Regexp, as func(string) string) string {
	var b strings.Builder
	last := 0
	for _, m := range re.FindAllStringIndex(l, -1) {
		if m[0] > 0 && isWordByte(l[m[0]-1]) || m[1] < len(l) && isWordByte(l[m[1]]) {
			continue
		}
		b.WriteString(l[last:m[0]])
		b.WriteString(as(l[m[0]:m[1]]))
		last = m[1]
	}
	b.WriteString(l[last:])
	return b.String()
}

func isWordByte(r byte) bool {
	return r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_'
}

// replaceWord: name replaced where it stands as a word of its own
func replaceWord(l, name, as string) string {
	if !strings.Contains(l, name) {
		return l
	}
	word := isWordByte
	var b strings.Builder
	for {
		i := strings.Index(l, name)
		if i < 0 {
			b.WriteString(l)
			return b.String()
		}
		end := i + len(name)
		if (i > 0 && word(l[i-1]) && word(name[0])) || (end < len(l) && word(l[end]) && word(name[len(name)-1])) {
			b.WriteString(l[:end])
		} else {
			b.WriteString(l[:i] + as)
		}
		l = l[end:]
	}
}

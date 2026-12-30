// Pung for Push 3: runs Schwung modules (Ableton Move's module ecosystem)
// on Push 3 Standalone. One slot = one Pung signal chain = one Live track.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/alsaseq"
	"github.com/federico-pepe/ableton-push-hack/core/audiobus"
	"github.com/federico-pepe/ableton-push-hack/core/hackcfg"
	"github.com/federico-pepe/ableton-push-hack/core/livedevice"
)

var buildVersion = "dev"

func main() {
	unniceThreads() // the service starts Pung at nice 19 (lockboost_linux.go)
	setProcs()      // before any device thread starts (procs.go)
	setGC()
	// how many of one emulator this deployment runs together: read by the emulators' own modules, here and in
	// every process Pung starts (deployment.go, native/<id>/dsp/emu_permit.h)
	os.Setenv(emulatorsEachEnv, strconv.Itoa(here.emulatorsEach()))
	exe, _ := os.Executable()
	base := filepath.Dir(exe)
	modules := flag.String("modules", filepath.Join(base, "modules"), "the module tree")
	data := flag.String("data", defaultDataDir(), "slot state")
	nslots := flag.Int("slots", 0, "version 1 tracks to open at start (0: Pung devices in Live only)")
	vst3 := flag.String("vst3-dir", defaultVST3Dir(), "where Live looks for VST3 plugins: Pung.vst3 goes here")
	presets := flag.String("presets", defaultPresets(), "Live's User Library presets: the browser entries go here (empty: none)")
	auDir := flag.String("au-dir", "", "where a Mac's hosts look for Audio Units: a component per instrument goes here (empty: the player's own folder, when the plugin is in the player's own too)")
	showVersion := flag.Bool("version", false, "print the version and exit")
	config := flag.String("config", "", "hack.json (push-catalog's service passes it)")
	writeClassesTo := flag.String("write-classes", "", "write the device classes to this file and exit (tests, packaging)")
	probeModule := flag.String("probe-module", "", "probe this one module and exit (the start's crash screen, screen.go)")
	probeOut := flag.String("probe-out", "", "with -probe-module: write its metadata here")
	scoutJobPath := flag.String("scout-job", "", "walk one module's sound list and exit (scout.go)")
	survey := flag.Bool("sounds-survey", false, "print how every module's sound list is named, and exit (scout.go)")
	scoutOut := flag.String("scout-out", "", "with -scout-job: write the names here")
	renderJob := flag.String("render-job", "", "play one preset through its instrument for a clip and exit (clips.go)")
	renderOut := flag.String("render-out", "", "with -render-job: write the clip here")
	socket := flag.String("socket", "", "the device control socket (default: devices.sock in the data folder)")
	agent := flag.String("agent", "", "install | remove | status | restart of what keeps Pung running on a Mac or a PC (agent_darwin.go, agent_windows.go)")
	offline := flag.Bool("offline", false, "call nothing and nobody: no peers, no network, no newest release (the Pung Rack's extension on an iPad, whose app synchronizes for it: docs/PUNG-IOS.md)")
	logFile := flag.String("log", "", "write the log to this file, appending (a PC's Pung started at sign-in: agent_windows.go)")
	flag.Parse()
	// a child of Pung's own: one module probed, a sound list walked, a clip rendered (no port, no supervisor)
	child := *probeModule != "" || *scoutJobPath != "" || *survey || *renderJob != ""
	if *agent != "" {
		var keep []string // the agent's Pung is started with the flags given here, but this one
		flag.Visit(func(f *flag.Flag) {
			if f.Name != "agent" {
				keep = append(keep, "-"+f.Name, f.Value.String())
			}
		})
		if err := agentMain(*agent, exe, keep); err != nil {
			fmt.Fprintln(os.Stderr, "pung:", err)
			os.Exit(1)
		}
		return
	}
	if *showVersion {
		fmt.Println(buildVersion)
		return
	}
	if *socket == "" {
		*socket = filepath.Join(*data, "devices.sock")
	}
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	if *logFile != "" {
		os.Setenv("PUNG_LOG", *logFile)
	}
	if *logFile != "" {
		logTo(*logFile)
	}
	// the service's Pung: this process only looks after the one that does the work (supervisor.go)
	if !child && *writeClassesTo == "" && supervise(exe, *data) {
		return
	}
	// the log kept small (agentlog.go: every deployment, at the start and every hour) by the Pung that does the work
	// alone: the watcher and it both did, at the same moment, and garbled it (the review of 2026-12-09)
	if !child && *writeClassesTo == "" {
		keepLogSmall()
		keepLogSmallWhileRunning()
	}
	if inApp() {
		// an iPad: what a release ships beside the binary (screens/, overrides/) is in the app's bundle, beside the
		// instruments, for the app and for the Pung Rack's extension alike, which runs from a bundle of its own
		app := filepath.Dir(*modules)
		shippedDir = func() string { return app }
	}
	startedAgain := os.Getenv(supervisedEnv) == "again"
	if startedAgain {
		os.Setenv(supervisedEnv, "1") // (a restart of its own, by exec, is not one after a death)
		log.Printf("Pung starts again after it ended unexpectedly")
	}

	cfgPath := *config
	if cfgPath == "" {
		cfgPath = filepath.Join(base, "hack.json")
	}
	cfg, err := hackcfg.Load(cfgPath, 7720)
	if cfg.Port == 0 {
		cfg.Port = 7720 // (no hack.json at all, as on a Move: Pung's own port, not a random one and its peers' beside it)
	}
	if err != nil {
		log.Printf("hack.json: %v (port %d)", err, cfg.Port)
	}
	pungPort = cfg.Port
	// the port first, before anything else of Pung's starts: a Pung that is
	// still stopping holds it, and the service's restart starts this one
	// the moment it has sent the old one kill -9 (2026-11-22: the new Pung
	// found the port taken, gave up, and Pung was down until started again)
	if !child && *writeClassesTo == "" {
		startsCalm(*data) // (a Mac: a Pung that cannot stay up does not start thirty times a minute; agent_darwin.go)
	}
	var ln net.Listener
	if !child && pageListens { // (an iPad's Pung has no port: its page is served in the process, inproc.go)
		ln = listenWaiting(listenAddr(cfg.Port), 15*time.Second)
	}
	if *nslots < 0 || *nslots > 16 {
		log.Fatalf("-slots must be 0..16")
	}
	if err := os.MkdirAll(*data, 0o755); err != nil {
		log.Fatalf("data dir: %v", err)
	}
	pushFolders(*data) // (a Mac: the Push's folders, answered in this process; place_darwin.go)
	// (an iPad: the instruments run from a mirror in the App Group, their own folders writable; moduletree.go)
	*modules = moduleTreeFor(*modules, *data)
	// the player's presets: on a computer in the data folder, which an update leaves (presetkeep.go); moved there
	// by the Pung that does the work, before a module is loaded and before Pung answers anybody
	presetsAt := presetsDir(soundsBase(base))
	if presetsInData { // (an iPad: the library in its data folder, the App Group's: place_ios.go)
		presetsAt = presetsDir(*data)
	}
	if presetsOutside {
		if !child && *writeClassesTo == "" {
			presetsAt = keepPresets(base, *data, linkPresets)
		} else {
			presetsAt = presetsWhere(base, *data)
		}
	}

	if !child {
		if pushLinks { // (not on Windows, not on a Move: place_windows.go, place_move.go)
			ensureMovePungLink(base)
			ensureMoveUserLibrary()
		}
		if !onMove {
			go tidyUserLibrary()
		}
		// what an earlier Pung's modules forked must not hold on (procs.go)
		leadProcessGroup()
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			killOrphans(real)
		}
	} else {
		ownChildren() // a probe's or a scout's: what its module starts ends with it (procs_*.go)
	}
	if err := engineInit(filepath.Join(*modules, "chain")); err != nil {
		log.Fatalf("chain host: %v", err)
	}
	// /data/UserData/schwung is this directory: the lock files modules take
	// there stay with the module that took them (bridge.c)
	if real, err := filepath.EvalSymlinks(base); err == nil {
		cLockDir(real + "/")
	}
	h := newHost(*modules, *data, audiobus.SocketPath(audiobus.DefaultDir))
	h.vst3Dir = *vst3
	if !child {
		h.countCrashWhileMaking() // (the Pung before ended while it made a device: crashmark.go)
	}
	if !child {
		// from the start: a module may hang while Pung starts (watchdog.go)
		go h.watchdog(nil, func(x hung) { h.restartAfterHang(x, exe, leaveSurface.Load()) })
	}
	forkingModulesDir = *modules // engine.go: a forking module's processes are loaded realtime
	// sounds: Schwung's presets folder (Pung's own, through the link above);
	// presets.json from Pung's overrides, the data folder's winning
	h.sounds = newSoundLib(h, presetsAt, filepath.Join(shippedDir(), "overrides"), filepath.Join(*data, "overrides"))
	setPieceDir(filepath.Join(presetsAt, pieceModule, pieceDirName)) // (a sound's tables stored once: soundpieces.go)
	h.files = newFileLib(*data)
	h.colls = newCollStore(h, filepath.Join(*data, "collections"))
	h.sounds.store.onRenamed, h.sounds.store.onDeleted = h.colls.renamed, h.colls.deleted // (a preset's collections follow it)
	h.sounds.store.onMoved = h.presetMoved                                                // (and the player's other Pungs: peerrename.go)
	if !child {
		h.originHeld("") // (what was here before the rule on what is shared, before anything more comes: origin.go)
	}
	if *probeModule != "" {
		probeModuleMain(h, *probeModule, *probeOut)
		return
	}
	if *scoutJobPath != "" {
		scoutMain(h, *scoutJobPath, *scoutOut)
		return
	}
	if *renderJob != "" {
		renderMain(*renderJob, *renderOut)
		return
	}
	if *survey {
		soundsSurvey(h)
		return
	}
	paramTrace.Store(os.Getenv("PUNG_PARAM_LOG") == "2" || exists(filepath.Join(*data, "param-trace"))) // (devices.go)
	// modules from the catalog: their links in place before anything reads
	// the module tree (modmgr.go)
	h.mods = newModMgr(h)
	// an Apply's hold of Live taken up before the page can ask (task.go): taken up after the server started, the first
	// answers said nothing held, and a page dropped its hold for ten seconds in the middle of the Apply (seen on the
	// owner's Push, 2026-12-09)
	loadLiveHold(*data, restartFlagFresh(h.mods.path(restartLiveFlag)))
	h.mods.linkModules()
	if *writeClassesTo != "" {
		classes := coreClasses(h.buildClasses())
		if _, err := livedevice.WriteClasses(*writeClassesTo, "", classes); err != nil {
			log.Fatal(err)
		}
		log.Printf("%d classes written to %s", len(classes), *writeClassesTo)
		return
	}

	// the HTTP API comes up at once; ALSA waits for the USB-A port to settle
	mux := http.NewServeMux()
	h.routes(mux)
	h.webRoutes(mux)
	h.governorRoutes(mux)
	h.governRoutes(mux)
	h.settingsRoutes(mux)
	h.systemRoutes(mux)
	h.stackRoutes(mux)
	h.layoutRoutes(mux)
	h.setStackRoutes(mux)
	h.mods.routes(mux)
	h.creditRoutes(mux)
	h.peerRoutes(mux)
	h.networkRoutes(mux)
	if onMove {
		h.schwungRoutes(mux, schwungHomeDir) // (what is in Schwung's slots, and a preset loaded into one: schwungslots.go)
	}
	h.sounds.routes(mux)
	h.fileRoutes(mux)
	h.sounds.libraryRoutes(mux)
	h.clipRoutes(mux) // (the player's own presets, heard and drawn on this deployment's page: clipstore.go)
	h.sounds.tagRoutes(mux)
	h.collRoutes(mux)
	registerRide(mux, *data, buildVersion)
	h.contractRoutes(mux)
	h.osUpdateRoutes(mux) // (before an Ableton update: osupdate.go)
	h.ifaceRoutes(mux)
	h.winRoutes(mux)
	h.paramRoutes(mux) // (each instrument's parameter table, and how this deployment's modules answer against it)
	if onComputer && !inApp() {
		// a device's frames and the Push's controls for the Max for Live devices (face.go, livewrap.go):
		// a computer's alone. On a Push the page answers the whole home network, and anybody there could
		// keep it encoding and writing frames to its flash (the review of 2026-12-03)
		h.faceRoutes(mux)
		h.wrapRoutes(mux)
	}
	h.rackRoutes(mux)
	h.windowFacesRoute(mux)
	srv := &http.Server{Addr: listenAddr(cfg.Port), Handler: withGuard(withSiteCORS(mux)), ReadHeaderTimeout: 5 * time.Second} // pung.live may talk to it (sitecors.go)
	// the process's own web views (an iPad's, with no port: inproc.go)
	inProcHandler.Store(http.Handler(mux))
	if ln == nil && pageListens {
		ln = listenWaiting(srv.Addr, 15*time.Second)
	}
	// a module's forked child must not keep this port (bridge.c)
	if ln != nil {
		if rc, err := ln.(*net.TCPListener).SyscallConn(); err == nil {
			rc.Control(func(fd uintptr) { cCloseInChildren(int(fd)) }) //nolint:errcheck
		}
	}
	// The logo's ride on the Push's screen, as the Push starts or after an
	// install (bootride.go). From here, not from the end of the start: as a
	// Push starts, Pung takes half a minute to lay its devices out (25 s on
	// 2026-11-28), and the ride then came seven seconds after Push Hack's own
	// picture had gone.
	stop := make(chan struct{})
	go startRide(*data, buildVersion, stop)
	if ln != nil {
		go func() {
			log.Printf("http on %s", listenAddr(cfg.Port))
			if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
				log.Fatalf("http: %v", err)
			}
		}()
	} else {
		log.Printf("http: no port; the page is served in the process (inproc.go)")
	}
	// a face's turns over UDP (face.go): a computer's Max for Live devices (none on an iPad)
	if onComputer && !inApp() {
		go h.serveFaceUDP(cfg.Port)
	}
	// the same over https, where this deployment has a certificate (secure.go)
	if h.secure = newSecureLink(*data, cfg.Port); h.secure != nil {
		h.secure.serve(srv.Handler, func(l net.Listener) {
			if rc, err := l.(*net.TCPListener).SyscallConn(); err == nil {
				rc.Control(func(fd uintptr) { cCloseInChildren(int(fd)) }) //nolint:errcheck
			}
		})
	}
	// this player's other deployments (peers.go): a Push is called by them always, a computer where it is at home
	if *offline {
		releaseURL = ""
		log.Printf("offline: no peers, no network, no newest release")
	} else {
		h.startPeers(context.Background(), cfg.Port, loopbackOnly, func(l net.Listener) {
			if rc, err := l.(*net.TCPListener).SyscallConn(); err == nil {
				rc.Control(func(fd uintptr) { cCloseInChildren(int(fd)) }) //nolint:errcheck
			}
		})
	}
	// a computer's page on its player's home network, for the browsers
	// pung.live vouches for (pagehome.go): where it is in an account and at home
	if loopbackOnly && h.peers != nil {
		go h.peers.pageGate(nil, cfg.Port, withGuardAt(false, withSiteCORS(mux)), func(l net.Listener) {
			if rc, err := l.(*net.TCPListener).SyscallConn(); err == nil {
				rc.Control(func(fd uintptr) { cCloseInChildren(int(fd)) }) //nolint:errcheck
			}
		})
	}
	// pung.live looks for Pung on 7720: Push Hack Catalog gives a hack the
	// first free port from 7711, so Pung answers there too (sitecors.go)
	if cfg.Port != sitePort && pageListens {
		if sl, err := net.Listen("tcp", listenAddr(sitePort)); err != nil {
			log.Printf("http: :%d is taken (%v): pung.live finds Pung at :%d only when told", sitePort, err, cfg.Port)
		} else {
			if rc, err := sl.(*net.TCPListener).SyscallConn(); err == nil {
				rc.Control(func(fd uintptr) { cCloseInChildren(int(fd)) }) //nolint:errcheck
			}
			log.Printf("http on :%d too (pung.live)", sitePort)
			go func() { _ = (&http.Server{Handler: srv.Handler, ReadHeaderTimeout: 5 * time.Second}).Serve(sl) }()
		}
	}

	if onMove {
		// a Move: the sync alone. Nothing of Live, the plugin, the Push's surface or the rack is made
		// (place_move.go, engine_nocgo.go); the press that lets an account in comes as a file (claimanswer.go)
		go h.runPieces(stop) // (Vivace's tables stored once: the Move's Library is its biggest folder, soundpieces.go)
		h.syncAlone(stop)
		return
	}

	// the Push's own sequencer port, for Live there, after its USB-A port has settled. A Linux computer has the
	// sequencer too, but no Live on it: its keyboards are the rack's (rackaudio_desktop.c), and a port of Pung's own
	// would only stand among them
	if !onDesktop && !inApp() {
		alsaseq.WaitForBootSettle()
		if err := h.openPort(); err != nil && !onComputer { // (a computer has no such port: Live reaches a device through the plugin)
			log.Printf("midi: %v (slots play, but Live cannot reach them)", err)
		}
	}
	for i := 0; i < *nslots; i++ {
		s, err := h.openSlot(i)
		if err != nil {
			log.Printf("slot %d: %v", i+1, err)
			continue
		}
		if err := h.restore(s); err != nil {
			log.Printf("%s: restore: %v", s.Name, err)
		}
		s.dirty.Store(false)
	}

	// DESIGN-v2: every Pung device in Live is a chain instance here, on
	// push-hack's Live device layer (core/livedevice)
	sclasses := h.buildClasses()
	h.fresh = sclasses // as built afresh, before this installation's own order (layouts.go)
	// every parameter where its class last had it: a Set's automation stays on it (stablelayout.go)
	known := knownClasses(*data)
	// the devices of the Set contract beside the ones from before (contract.go). A Live that runs on
	// and has only the ones from before is not offered the new ones yet: they are written for its
	// next start (contractWaits)
	classesPath, liveKeep := livedevice.ClassesPath(*vst3, "Pung"), filepath.Join(*data, "classes.live.json")
	restartComing := restartFlagFresh(h.mods.path(restartLiveFlag))
	if contractOn(*data) {
		liveAt, liveRuns := liveStarted()
		var liveHas []*livedevice.Class
		if liveRuns {
			liveHas = layoutLiveHas(classesPath, liveKeep, liveAt)
		}
		waits := contractWaits(sclasses, liveHas, liveRuns, restartComing)
		var old map[string]bool
		sclasses, old = h.withContract(sclasses, known, waits)
		h.contractSet(waits, old)
	}
	sclasses = stableLayouts(sclasses, known)
	// a class whose layout changed keeps the one a running Live has (classlock.go)
	sclasses = classesForLive(sclasses, classesPath, liveKeep, restartComing)
	classes := coreClasses(sclasses)
	shown := coreClasses(offered(sclasses)) // all but the devices kept from before the contract: these have browser entries
	// The class file lives in the bundle (livedevice.ClassesPath): if the hack
	// is removed, Sets that use its devices still open. hack.json's
	// "live_devices" lets push-catalog remove the browser entries with it.
	// Pung.vst3: Pung's plugins in Live, Pung's browser folders. (The rename
	// from Schwung, 2026-11-15, gave the classes new UIDs: devices.go.)
	bcfg := livedevice.BundleConfig{Vendor: "Pung", URL: "https://pung.live", Socket: *socket}
	setDevicePage(&bcfg, cfg.Port) // (a device's own window, where the plugin has one: deployment_darwin.go)
	if *presets != "" {
		bcfg.Presets = livedevice.PresetFolders(*presets, "Pung", shown)
	}
	so, bcfg, _, err := livedevice.InstallBundle(*vst3, "Pung", filepath.Join(base, "livedevice.so"), bcfg)
	if err != nil {
		log.Printf("devices: plugin: %v (Live keeps the one it has)", err)
		bcfg.Classes = livedevice.ClassesPath(*vst3, "Pung")
	}
	// a removed module's class stays known to Live (modroutes.go, withRetired)
	allClasses := withRetired(*data, classes)
	if _, err := writeClasses(bcfg.Classes, so, allClasses); err != nil {
		log.Printf("devices: %v", err)
	}
	// and every instrument as an Audio Unit, for a Mac's hosts that take no VST3 (audiounit.go). Beside the
	// start, not in it: a first time signs a component per instrument
	go installAudioUnits(audioUnitDir(*auDir, *vst3), base, *data, *vst3, allClasses)
	h.contractReady(bcfg.Classes, so) // (contractold.go writes the file again when old devices go or come back)
	// every instrument as one Max for Live device, for Live on a computer (livewrap.go)
	h.writeLiveWrappers(shown, cfg.Port, *data == defaultDataDir())
	if *presets != "" {
		// WritePresets removes every rack in Pung's folders that is not a
		// class's: one Live saved there is given back (sounds_racks.go)
		giveBack := keepForeignRacks(*presets, shown)
		n, err := livedevice.WritePresets(*presets, "Pung", shown)
		giveBack()
		if err != nil {
			log.Printf("devices: browser entries: %v", err)
		} else if n > 0 {
			log.Printf("devices: %d browser entries written", n)
		}
		// and their tags in Live's browser (abletontags.go); the catalog
		// first, for a module the tag table does not name
		h.mods.catalog(false)
		if n, err := writeAbletonTags(*presets, "Pung", shown, h.tagsForClass, h.dataDir); err != nil {
			log.Printf("devices: browser tags: %v", err)
		} else if n > 0 {
			log.Printf("devices: browser tags written in %d folders", n)
		}
	}
	// every user sound as a rack beside its module's (sounds_racks.go)
	if *presets != "" {
		h.sounds.racks = &soundRacks{presets: *presets, classes: offered(sclasses)}
		go h.sounds.SyncAllRacks()
	}
	h.prov = newProvider(h, sclasses)
	go h.stacks.syncRacks() // the stacks this device keeps, as racks beside the sounds' (stacks.go)
	go h.unnameStacks()     // stacks kept before 2026-12-15 lose their machine's name (stackunname.go)
	devs := livedevice.NewServer(livedevice.Config{Name: "pung", Socket: *socket}, h.prov, classes)
	mux.Handle("GET /api/devices", devs.Handler())
	devStats = devs.Stats // (the report says them: report.go)
	logVst3Scan()         // (Live loads none of them while its VST3 scanning is off: vst3scan.go)
	if err := devs.Listen(); err != nil {
		log.Printf("devices: %v (Pung devices in Live stay silent)", err)
	}
	h.mods.afterStart(base) // an Apply that started this Pung: Live next

	// the rack: Pung played without a DAW (rack.go). It is made wherever Pung
	// runs, so its page can say what it would be; it holds an audio device
	// only where it can have one, and only once it is switched on.
	h.rack = newRack(h)
	if rackHasAudio && h.rack.on {
		if err := h.rack.start(); err != nil {
			log.Printf("rack: it does not play: %v", err)
		}
	}
	// an Audio Unit instance may have a rack of its own from here on: the devices' provider is there (racks.go)
	hostUp.Store(h)

	go runEngine(h, stop)
	lv := newLive(h)
	h.live = lv
	go lv.run(stop)
	uiClearForRelease(h) // (before any screen file is read: catalogui.go)
	surf := newSurface(h)
	// the pictures of an instrument no catalog pictures, drawn here once the start is through
	// (screendraw.go), so the Instruments page has them when it is first opened
	time.AfterFunc(drawnWait+time.Second, func() { h.mods.uiPicturesIndex() })
	h.surf.Store(surf)
	surf.live = lv
	lv.state().onChange = func() { surf.frameStats.byLive.Add(1); surf.dirty.Store(true) }
	go surf.run(stop)
	surf.routes(mux)
	mux.HandleFunc("GET /api/live", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "live": lv.status()})
	})
	mux.HandleFunc("POST /api/slots/{n}/tracks", func(w http.ResponseWriter, r *http.Request) {
		s, ok := h.slotFromPath(w, r)
		if !ok {
			return
		}
		res, err := ensureTracks(s.Index)
		if err != nil {
			writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error(), "result": res})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "result": res})
	})
	go h.transport.watch()
	saved := make(chan struct{})
	go func() { h.autosave(stop); close(saved) }()
	go h.prov.keepWhileRunning(stop) // the devices' states, for a Pung that does not stop cleanly
	go h.watchMoveSetsInLive(stop)   // a Move's Set opened in Live, completed with its Schwung slots (moveinlive.go)
	go h.runPieces(stop)             // Vivace's tables and samples stored once (soundpieces.go)
	go putRemoteScript()             // on a computer: Pung's Remote Script in Live's User Library (remotescript.go)
	leave := func() {                // what a restart after a hang does with the surface (watchdog.go)
		if surf.focused.Load() {
			surf.pm.SurfaceLeave("live") //nolint:errcheck
		}
	}
	leaveSurface.Store(&leave)
	if startedAgain {
		// the Pung before this one may have held the Push's surface when it died
		go surf.pm.SurfaceLeave("live") //nolint:errcheck // (not held: push-manager says so, and nothing is to do)
	}

	sig := make(chan os.Signal, 1)
	if !inApp() { // (on an iPad Pung lives in the app's or the extension's process: its signals are theirs)
		signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	}
	restart := false
	select {
	case s := <-sig:
		log.Printf("signal: %v", s)
	case <-stopRequests(*data, supervisedBy() == 0): // (Windows: asked by the agent or the watcher, stop_windows.go)
	case <-restartCh: // Apply (modroutes.go): stop, and start again as the same process
		restart = true
	}
	log.Printf("stopping")
	h.rack.keepNow()    // (a Rack plays without a host that would keep it: rack.go)
	h.prov.keepStates() // before anything closes: what each device is now (keptstate.go)
	// The surface goes to Live, not to whatever push-manager falls back to:
	// a Pung that stopped holding it (an update, an Apply) left Home holding
	// the buttons and a black screen, and Live's question after its restart
	// ("recover your work?") could not be answered (2026-11-15).
	if surf.focused.Load() {
		if err := surf.pm.SurfaceLeave("live"); err != nil {
			log.Printf("surface: giving it to Live: %v", err)
		}
	}
	close(stop)
	select {
	case <-saved:
	case <-time.After(3 * time.Second):
	}
	devs.Close()
	// every chain unloaded, so the processes modules started end with it (a
	// version 1 slot, or one opened through the API, was left running)
	for i := 0; i < maxSlots; i++ {
		if h.slot(i) != nil {
			h.closeSlot(i)
		}
	}
	srv.Close()
	killGroup() // what a module forked and did not end
	if restart {
		// the same pid (the service's pid file stays true), new classes
		log.Printf("starting again")
		if err := startAgain(exe); err != nil {
			log.Fatalf("starting again: %v", err)
		}
	}
}

// addrInUse: the port is held by another (Windows says so in a code of its
// own, WSAEADDRINUSE, which Go does not take for EADDRINUSE)
func addrInUse(err error) bool {
	if errors.Is(err, syscall.EADDRINUSE) {
		return true
	}
	var e syscall.Errno
	return onWindows && errors.As(err, &e) && e == 10048
}

// listenWaiting: the port, waiting up to max for a Pung that still holds it
// to be gone. Fatal after that, as before.
func listenWaiting(addr string, max time.Duration) net.Listener {
	until := time.Now().Add(max)
	for said := false; ; {
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			return ln
		}
		if !addrInUse(err) || time.Now().After(until) {
			log.Fatalf("http: %v", err)
		}
		if !said {
			log.Printf("http: %s is still taken (a Pung stopping?): waiting for it", addr)
			said = true
		}
		time.Sleep(250 * time.Millisecond)
	}
}

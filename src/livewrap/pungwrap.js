// pungwrap.js: a Pung instrument as one Max for Live device in Live (Pung writes the device: src/livewrap.go).
//
// The instrument is Pung's own plug-in, hosted inside this device by [vst~] and chosen by its class name
// from the Pung bundle. This script
//   - finds which of Pung's devices is the one inside this device (it sets a parameter that plays nothing
//     to a number of its own and asks Pung which device was told it), and finds it again after Pung or
//     the plug-in started anew;
//   - shows that device's Pung screen in Live's device chain ([jweb] with Pung's window page), or leaves
//     the chain to a narrow strip and opens the plug-in's own window, as the player chose;
//   - on a Push 3 in Control mode, while the Push shows this device: hides Push's own encoder row
//     (Live's view_state API), puts the device's Pung screen on the Push's display ([live.push] takes a
//     960x160 ARGB matrix: github.com/Cardamien/push3-max-lab), and hands the Push's encoders, their
//     touch, the jog wheel and - in the Push's edit mode for this device - the buttons around the display
//     to Pung's view of the device, as the Push's own MIDI (src/face.go). Out of edit mode the Push draws
//     Live's tracks over the last rows of the picture: Pung then draws into the rows above them;
//   - sets Live's parameters of this device to what the instrument changed itself.
//
// Arguments: the class's name, the place (from 1) of a parameter that plays nothing (0: none), the kind,
// Pung's port, the class's number in the plug-in host. Outlets: 0 -> [live.push], 1 -> [jweb], 2 -> [vst~]. Inlet: [vst~]'s parameter reports
// (index value), "window 0|1" from the switch, a bang from [live.thisdevice].
autowatch = 1;
inlets = 1;
outlets = 3;

var CLASS = jsarguments.length > 1 ? String(jsarguments[1]) : "";
var MARK = jsarguments.length > 2 ? Number(jsarguments[2]) || 0 : 0;
var KIND = jsarguments.length > 3 ? String(jsarguments[3]) : "instrument";
var PUNG = "http://127.0.0.1:" + (jsarguments.length > 4 ? Number(jsarguments[4]) || 7720 : 7720);
var SUBID = jsarguments.length > 5 ? Number(jsarguments[5]) || 0 : 0; // the class's number in the plug-in host (0: asked by name)
var STRIP = 22, WEB_W = 1008, WEB_H = 168, ROWS_UNDER_TRACKS = 140;

var me = null, host = null, pungN = -1, myMark = -1, started = 0, tries = 0, plugs = 0, binding = false;
var push = null, viewObs = null, stateObs = null, surfObs = null, surfSeen = "", shown = false, editMode = false, cleaned = false, pushTries = 0;
var mat = null, blank = null, seq = 0, looping = false, askTask = null, frameTask = null, frameFile = "";
var grabbed = [], grabbedEdit = [], windowed = false, pungUp = true, engaged = false, gone = false, gaveUpAt = 0, keepTask = null;

// ---- a log, for whoever looks into a fault: lines go to Pung, which writes them into its own log where
// a file face-debug lies in its data folder, and says so; until it has said no, they are sent
var logOn = true;
function log(s) {
	if (!logOn) return;
	var x = new XMLHttpRequest();
	x.open("POST", PUNG + "/api/face/log");
	x.setRequestHeader("Content-Type", "application/json");
	x.onreadystatechange = function () {
		if (x.readyState != 4 || x.status != 200) return;
		try { if (JSON.parse(x.responseText).on === false) logOn = false; } catch (e) {}
	};
	x.send(JSON.stringify({ who: CLASS + (me ? " " + me.id : ""), line: String(s) }));
}

function http(method, path, body, done) {
	var x = new XMLHttpRequest();
	x.open(method, PUNG + path);
	x.onreadystatechange = function () {
		if (x.readyState != 4) return;
		var o = null;
		try { o = JSON.parse(x.responseText); } catch (e) {}
		if (done) done(x.status, o);
	};
	if (body) { x.setRequestHeader("Content-Type", "application/json"); x.send(JSON.stringify(body)); } else x.send();
}

function bang() { if (!started) { started = 1; init(); } }
var boot = new Task(function () { if (!started) { started = 1; init(); } });
boot.schedule(1500);

function init() {
	// Live's API answers wrongly while the device is still being made (this_device came back as a control
	// surface): asked again until it says it is a device on a track
	me = new LiveAPI("this_device");
	if (me.type != "MaxDevice" || !/devices \d+"?$/.test(String(me.path))) {
		if (tries++ < 60) { var a = new Task(init); a.schedule(500); }
		return;
	}
	host = this.patcher.getnamed("punghost");
	udp = this.patcher.getnamed("pungudp"); // (none in a device written before Pung took datagrams: every message then goes as a request)
	log("---- starts: device id " + me.id + " at " + me.path);
	var w = this.patcher.getnamed("pungwin");
	if (w) { try { windowed = Number(w.getvalueof()) > 0; } catch (e) {} }
	layout();
	loadInstrument();
	findPush();
	keepTask = new Task(function () { if (gone) return; keep(); keepTask.schedule(3000); });
	keepTask.schedule(8000);
}

// ---- the instrument -------------------------------------------------------------------------
// A device that Live restored (a Set opened, a copy, an undo) has its plug-in and its state already:
// asking for the plug-in again would throw the restored state away.
// what the plug-in host holds: 0 nothing, else the class's number in the bundle (-1: one, its number unknown)
function hostHas() {
	if (!host) return 0;
	var cur = host.getattr("currentplug");
	if (!cur || cur == 0 || String(cur) == "" || String(cur) == "0") return 0;
	return cur.length > 1 && Number(cur[1]) ? Number(cur[1]) : -1;
}
function plugged() { return hostHas() != 0; }
function rightClass() { var has = hostHas(); return has != 0 && (SUBID == 0 || has == -1 || has == SUBID); }
function loadInstrument() {
	if (rightClass()) { log("the plug-in is there (restored by Live)"); identify(false); return; }
	plug();
}
// plug: the class asked of the plug-in host, by its number in the bundle (by name where the number is not
// known), and what the host then holds read back: asked again while it is another class.
function plug() {
	plugs++;
	log("asking the plug-in host for " + CLASS + " (try " + plugs + ")");
	outlet(2, "plug", "C74_VST3:/Pung", SUBID != 0 ? SUBID : CLASS);
	var polls = 0;
	var t = new Task(function () {
		if (rightClass()) { identify(true); return; }
		if (plugged() && plugs < 5) { log("the plug-in host took class " + hostHas() + ", not " + SUBID); plug(); return; }
		if (polls++ < 60) t.schedule(250);
		else log("the plug-in host did not load " + CLASS + ": is Pung installed, and scanned by Max?");
	});
	t.schedule(400);
}

function same(d) {
	var want = CLASS.toLowerCase();
	return String(d.name || "").toLowerCase() == want || String(d.module || "").toLowerCase() == want.replace(/[^a-z0-9]/g, "");
}

// identify: which of Pung's devices is the one inside this device. fresh: this script just asked the host
// for the plug-in (a class that is not the one asked for is asked for again).
function identify(fresh) {
	if (binding) return;
	binding = true;
	if (MARK > 0) {
		myMark = 1 + Math.floor(Math.random() * 999998);
		outlet(2, MARK, myMark / 1000000);
	}
	var polls = 0, limit = fresh ? 10 : 60;
	var t = new Task(function () {
		if (gone) { binding = false; return; }
		http("GET", "/api/face/marks", null, function (st, o) {
			var ds = (o && o.devices) || [], i;
			pungUp = st == 200;
			if (MARK > 0) {
				for (i = 0; i < ds.length; i++) {
					if (ds[i].mark !== undefined && Math.abs(Number(ds[i].mark) - myMark) <= 1) { found(ds[i], fresh); return; }
				}
				if (polls == 5) outlet(2, MARK, myMark / 1000000); // (said once more: the plug-in may not have been ready)
				if (polls++ < limit) { t.schedule(250); return; }
				binding = false;
				// Pung answers and no device of its took the mark: the host holds another class of the bundle
				// than this device's (or none of Pung's). Asked for again - never while Pung is silent: the
				// plug-in then waits for Pung with its restored state, which asking again would throw away.
				if (pungUp && !rightClass() && plugs < 5) { log("no device of Pung's took the mark, and the host has another class"); plug(); return; }
				gaveUpAt = Date.now();
				log("could not tell which of Pung's " + ds.length + " device(s) is this one" + (pungUp ? "" : " (Pung does not answer)"));
				return;
			}
			// a class with no free place for a mark: the one of its kind, where there is exactly one
			var mine = ds.filter(same);
			if (mine.length == 1) { found(mine[0], fresh); return; }
			if (polls++ < limit) { t.schedule(250); return; }
			binding = false;
			gaveUpAt = Date.now();
			log("could not tell which of Pung's " + ds.length + " device(s) is this one (" + mine.length + " of its kind)");
		});
	});
	t.schedule(250);
}

function found(d, fresh) {
	binding = false;
	if (!same(d)) {
		log("the plug-in host has " + (d.name || d.module) + ", not " + CLASS);
		if (plugs < 5) { plug(); return; }
	}
	var changed = d.n != pungN;
	if (changed && looping) stopFrames(); // (told to the device it was: the new one is asked next)
	if (changed) queue = [];
	pungN = d.n;
	log("the instrument inside is Pung device " + pungN);
	if (changed || !webShown) showWeb();
	if (shown) { engage(); startFrames(); }
	if (windowed && host) host.message("open");
}

// keep: every few seconds, is Pung there and is our device still ours (Pung started anew, the plug-in
// made its device again: its number and its mark are gone)
function keep() {
	if (binding || !host || gone) return;
	http("GET", "/api/face/marks", null, function (st, o) {
		var up = st == 200 && !!o;
		if (up != pungUp) { pungUp = up; log(up ? "Pung answers again" : "Pung does not answer"); if (up) webShown = false; }
		if (!up) { say("Pung is not answering on this computer. This device keeps looking for it; its sound and its screen come back by themselves."); return; }
		var ds = o.devices || [], ok = false;
		for (var i = 0; i < ds.length; i++) {
			if (ds[i].n != pungN) continue;
			ok = MARK > 0 ? (ds[i].mark !== undefined && Math.abs(Number(ds[i].mark) - myMark) <= 1) : same(ds[i]);
		}
		if (!ok && plugged() && pungN >= 0) {
			// (Pung started anew and numbered its devices anew: the old number may be another device's now,
			// whose frames and controls are not this one's to take)
			log("the device inside is no longer where it was: looking for it again");
			stopFrames();
			pungN = -1;
			queue = [];
			identify(false);
		} else if (pungN < 0 && plugged() && Date.now() - gaveUpAt > 20000) {
			say("Looking for this instrument in Pung. It is looked for again every few seconds.");
			// never found, or lost: Pung was not there yet when the Set opened, or the device took long to
			// come up. Looked for again now and then, never given up for good
			identify(false);
		} else if (ok && !webShown) showWeb();
	});
}

// ---- the screen in Live's chain, or a window ------------------------------------------------
var webShown = false;
// say: what the device's screen says while Pung's own screen cannot be shown (Pung not answering, the instrument
// not found in it yet): a blank screen before (docs/WAITING.md in core). A page of its own, made here, since Pung
// may not be there to serve one.
var said = "";
function say(text) {
	if (windowed || text == said) return;
	said = text;
	webShown = false;
	var html = "<!doctype html><meta charset=utf-8><body style=\"margin:0;background:#0b0c0d;color:#8b929b;font:12px/1.45 -apple-system,'Segoe UI',sans-serif;display:grid;place-items:center;height:100vh;text-align:center;padding:0 16px;box-sizing:border-box\"><div>" +
		text.replace(/&/g, "&amp;").replace(/</g, "&lt;") + "</div></body>";
	outlet(1, "url", "data:text/html;charset=utf-8," + encodeURIComponent(html));
}
function showWeb() {
	if (pungN < 0) return;
	webShown = true;
	said = "";
	if (!windowed) outlet(1, "url", PUNG + "/window.html?n=" + pungN);
}
function window(v) {
	var w = Number(v) > 0;
	if (w == windowed) return;
	windowed = w;
	layout();
	if (!windowed) { webShown = false; showWeb(); }
}
function layout() {
	var web = this.patcher.getnamed("pungweb");
	if (web) {
		// in a window: the chain keeps the strip with the switch, and the plug-in's own window is opened
		web.setboxattr("presentation_rect", STRIP, 0, windowed ? 1 : WEB_W, WEB_H);
		web.setboxattr("hidden", windowed ? 1 : 0);
	}
	if (host && plugged()) host.message(windowed ? "open" : "wclose");
	if (windowed) outlet(1, "url", "about:blank");
}

// ---- Live's parameters follow what the instrument changed itself -----------------------------
var ptype = {};
function list() {
	var a = arrayfromargs(arguments);
	if (a.length != 2) return;
	var at = Number(a[0]), v = Number(a[1]);
	if (at == MARK) return;
	var o = this.patcher.getnamed("p" + at);
	if (!o) return;
	var t = ptype[at];
	if (!t) {
		var r = [0, 1], ty = 0;
		try { r = o.getattr("_parameter_range"); ty = Number(o.getattr("_parameter_type")); } catch (e) {}
		t = ptype[at] = { type: ty, min: Number(r[0]), max: Number(r[r.length - 1]), n: r.length };
	}
	if (t.type == 2) o.message("set", Math.round(v * (t.n - 1)));
	else if (t.type == 1) o.message("set", Math.round(t.min + v * (t.max - t.min)));
	else o.message("set", v);
}
function anything() {}

// ---- the Push -------------------------------------------------------------------------------
// its controls as the Push's own MIDI (core push3): Pung's whenever the Push shows this device ...
var GRAB = {};
// ... and Pung's only while the Push is in this device's edit mode (the tracks' row gone)
var GRAB_EDIT = {};
(function () {
	for (var i = 0; i < 8; i++) {
		GRAB["Track_Control_" + i] = [0xB0, 71 + i];           // encoders (relative)
		GRAB["Track_Control_Touch_" + i] = [0x90, i];          // their touch
		// the row above the display (the Push script's "state" row). The first stays the Push's: "back"
		if (i > 0) GRAB_EDIT["Track_State_Button" + i] = [0xB0, 102 + i];
		GRAB_EDIT["Track_Select_Button" + i] = [0xB0, 20 + i]; // the row below it ("select")
	}
	GRAB["Page_Left_Button"] = [0xB0, 62];
	GRAB["Page_Right_Button"] = [0xB0, 63];
	GRAB["Shift_Button"] = [0xB0, 49];
	GRAB["Select_Button"] = [0xB0, 48];
	GRAB["Delete_Button"] = [0xB0, 118];
	GRAB["Jogwheel"] = [0xB0, 70];
	GRAB["Jogwheel_Press"] = [0xB0, 94];
	GRAB["Jogwheel_Left_nudge"] = [0xB0, 93];
	GRAB["Jogwheel_Right_nudge"] = [0xB0, 95];
})();

// The Push comes and goes (a restart, a cable, Standalone and back): Live's list of control surfaces is
// read every two seconds, and at every change the Push is looked for afresh, with nothing kept from the one
// before. Read, not observed: the list belongs to Live, not to a Set, and Live rebuilds it as it changes
// Sets, while the old Set's devices are being taken apart; an observer of it in each of them was told so
// about fifteen times a device, and every telling failed ("The Max function SendMessage returned with error
// 2: Bad parameter value" in Live's log, 2026-12-04, at each Set opened on a PC with a Pung device).
// isPush: a control surface that is a Push (Live's own Push, Push2, Push3 scripts), not any whose name begins so:
// Pung's own Remote Script on a computer is Push Hack's, its class named PushHack, and taken for a Push it was
// asked for a Push's view_device (Live's log: "'LocalControlSurfaceWrapper' object has no attribute
// 'view_device'", the owner's PC, 2026-12-09)
function isPush(c) { return /^Push\d*$/.test(String(c.type)); }
function surfacesNow() {
	var cs = new LiveAPI("live_app").get("control_surfaces"), ids = [];
	for (var i = 0; cs && i < cs.length; i++) if (typeof cs[i] == "number") ids.push(cs[i]);
	return ids.join(",");
}
function watchSurfaces() {
	if (surfObs) return;
	surfSeen = surfacesNow();
	surfObs = new Task(function () {
		if (gone) return;
		var now = surfacesNow();
		if (now != surfSeen) {
			surfSeen = now;
			log("Live's control surfaces changed: looking for the Push again");
			if (!pushPresent()) { pushLeft("the Push is no longer one of Live's control surfaces"); }
			else { stopFrames(); forget(); }
			var t = new Task(findPush);
			t.schedule(1500);
		}
		surfObs.schedule(2000);
	});
	surfObs.schedule(2000);
}
function forget() {
	var i;
	try { if (viewObs) viewObs.property = ""; } catch (e) {}
	try { if (stateObs) stateObs.property = ""; } catch (e) {}
	for (i = 0; i < grabbed.length; i++) try { grabbed[i].obs.property = ""; } catch (e) {}
	for (i = 0; i < grabbedEdit.length; i++) try { grabbedEdit[i].obs.property = ""; } catch (e) {}
	grabbed = []; grabbedEdit = [];
	push = null; viewObs = null; stateObs = null; shown = false; editMode = false; cleaned = false; pushTries = 0; engaged = false;
}

// pushPresent: a Push is one of Live's control surfaces. When Live quits it takes its Push script away
// first, and the Push's own program then draws Live's quit on the display until it closes it (the owner's
// Air, 2026-12-05: the script gone at 20:06:19.724, the Push "Preparing to quit" at .738, the Set and this
// device taken apart at 20.127, the display closed at 20.544). A frame this device sent in that time - a
// Pung picture, and last the transparent one that clears the screen - was the last thing the Push showed:
// it stayed black after Live had gone. From the moment no Push is listed, nothing more goes to it.
function pushPresent() {
	try {
		var cs = new LiveAPI("live_app").get("control_surfaces");
		for (var i = 0; cs && i < cs.length; i++) {
			if (cs[i] == "id" && cs[i + 1] != 0) {
				var c = new LiveAPI("id " + cs[i + 1]);
				if (isPush(c)) return true;
			}
		}
	} catch (e) {}
	return false;
}
// pushHere: the Push this device holds is still listed (one read of Live's list: looked at while frames go)
function pushHere() {
	if (!push) return false;
	try { return ("," + surfacesNow() + ",").indexOf("," + push.id + ",") >= 0; } catch (e) { return false; }
}
// pushLeft: the Push went (Live quitting, a cable, Standalone): this device stops at once and sends it
// nothing - no frame, no clearing frame, no control given back (there is nobody to give it to)
function pushLeft(why) {
	if (push || looping) log(why + ": nothing more is sent to it");
	stopFrames(true);
	forget();
}

function findPush() {
	if (gone) return;
	watchSurfaces();
	if (push) return;
	var cs = new LiveAPI("live_app").get("control_surfaces");
	for (var i = 0; i < cs.length; i++) {
		if (cs[i] == "id" && cs[i + 1] != 0) {
			var c = new LiveAPI("id " + cs[i + 1]);
			if (isPush(c)) { push = c; break; }
		}
	}
	if (!push) {
		// (Live's list may not be complete yet: looked at again for a while; after that at its next change)
		if (pushTries++ < 15) { var again = new Task(findPush); again.schedule(2000); }
		return;
	}
	log("Push found: " + push.type);
	if (!cleaned) { cleaned = true; releaseAll(); }
	viewObs = new LiveAPI(onView, "id " + push.id);
	viewObs.property = "view_device";
	stateObs = new LiveAPI(onState, "id " + push.id);
	stateObs.property = "view_state";
	// (the Push may show this device already, and be in its edit mode: the observers say so only at a change)
	var v = push.get("view_device");
	if (v && v[v.length - 1] == me.id && !shown) onView(v);
}

function onView(args) {
	var now = !!(me && args && args[args.length - 1] == me.id);
	if (now == shown) return;
	shown = now;
	log("the Push " + (shown ? "shows this device" : "shows another"));
	if (shown) {
		var t = new Task(function () { if (push && shown) engage(); });
		t.schedule(200);
		startFrames();
	} else if (!pushPresent()) {
		pushLeft("the Push went");
	} else {
		engaged = false;
		send([0xB0, 49, 0]); // (Shift may be down: Shift + the wheel led to the other device, and its release goes there)
		give(grabbed);
		give(grabbedEdit);
		editMode = false;
		stopFrames();
	}
}

// engage: the Push's own encoder row hidden and its controls taken, once this device knows its Pung device:
// until then the Push stays Live's (a device that never found its own had taken the controls and done
// nothing with them: the review of 2026-12-03)
function engage() {
	if (engaged || !push || !shown || pungN < 0 || gone) return;
	engaged = true;
	var hide = { EncodersVisualStyle: [], EncodersValueStyle: [], EncodersShowLabel: [] };
	for (var i = 0; i < 8; i++) { hide.EncodersVisualStyle.push("None"); hide.EncodersValueStyle.push("None"); hide.EncodersShowLabel.push(0); }
	push.call("request_view_state_change", JSON.stringify(hide)); // (as text: a dictionary is not taken)
	take(GRAB, grabbed);
	onState(push.get("view_state"));
}

// the Push's view of this device: is it in its edit mode (the device's banks where the tracks were, behind
// the picture), in which Pung has the whole screen and the buttons around it
function onState(args) {
	if (!shown || !push || !engaged) return;
	// (Live hands the state over as an object in the observer, as text when asked: both are taken)
	var v = args[args.length - 1], o = null;
	try { o = typeof v == "string" ? JSON.parse(v) : JSON.parse(JSON.stringify(v)); } catch (e) { return; }
	if (!o || typeof o != "object" || o.BankIndex === undefined) return;
	var now = !!o.ButtonsVisible;
	if (now == editMode && (now ? grabbedEdit.length > 0 : grabbedEdit.length == 0)) return;
	editMode = now;
	log("the Push's edit mode for this device: " + (editMode ? "on" : "off"));
	if (editMode) take(GRAB_EDIT, grabbedEdit); else give(grabbedEdit);
	ask(); // (the picture's rows change with it)
}

function take(set, into) {
	if (into.length || !push) return;
	for (var name in set) {
		var r = push.call("get_control", name);
		var id = r && r.length ? r[r.length - 1] : 0;
		if (!id || id == 0) continue;
		push.call("grab_control", "id", id);
		var obs = new LiveAPI(controlSaid(name, set), "id " + id);
		obs.property = "value";
		into.push({ name: name, id: id, obs: obs });
	}
}
function give(list) {
	for (var i = 0; i < list.length; i++) {
		list[i].obs.property = "";
		try { if (push) push.call("release_control", "id", list[i].id); } catch (e) {}
	}
	list.length = 0;
}
// A clean slate: a script that is loaded again never ran its release, and what its earlier copy held of the
// Push stayed held by nobody (the jog wheel and the buttons around the display went dead on a Push,
// 2026-12-03). Every control this device may ever take is released before anything is taken.
function releaseAll() {
	var names = [], a, i;
	for (a in GRAB) names.push(a);
	for (a in GRAB_EDIT) names.push(a);
	names.push("Track_State_Button0");
	for (i = 0; i < names.length; i++) {
		var r = push.call("get_control", names[i]);
		var id = r && r.length ? r[r.length - 1] : 0;
		if (!id || id == 0) continue;
		try { push.call("release_control", "id", id); } catch (e) {}
	}
}

function controlSaid(name, set) {
	var m = set[name], first = true;
	return function (args) {
		var v = Number(args[args.length - 1]);
		if (first) { // (the observer says the value it found when made: nothing was pressed; but a Shift still held
			first = false; // is, by the hand that came here with Shift + the wheel)
			if (name != "Shift_Button" || !(v > 0)) return;
		}
		if (pungN < 0 || isNaN(v)) return;
		send(m[0] == 0x90 ? (v > 0 ? [0x90, m[1], 127] : [0x80, m[1], 0]) : [0xB0, m[1], v]);
	};
}

// the Push's messages to Pung as datagrams (Pung's serveFaceUDP), at once and in order: a web request from
// Max took about 35 ms on a PC, most of the time between a turn and the screen (2026-12-04). The jog goes
// as a request, whose answer says whether it went on past the device's pages (neighbour).
var udp = null;
// the Push's messages to Pung: one request at a time, what came meanwhile in the next one
// (at most 256 waiting: a Pung that hangs gets the newest turns when it answers, not an endless list; a
// request that has not come back in three seconds is given up on)
var queue = [], inFlight = false, sentAt = 0;
function send(msg) {
	if (udp && pungN >= 0 && !gone && !queue.length && !inFlight && !(msg[0] == 0xB0 && msg[1] == 70)) {
		udp.message("/pung/face", pungN, msg[0], msg[1], msg[2]);
		return;
	}
	queue.push(msg);
	if (queue.length > 256) queue.splice(0, queue.length - 256);
	if (inFlight && Date.now() - sentAt > 3000) inFlight = false;
	if (!inFlight) flush();
}
function flush() {
	if (!queue.length || pungN < 0 || gone) { inFlight = false; queue = []; return; }
	inFlight = true;
	sentAt = Date.now();
	var msgs = queue;
	queue = [];
	http("POST", "/api/devices/" + pungN + "/face/midi", { msgs: msgs }, function (st, o) {
		if (o && o.past) neighbour(Number(o.past));
		flush();
	});
}

// neighbour: the jog turned past this device's first or last page: Live's selection moves to the device
// before or after it in its chain, and the Push follows, as Push's own jog moves through a chain's devices
// and their banks in Live 13. At either end of the chain nothing moves.
var movedAt = 0;
function neighbour(d) {
	if (!me || gone || Date.now() - movedAt < 400) return; // (one move for one spin's worth of turns)
	var path = String(me.path).replace(/"/g, "");
	var m = path.match(/^(.*) devices (\d+)$/);
	if (!m) return;
	var parent = new LiveAPI(m[1]);
	var at = Number(m[2]) + d;
	if (at < 0 || at >= parent.getcount("devices")) return;
	var next = new LiveAPI(m[1] + " devices " + at);
	if (!next.id || next.id == 0) return;
	movedAt = Date.now();
	log("the jog went on past the " + (d > 0 ? "last" : "first") + " page: Live selects the device " + (d > 0 ? "after" : "before") + " this one");
	new LiveAPI("live_set view").call("select_device", "id", next.id);
}

// ---- frames: Pung writes the device's frame to a file while asked, its number beside it; the number is
// looked at 60 times a second and a new frame loaded and shown (the Push shows about 30 a second)
function startFrames() {
	if (looping || pungN < 0 || !shown) return;
	looping = true;
	seq = 0;
	if (!mat) mat = new JitterMatrix("pungwrap" + me.id, 4, "char", 960, 160);
	ask();
	askTask = new Task(ask);
	askTask.interval = 1500;
	askTask.repeat();
	frameTask = new Task(look);
	frameTask.interval = 16;
	frameTask.repeat();
}
function ask() {
	if (!looping || pungN < 0) return;
	http("POST", "/api/devices/" + pungN + "/face", { on: true, rows: editMode ? 0 : ROWS_UNDER_TRACKS }, function (st, o) {
		if (o && o.file) frameFile = o.file;
	});
}
var looks = 0;
function look() {
	if (!looping) return;
	// (every fourth look, about 15 times a second: is the Push still Live's? Live quitting takes it away
	// first, and the frames must stop before the Push's own program draws the quit: pushPresent)
	if (++looks % 4 == 0 && !pushHere() && !pushPresent()) { pushLeft("the Push is no longer one of Live's control surfaces"); return; }
	if (!frameFile) return;
	var f = new File(frameFile + ".seq", "read");
	if (!f.isopen) return;
	var line = String(f.readline() || "").split(" ");
	f.close();
	var n = Number(line[0]);
	if (!n || n == seq || !line[1]) return;
	seq = n;
	// the frame's own picture, named beside its number: Pung writes three in turn, so one is never
	// replaced while it is loaded here (Windows refuses that, and the frame was lost)
	mat.importmovie(frameFile.substring(0, frameFile.lastIndexOf("/") + 1) + line[1]);
	outlet(0, "jit_matrix", mat.name);
}
// stopFrames: no more frames asked for or shown. quiet: the Push is gone - not even the transparent frame
function stopFrames(quiet) {
	if (!looping) return;
	looping = false;
	if (askTask) askTask.cancel();
	if (frameTask) frameTask.cancel();
	if (pungN >= 0) http("POST", "/api/devices/" + pungN + "/face", { on: false }, null);
	if (quiet) return;
	if (!blank) { blank = new JitterMatrix("pungwrapblank", 4, "char", 960, 160); blank.setall(0, 0, 0, 0); }
	outlet(0, "jit_matrix", blank.name); // (a transparent frame: without it the last picture stays)
}

// the device is gone (deleted, its track deleted, the Set closed): everything it held of the Push given
// back, nothing of it left running
function notifydeleted() {
	gone = true;
	// (Live quitting: its Push was taken away before this device, and the Push now shows Live's quit)
	if (push && !pushPresent()) pushLeft("the Push went before this device");
	give(grabbed);
	give(grabbedEdit);
	stopFrames();
	if (keepTask) keepTask.cancel();
	if (surfObs) surfObs.cancel();
	forget();
	queue = [];
}

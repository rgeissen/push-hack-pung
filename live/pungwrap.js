// pungwrap.js: a Pung instrument as one Max for Live device in Live (live/gen_wrapper.py writes the
// device). The instrument is Pung's own plugin, hosted inside this device by [vst~] and chosen by
// name from the Pung bundle; this script:
//   - finds which of Pung's devices is the one inside this device (it appears when vst~ loads it),
//   - shows that device's Pung screen inline in the chain ([jweb] with Pung's window page),
//   - on a Push 3 in Control mode, while the Push shows this device: hides Push's own encoder row
//     (Live's view_state API), puts the device's Pung screen on the Push's display ([live.push] takes
//     a 960x160 ARGB matrix: github.com/Cardamien/push3-max-lab), and hands the Push's encoders,
//     touches and buttons to Pung's view of the device as the Push's own MIDI (src/face.go),
//   - keeps Live's parameters of this device in step with the instrument's (they drive it through
//     vst~; what the instrument changes itself comes back here and is set without output).
// Outlets: 0 -> [live.push], 1 -> [jweb], 2 -> [vst~]. Inlet 0: vst~'s reports.
autowatch = 1;
inlets = 1;
outlets = 3;

var PUNG = "http://127.0.0.1:7720";
var CLASS = jsarguments.length > 1 ? jsarguments[1] : "";        // the instrument's class name in the Pung bundle
var LOG = "Macintosh HD:/Users/rainergeissendoerfer/Music/Ableton/User Library/Pung Test/pung-wrap.txt";

var me = null, pungN = -1, push = null, viewObs = null, shown = false, started = 0, tries = 0;
var mat = null, blank = null, seq = 0, looping = false, askTask = null;
var grabbed = [];       // [{name, id, obs}]
var pushTries = 0;

// the Push's controls this device takes while the Push shows it, as the Push's own MIDI (core push3)
var GRAB = {};
(function () {
	for (var i = 0; i < 8; i++) {
		GRAB["Track_Control_" + i] = [0xB0, 71 + i];          // encoders (relative)
		GRAB["Track_Control_Touch_" + i] = [0x90, i];         // their touch
		GRAB["Track_State_Button" + i] = [0xB0, 102 + i];     // the row above the display (the Push script's "state" row)
		GRAB["Track_Select_Button" + i] = [0xB0, 20 + i];     // the row below it ("select")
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

function log(s) {
	var f = new File(LOG, "readwrite");
	if (!f.isopen) f = new File(LOG, "write");
	if (!f.isopen) return;
	f.position = f.eof;
	f.writeline(new Date().toISOString() + " [" + CLASS + "] " + s);
	f.close();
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
var boot = new Task(function () { if (!started) { started = 1; init(); } }); boot.schedule(1500);

function init() {
	// Live's API answers wrongly while the device is still being made (this_device came back as a
	// control surface): asked again until it says it is a device on a track
	me = new LiveAPI("this_device");
	if (me.type != "MaxDevice" || !/devices \d+"?$/.test(String(me.path))) { if (tries++ < 40) { var a = new Task(init); a.schedule(500); } return; }
	log("---- starts: device id " + me.id + " at " + me.path);
	loadInstrument();
	findPush();
}

// ---- the instrument: loaded from the Pung bundle; Pung's new device of that class is ours
// (vst~ sometimes takes the bundle's first instrument when asked for one inside it: what Pung sees
// connect is checked, and the instrument asked for again until it is the one)
var plugs = 0;
function same(d) { return String(d.name || "").toLowerCase() == CLASS.toLowerCase() || String(d.module || "") == CLASS.toLowerCase().replace(/[^a-z0-9]/g, ""); }
function loadInstrument() {
	http("GET", "/api/devices", null, function (st, o) {
		// (Pung gives a new device the number of one just gone: a number whose instrument changed is new too)
		var before = {};
		((o && o.devices) || []).forEach(function (d) { before[d.n] = String(d.module || "") + "|" + String(d.name || ""); });
		plugs++;
		log("asking the plug-in host for " + CLASS + " (try " + plugs + ")");
		outlet(2, "plug", "C74_VST3:/Pung", CLASS);
		var polls = 0;
		var t = new Task(function () {
			http("GET", "/api/devices", null, function (st2, o2) {
				var ds = (o2 && o2.devices) || [];
				for (var i = 0; i < ds.length; i++) {
					if (before[ds[i].n] == String(ds[i].module || "") + "|" + String(ds[i].name || "")) continue;
					if (same(ds[i])) { bound(ds[i].n); return; }
					log("the plug-in host loaded " + (ds[i].name || ds[i].module) + ", not " + CLASS);
					if (plugs < 4) { var again = new Task(loadInstrument); again.schedule(500); }
					return;
				}
				if (polls++ < 12) { t.schedule(250); return; }
				// nothing new: the instrument was already loaded (the script started again in a running device).
				// One of its kind in Pung is ours. (Several alike need a sure match: a later step.)
				var mine = ds.filter(same);
				if (mine.length == 1) { log("already loaded"); bound(mine[0].n); return; }
				log("no new Pung device appeared for " + CLASS + ", and " + mine.length + " of its kind are there");
			});
		});
		t.schedule(300);
	});
}

function bound(n) {
	pungN = n;
	log("the instrument inside is Pung device " + n);
	outlet(1, "url", PUNG + "/window.html?n=" + n);
	if (shown) startFrames();
}

// ---- reports from vst~: a parameter the instrument changed itself goes to Live's parameter
function list() {
	var a = arrayfromargs(arguments);
	if (a.length != 2) return;
	var o = this.patcher.getnamed("p" + a[0]);
	if (o) o.message("set", a[1]);
}
function anything() {}

// ---- the Push
function findPush() {
	var app = new LiveAPI("live_app");
	var cs = app.get("control_surfaces");
	for (var i = 0; i < cs.length; i++) {
		if (cs[i] == "id" && cs[i + 1] != 0) {
			var c = new LiveAPI("id " + cs[i + 1]);
			if (String(c.type).indexOf("Push") == 0) { push = c; break; }
		}
	}
	if (!push) {
		// (Live's list of control surfaces may not be complete yet: looked at again for a while)
		if (pushTries++ < 15) { var again = new Task(findPush); again.schedule(2000); }
		else log("no Push in Control mode: the screen is in the chain only");
		return;
	}
	log("Push found: " + push.type);
	viewObs = new LiveAPI(onView, "id " + push.id);
	viewObs.property = "view_device";
}

function onView(args) {
	var now = !!(me && args && args[args.length - 1] == me.id);
	if (now == shown) return;
	shown = now;
	log("the Push " + (shown ? "shows this device" : "shows another"));
	if (shown) {
		var t = new Task(function () {
			var hide = { EncodersVisualStyle: [], EncodersValueStyle: [], EncodersShowLabel: [] };
			for (var i = 0; i < 8; i++) { hide.EncodersVisualStyle.push("None"); hide.EncodersValueStyle.push("None"); hide.EncodersShowLabel.push(0); }
			push.call("request_view_state_change", JSON.stringify(hide));
			grab();
		});
		t.schedule(200);
		startFrames();
	} else {
		release();
		stopFrames();
	}
}

function grab() {
	if (grabbed.length) return;
	for (var name in GRAB) {
		var r = push.call("get_control", name);
		var id = r && r.length ? r[r.length - 1] : 0;
		if (!id || id == 0) continue;
		push.call("grab_control", "id", id);
		var obs = new LiveAPI(controlSaid(name), "id " + id);
		obs.property = "value";
		grabbed.push({ name: name, id: id, obs: obs });
	}
	log("took " + grabbed.length + " of the Push's controls");
}

function controlSaid(name) {
	var m = GRAB[name], first = true;
	return function (args) {
		if (first) { first = false; return; } // (the observer says the value it found when made)
		var v = Number(args[args.length - 1]);
		if (pungN < 0 || isNaN(v)) return;
		var msg = m[0] == 0x90 ? (v > 0 ? [0x90, m[1], 127] : [0x80, m[1], 0]) : [0xB0, m[1], v];
		send(msg);
	};
}

// the Push's messages to Pung: one request at a time, what came meanwhile in the next one
var queue = [], inFlight = false, stat = { turns: 0, sends: 0, sendMs: 0, frames: 0, loadMs: 0, gapMs: 0, lastTurn: 0, turnToFrame: [] };
function send(msg) {
	queue.push(msg);
	stat.turns++;
	stat.lastTurn = Date.now();
	if (!inFlight) flush();
}
function flush() {
	if (!queue.length || pungN < 0) { inFlight = false; return; }
	inFlight = true;
	var msgs = queue; queue = [];
	var t0 = Date.now();
	http("POST", "/api/devices/" + pungN + "/face/midi", { msgs: msgs }, function () {
		stat.sends++; stat.sendMs += Date.now() - t0;
		flush();
	});
}
var statTask = new Task(function () {
	if (!stat.turns && !stat.frames) return;
	var tf = stat.turnToFrame.length ? Math.round(stat.turnToFrame.reduce(function (a, b) { return a + b; }, 0) / stat.turnToFrame.length) : -1;
	log("2 s: " + stat.turns + " Push messages in " + stat.sends + " requests (" + (stat.sends ? Math.round(stat.sendMs / stat.sends) : 0) + " ms each); " +
		stat.frames + " frames (load " + (stat.frames ? (stat.loadMs / stat.frames).toFixed(1) : 0) + " ms, gap " + (stat.frames ? Math.round(stat.gapMs / stat.frames) : 0) + " ms); turn to next frame " + tf + " ms");
	stat = { turns: 0, sends: 0, sendMs: 0, frames: 0, loadMs: 0, gapMs: 0, lastTurn: stat.lastTurn, turnToFrame: [] };
});
statTask.interval = 2000; statTask.repeat();
var lastFrame = 0;

function release() {
	for (var i = 0; i < grabbed.length; i++) {
		grabbed[i].obs.property = "";
		try { push.call("release_control", "id", grabbed[i].id); } catch (e) {}
	}
	if (grabbed.length) log("gave the Push's controls back");
	grabbed = [];
}

// ---- frames: Pung writes the device's frame to a file while asked; each new one goes to the Push
function startFrames() {
	if (looping || pungN < 0 || !shown) return;
	looping = true;
	if (!mat) mat = new JitterMatrix("pungwrap" + me.id, 4, "char", 960, 160);
	ask();
	askTask = new Task(ask); askTask.interval = 1500; askTask.repeat();
	frameTask = new Task(look); frameTask.interval = 16; frameTask.repeat();
}
function ask() {
	http("POST", "/api/devices/" + pungN + "/face", { on: true }, function (st, o) {
		if (o && o.file) frameFile = o.file;
	});
}
// the frame's number beside the picture, looked at 60 times a second; a new one is loaded and shown
var frameFile = "", frameTask = null;
function look() {
	if (!looping || !frameFile) return;
	var f = new File("Macintosh HD:" + frameFile + ".seq", "read");
	if (!f.isopen) return;
	var n = Number(f.readline());
	f.close();
	if (!n || n == seq) return;
	seq = n;
	var t0 = Date.now();
	mat.importmovie("Macintosh HD:" + frameFile);
	outlet(0, "jit_matrix", mat.name);
	var now = Date.now();
	stat.frames++; stat.loadMs += now - t0; stat.gapMs += lastFrame ? now - lastFrame : 0; lastFrame = now;
	if (stat.lastTurn && now - stat.lastTurn < 1000) stat.turnToFrame.push(now - stat.lastTurn);
}
function stopFrames() {
	if (!looping) return;
	looping = false;
	if (askTask) askTask.cancel();
	if (frameTask) frameTask.cancel();
	if (pungN >= 0) http("POST", "/api/devices/" + pungN + "/face", { on: false }, null);
	if (!blank) { blank = new JitterMatrix("pungwrapblank", 4, "char", 960, 160); blank.setall(0, 0, 0, 0); }
	outlet(0, "jit_matrix", blank.name);
}

function notifydeleted() { release(); stopFrames(); }

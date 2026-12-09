package main

import (
	"strings"
	"testing"

	"github.com/dop251/goja"
)

// wrapLive: the device's script (livewrap/pungwrap.js, as Pung writes it beside the devices) run in a
// stand-in for Max inside Live: Max's Task on a clock the test moves, Live's API over a Set with this
// device and a Push 3 in Control mode, Pung's answers, and a record of what the script sent where.
const wrapLive = `
var __now = 0, __tasks = [];
Date.now = function () { return 1700000000000 + __now; };
function Task(fn) { this.fn = fn; this.at = -1; this.interval = 0; this.rep = false; }
Task.prototype.schedule = function (ms) { this.at = __now + (ms || 0); this.rep = false; if (__tasks.indexOf(this) < 0) __tasks.push(this); };
Task.prototype.repeat = function () { this.rep = true; this.at = __now + this.interval; if (__tasks.indexOf(this) < 0) __tasks.push(this); };
Task.prototype.cancel = function () { this.at = -1; };
function __advance(ms) {
	var end = __now + ms;
	for (;;) {
		var next = null;
		for (var i = 0; i < __tasks.length; i++) {
			var t = __tasks[i];
			if (t.at >= 0 && t.at <= end && (!next || t.at < next.at)) next = t;
		}
		if (!next) break;
		__now = next.at;
		next.at = next.rep ? __now + Math.max(1, next.interval) : -1;
		next.fn();
	}
	__now = end;
}

// what the script sent: to its outlets, to Live's objects, to Pung
var __out = [], __calls = [], __http = [];
function outlet() { __out.push({ at: __now, args: Array.prototype.slice.call(arguments) }); }
function post() {}
function arrayfromargs(a) { return Array.prototype.slice.call(a); }

// the device's boxes
var __mark = -1;
var patcher = { getnamed: function (n) {
	if (n == "punghost") return { getattr: function () { return ["C74_VST3:/Pung", 5]; }, message: function () {} };
	if (n == "pungweb") return { setboxattr: function () {} };
	return null;
} };
function JitterMatrix(name) { this.name = name; }
JitterMatrix.prototype.setall = function () {};
JitterMatrix.prototype.importmovie = function () {};
var __seq = 0;
function File(path) { this.isopen = /\.seq$/.test(path); }
File.prototype.readline = function () { __seq++; return __seq + " 0-" + (__seq % 3) + ".png"; };
File.prototype.close = function () {};

// Pung: the device inside is Pung's device 0, and it answers the mark this device set
function XMLHttpRequest() { this.readyState = 0; }
XMLHttpRequest.prototype.open = function (m, url) { this.m = m; this.url = url; };
XMLHttpRequest.prototype.setRequestHeader = function () {};
XMLHttpRequest.prototype.send = function (body) {
	var x = this, path = x.url.replace(/^http:\/\/[^/]+/, "");
	__http.push({ at: __now, m: x.m, path: path, body: body || "" });
	var answer = {};
	if (path == "/api/face/marks") answer = { devices: [{ n: 0, name: "Braids", module: "braids", mark: __mark }] };
	else if (/\/face$/.test(path)) answer = { ok: true, file: "/frames/0" };
	var t = new Task(function () { x.readyState = 4; x.status = 200; x.responseText = JSON.stringify(answer); if (x.onreadystatechange) x.onreadystatechange(); });
	t.schedule(1);
};

// Live: this device (id 1) on a track, and a Push 3 (id 3) showing it
var __live = { surfaces: ["id", 3, "id", 0], gone: {}, obs: [] };
var __objs = {
	1: { type: "MaxDevice", path: '"live_set tracks 0 devices 0"', props: {} },
	3: { type: "Push3", path: "control_surfaces 6", props: { view_device: ["id", 1], view_state: '{"BankIndex":0,"ButtonsVisible":0}' } }
};
function LiveAPI(a, b) {
	var path = typeof a == "function" ? b : a;
	this.cb = typeof a == "function" ? a : null;
	var id = 0;
	if (path == "this_device") id = 1;
	else if (path == "live_app") id = 99;
	else if (path == "live_set view") id = 98;
	else if (/^id /.test(path)) id = Number(String(path).slice(3));
	this.id = id;
	var o = __objs[id];
	this.type = o && !__live.gone[id] ? o.type : undefined;
	this.path = o ? o.path : "";
	var me = this, prop = "";
	Object.defineProperty(this, "property", {
		get: function () { return prop; },
		set: function (v) { prop = v; if (v) __live.obs.push(me); else __live.obs = __live.obs.filter(function (x) { return x !== me; }); }
	});
}
LiveAPI.prototype.get = function (p) {
	if (this.id == 99 && p == "control_surfaces") return __live.surfaces.slice();
	var o = __objs[this.id];
	return o ? o.props[p] : undefined;
};
LiveAPI.prototype.call = function () {
	var a = Array.prototype.slice.call(arguments);
	__calls.push({ at: __now, id: this.id, gone: !!__live.gone[this.id], args: a });
	if (a[0] == "get_control") return ["id", 100 + __calls.length];
};
LiveAPI.prototype.getcount = function () { return 1; };
// Live tells an observer that what it watches changed
function __fire(id, prop, value) {
	__live.obs.slice().forEach(function (o) { if (o.id == id && o.property == prop && o.cb) o.cb(value); });
}
`

// wrapRun: the script started in the stand-in and bound to its Pung device, the Push showing it
func wrapRun(t *testing.T) *goja.Runtime {
	t.Helper()
	vm := goja.New()
	if _, err := vm.RunString(wrapLive); err != nil {
		t.Fatal(err)
	}
	vm.Set("jsarguments", []any{"pungwrap.js", "Braids", 6, "instrument", 7720, 0})
	if _, err := vm.RunScript("pungwrap.js", string(wrapScript)); err != nil {
		t.Fatal(err)
	}
	// the mark the device sets on its parameter is the one Pung reports for its device
	if _, err := vm.RunString(`
		var __outlet = outlet;
		outlet = function () { var a = Array.prototype.slice.call(arguments); if (a[0] == 2 && a[1] == 6) __mark = a[2] * 1000000; __outlet.apply(null, a); };
		__advance(4000);`); err != nil {
		t.Fatal(err)
	}
	return vm
}

func wrapEval(t *testing.T, vm *goja.Runtime, js string) goja.Value {
	t.Helper()
	v, err := vm.RunString(js)
	if err != nil {
		t.Fatalf("%s: %v", js, err)
	}
	return v
}

// The device on a Push in Control mode, as it starts: it finds its Pung device, shows its frames on the
// Push and takes the Push's controls.
func TestTheDeviceShowsItsScreenOnThePush(t *testing.T) {
	vm := wrapRun(t)
	if n := wrapEval(t, vm, `__out.filter(function (o) { return o.args[0] == 0 && o.args[2] == "pungwrap1"; }).length`).ToInteger(); n < 10 {
		t.Fatalf("%d frames went to the Push in four seconds", n)
	}
	if n := wrapEval(t, vm, `__calls.filter(function (c) { return c.id == 3 && c.args[0] == "grab_control"; }).length`).ToInteger(); n == 0 {
		t.Errorf("no control of the Push was taken")
	}
}

// Live quitting takes its Push away before the Set (Live 13.0b29, the owner's Air, 2026-12-05): from then
// on the Push's own program draws Live's quit until it closes the display. A frame sent in that time - a
// Pung picture or the transparent one that clears the screen - left the Push black after Live had gone
// ("when I close live in live connect mode on the push I get a black screen when a Pung instrument was
// on before the close", the owner, 2026-12-06). Nothing more goes to the Push once Live lists none.
func TestLiveQuittingLeavesThePushAlone(t *testing.T) {
	vm := wrapRun(t)
	// Live's Push script goes; the observers of its objects are not told (Live's log: "SendMessage
	// returned with error 2", hundreds of times); 400 ms later the Set and the device are taken apart
	wrapEval(t, vm, `__live.surfaces = ["id", 0, "id", 0]; __live.gone[3] = true; var quitAt = __now; __advance(400); notifydeleted(); __advance(2000);`)
	if n := wrapEval(t, vm, `__out.filter(function (o) { return o.args[0] == 0 && o.at > quitAt + 70; }).length`).ToInteger(); n != 0 {
		t.Errorf("%d frames went to the Push more than 70 ms after Live had taken it away", n)
	}
	if n := wrapEval(t, vm, `__out.filter(function (o) { return o.args[0] == 0 && o.args[2] == "pungwrapblank"; }).length`).ToInteger(); n != 0 {
		t.Errorf("the transparent frame went to a Push that Live no longer had")
	}
	if n := wrapEval(t, vm, `__calls.filter(function (c) { return c.id == 3 && c.at >= quitAt; }).length`).ToInteger(); n != 0 {
		t.Errorf("%d calls went to the Push after Live had taken it away", n)
	}
	if n := wrapEval(t, vm, `__http.filter(function (r) { return r.path == "/api/devices/0/face" && /"on":false/.test(r.body) && r.at >= quitAt; }).length`).ToInteger(); n != 1 {
		t.Errorf("Pung was told %d times to stop the device's frames", n)
	}
}

// A Set closed (or the device deleted) while the Push stays Live's: the screen is cleared and every
// control given back, as before.
func TestADeviceDeletedGivesThePushBack(t *testing.T) {
	vm := wrapRun(t)
	wrapEval(t, vm, `var at = __now; notifydeleted(); __advance(500);`)
	if n := wrapEval(t, vm, `__out.filter(function (o) { return o.args[0] == 0 && o.args[2] == "pungwrapblank" && o.at >= at; }).length`).ToInteger(); n != 1 {
		t.Errorf("the screen was cleared %d times", n)
	}
	if n := wrapEval(t, vm, `__calls.filter(function (c) { return c.id == 3 && c.args[0] == "release_control" && c.at >= at; }).length`).ToInteger(); n == 0 {
		t.Errorf("no control was given back")
	}
	if n := wrapEval(t, vm, `__out.filter(function (o) { return o.args[0] == 0 && o.args[2] == "pungwrap1" && o.at > at; }).length`).ToInteger(); n != 0 {
		t.Errorf("%d frames went after the device was gone", n)
	}
}

// The Push turns to another device: the screen is cleared and the controls go back to Live's script.
func TestThePushShowingAnotherDeviceGetsItsControlsBack(t *testing.T) {
	vm := wrapRun(t)
	wrapEval(t, vm, `var at = __now; __objs[3].props.view_device = ["id", 2]; __fire(3, "view_device", ["id", 2]); __advance(500);`)
	if n := wrapEval(t, vm, `__out.filter(function (o) { return o.args[0] == 0 && o.args[2] == "pungwrapblank" && o.at >= at; }).length`).ToInteger(); n != 1 {
		t.Errorf("the screen was cleared %d times", n)
	}
	if n := wrapEval(t, vm, `__calls.filter(function (c) { return c.id == 3 && c.args[0] == "release_control" && c.at >= at; }).length`).ToInteger(); n == 0 {
		t.Errorf("no control was given back")
	}
}

// The device's screen in Live's chain says why it is blank (docs/WAITING.md): Pung not answering, and once Pung
// answers again its own screen comes back by itself.
func TestTheDeviceSaysWhyItsScreenIsBlank(t *testing.T) {
	vm := wrapRun(t)
	wrapEval(t, vm, `
		var __down = false, __send = XMLHttpRequest.prototype.send;
		XMLHttpRequest.prototype.send = function (body) {
			if (!__down) return __send.call(this, body);
			var x = this; __http.push({ at: __now, m: x.m, path: x.url, body: body || "" });
			var t = new Task(function () { x.readyState = 4; x.status = 0; x.responseText = ""; if (x.onreadystatechange) x.onreadystatechange(); });
			t.schedule(1);
		};
		function __urls() { return __out.filter(function (o) { return o.args[0] == 1 && o.args[1] == "url"; }).map(function (o) { return o.args[2]; }); }
		__advance(10000);`)
	if v := wrapEval(t, vm, `__urls().filter(function (u) { return /window\.html\?n=0/.test(u); }).length`).ToInteger(); v < 1 {
		t.Fatalf("Pung's own screen was never shown: %v", wrapEval(t, vm, `JSON.stringify(__urls())`))
	}
	wrapEval(t, vm, `__down = true; __out = []; __advance(8000);`)
	said := wrapEval(t, vm, `decodeURIComponent(__urls().join(" "))`).String()
	if !strings.Contains(said, "Pung is not answering on this computer") {
		t.Fatalf("while Pung is down the screen said: %q", said)
	}
	wrapEval(t, vm, `__down = false; __out = []; __advance(8000);`)
	if v := wrapEval(t, vm, `__urls().filter(function (u) { return /window\.html\?n=0/.test(u); }).length`).ToInteger(); v < 1 {
		t.Fatalf("Pung's screen did not come back by itself: %v", wrapEval(t, vm, `JSON.stringify(__urls())`))
	}
}

// A stand-in for the host's bridge (schwung-remote-api.js), to look at the page with no device: never shipped.
// tools/remote_preview.py puts it beside the page with states and page files taken from a real engine
// (window.MOCK = [{state: {...}, live: "remote/live-0.json"}, ...]); a load moves to the next of them.
(function () {
  var cb = null, at = 0, log = [];
  function flat(s) { var o = {}; for (var k in s) if (typeof s[k] !== "object") o["synth:" + k] = String(s[k]); return o; }
  function push() { var m = window.MOCK[at], s = Object.assign({}, m.state, { ui_file: m.live }); if (cb) cb(flat(s)); }
  window.schwungRemote = {
    component: "synth", log: log,
    onParamChange: function (f) { cb = f; setTimeout(push, 60); },
    setParam: function (k, v) {
      log.push([k, String(v)]);
      if (k === "synth:load") { var m = window.MOCK[at]; at = (at + 1) % window.MOCK.length;
        window.MOCK[at].state.ui_rev = (m.state.ui_rev | 0) + 1; setTimeout(push, 500); }
    },
    getParam: function () { return Promise.resolve(undefined); },
    getHierarchy: function () { return Promise.resolve(null); }, getChainParams: function () { return Promise.resolve(null); }
  };
})();

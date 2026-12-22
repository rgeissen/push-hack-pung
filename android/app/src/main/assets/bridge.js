// bridge.js: Pung's page in the Android app, before any script of its own (WebBridge.kt puts it into each page at its
// start). The page asks Pung in this process, with no port. Android's web view hands a request over without its body,
// and an answer only once a good part of it is there, so three things go through the app instead:
//   a body      left with the app first (PungApp.body), the request then names it (X-Pung-Body)
//   a stream    EventSource is the app's own channel (PungPort): each event as Pung writes it
//   a message   window.webkit.messageHandlers.<name>, the words the page has for the app around it (the iPad's)
(() => {
  if (window.__pungBridge) return;
  window.__pungBridge = true;
  const ORIGIN = location.origin;
  const port = window.PungPort, app = window.PungApp;

  // ---- the app around the page
  const say = (name) => ({ postMessage: (m) => port.postMessage(JSON.stringify({ to: name, m })) });
  const handlers = {};
  for (const name of (app.handlers() || "").split(",")) if (name) handlers[name] = say(name);
  window.webkit = { messageHandlers: handlers };
  window.PungInApp = "android";
  addEventListener("error", (e) => port.postMessage(JSON.stringify({ to: "log", m: "error: " + e.message + " at " + e.filename + ":" + e.lineno })));
  addEventListener("unhandledrejection", (e) => port.postMessage(JSON.stringify({ to: "log", m: "rejected: " + ((e.reason && e.reason.message) || e.reason) })));

  // ---- bodies
  let n = 0;
  const own = (u) => { try { return new URL(u, location.href).origin === ORIGIN; } catch (e) { return false; } };
  const page = Math.random().toString(36).slice(2);
  const leave = async (body) => {   // -> the name the request gives for its body
    const bytes = new Uint8Array(await new Response(body).arrayBuffer());
    const key = page + "." + ++n, STEP = 0x60000;   // (in parts: a sample is megabytes; a multiple of 3, so the parts' base64 joins)
    for (let i = 0; i < bytes.length || i === 0; i += STEP) {
      let s = "";
      const part = bytes.subarray(i, i + STEP);
      for (let k = 0; k < part.length; k += 0x8000) s += String.fromCharCode.apply(null, part.subarray(k, k + 0x8000));
      app.body(key, btoa(s));
      if (bytes.length > STEP) await new Promise((go) => setTimeout(go, 0));
    }
    return key;
  };
  const realFetch = window.fetch.bind(window);
  window.fetch = async (what, opts) => {
    const req = what instanceof Request ? what : null;
    const url = req ? req.url : String(what), method = ((opts && opts.method) || (req && req.method) || "GET").toUpperCase();
    if (method === "GET" || method === "HEAD" || !own(url)) return realFetch(what, opts);
    const r = new Request(what, opts);
    const h = new Headers(r.headers);
    const body = opts && opts.body != null ? opts.body : req ? await req.clone().arrayBuffer() : null;
    if (body != null) h.set("X-Pung-Body", await leave(body));
    return realFetch(url, { method, headers: h, signal: r.signal, cache: "no-store" });
  };
  const X = XMLHttpRequest.prototype, xOpen = X.open, xSend = X.send, xHead = X.setRequestHeader;
  X.open = function (method, url, ...rest) { this.__pung = own(url) && !/^(GET|HEAD)$/i.test(method); return xOpen.call(this, method, url, ...rest); };
  X.send = function (body) {
    if (!this.__pung || body == null) return xSend.call(this, body);
    leave(body).then((key) => { xHead.call(this, "X-Pung-Body", key); xSend.call(this, null); }, () => this.dispatchEvent(new ProgressEvent("error")));
  };
  // (the page is going: said to the app at once, which sends it itself)
  navigator.sendBeacon = (url) => { const u = new URL(url, location.href); if (u.origin !== ORIGIN) return false; app.beacon(u.pathname + u.search); return true; };

  // ---- streams
  const open = new Map();
  let told = false;
  class Events extends EventTarget {
    constructor(url) {
      super();
      this.url = new URL(url, location.href).href;
      this.withCredentials = false;
      this.onopen = this.onmessage = this.onerror = null;
      this._go();
    }
    _go() {
      const u = new URL(this.url);
      this.readyState = 0;
      this._id = page + ".s" + ++n;
      this._rest = ""; this._data = []; this._type = ""; this._last = this._last || "";
      open.set(this._id, this);
      port.postMessage(JSON.stringify({ to: "stream", id: this._id, path: u.pathname + u.search }));
    }
    _fire(ev) { const h = this["on" + ev.type]; if (h) h.call(this, ev); this.dispatchEvent(ev); }
    _head(code) {
      if (code === 200) { this.readyState = 1; this._fire(new Event("open")); return; }
      open.delete(this._id);          // (refused: as a browser has it, it is over)
      this.readyState = 2;
      this._fire(new Event("error"));
    }
    _part(t) {
      const lines = (this._rest + t).split("\n");
      this._rest = lines.pop();
      for (let l of lines) {
        if (l.endsWith("\r")) l = l.slice(0, -1);
        if (l === "") {
          if (this._data.length && handlers.drawn && !told) { told = true; handlers.drawn.postMessage(1); }   // (a panel's first frame)
          if (this._data.length) this._fire(new MessageEvent(this._type || "message", { data: this._data.join("\n"), origin: ORIGIN, lastEventId: this._last }));
          this._data = []; this._type = "";
          if (this.readyState === 2) return;   // (closed by what it heard)
          continue;
        }
        const c = l.indexOf(":");
        if (c === 0) continue;
        const k = c < 0 ? l : l.slice(0, c), v = c < 0 ? "" : l.slice(c + (l[c + 1] === " " ? 2 : 1));
        if (k === "data") this._data.push(v); else if (k === "event") this._type = v; else if (k === "id") this._last = v;
      }
    }
    _end() {   // (it ended by itself: asked again, as a browser does)
      open.delete(this._id);
      if (this.readyState === 2) return;
      this.readyState = 0;
      this._fire(new Event("error"));
      setTimeout(() => { if (this.readyState !== 2) this._go(); }, 3000);
    }
    close() {
      if (this.readyState === 2) return;
      this.readyState = 2;
      open.delete(this._id);
      port.postMessage(JSON.stringify({ to: "stop", id: this._id }));
    }
  }
  Object.assign(Events, { CONNECTING: 0, OPEN: 1, CLOSED: 2 });
  Object.assign(Events.prototype, { CONNECTING: 0, OPEN: 1, CLOSED: 2 });
  window.EventSource = Events;
  port.onmessage = (e) => {
    // "<id> h <status>", "<id> d <text>", "<id> e"
    const s = e.data, a = s.indexOf(" "), es = open.get(s.slice(0, a)), what = s[a + 1], rest = s.slice(a + 3);
    if (!es) return;
    if (what === "h") es._head(+rest); else if (what === "d") es._part(rest); else es._end();
  };
  addEventListener("pagehide", () => { for (const es of [...open.values()]) es.close(); });
})();

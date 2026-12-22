// the script of macos/webkit-check.sh, run in the page of strips
const H = webkit.messageHandlers.h, log = (t) => H.postMessage("log " + t), shot = (name) => H.postMessage(name), sl = (ms) => new Promise((r) => setTimeout(r, ms));
const n = new URLSearchParams(location.search).get("n"), W = innerWidth, look = matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark", bad = [];
const ok = (what, c, x) => { if (!c) { bad.push(what); return log("  FAIL " + what + (x === undefined ? "" : " " + JSON.stringify(x))); } };
const api = async (view) => (await (await fetch(`/api/devices/${n}/strips`, view ? { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ view }) } : { cache: "no-store" })).json());
const until = async (f, ms = 5000) => { for (let t = 0; t < ms; t += 50) { if (await f()) return true; await sl(50); } return false; };
const tap = async (el, x, y) => { // a finger: down, up where it came down, and the click that follows
  const o = { bubbles: true, cancelable: true, pointerId: 7, pointerType: "touch", isPrimary: true, button: 0, buttons: 1, clientX: x, clientY: y, detail: 1 };
  el.dispatchEvent(new PointerEvent("pointerdown", o)); await sl(40);
  el.dispatchEvent(new PointerEvent("pointerup", Object.assign({}, o, { buttons: 0 }))); el.dispatchEvent(new PointerEvent("pointerleave", o));
  if (el.tagName !== "CANVAS") el.click();
};
const press = async (sel) => { const e = document.querySelector(sel); if (!e) { ok("there is a " + sel, false); return; } const r = e.getBoundingClientRect(); await tap(e, r.left + r.width / 2, r.top + r.height / 2); };
const canvas = (id) => document.querySelector(`.pstrip[data-id="${CSS.escape(id)}"] canvas`);
const on = async (id, x, y) => { const c = canvas(id), r = c.getBoundingClientRect(), k = r.width / 960; await tap(c, r.left + x * k, r.top + y * k); };
const boxes = () => [...document.querySelectorAll(".pstrip")].map((e) => { const a = e.getBoundingClientRect(), b = e.querySelector("canvas").getBoundingClientRect(); return [e.dataset.id, a.width, a.height, b.width, b.height]; });
const sixToOne = () => { const w = document.querySelector(".plist").clientWidth; return w > 0 && w <= W && boxes().every((b) => Math.abs(b[1] - w) < 1 && Math.abs(b[2] - w / 6) < 1 && Math.abs(b[3] - w) < 1 && Math.abs(b[4] - w / 6) < 1); };
const shown = async (id) => until(async () => (await api()).view[0] === id && boxes().length === 1 && boxes()[0][0] === id && !document.querySelector(".pstrip.wait"));
// how much of a strip over its foot is not its commonest colour
const drawn = (id) => { const c = canvas(id), h = Math.round(c.height * 0.86), d = c.getContext("2d").getImageData(0, 0, c.width, h).data, m = new Map(); let k = 0; for (let i = 0; i < d.length; i += 28, k++) { const q = ((d[i] >> 4) << 8) | ((d[i + 1] >> 4) << 4) | (d[i + 2] >> 4); m.set(q, (m.get(q) || 0) + 1); } return 1 - Math.max(...m.values()) / k; };

await until(() => document.querySelector(".pstrip"));
for (let i = 0; i < 12; i++) { ok("six to one as it opens", sixToOne(), boxes()); if (bad.length) break; await sl(60); }
await api([]);
const doc = await api(), ids = doc.comps.map((c) => c.id), first = doc.maker[0];
await until(() => document.querySelectorAll(".pstrip").length === doc.maker.length);
await api([first]); await shown(first); await sl(500);
await shot(`${look}-${W}-first`);
let id = first;
for (let i = 0; i < ids.length && ids.length > 1; i++) { // each of them by the strip's own arrow
  ok("something is drawn in " + id, await until(() => drawn(id) > 0.03, 2500), drawn(id));
  const next = ids[(ids.indexOf(id) - 1 + ids.length) % ids.length];
  await on(id, 9, 151);
  ok(`the arrow in ${id} leads to ${next}`, await shown(next), (await api()).view);
  id = next;
  ok("six to one: " + id, sixToOne(), boxes());
}
if (ids.length > 1) {
  await sl(400); await on(id, 30, 151); await sl(500); await shot(`${look}-${W}-list`);
  await api([ids[1]]); await shown(ids[1]); await api([first]); await shown(first); await sl(400);
  await shot(`${look}-${W}-back`);
  for (const i of ids) if (i !== first) { await api((await api()).view.concat([i])); }
  ok("all of them are there", await until(() => boxes().length === ids.length), boxes().length); await sl(600);
  ok("all six to one", sixToOne(), boxes());
  for (const i of ids) if (i !== first) await (press(`.pchip[data-id="${CSS.escape(i)}"] .x`), until(async () => !(await api()).view.includes(i)));
  ok("hidden again, one by one", await shown(first), (await api()).view);
}
window.pungWindow.sounds(true); await sl(900);
const s = document.querySelector(".psounds canvas").getBoundingClientRect();
ok("the sounds are six to one", Math.abs(s.height - s.width / 6) < 1.5 && s.width <= W, [s.width, s.height]);
window.pungWindow.sounds(false); await sl(900);
ok("and the strips after them", sixToOne(), boxes());
ok("nothing is wider than the page", document.documentElement.scrollWidth <= W, document.documentElement.scrollWidth);
await api([]);
return bad.length ? bad.length + " faults" : "ok";

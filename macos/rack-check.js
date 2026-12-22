// the script of macos/rack-check.sh, run in Pung's own page at #rack
const H = webkit.messageHandlers.h, log = (t) => H.postMessage("log " + t), shot = (name) => H.postMessage(name), sl = (ms) => new Promise((r) => setTimeout(r, ms));
const W = innerWidth, light = () => matchMedia("(prefers-color-scheme: light)").matches, look = light() ? "light" : "dark", bad = [], errs = [];
addEventListener("error", (e) => errs.push(e.message)); addEventListener("unhandledrejection", (e) => errs.push(String((e.reason && e.reason.message) || e.reason)));
const $ = (s) => document.querySelector(s), $$ = (s) => [...document.querySelectorAll(s)];
const ok = (what, c, x) => { if (!c) { bad.push(what); return log("  FAIL " + what + (x === undefined ? "" : " " + JSON.stringify(x))); } };
const api = async (p, b, m) => (await fetch(p, b || m ? { method: m || "POST", headers: { "Content-Type": "application/json" }, body: b ? JSON.stringify(b) : undefined } : { cache: "no-store" })).json();
const until = async (f, ms = 8000) => { for (let t = 0; t < ms; t += 50) { if (await f()) return true; await sl(50); } return false; };
const at = (e) => { const r = e.getBoundingClientRect(); return [r.left + r.width / 2, r.top + r.height / 2]; };
const ev = (el, type, x, y, buttons = 1) => el.dispatchEvent(new PointerEvent(type, { bubbles: true, cancelable: true, pointerId: 5, pointerType: "mouse", isPrimary: true, button: 0, buttons, clientX: x, clientY: y, detail: 1 }));
// a press where the thing is: what lies there must be the thing, or a hand would miss it
const press = async (sel, w = 250) => {
  const e = typeof sel === "string" ? $(sel) : sel;
  if (!e) { ok("there is a " + sel, false); return; }
  e.scrollIntoView({ block: "nearest" });
  const [x, y] = at(e), hit = document.elementFromPoint(x, y);
  ok(`${sel.className || sel} can be reached`, hit && (hit === e || e.contains(hit) || hit.contains(e)), hit && hit.className);
  ev(e, "pointerdown", x, y); await sl(30); ev(e, "pointerup", x, y, 0);
  if (e.tagName !== "CANVAS") e.click();
  await sl(w);
};
const key = async (k, el, w = 200) => { const t = el || document.activeElement || document.body, o = { key: k, bubbles: true, cancelable: true }; const d = new KeyboardEvent("keydown", o); t.dispatchEvent(d); if (k === "Enter" && !d.defaultPrevented && t.tagName === "BUTTON") t.click(); t.dispatchEvent(new KeyboardEvent("keyup", o)); await sl(w); };
const rack = () => api("/api/rack"), chain = async (i) => (await rack()).chains[i];
const strips = () => $$(".pstrip:not(.gone)"), drawn = () => { const c = $(".pstrip canvas"); if (!c || !c.width) return 0; const d = c.getContext("2d").getImageData(0, 0, c.width, Math.round(c.height * 0.86)).data, m = new Map(); let k = 0; for (let i = 0; i < d.length; i += 28, k++) { const q = ((d[i] >> 4) << 8) | ((d[i + 1] >> 4) << 4) | (d[i + 2] >> 4); m.set(q, (m.get(q) || 0) + 1); } return 1 - Math.max(...m.values()) / k; };
const sixToOne = () => strips().length > 0 && strips().every((e) => { const r = e.getBoundingClientRect(), b = $(".rk-strips").getBoundingClientRect(); return Math.abs(r.width / r.height - 6) < 0.05 && r.width <= b.width; });
const fits = (what) => ok(what + ": nothing beyond the window", document.documentElement.scrollWidth <= W && document.documentElement.scrollHeight <= innerHeight, [document.documentElement.scrollWidth, W, document.documentElement.scrollHeight, innerHeight]);

["pung.rack.view", "pung.rack.folded", "pung.faceplates", "pung.theme"].forEach((k) => localStorage.removeItem(k));
await until(() => $('.views button[data-view="rack"]') && !$('.views button[data-view="rack"]').hidden);
await press('.views button[data-view="rack"]', 600);
await until(async () => $("#rk-side .rk-srow"));
const had = (await rack()).chains.length;

// a chain made from nothing: Add, a name, a press; it opens on its Sound with its panel
const add = async (from, name) => { await press(from, 500); ok("the picker opens", $("#rk-pick.on")); const i = $("#rk-pick input"); i.value = name; i.dispatchEvent(new Event("input", { bubbles: true })); await sl(100); await press("#rk-pick li[data-mod]", 100); };
await add("#rk-addbtn", "amino");
ok("a chain is there", await until(async () => (await rack()).chains.length === had + 1));
ok("its panel is drawn", await until(() => strips().length === 1 && drawn() > 0.03 && /Amino/.test($("#rk-phead h3").textContent)));
ok("six to one", sixToOne()); fits("a chain");
const mine = async () => (await rack()).chains[had], id = (await mine()).id;
await shot(`rack-${look}-${W}-chain`);

// an effect after it: a press on it is its panel, a press on the Sound the Sound's
await add('[data-plus="audio_fx"]', "5fold");
ok("the effect is in the chain", await until(async () => (await mine()).devices.length === 2));
ok("and its panel is shown", await until(() => /5Fold/.test($("#rk-phead h3").textContent) && drawn() > 0.03));
await press("#rk-path .rk-seg.inst", 300);
ok("back on the Sound", await until(() => /Amino/.test($("#rk-phead h3").textContent) && drawn() > 0.03));

// its compartments: one added in the list, one by the map, one hidden, and Undo
const view = async () => (await api(`/api/devices/${(await mine()).devices[0].n}/strips`)).view;
await press(".padd", 900);
ok("the list of compartments opens", $(".ppop .pit"));
if ($(".ppop")) { const r = $(".ppop").getBoundingClientRect(), d = $("#rk-det").getBoundingClientRect(); ok("inside what is shown", r.bottom <= d.bottom + 1 && r.right <= d.right + 1, [r.bottom, d.bottom]); }
await shot(`rack-${look}-${W}-list`);
await press('.ppop .pit[data-id="tone"]', 600);
await key("Escape", $(".ppop input"), 300);
ok("the list closes with Escape", !$(".ppop"));
ok("two strips", await until(() => strips().length === 2) && sixToOne(), await view());
if ($(".pmap")) await press('.pmap button[data-m="osc"]', 700); else await api(`/api/devices/${(await mine()).devices[0].n}/strips`, { view: ["panel", "tone", "osc"] });
ok("three strips", await until(() => strips().length === 3), await view());
if ($(".pmap")) { await press('.pmap button[data-m="osc"]', 700); ok("a dot of the map hides it again", await until(() => strips().length === 2), await view()); await press('.pmap button[data-m="osc"]', 700); ok("and shows it", await until(() => strips().length === 3)); }
await press('.pchip[data-id="tone"] .x', 600);
ok("one hidden", await until(() => strips().length === 2), await view());
await press(".ptoast button", 700);
ok("Undo brings it back", await until(() => strips().length === 3), await view());
await press("#rk-side [data-pick]", 100); // (another chain and back: the choice is kept)
await press(`[data-pick="${id}"]`, 300);
ok("kept", await until(() => strips().length === 3 && /Amino/.test($("#rk-phead h3").textContent)));

// a knob in the panel is turned where it is: the first of the row
const n = (await mine()).devices[0].n, val = async (k) => (await api(`/api/devices/${n}/param?key=synth:${k}`)).value;
await until(() => drawn() > 0.03);
{ const c = $('.pstrip[data-id="panel"] canvas'); c.scrollIntoView({ block: "center" }); await sl(400); const r = c.getBoundingClientRect(), k = r.width / 960, was = await val("cutoff"), x = r.left + 40 * k, y = r.top + 122 * k; ev(c, "pointermove", x, y, 0); ev(c, "pointerdown", x, y); for (let i = 1; i <= 8; i++) { ev(c, "pointermove", x, y + i * 4 * k); await sl(25); } ev(c, "pointerup", x, y + 32 * k, 0); ok("a knob turns", await until(async () => (await val("cutoff")) !== was, 2000), was); }

// the sounds in the panel's place, by the switch and by Enter in a strip; out by the switch and by Escape
await press('[data-snd="1"]', 900);
ok("the sounds are there", !$(".psounds").hidden && $(".plist").hidden && $('[data-snd="1"]').getAttribute("aria-pressed") === "true"); await shot(`rack-${look}-${W}-sounds`);
await press('[data-snd="0"]', 900);
ok("and the panel again", $(".psounds").hidden && !$(".plist").hidden);
$(".pstrip canvas").focus(); await key("Enter", $(".pstrip canvas"), 1500);
ok("Enter in a strip opens them", !$(".psounds").hidden && $('[data-snd="1"]').getAttribute("aria-pressed") === "true");
await key("Escape", $(".psounds canvas"), 1500);
ok("Escape in them closes them", $(".psounds").hidden && $('[data-snd="0"]').getAttribute("aria-pressed") === "true");

// how it is played
await press("[data-zone]"); ok("Channel & keys opens", !$("#rk-zone").hidden); fits("Channel & keys");
{ const s = $('[data-f="channel"]'); s.value = "2"; s.dispatchEvent(new Event("change", { bubbles: true })); ok("the channel is set", await until(async () => (await mine()).channel === 2)); ok("and said", await until(() => /Channel 3/.test($("#rk-dhead p").textContent))); }
{ const s = $('[data-f="name"]'); s.value = "Night <b>"; s.dispatchEvent(new Event("change", { bubbles: true })); ok("the name is set", await until(async () => (await mine()).name === "Night <b>")); ok("and shown as written", await until(() => $("#rk-dhead h2").textContent === "Night <b>")); }
await press("[data-zone]"); ok("and closes", $("#rk-zone").hidden);
{ const v = $('[data-fader="gain_db"]'); v.value = "-6"; v.dispatchEvent(new Event("input", { bubbles: true })); v.dispatchEvent(new Event("change", { bubbles: true })); ok("the volume is set", await until(async () => (await mine()).gain_db === -6)); }
if (W > 760) {
  await press(`[data-mute="${id}"]`); ok("mute", await until(async () => (await mine()).mute)); await press(`[data-mute="${id}"]`); ok("and not", await until(async () => !(await mine()).mute));
  await press("[data-fold]", 500); ok("the list folds", $("#rk-side").getBoundingClientRect().width < 100 && sixToOne()); fits("folded"); await shot(`rack-${look}-${W}-folded`); await press("[data-fold]", 500);
}

// Pung's keyboard plays the chain shown
await press("#kb-toggle", 300); fits("with the keyboard");
ok("the keyboard says whom it plays", /Night/.test($("#kb-to").textContent), $("#kb-to").textContent);
{ const w = $('#kb-keys .w'), [x, y] = at(w); ev(w, "pointerdown", x, y + 20); ok("a note is heard by this chain alone", await until(async () => { const m = await api("/api/rack/moving"); return m.chains.some((c) => c.id === id && (c.held || []).length) && !m.chains.some((c) => c.id !== id && (c.held || []).length); }, 2500)); await shot(`rack-${look}-${W}-keys-down`); ev(w, "pointerup", x, y + 20, 0); ok("and let go", await until(async () => !(await api("/api/rack/moving")).chains.some((c) => (c.held || []).length), 2500)); }
// the letters play it from the panel and from the sounds, and are the search's only while its field is pressed
{ const held = async () => (await api("/api/rack/moving")).chains.some((c) => c.id === id && (c.held || []).length), down = (k, t, o) => t.dispatchEvent(new KeyboardEvent("keydown", Object.assign({ key: k, bubbles: true, cancelable: true }, o))), up = (k, t) => t.dispatchEvent(new KeyboardEvent("keyup", { key: k, bubbles: true, cancelable: true }));
  const c = $(".pstrip canvas"); c.focus(); down("a", c); ok("a letter plays from the panel", await until(held, 2500)); up("a", c); ok("and stops", await until(async () => !(await held()), 2500));
  await press('[data-snd="1"]', 1200); const l = $(".psounds canvas"), r = l.getBoundingClientRect(), k = r.width / 960, hit = async (x, y) => { ev(l, "pointerdown", r.left + x * k, r.top + y * k); await sl(40); ev(l, "pointerup", r.left + x * k, r.top + y * k, 0); await sl(700); };
  await hit(360, 64); down("a", l); ok("a sound pressed is played by the next letter", await until(held, 2500)); up("a", l); ok("and is let go", await until(async () => !(await held()), 2500)); ok("no search by itself", !l.dataset.typing);
  await hit(420, 19); ok("the field pressed is written into", await until(() => l.dataset.typing === "1", 2500)); down("a", l); up("a", l); await sl(400); ok("a letter in it plays nothing", !(await held())); await shot(`rack-${look}-${W}-search`);
  down("Escape", l); up("Escape", l); ok("Escape leaves the search, not the sounds", await until(() => !l.dataset.typing, 2500) && !$(".psounds").hidden);
  down("f", l, { metaKey: true }); ok("Command and F is the search", await until(() => l.dataset.typing === "1", 2500)); down("Enter", l); up("Enter", l); await until(() => !l.dataset.typing, 2500);
  down("a", l); ok("and after it the letters play again", await until(held, 2500)); up("a", l); await press('[data-snd="0"]', 900); }
await press("#kb-toggle", 200);

// by the keys: the chains up and down, the devices across, into the panel and out of it
$("#rk-dhead").tabIndex = -1; $("#rk-dhead").focus();
await key("ArrowRight"); ok("right: the effect", await until(() => /5Fold/.test($("#rk-phead h3").textContent)));
await key("ArrowLeft"); ok("left: the Sound", await until(() => /Amino/.test($("#rk-phead h3").textContent) && strips().length === 3 && drawn() > 0.03));
$("#rk-path .rk-seg.on").focus(); await key("Enter"); ok("Enter: into the panel", document.activeElement.tagName === "CANVAS", document.activeElement.className);
await key("Escape"); ok("Escape: out of it", document.activeElement.classList.contains("rk-seg"), document.activeElement.className);
await key("ArrowDown", document.body); ok("down: the next, the master", await until(() => $("#rk-dhead h2").textContent === "Master")); fits("the master"); await shot(`rack-${look}-${W}-master`);

// the other two views
await press('[data-rv="rack"]'); ok("a row for each", $$("#rk-list .rk-row").length === had + 1 && !strips().length); fits("the rack"); await shot(`rack-${look}-${W}-rack`);
ok("K is to be seen", $("#rk-list [data-kb]").offsetWidth > 0);
await press('[data-rv="keys"]'); fits("the keys");
{ const h = $(`[data-lane="${id}"] [data-end="lo"]`), box = $(`[data-lane="${id}"]`); h.scrollIntoView({ block: "center" }); const r = box.getBoundingClientRect(), [x, y] = at(h); ev(h, "pointerdown", x, y); ev(h, "pointermove", r.left + r.width / 2, y); await sl(60); ev(h, "pointerup", r.left + r.width / 2, y, 0); ok("a zone's end is dragged to a key", await until(async () => { const c = await mine(); return c.key_lo > 58 && c.key_lo < 70; }), (await mine()).key_lo); const was = (await mine()).key_lo; await key("ArrowRight", $(`[data-lane="${id}"] [data-end="lo"]`)); ok("and walked by the arrows", await until(async () => (await mine()).key_lo === was + 1)); }
await shot(`rack-${look}-${W}-keys`);
await press('[data-rv="rack"]'); await press(`#rk-list [data-open="${id}"]`, 300); ok("a row opens its chain", await until(() => $("#rk-dhead h2").textContent === "Night <b>" && strips().length === 3));

// the settings under the bar, and the look: the page's own choice turns the panel, the faceplates by themselves
for (const k of ["output", "midi", "tempo", "load"]) { await press(`[data-set="${k}"]`, 120); ok(k + " opens", !$("#rk-settings").hidden && $("#rk-settings").textContent.length > 20); fits(k); }
await press('[data-set="load"]', 120); await press("#rk-lib", 300); ok("Save opens the racks", $("#rk-name")); await press("#rk-lib", 120); ok("and closes", $("#rk-settings").hidden);
const bright = () => { const c = $('.pstrip[data-id="tone"] canvas'), d = c.getContext("2d").getImageData(0, 0, c.width, c.height).data; let s = 0, k = 0; for (let i = 0; i < d.length; i += 44, k++) s += d[i] + d[i + 1] + d[i + 2]; return s / k / 765; };
await press("#theme-sw", 150); await press('[data-t="light"]', 700); const l = bright(); await press("#theme-sw", 150); await press('[data-t="dark"]', 700); const d = bright();
ok("the panels follow the page's light and dark", l > 0.6 && d < 0.3, [l, d]);
await press("#theme-sw", 150); ok("the faceplates are to be chosen", $('[data-fp="light"]').offsetWidth > 0); await press('[data-t="system"]', 300);

// away and back, then the chain removed
await press('.views button[data-view="setup"]', 300); ok("another section: no panel is drawn", !strips().length); await press('.views button[data-view="rack"]', 300); ok("and back where it was", await until(() => strips().length === 3 && $("#rk-dhead h2").textContent === "Night <b>"));
await api(`/api/devices/${n}/strips`, { view: [] });
await press("[data-zone]"); await press("[data-ddrop]", 400);
{ const yes = $$("dialog button, [role=dialog] button, .ask button, .confirm button").find((b) => /^Remove$/i.test(b.textContent.trim()) && b.offsetWidth); if (yes) await press(yes, 300); }
ok("removed", await until(async () => (await rack()).chains.length === had), (await rack()).chains.length);
if ((await rack()).chains.length > had) await api(`/api/rack/chains/${id}`, null, "DELETE");
ok("no script error", !errs.length, errs);
return bad.length ? bad.length + " faults" : "ok";

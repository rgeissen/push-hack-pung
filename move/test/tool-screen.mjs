// the tool's drawing with a stand-in screen: text_width at 6 and at 7 pixels a letter, every line within 128, ASCII,
// no overlap; for each thing the screen can say (node move/test/tool-screen.mjs move/tool/ui.js)
import fs from "fs";
const src = fs.readFileSync(process.argv[2], "utf8").replace(/^import .*$/m, "const Black=0, BrightGreen=126, BrightRed=1;");
const question = JSON.stringify({ ok: true, in: false, claim: { waiting: { account: "dc11984826bbb679", nick: "Rainer Geißendörfer", until: new Date(Date.now() + 9 * 60000).toISOString() } } });
const scenes = {
  // a question stands: the account's name, Yes and No
  question: { identity: question, target: "schwung-pung", ticks: 100 },
  // the first second: nothing asked back yet
  asking: { identity: "", target: "schwung-pung", ticks: 10 },
  // Pung Sync does not answer, and its service is switched off in Schwung Manager (services.json says so)
  off: { identity: "", target: "off", ticks: 200 },
  // it does not answer, though the Move started with it
  stopped: { identity: "", target: "schwung-pung", ticks: 200 },
  // a Yes was pressed; Pung's answer not read yet
  sending: { identity: question, target: "schwung-pung", ticks: 100, press: 68 },
  // Keep Set pressed, Pung's answer not read yet, three seconds on
  keeping: { identity: JSON.stringify({ ok: true, in: true }), target: "schwung-pung", ticks: 200, keep: true },
};
let fails = 0;
for (const [name, sc] of Object.entries(scenes)) {
  for (const cw of [6, 7]) {
    const out = [];
    const files = {};
    const read = (p) => {
      if (p.endsWith("identity.json")) return sc.identity;
      if (p.endsWith("schwung/services.json")) return JSON.stringify({ pung: { enabled: sc.target !== "off", dir: "/data/UserData/schwung/modules/tools/pung" } });
      return files[p] !== undefined ? files[p] : "null";
    };
    const g = { print: (x, y, t) => out.push({ x, y, t, w: t.length * cw }), text_width: (t) => t.length * cw, draw_line: () => {}, clear_screen: () => out.length = 0,
      host_ensure_dir: () => true, host_http_download_background: () => {}, host_http_request_background: () => true, host_read_file: read,
      host_write_file: (p, s) => { files[p] = s; return true; }, host_get_device_ip: () => "192.168.1.23", move_midi_internal_send: () => {}, host_exit_module: () => {} };
    const fn = new Function(...Object.keys(g), src + "\nreturn {init: globalThis.init, tick: globalThis.tick, midi: globalThis.onMidiMessageInternal};");
    const api = fn(...Object.values(g));
    api.init();
    for (let i = 0; i < sc.ticks; i++) api.tick();
    if (sc.press) { api.midi([0x90, sc.press, 100]); for (let i = 0; i < 3; i++) api.tick(); }
    if (sc.keep) { api.midi([0x90, 68 + 24, 100]); for (let i = 0; i < 3 * 44; i++) api.tick(); }
    const bad = out.filter((o) => o.x < 0 || o.x + o.w > 128 || o.y + 9 > 64 || /[^\x20-\x7e]/.test(o.t));
    const rows = {}; for (const o of out) (rows[o.y] = rows[o.y] || []).push(o);
    for (const y in rows) { const r = rows[y].sort((a, b) => a.x - b.x); for (let i = 1; i < r.length; i++) if (r[i].x < r[i - 1].x + r[i - 1].w) bad.push({ overlap: r[i].t }); }
    const text = out.map((o) => o.t).join(" ");
    const want = { question: "Let this Move in?", asking: "Asking Pung Sync", off: "Enable its service", stopped: "restart the Move", sending: "Sending your answer", keeping: "Keeping the Set" }[name];
    if (name === "question" && !/\b9m\b/.test(text)) bad.push({ missing: "the question's time left (9m)" });
    if (name === "keeping" && !/\b3 s\b/.test(text)) bad.push({ missing: "Keep's seconds (3 s)" });
    if (!text.includes(want)) bad.push({ missing: want });
    fails += bad.length ? 1 : 0;
    console.log(`--- ${name}, ${cw} px a letter: ${bad.length ? "PROBLEMS " + JSON.stringify(bad) : "fits, ASCII, no overlap, says what it should"}`);
    for (const o of out) console.log(`  y${String(o.y).padStart(2)} x${String(o.x).padStart(3)} |${o.t}|`);
  }
}
process.exit(fails ? 1 : 0);

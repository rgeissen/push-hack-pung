// the tool's drawing with a stand-in screen: text_width at 6 and at 7 pixels a letter, every line within 128
import fs from "fs";
const src = fs.readFileSync(process.argv[2], "utf8").replace(/^import .*$/m, "const Black=0, BrightGreen=126, BrightRed=1;");
for (const cw of [6, 7]) {
  const out = [];
  const g = { print: (x, y, t) => out.push({ x, y, t, w: t.length * cw }), text_width: (t) => t.length * cw, draw_line: () => {}, clear_screen: () => out.length = 0,
    host_ensure_dir: () => true, host_http_download: () => true, host_read_file: (p) => p.endsWith("identity.json") ? JSON.stringify({ ok: true, in: false, claim: { waiting: { account: "dc11984826bbb679", nick: "Rainer Geißendörfer" } } }) : "null",
    host_write_file: () => true, host_get_device_ip: () => "192.168.1.23", move_midi_internal_send: () => {}, host_exit_module: () => {} };
  const fn = new Function(...Object.keys(g), src + "\nreturn {init: globalThis.init, tick: globalThis.tick};");
  const api = fn(...Object.values(g)); api.init(); for (let i = 0; i < 45; i++) api.tick();
  let bad = out.filter((o) => o.x < 0 || o.x + o.w > 128 || /[^\x20-\x7e]/.test(o.t));
  const rows = {}; for (const o of out) (rows[o.y] = rows[o.y] || []).push(o);
  for (const y in rows) { const r = rows[y].sort((a, b) => a.x - b.x); for (let i = 1; i < r.length; i++) if (r[i].x < r[i - 1].x + r[i - 1].w) bad.push({ overlap: r[i].t }); }
  console.log(`--- ${cw} px a letter: ${bad.length ? "PROBLEMS " + JSON.stringify(bad) : "every line fits, ASCII, no overlap"}`);
  for (const o of out) console.log(`  y${String(o.y).padStart(2)} x${String(o.x).padStart(3)} |${o.t}|`);
}

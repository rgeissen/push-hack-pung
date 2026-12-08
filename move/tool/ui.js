/*
 * Pung on an Ableton Move: the screen of the sync, and the press at the machine.
 *
 * Pung's own program runs beside Schwung and keeps this Move's instrument
 * firmware, samples and presets in step with the player's other deployments (a Push,
 * a Mac). It draws nothing itself: Schwung has the screen. This tool is that
 * screen. It reads what Pung answers on this Move (127.0.0.1:7720) and shows
 * how the sync stands; and when an account on pung.live asks for this Move,
 * it shows the question and takes the Yes or No - the press that only hands
 * at the machine can make. The answer goes to Pung as a file it watches
 * (<data>/peer/answer), which is what a tool's script can write.
 *
 * And it keeps this Set as a stack: the top row of pads, lit while nothing is asked. The press is a file Pung
 * watches (<data>/schwung/keep); what came of it is a file it writes (<data>/schwung/kept.json): the stack's name,
 * on the player's other Pungs within seconds, and on the network where they share stacks (src/schwungslots.go).
 *
 * What a tool's script has (Schwung docs/API.md): the 128x64 display, the
 * pads' notes and LEDs, host_http_download, host_read_file, host_write_file.
 */

// (Schwung's colour table has no BrightGreen: the import read undefined and the pads came up yellow, 2026-12-03)
import { Black, PureGreen as BrightGreen, BrightRed } from '/data/UserData/schwung/shared/constants.mjs';

const W = 128, H = 64;
const PUNG = "http://127.0.0.1:7720";
const DATA = "/data/UserData/pung";
const TMP = DATA + "/tmp";
const ANSWER = DATA + "/peer/answer";
const KEEP = DATA + "/schwung/keep", KEPT = DATA + "/schwung/kept.json";
const KEEP_ROW = 24;                 // the top row of pads (8 a row, bottom-left first): keep this Set

const CC_BACK = 51;
const PAD1 = 68, PADS = 32;          // the pads' notes, bottom-left first, 8 a row
const TICKS_PER_S = 44;              // tick() runs about 44 times a second

let frame = 0;
let ident = null;                    // /api/peers/identity: in, account, claim.waiting, pair_code
let peers = null;                    // /api/peers: peers and how each stands
let pungUp = false;
let sent = null;                     // {yes, until}: what was just answered, shown for a moment
let padLit = false;                  // the pads are lit for a question
let padColors = new Array(PADS).fill(Black);
let padInit = false;
let keeping = null;                  // {at, until}: a keep asked for; then what came of it, shown for a moment

/* ---- reading Pung ---- */

function readJSON(path, dest) {
    host_ensure_dir(TMP);
    if (!host_http_download(PUNG + path, dest)) return null;
    try { return JSON.parse(host_read_file(dest) || "null"); } catch (e) { return null; }
}

function refresh() {
    const id = readJSON("/api/peers/identity", TMP + "/identity.json");
    pungUp = id !== null && id.ok === true;
    ident = pungUp ? id : null;
    if (pungUp && (frame % (3 * TICKS_PER_S)) === 0) peers = readJSON("/api/peers", TMP + "/peers.json");
    if (!pungUp) peers = null;
}

function waiting() { return ident && ident.claim && ident.claim.waiting ? ident.claim.waiting : null; }

/* ---- the answer ---- */

function answer(yes) {
    const w = waiting();
    if (!w) return;
    const ok = host_write_file(ANSWER, JSON.stringify({ account: w.account, yes: yes, t: Math.floor(Date.now() / 1000) }));
    sent = { yes: yes, ok: ok, until: frame + 4 * TICKS_PER_S };
    if (ident && ident.claim) ident.claim.waiting = null;   // (the question is answered here; Pung confirms within a second)
}

/* ---- keeping this Set ---- */

function keepSet() {
    if (keeping && !keeping.result) return;          // (one at a time)
    host_ensure_dir(DATA + "/schwung");
    try { host_write_file(KEPT, ""); } catch (e) { /* */ }
    const ok = host_write_file(KEEP, JSON.stringify({ t: Math.floor(Date.now() / 1000) }));
    keeping = { at: frame, until: frame + 8 * TICKS_PER_S, result: ok ? null : { ok: false, error: "The press was not written. Try again." } };
}

function readKept() {
    if (!keeping || keeping.result) return;
    let r = null;
    try { r = JSON.parse(host_read_file(KEPT) || "null"); } catch (e) { r = null; }
    if (r && typeof r.ok === "boolean") { keeping.result = r; keeping.until = frame + 5 * TICKS_PER_S; }
    else if (frame > keeping.until) keeping.result = { ok: false, error: "Pung did not answer. Is it running?" };
}

function drawKept() {
    header("Keep this Set");
    const r = keeping.result;
    let y = 16;
    if (!r) { centered(26, "Keeping..."); return; }
    const lines = r.ok ? wrap("Kept as " + (r.name || "a stack") + ". On your other Pungs in seconds.") : wrap(r.error || "It was not kept.");
    for (const l of lines.slice(0, 4)) { centered(y, l); y += LINE; }
}

/* ---- drawing ----
 * Every line is measured (text_width) and fitted to the 128-pixel screen: the Move's font is wider
 * than a guess of 6 pixels a letter, and the first drawing ran off the right edge (seen on the owner's
 * Move, 2026-12-03). The font is ASCII: a name with letters beyond it is written in ASCII. */

const X = 2, LINE = 10;

function ascii(s) {
    const map = { "ß": "ss", "ä": "ae", "ö": "oe", "ü": "ue", "Ä": "Ae", "Ö": "Oe", "Ü": "Ue",
                  "é": "e", "è": "e", "ê": "e", "á": "a", "à": "a", "â": "a", "ó": "o", "ò": "o", "ô": "o",
                  "í": "i", "ì": "i", "î": "i", "ú": "u", "ù": "u", "û": "u", "ç": "c", "ñ": "n", "ø": "o", "å": "a" };
    let out = "";
    for (const c of String(s || "")) out += map[c] !== undefined ? map[c] : (c.charCodeAt(0) < 128 ? c : "?");
    return out;
}

function fits(text) { return text_width(text) <= W - 2 * X; }

// fit: one line, cut with ".." where it does not fit
function fit(text) {
    text = ascii(text);
    if (fits(text)) return text;
    while (text.length > 1 && !fits(text + "..")) text = text.slice(0, -1);
    return text + "..";
}

// wrap: lines that fit, broken between words
function wrap(text) {
    const lines = [];
    let line = "";
    for (const word of ascii(text).split(" ")) {
        const next = line ? line + " " + word : word;
        if (fits(next) || !line) { line = next; } else { lines.push(line); line = word; }
    }
    if (line) lines.push(line);
    return lines.map(fit);
}

function centered(y, text) { text = fit(text); print(Math.max(0, Math.floor((W - text_width(text)) / 2)), y, text, 1); }

function header(title) {
    print(X, 1, fit(title), 1);
    draw_line(0, 10, W - 1, 10, 1);
}

// the foot: one word or two at each end, never overlapping
function foot(left, right) {
    draw_line(0, 53, W - 1, 53, 1);
    print(X, 55, left, 1);
    if (right) print(W - X - text_width(right), 55, right, 1);
}

function paragraph(y, text, maxLines) {
    for (const l of wrap(text).slice(0, maxLines)) { print(X, y, l, 1); y += LINE; }
    return y;
}

function who(w) {
    const n = (w.nick || "").trim();
    if (n) return n;
    const a = w.account || "";
    return a.length > 10 ? a.slice(0, 10) + "..." : a;
}

function drawQuestion(w) {
    header("Let this Move in?");
    print(X, 13, fit(who(w)), 1);
    paragraph(24, "It shares firmware, samples and presets.", 3);
    foot("< Yes", "No >");     // (the left four pad columns, the right four)
}

function drawStanding() {
    header("Pung Sync");
    if (!pungUp) {
        paragraph(13, "Pung is not running here. Restart the Move.", 4);
    } else if (!ident.in) {
        let y = paragraph(13, "Not in an account. On pung.live, Deployments, add:", 3);
        const ip = (typeof host_get_device_ip === "function" && host_get_device_ip()) || "";
        print(X, y, fit(ip ? ip : "(no network address)"), 1);
    } else {
        const list = (peers && peers.peers) || [];
        print(X, 13, fit("In your account"), 1);
        if (list.length === 0) {
            paragraph(24, "No other deployment yet.", 2);
        } else {
            let y = 24;
            for (const p of list.slice(0, 3)) {
                const state = ascii(p.state || "");
                const room = W - 2 * X - text_width(state) - 4;
                let name = ascii(p.name || p.kind || "?");
                while (name.length > 1 && text_width(name) > room) name = name.slice(0, -1);
                print(X, y, name, 1);
                print(W - X - text_width(state), y, state, 1);
                y += LINE;
            }
        }
    }
    foot(pungUp ? "Back" : "Back: leave", pungUp ? "Keep Set" : "");    // (Keep Set: the lit top row of pads)
}

function drawSent() {
    header("Pung Sync");
    let text;
    if (!sent.ok) text = "The answer was not written. Try again.";
    else if (sent.yes) text = "Yes. This Move is in the account now.";
    else text = "No. Nothing of this Move went anywhere.";
    let y = 20;
    for (const l of wrap(text).slice(0, 3)) { centered(y, l); y += LINE; }
}

/* ---- pads: green left, red right while a question stands ---- */

function sendLed(note, color) {
    if (typeof move_midi_internal_send !== "function") return;
    move_midi_internal_send([0x09, 0x90, note, color]);
}

function paintPads(question, keep) {
    const target = new Array(PADS).fill(Black);
    if (question) for (let i = 0; i < PADS; i++) target[i] = (i % 8) < 4 ? BrightGreen : BrightRed;
    else if (keep) for (let i = KEEP_ROW; i < KEEP_ROW + 8; i++) target[i] = BrightGreen;
    for (let i = 0; i < PADS; i++) {
        if (!padInit || target[i] !== padColors[i]) { sendLed(PAD1 + i, target[i]); padColors[i] = target[i]; }
    }
    padInit = true;
    padLit = question;
}

/* ---- lifecycle ---- */

globalThis.init = function () {
    frame = 0; ident = null; peers = null; pungUp = false; sent = null; keeping = null;
    padColors = new Array(PADS).fill(Black); padInit = false; padLit = false;
    refresh();
};

globalThis.tick = function () {
    frame++;
    if ((frame % TICKS_PER_S) === 0) refresh();
    clear_screen();
    const w = waiting();
    if (keeping && (frame % 11) === 0) readKept();
    if (sent && frame < sent.until) { drawSent(); paintPads(false); }
    else if (keeping && !w && (!keeping.result || frame < keeping.until)) { drawKept(); paintPads(false); }
    else { sent = null; if (keeping && keeping.result) keeping = null; if (w) drawQuestion(w); else drawStanding(); paintPads(!!w, !w && pungUp); }
};

globalThis.onUnload = function () { paintPads(false); };

globalThis.onMidiMessageInternal = function (data) {
    const status = data[0] & 0xF0, d1 = data[1], d2 = data[2];
    if ((status === 0x90 || status === 0x80) && d1 < 16) return;        // knob touches
    if (status === 0xB0 && d1 === CC_BACK && d2 > 0) { host_exit_module(); return; }
    if (status === 0x90 && d2 > 0 && d1 >= PAD1 && d1 < PAD1 + PADS && padLit) {
        answer(((d1 - PAD1) % 8) < 4);
        return;
    }
    if (status === 0x90 && d2 > 0 && d1 >= PAD1 + KEEP_ROW && d1 < PAD1 + KEEP_ROW + 8 && !waiting() && pungUp) keepSet();
};

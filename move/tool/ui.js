/*
 * Pung on an Ableton Move: the screen of the sync, and the press at the machine.
 *
 * Pung's own program runs beside Schwung and keeps this Move's instrument
 * firmware, samples and presets in step with the player's other deployments (a Push,
 * a Mac). It draws nothing itself: Schwung has the screen. This tool is that
 * screen. It reads what Pung answers on this Move (127.0.0.1:7720) and shows
 * how the sync stands; and when an account on pung.live asks for this Move,
 * it shows the question and takes the Yes or No - the press that only hands
 * at the machine can make. The answer goes to Pung on this Move itself, a POST
 * to 127.0.0.1 through Schwung's background request: Pung takes it from there
 * alone (src/claimanswer.go). It was a file until 2026-12-09, and Schwung
 * Manager serves the folder it was in to the home network with no login.
 *
 * Nothing here waits for Pung: what it says is asked in the background and read
 * a second later, so a slow Pung never holds this screen or the Back button.
 *
 * And it keeps this Set as a stack: the top row of pads, lit while nothing is asked. The press is a file Pung
 * watches (<data>/schwung/keep); what came of it is a file it writes (<data>/schwung/kept.json): the stack's name,
 * on the player's other Pungs within seconds, and on the network where they share stacks (src/schwungslots.go).
 *
 * What a tool's script has (Schwung docs/API.md): the 128x64 display, the
 * pads' notes and LEDs, host_http_download_background, host_http_request_background
 * (Schwung 0.9.8 on; Pung Sync needs 1.10, where it is a background service), host_read_file,
 * host_write_file.
 */

// (Schwung's colour table has no BrightGreen: the import read undefined and the pads came up yellow, 2026-12-03)
import { Black, PureGreen as BrightGreen, BrightRed } from '/data/UserData/schwung/shared/constants.mjs';

const W = 128, H = 64;
const PUNG = "http://127.0.0.1:7720";
const DATA = "/data/UserData/pung";
const TMP = DATA + "/tmp";
const SERVICES = "/data/UserData/schwung/services.json";  // Schwung Manager's record of which services are on
const KEEP = DATA + "/schwung/keep", KEPT = DATA + "/schwung/kept.json";
const KEEP_ROW = 24;                 // the top row of pads (8 a row, bottom-left first): keep this Set

const CC_BACK = 51;
const PAD1 = 68, PADS = 32;          // the pads' notes, bottom-left first, 8 a row
const TICKS_PER_S = 44;              // tick() runs about 44 times a second

let frame = 0;
let ident = null;                    // /api/peers/identity: in, account, claim.waiting, pair_code
let peers = null;                    // /api/peers: peers and how each stands
let pungUp = false;
let misses = 0;                      // seconds in a row Pung said nothing
let sent = null;                     // {yes, until}: what was just answered, shown for a moment
let padLit = false;                  // the pads are lit for a question
let padColors = new Array(PADS).fill(Black);
let padInit = false;
let keeping = null;                  // {at, until}: a keep asked for; then what came of it, shown for a moment

/* ---- reading Pung ---- */

// readJSON: what the last background ask of this path brought (null: nothing yet, or nothing came), and the next ask
function readJSON(path, dest) {
    host_ensure_dir(TMP);
    let got = null;
    try { got = JSON.parse(host_read_file(dest) || "null"); } catch (e) { got = null; }
    try { host_write_file(dest, ""); } catch (e) { /* */ }
    host_http_download_background(PUNG + path, dest);
    return got;
}

function refresh() {
    const id = readJSON("/api/peers/identity", TMP + "/identity.json");
    if (id !== null && id.ok === true) { ident = id; misses = 0; }
    else misses++;
    pungUp = ident !== null && misses < 3;          // (a second or two without an answer is a slow Pung, not a gone one)
    if (!pungUp) ident = null;
    if (pungUp && (frame % (3 * TICKS_PER_S)) === 0) { const p = readJSON("/api/peers", TMP + "/peers.json"); if (p) peers = p; }
    if (!pungUp) peers = null;
}

function waiting() { return ident && ident.claim && ident.claim.waiting ? ident.claim.waiting : null; }

/* ---- the answer ---- */

function answer(yes) {
    const w = waiting();
    if (!w) return;
    host_ensure_dir(TMP);
    try { host_write_file(TMP + "/answer.status", ""); } catch (e) { /* */ }
    const ok = host_http_request_background({
        url: PUNG + "/api/move/answer", method: "POST",
        body_form: [{ name: "account", value: String(w.account) }, { name: "yes", value: yes ? "1" : "0" }],
        response_path: TMP + "/answer.json", status_path: TMP + "/answer.status", timeout_seconds: 10 });
    sent = { yes: yes, ok: ok ? null : false, until: frame + 12 * TICKS_PER_S };   // (ok: null until Pung's answer is read)
    if (ident && ident.claim) ident.claim.waiting = null;   // (the question is answered here; Pung confirms within a second)
}

// readSent: what Pung said to the answer (its status file, written when the request is over)
function readSent() {
    if (!sent || sent.ok !== null) return;
    let s = null;
    try { s = JSON.parse(host_read_file(TMP + "/answer.status") || "null"); } catch (e) { s = null; }
    if (s && typeof s.http_status === "number") { sent.ok = s.http_status === 200; sent.until = frame + 4 * TICKS_PER_S; }
    else if (frame > sent.until) sent.ok = false;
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
    if (!r) {
        const s = Math.floor((frame - keeping.at) / TICKS_PER_S);
        centered(22, "Keeping the Set");
        if (s >= 2) centered(34, s + " s");
        return;
    }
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

// standsFor: how long the question still stands, in two or three letters for the header's right end ("9m", "<1m"):
// unanswered, it goes, and is asked again only by a press on pung.live (docs/WAITING.md in core, rule 7)
function standsFor(w) {
    const until = Date.parse(w.until || "");
    if (!(until > 0)) return "";
    const left = until - Date.now();
    return left > 90000 ? Math.round(left / 60000) + "m" : left > 0 ? "<1m" : "";
}

function drawQuestion(w) {
    header("Let this Move in?");
    print(X, 13, fit(who(w)), 1);
    paragraph(24, "It shares firmware, samples and presets.", 3);
    foot("< Yes", "No >");     // (the left four pad columns, the right four)
    const t = standsFor(w);    // (between them, the time it still stands)
    if (t) print(Math.floor((W - text_width(t)) / 2), 55, t, 1);
}

function drawStanding() {
    header("Pung Sync");
    if (!pungUp && misses < 3) {
        paragraph(13, "Asking Pung Sync...", 2);         // (the first answer comes a second after the tool opens)
    } else if (!pungUp) {
        // why it is not running, in the player's words: its service is switched off in Schwung Manager (Schwung 1.10
        // on: the record of the switch is Schwung's services.json), or it has stopped and is being started again
        let on = null;
        try { on = !!(JSON.parse(host_read_file(SERVICES) || "{}").pung || {}).enabled; } catch (e) { on = null; }
        if (on === false) paragraph(13, "Off. In Schwung Manager: Modules, Pung Sync, Enable its service.", 4);
        else paragraph(13, "Not answering yet. If this stays, restart the Move.", 4);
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
    if (sent.ok === null) text = "Sending your answer...";
    else if (!sent.ok) text = "Pung did not take the answer. Try again.";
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
    frame = 0; ident = null; peers = null; pungUp = false; misses = 0; sent = null; keeping = null;
    padColors = new Array(PADS).fill(Black); padInit = false; padLit = false;
    refresh();
};

globalThis.tick = function () {
    frame++;
    if ((frame % TICKS_PER_S) === 0) refresh();
    clear_screen();
    const w = waiting();
    if (keeping && (frame % 11) === 0) readKept();
    if (sent && (frame % 11) === 0) readSent();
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

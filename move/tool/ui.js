/*
 * Pung on an Ableton Move: the screen of the sync, and the press at the machine.
 *
 * Pung's own program runs beside Schwung and keeps this Move's instrument
 * firmware and presets in step with the player's other deployments (a Push,
 * a Mac). It draws nothing itself: Schwung has the screen. This tool is that
 * screen. It reads what Pung answers on this Move (127.0.0.1:7720) and shows
 * how the sync stands; and when an account on pung.live asks for this Move,
 * it shows the question and takes the Yes or No - the press that only hands
 * at the machine can make. The answer goes to Pung as a file it watches
 * (<data>/peer/answer), which is what a tool's script can write.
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

/* ---- drawing ---- */

function centered(y, text) { print(Math.max(0, Math.floor((W - text_width(text)) / 2)), y, text, 1); }

function header(title) {
    print(2, 2, title, 1);
    draw_line(0, 11, W - 1, 11, 1);
}

function who(w) {
    const n = (w.nick || "").trim();
    if (n) return n;
    const a = w.account || "";
    return a.length > 10 ? a.slice(0, 10) + "..." : a;
}

function drawQuestion(w) {
    header("Pung: let this Move in?");
    print(2, 15, "Account: " + who(w), 1);
    print(2, 26, "Your Pung instruments'", 1);
    print(2, 35, "firmware and the presets", 1);
    print(2, 44, "beside it go between them.", 1);
    draw_line(0, 53, W - 1, 53, 1);
    print(2, 56, "Green pads: Yes", 1);
    print(76, 56, "Red: No", 1);
}

function drawStanding() {
    header("Pung");
    if (!pungUp) {
        print(2, 16, "Pung is not running here.", 1);
        print(2, 27, "It starts with the Move;", 1);
        print(2, 36, "if not: restart the Move.", 1);
    } else if (!ident.in) {
        print(2, 15, "Not in an account yet.", 1);
        print(2, 26, "On pung.live, Deployments,", 1);
        print(2, 35, "add this Move:", 1);
        const ip = (typeof host_get_device_ip === "function" && host_get_device_ip()) || "";
        print(2, 44, ip ? ip + ":7720" : "(no network address)", 1);
        if (ident.pair_code) print(2, 56, "or its code: " + ident.pair_code, 1);
    } else {
        const list = (peers && peers.peers) || [];
        print(2, 15, "In your account.", 1);
        if (list.length === 0) {
            print(2, 27, "No other deployment yet.", 1);
        } else {
            let y = 26;
            for (const p of list.slice(0, 3)) {
                const name = (p.name || p.kind || "?").slice(0, 10);
                print(2, y, name, 1);
                print(70, y, (p.state || "").slice(0, 9), 1);
                y += 9;
            }
            if (list.length > 3) print(2, y, "+" + (list.length - 3) + " more", 1);
        }
    }
    draw_line(0, 53, W - 1, 53, 1);
    print(2, 56, "Back: leave", 1);
}

function drawSent() {
    header("Pung");
    if (!sent.ok) {
        centered(24, "The answer was not");
        centered(34, "written. Try again.");
    } else if (sent.yes) {
        centered(24, "Yes. This Move is in");
        centered(34, "the account now.");
    } else {
        centered(24, "No. Nothing of this");
        centered(34, "Move went anywhere.");
    }
}

/* ---- pads: green left, red right while a question stands ---- */

function sendLed(note, color) {
    if (typeof move_midi_internal_send !== "function") return;
    move_midi_internal_send([0x09, 0x90, note, color]);
}

function paintPads(question) {
    const target = new Array(PADS).fill(Black);
    if (question) for (let i = 0; i < PADS; i++) target[i] = (i % 8) < 4 ? BrightGreen : BrightRed;
    for (let i = 0; i < PADS; i++) {
        if (!padInit || target[i] !== padColors[i]) { sendLed(PAD1 + i, target[i]); padColors[i] = target[i]; }
    }
    padInit = true;
    padLit = question;
}

/* ---- lifecycle ---- */

globalThis.init = function () {
    frame = 0; ident = null; peers = null; pungUp = false; sent = null;
    padColors = new Array(PADS).fill(Black); padInit = false; padLit = false;
    refresh();
};

globalThis.tick = function () {
    frame++;
    if ((frame % TICKS_PER_S) === 0) refresh();
    clear_screen();
    const w = waiting();
    if (sent && frame < sent.until) { drawSent(); paintPads(false); }
    else { sent = null; if (w) drawQuestion(w); else drawStanding(); paintPads(!!w); }
};

globalThis.onUnload = function () { paintPads(false); };

globalThis.onMidiMessageInternal = function (data) {
    const status = data[0] & 0xF0, d1 = data[1], d2 = data[2];
    if ((status === 0x90 || status === 0x80) && d1 < 16) return;        // knob touches
    if (status === 0xB0 && d1 === CC_BACK && d2 > 0) { host_exit_module(); return; }
    if (status === 0x90 && d2 > 0 && d1 >= PAD1 && d1 < PAD1 + PADS && padLit) {
        answer(((d1 - PAD1) % 8) < 4);
    }
};

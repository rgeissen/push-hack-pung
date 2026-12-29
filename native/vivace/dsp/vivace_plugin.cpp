// Vivace for Pung: the synthesis engine of an open-source spectral warping
// wavetable synthesizer (GPLv3; its name is its author's trademark and is not
// used), headless, behind the chain host's plugin API. A Pung-native module
// (docs/NATIVE-MODULES.md, Vivace).
//
// Threads. The engine renders on its own thread ("vivace", FIFO 45) into a
// ring; render_block only reads the ring. A second thread ("vivace-io", an
// ordinary one) does everything slow: it builds the engine, reads preset
// files and the library, and loads sounds (a wavetable is computed when it
// loads: tens to hundreds of milliseconds). While it loads, the render thread
// finds the engine taken and writes silence, so the ring never runs dry and
// a sound change is a short gap, not a dropout.
//
// The host's calls (set_param, get_param, on_midi) never wait for either
// thread: Pung holds the device's lock while it calls, and its realtime
// thread gives up on a block it cannot get the lock for. A knob writes the
// engine's control directly (a float, as the synth's own plugin does from its
// host's thread); a sound, a state, or a change that needs the engine still
// (the oversampling) goes to a thread as a request; the state is assembled
// from the controls as they are and the parts of the sound that only a load
// changes (wavetables, LFO shapes, modulation routes), kept as text.
//
// Sounds. The package's factory/ folder (Vivace's own sounds, written at build
// time by vivace-export from vivace_factory.cpp) is the first bank; every
// folder in presets/ is a bank of the user's preset files (the synth's JSON
// preset format), presets/ itself one more for the files at its top.
//
// Parameters. tools/gen_params.py writes vivace_params.h from the engine's
// own parameter definitions: which knobs, on which pages, and the text of
// each knob position as the synth displays it.

#include <algorithm>
#include <atomic>
#include <climits>
#include <cmath>
#include <condition_variable>
#include <cstdarg>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <functional>
#include <memory>
#include <map>
#include <mutex>
#include <string>
#include <thread>
#include <tuple>
#include <unordered_map>
#include <vector>

#include <dirent.h>
#include <pthread.h>
#include <sched.h>
#include <semaphore.h>
#include <sys/stat.h>
#include <time.h>
#include <unistd.h>

#include "JuceHeader.h"
#include "line_generator.h"
#include "load_save.h"
#include "modulation_connection_processor.h"
#include "fourier_transform.h"
#include "sound_engine.h"
#include "synth_oscillator.h"
#include "synth_base.h"
#include "synth_parameters.h"
#include "wavetable.h"
#include "wavetable_creator.h"
#include "vivace_wavetables.h"

#include "mpefold.h"
#include "vivace_params.h"

extern "C" {
#include "host/plugin_api_v1.h"
}

namespace {

const host_api_v1_t *g_host = nullptr;

void plog(const char *fmt, ...) {
    char b[512];
    va_list ap;
    va_start(ap, fmt);
    vsnprintf(b, sizeof(b), fmt, ap);
    va_end(ap);
    if (g_host && g_host->log) {
        char m[560];
        snprintf(m, sizeof(m), "vivace: %s", b);
        g_host->log(m);
    } else {
        fprintf(stderr, "vivace: %s\n", b);
    }
}

int64_t now_us() {
    timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return int64_t(ts.tv_sec) * 1000000 + ts.tv_nsec / 1000;
}

// How long the host's calls take. On a Move every one of them (a write, a question, a note) is answered inside the
// audio callback, where a frame is 2.7 ms: a call that takes longer is a dropout of the whole device, whatever the
// engine does (the owner's Move, 2026-12-13: Schwung's own table said its "Param requests" took 47 ms at every sound
// change from its Remote UI, and nothing here said which call). So each call is timed, with two readings of the
// clock; the slowest since the last look is kept by its key, and the io thread writes it down when it was long
// (slow_report: never the callback itself). VIVACE_SLOW_US sets from how long on (default 1000); the file is
// slow.log in the module's folder, a few lines, started anew at each load.
struct SlowCall {
    std::atomic<uint32_t> us{0};
    std::atomic<uint32_t> seq{0}; // odd while the key is being written
    char key[48] = {0};
    char kind = '?';
};
SlowCall g_slow;
std::atomic<uint32_t> g_calls{0};
void slow_note(char kind, const char *key, int64_t us) {
    g_calls.fetch_add(1, std::memory_order_relaxed);
    if (us <= int64_t(g_slow.us.load(std::memory_order_relaxed))) return;
    g_slow.seq.fetch_add(1, std::memory_order_acq_rel);
    g_slow.us.store(uint32_t(us > 0xffffffffLL ? 0xffffffffLL : us), std::memory_order_relaxed);
    g_slow.kind = kind;
    size_t i = 0;
    for (; key && key[i] && i + 1 < sizeof(g_slow.key); i++) g_slow.key[i] = key[i];
    g_slow.key[i] = 0;
    g_slow.seq.fetch_add(1, std::memory_order_acq_rel);
}
// (the io thread's) the slowest call since the last look, written down when it was long
void slow_report(const std::string &dir) {
    static const uint32_t least = [] { const char *e = getenv("VIVACE_SLOW_US"); return uint32_t(e && atoi(e) > 0 ? atoi(e) : 1000); }();
    static int lines = 0;
    const uint32_t us = g_slow.us.load(std::memory_order_relaxed);
    if (us < least) {
        if (us) g_slow.us.store(0, std::memory_order_relaxed);
        return;
    }
    char key[48];
    char kind;
    for (int tries = 0; tries < 8; tries++) {
        const uint32_t a = g_slow.seq.load(std::memory_order_acquire);
        memcpy(key, g_slow.key, sizeof(key));
        kind = g_slow.kind;
        if (!(a & 1) && a == g_slow.seq.load(std::memory_order_acquire)) break;
    }
    key[sizeof(key) - 1] = 0;
    g_slow.us.store(0, std::memory_order_relaxed);
    if (lines >= 400) return;
    if (FILE *f = fopen((dir + "/slow.log").c_str(), lines++ ? "a" : "w")) {
        timespec ts;
        clock_gettime(CLOCK_REALTIME, &ts);
        fprintf(f, "%lld.%03ld %s %s took %u us (calls so far %u)\n", (long long)ts.tv_sec, ts.tv_nsec / 1000000,
                kind == 'g' ? "get" : kind == 's' ? "set" : kind == 'm' ? "midi" : kind == 'r' ? "render" : "call", key, us, g_calls.load());
        fclose(f);
    }
}

bool read_text(const std::string &p, std::string &out) {
    FILE *f = fopen(p.c_str(), "rb");
    if (!f) return false;
    fseek(f, 0, SEEK_END);
    const long n = ftell(f);
    fseek(f, 0, SEEK_SET);
    if (n <= 0 || n > 64 * 1024 * 1024) {
        fclose(f);
        return false;
    }
    out.resize(size_t(n));
    const bool ok = fread(&out[0], 1, size_t(n), f) == size_t(n);
    fclose(f);
    return ok;
}

// A sound stored once (Pung's soundpieces.go, from Vivace 0.1.6 on): where a preset's or a carried sound's wavetable or
// sample stood, its file holds {"pung_piece":"<sha256>"}, and the bytes as they stood are in the store's .pieces
// folder (<presets>/vivace/.pieces: beside a preset of the store, the library's for a sound in this module's folder).
// A sound is read whole: each reference is put back as its piece's bytes, which is the file exactly as it was
// written. Only Pung stores a sound once; Vivace reads them and writes its own whole.
std::string g_pieces;            // the library's .pieces folder (set once, at the first instance: v2_create)
std::once_flag g_pieces_once;

bool expand_pieces(std::string &text, const std::string &beside) {
    static const std::string mark = "{\"pung_piece\":\"";
    size_t at = text.find(mark);
    if (at == std::string::npos) return true;
    std::string out;
    out.reserve(text.size() * 4);
    size_t from = 0;
    while (at != std::string::npos) {
        const size_t h = at + mark.size();
        if (h + 66 > text.size() || text[h + 64] != '"' || text[h + 65] != '}') return false;
        const std::string sha = text.substr(h, 64);
        if (sha.find_first_not_of("0123456789abcdef") != std::string::npos) return false;
        std::string piece;
        if (!(!beside.empty() && read_text(beside + "/" + sha, piece)) && !(!g_pieces.empty() && read_text(g_pieces + "/" + sha, piece))) {
            plog("a piece of a sound stored once is missing: %s", sha.c_str());
            return false;
        }
        out.append(text, from, at - from);
        out += piece;
        from = h + 66;
        at = text.find(mark, from);
    }
    out.append(text, from, std::string::npos);
    text.swap(out);
    return true;
}

// read_sound_text: a sound's file, whole (its pieces put back: above)
bool read_sound_text(const std::string &p, std::string &out) {
    if (!read_text(p, out)) return false;
    const size_t slash = p.find_last_of("/\\"); // (a Windows path's own separator too)
    return expand_pieces(out, slash == std::string::npos ? std::string(".pieces") : p.substr(0, slash) + "/.pieces");
}

std::string jesc(const std::string &s) {
    std::string o;
    for (char c : s) {
        if (c == '"' || c == '\\') o.push_back('\\');
        if (uint8_t(c) >= 32 && uint8_t(c) < 127) o.push_back(c);
        else if (uint8_t(c) >= 128) o.push_back('?'); // the screens draw ASCII
    }
    return o;
}

// ---- the engine -----------------------------------------------------------------

class Engine : public SynthBase {
  public:
    Engine() {
        engine_->setSampleRate(44100);
        midi_manager_->setSampleRate(44100);
        engine_->updateAllModulationSwitches();
    }
    const CriticalSection &getCriticalSection() override { return cs_; }
    void pauseProcessing(bool pause) override {
        if (pause) {
            held_.fetch_add(1);
            cs_.enter();
        } else {
            cs_.exit();
            held_.fetch_sub(1);
        }
    }
    // held by another thread now (a sound going in, a route, a table): a gap in the output then is not a dropout
    bool heldElsewhere() const { return held_.load(std::memory_order_relaxed) > 0; }
    bool tryLock() { return cs_.tryEnter(); }
    std::atomic<int> held_{0};
    void lock() { cs_.enter(); }
    void unlock() { cs_.exit(); }
    bool load(const json &j) { return loadFromJson(j); }
    json save() { return saveToJson(); }
    // one block, the engine held by the caller
    void block(AudioSampleBuffer &b, MidiBuffer &m, int n, double secs) {
        processModulationChanges();
        engine_->correctToTime(secs);
        processMidi(m);
        processAudio(&b, 2, n, 0);
    }
    vital::SoundEngine *eng() { return engine_.get(); }
    std::map<std::string, String> &info() { return save_info_; }
    // No message thread here: the wheel and learned controllers set the
    // engine and tell nobody (the synth's own versions post to a GUI).
    void valueChangedThroughMidi(const std::string &name, vital::mono_float value) override { controls_[name]->set(value); }
    void pitchWheelMidiChanged(vital::mono_float) override {}
    void modWheelMidiChanged(vital::mono_float) override {}

  protected:
    SynthGuiInterface *getGuiInterface() override { return nullptr; }

  private:
    CriticalSection cs_;
};

// ---- the library ------------------------------------------------------------------

struct Bank {
    std::string name, dir;
    std::vector<std::string> files, names;
};

std::string stem(const std::string &f) {
    std::string s = f;
    const size_t sl = s.rfind('/');
    if (sl != std::string::npos) s = s.substr(sl + 1);
    const size_t dot = s.rfind('.');
    if (dot != std::string::npos) s = s.substr(0, dot);
    return s;
}

bool ends_with(const std::string &s, const char *e) {
    const size_t n = strlen(e);
    return s.size() >= n && !strcasecmp(s.c_str() + s.size() - n, e);
}

// A folder's preset files, in the order its index.txt gives (the factory
// bank's), else by name.
void read_bank(Bank &b) {
    std::vector<std::string> fs;
    if (DIR *d = opendir(b.dir.c_str())) {
        while (dirent *e = readdir(d)) {
            const std::string n = e->d_name;
            if (n[0] != '.' && ends_with(n, ".vital")) fs.push_back(n);
        }
        closedir(d);
    }
    std::sort(fs.begin(), fs.end(), [](const std::string &a, const std::string &c) { return strcasecmp(a.c_str(), c.c_str()) < 0; });
    std::string idx;
    if (read_text(b.dir + "/index.txt", idx)) {
        std::vector<std::string> ord;
        size_t a = 0;
        while (a < idx.size()) {
            size_t e = idx.find('\n', a);
            if (e == std::string::npos) e = idx.size();
            std::string l = idx.substr(a, e - a);
            while (!l.empty() && (l.back() == '\r' || l.back() == ' ')) l.pop_back();
            auto it = std::find(fs.begin(), fs.end(), l);
            if (!l.empty() && it != fs.end()) {
                ord.push_back(l);
                fs.erase(it);
            }
            a = e + 1;
        }
        ord.insert(ord.end(), fs.begin(), fs.end());
        fs = ord;
    }
    for (auto &f : fs) {
        b.files.push_back(b.dir + "/" + f);
        b.names.push_back(stem(f));
    }
}

void add_tree(std::vector<Bank> &out, const std::string &dir, const std::string &name, int depth) {
    Bank b;
    b.name = name;
    b.dir = dir;
    read_bank(b);
    if (!b.files.empty()) out.push_back(b);
    if (depth > 3) return;
    std::vector<std::string> subs;
    if (DIR *d = opendir(dir.c_str())) {
        while (dirent *e = readdir(d)) {
            if (e->d_name[0] == '.') continue;
            const std::string p = dir + "/" + e->d_name;
            struct stat st;
            if (stat(p.c_str(), &st) == 0 && S_ISDIR(st.st_mode)) subs.push_back(e->d_name);
        }
        closedir(d);
    }
    std::sort(subs.begin(), subs.end(), [](const std::string &a, const std::string &c) { return strcasecmp(a.c_str(), c.c_str()) < 0; });
    for (auto &s : subs) add_tree(out, dir + "/" + s, depth == 0 ? s : name + "/" + s, depth + 1);
}

// what the library is made of now: a change in any folder's time is a rescan
// Where the host keeps this module's presets as files of their own (Schwung on a Move:
// <schwung>/presets/vivace/*.json, which Pung Sync fills from a player's other Pungs). A preset there carries its
// whole sound, one to three megabytes, and Schwung's own preset path takes 64 KB: so the folder is a bank of
// Vivace's own, "Library", read by Vivace itself (MEANS.remote; rescan, load_preset).
std::string library_dir(const std::string &dir) { return dir + "/../../../presets/vivace"; }

std::string library_stamp(const std::string &dir, bool host_presets) {
    std::string s;
    std::vector<std::string> todo = {dir + "/factory", dir + "/presets"};
    if (host_presets) todo.push_back(library_dir(dir));
    while (!todo.empty() && todo.size() < 400) {
        const std::string d = todo.back();
        todo.pop_back();
        struct stat st;
        if (stat(d.c_str(), &st) != 0) continue;
        s += d + ":" + std::to_string(st.st_mtime) + ";";
        if (DIR *h = opendir(d.c_str())) {
            while (dirent *e = readdir(h)) {
                if (e->d_name[0] == '.') continue;
                const std::string p = d + "/" + e->d_name;
                struct stat s2;
                if (stat(p.c_str(), &s2) == 0 && S_ISDIR(s2.st_mode)) todo.push_back(p);
            }
            closedir(h);
        }
    }
    return s;
}

// ---- the instance -------------------------------------------------------------------

const int RING = 4096;      // stereo frames, a power of two

// What the machine can carry (docs/NATIVE-MODULES.md, Vivace): the same instrument and the same sounds
// everywhere, rendered within the machine's means. A Push, a Mac and a PC render at twice the rate in blocks
// of 64 frames. A Move (VIVACE_MOVE, set by its build: a Cortex-A72 at 1.5 GHz) renders at the rate itself,
// the engine's own "1x" setting, in blocks of 128: half the samples and half the blocks, which is what the
// engine's fixed work per block and per sample is measured in. The environment overrides each for a
// measurement (VIVACE_BLOCK 32..128, VIVACE_OVERSAMPLING 0 or 1, VIVACE_VOICES 1..16, VIVACE_REST and
// VIVACE_KEEP 0 or 1).
struct Means {
    int block;        // frames the engine renders at a time; times the oversampling at most 128, the engine's own limit
    int oversampling; // the highest setting a sound may ask for: 0 is 1x, 1 is 2x
    int voices;       // the most voices a sound may ask for
    bool rest;        // with no voice and nothing to hear for two seconds the engine is left alone (render_one)
    bool keep;        // a sound that needs more than real time is held to the voices that fit (keep_within)
    int ahead;        // frames kept ready for the host; four times as many for a while after a miss
    bool remote;      // a host whose own answers are few and slow, with a page beside it (Schwung on a Move): every
                      // answer prepared ahead (prepare_answers), and the host's preset files as a bank, "Library"
    bool page;        // Vivace's page (web_ui.html) is fed: every control's value in the state, the routes' depths
                      // (ui_mod), and what only a load changes as a file (remote_write). In Schwung's Remote UI on a
                      // Move and in Pung's own page on a Push, a Mac and a PC alike: one page wherever Vivace runs
    bool warmLoad;    // every sound that goes in is warmed up (warm), as the first one is: a Move's first blocks of a
                      // new sound ran slow and dropped out; elsewhere they did not, and a warm-up leaves a free LFO
                      // at another phase, so a sound there starts exactly as it always has
};
Means means_here() {
#ifdef VIVACE_MOVE
    Means m{128, 0, vv::kMaxVoices, true, true, 512, true, true, true};
#else
    Means m{64, 1, vv::kMaxVoices, false, false, 256, false, true, false};
#endif
    if (const char *e = getenv("VIVACE_WARM")) m.warmLoad = atoi(e) > 0;
    if (const char *e = getenv("VIVACE_OVERSAMPLING")) m.oversampling = atoi(e) > 0 ? 1 : 0;
    if (const char *e = getenv("VIVACE_BLOCK")) m.block = std::max(32, std::min(128, atoi(e)));
    if (const char *e = getenv("VIVACE_REST")) m.rest = atoi(e) > 0;
    if (const char *e = getenv("VIVACE_KEEP")) m.keep = atoi(e) > 0;
    if (const char *e = getenv("VIVACE_REMOTE")) m.remote = atoi(e) > 0;
    if (const char *e = getenv("VIVACE_PAGE")) m.page = atoi(e) > 0;
    m.page = m.page || m.remote; // (a Move's page: the prepared answers carry its fields)
    if (const char *e = getenv("VIVACE_AHEAD")) m.ahead = std::max(128, std::min(1024, atoi(e)));
    if (const char *e = getenv("VIVACE_VOICES")) m.voices = std::max(1, std::min(vv::kMaxVoices, atoi(e)));
    m.block = std::min(m.block, 128 >> m.oversampling) & ~3;
    return m;
}
const Means MEANS = means_here();
// VIVACE_SYNC (a test's, never a player's): no render thread. The engine renders inside the host's call,
// once a sound was asked for and when it is in, so the same calls give the same samples every time and two
// builds can be compared sample for sample (the render thread's blocks fall where the machine's timing puts them).
const bool SYNC = getenv("VIVACE_SYNC") != nullptr;
const int BLOCK = MEANS.block; // frames the engine renders at a time
// Frames kept ready for the host: 256 (5.8 ms) where the engine renders 64 at a time. A Move's engine renders 128
// at a time and its host takes 128 at a time, so 256 would leave one block's time to spare, with the host's own
// audio threads ahead of the engine's on all four cores: there it is 512 (in Schwung on a Move, 2026-12-08: "a lot
// of dropouts" with 256, which the test host, alone on the machine, never showed).
const int AHEAD = MEANS.ahead;
const int AHEAD_DEEP = MEANS.ahead * 4; // after a miss, for MISS_DEEP_US
const int64_t MISS_DEEP_US = 3000000;
const uint32_t FADE = 64;   // a short block fades out, the next one in (1.5 ms: no click on a loud low note)
const int MIDIQ = 1024;     // MIDI events waiting for the render thread

struct MidiEv {
    uint8_t b[3];
    uint8_t len;
};

struct Request {
    enum Kind { kNone, kPreset, kState, kLibrary } kind = kNone; // kLibrary: a sound of the host's presets by its name (state)
    int bank = 0, preset = 0;
    std::string state;
};

struct Heavy { // what only a load changes, as the screens read it
    std::string info;      // "preset_name":..,"author":.. (the save info)
    std::string waveView;  // get_param("wave_view")
    std::string routes;    // get_param("mod_routes")
    std::string lfoShapes; // get_param("lfo_shapes")
    std::string tables;    // get_param("wavetable_names")
    // the routes, as the modulation map (mod_map) and the state (mods) say them:
    // slot (1-based), source, destination; and as one line, to compare
    std::vector<std::tuple<int, std::string, std::string>> mods;
    std::string modSig;
};

struct Instance {
    std::string dir;
    std::unique_ptr<Engine> synth;
    std::atomic<bool> ready{false};
    // what was set while the engine was still starting, the last word for each control: a host sends its values in the first
    // moments, and they were dropped without a word (2026-12-27). Set once it runs, over the sound it starts with
    std::mutex earlyMu;
    std::map<int, std::string> early;
    std::atomic<int> loading{1};     // nothing to hear: the engine is not built yet
    std::atomic<int> soundLoads{0};  // a sound going in (silence is not a miss then)
    // the hush around a sound change (hush, unhush): 1 the render thread is asked to fade out, 2 it has and writes
    // silence; fadeIn: the first block after it comes in with a fade
    std::atomic<int> mute{0};
    std::atomic<bool> fadeIn{false};
    // frames the host was given as silence because nothing was ready (a hold, a dropout): the engine's clock follows
    // the host's time through them (render_one), as it did when a held block was written as zeros
    std::atomic<uint32_t> lostFrames{0};
    vital::Value *ctl[vv::kNumParams][2] = {};
    std::vector<std::pair<std::string, vital::Value *>> allControls;
    std::thread render, io;
    std::atomic<bool> quit{false};
    sem_t wake;

    // ring
    int16_t ring[RING * 2];
    std::atomic<uint32_t> wr{0}, rd{0};
    std::atomic<uint32_t> underruns{0};
    std::atomic<int64_t> missAt{0};
    bool hole = false;
    std::atomic<uint32_t> blockUs{0}, blockMaxUs{0};
    // while a voice sounds: the time the engine took and the frames it made in it (a share of real time, exactly)
    std::atomic<uint64_t> busyUs{0}, busyFrames{0};
    // VIVACE_SYNC: the requests posted and the ones the io thread is through with; whether one came at all
    std::atomic<uint32_t> asked{0}, done{0};
    std::atomic<bool> syncGo{false};
    // the rest (MEANS.rest): the blocks in a row with no voice and nothing to hear (the render thread's own),
    // a change from the host since the last block, and whether the engine is resting now
    uint32_t quiet = 0;
    std::atomic<bool> touched{false}, resting{false};
    // within real time (MEANS.keep, keep_within): the voices the player asked for, the engine's time for a
    // block as a share of the block's own (smoothed; the render thread's), the voices this sound is held to
    // (0: as asked), when that was last lowered, since when there has been room for more, and a new sound or
    // a new wish (the count starts again)
    std::atomic<int> askedVoices{8}, heldVoices{0};
    float load = 0.0f;
    bool sounding = false;
    int64_t loweredAt = 0, roomSince = 0;
    std::atomic<bool> keepAnew{false};
    // the page (MEANS.page): what only a load changes is written to a file of this instance's under remote/
    // (remote_write) when it changed, and the state says which and how often (ui_file, ui_rev)
    // what the host found when it came for its frames: the fewest that were ready since the state was last read,
    // and how many it takes at a time (the page's diagnosis, ui_dbg)
    std::atomic<uint32_t> minFill{0xffffffffu}, hostFrames{0};
    std::atomic<bool> remoteDirty{true};
    // answers prepared on the io thread (MEANS.remote, prepare_answers): what the host asks often or on a sound
    // change, served as a copy, because a host may ask from its audio callback (Schwung does: one request a frame)
    std::shared_ptr<const std::string> ansState;
    std::shared_ptr<const std::string> ansUi; // ui_state (MEANS.page)
    std::atomic<bool> stateDirty{true};
    int64_t ansStateAt = 0;
    std::atomic<uint32_t> remoteRev{0};
    std::string remoteFile; // relative to the module's folder; the io thread's
    std::unique_ptr<AudioSampleBuffer> syncBuf;
    MidiBuffer syncMidi;
    std::atomic<uint32_t> loadMs{0};
    std::atomic<int> voices{0};
    std::atomic<float> gain{1.0f};
    double secs = 0; // the engine's own clock (render thread)

    // MIDI: one writer at a time (the host serialises its calls), one reader
    MidiEv mq[MIDIQ];
    mpefold fold{};                  // the audio thread's: the channels made one while MPE is off
    bool mpeOn = false;              // what the engine was told of the MPE switch (the audio thread's)
    vital::Value *mpeCtl = nullptr;  // that switch
    std::atomic<uint32_t> mqW{0}, mqR{0};
    std::atomic<bool> oversampleCheck{false}, panic{false};

    // requests for the io thread
    std::mutex reqMu;
    std::condition_variable reqCv;
    Request req;

    // what the host reads, under infoMu (held only to copy)
    std::mutex infoMu;
    std::vector<Bank> banks;
    int bank = 0, preset = 0;
    std::string presetName = "Init", status = "Starting", error;
    std::shared_ptr<const Heavy> heavy = std::make_shared<Heavy>();
    int userPolyphony = 8;
    std::string file;            // the preset file the sound came from, in the module's folder
    std::vector<float> baseline; // the controls as that file set them (allControls' order)

    // The wavetable library (vivace_wavetables.h) and each oscillator's
    // choice from it: class 0 is the preset's own table, class c > 0 the
    // library's category c - 1 and its table. Under infoMu; a changed choice
    // is applied by the io thread (wtDirty), the engine held.
    wtlib::Library lib;
    std::string libNames; // what the screens list (wt_lib)
    // "From Presets", the last category: every table the preset files on the
    // Push carry (the factory bank's and the player's own), each once. A
    // preset made elsewhere brings its tables in its file; they are
    // choosable for any oscillator here, and never leave the Push.
    struct Harvest {
        std::string name, file;
        int osc = 0;
    };
    std::vector<Harvest> harvested;
    bool harvestedOnce = false; // (the io thread's)
    int wtClass[vital::kNumOscillators] = {}, wtTable[vital::kNumOscillators] = {};
    std::atomic<bool> wtDirty[vital::kNumOscillators] = {};
    json presetTables[vital::kNumOscillators]; // each oscillator's table as the sound brought it (the io thread's)

    // Where each oscillator is in its table as it plays (0..1): its frame
    // knob with every modulation of it (the engine's readouts, as its own
    // editor's 3D view reads them), written after each block. 2: off.
    std::atomic<float> wavePos[vital::kNumOscillators];
    vital::Output *frameMono[vital::kNumOscillators] = {}, *framePoly[vital::kNumOscillators] = {};
    vital::Value *oscOn[vital::kNumOscillators] = {};
    // Every control a modulation route reaches, and where the sound has it
    // now (get_param("live_mod"), Pung's livemod.go): the taps are set with
    // the routes (refresh_heavy, the engine held) and read after each block
    // (the render thread, the engine held); the values are atomics, so the
    // host's get_param never waits.
    static constexpr int kMaxTaps = 64;
    struct Tap {
        int param = -1;
        vital::Output *mono = nullptr, *poly = nullptr;
    };
    Tap taps[kMaxTaps];
    int ntaps = 0; // (the engine held)
    std::atomic<int> modN{0}, modParam[kMaxTaps];
    std::atomic<float> modVal[kMaxTaps];
    std::atomic<bool> modSounding{false}; // a voice sounds: the values move
    // Each oscillator's table as it plays (get_param("wave_play")): every
    // view frame through the spectral morph and the warp, as the engine
    // computes them, at their values with what modulates them (as the
    // synth's own editor draws its table). Made by the io thread while
    // they change; the controls and readouts from resolve_controls.
    struct OscView {
        vital::Value *frame = nullptr, *morphType = nullptr, *morph = nullptr, *distType = nullptr, *dist = nullptr, *phase = nullptr;
        vital::Output *frameM = nullptr, *frameP = nullptr, *morphM = nullptr, *morphP = nullptr, *distM = nullptr, *distP = nullptr,
                      *phaseM = nullptr, *phaseP = nullptr;
    };
    OscView ov[vital::kNumOscillators];
    std::mutex playMu;
    std::string wavePlay; // (playMu)
    std::string playSig;  // (the io thread's)
    unsigned playSeq = 0; // (the io thread's)
    // Assigning modulation (Pung's assign.go): each slot's depth control, the
    // knobs a route may reach, routes waiting for the io thread (a new one
    // or one removed: the engine held), the routes the sound's file brought
    vital::Value *modAmt[vital::kMaxModulationConnections] = {};
    vital::Value *modBip[vital::kMaxModulationConnections] = {}; // a route's polarity: both ways around the knob, or one
    // the rest of a slot's settings: its curve's power, stereo and bypass (made as the synth's own editor makes a
    // route: everything at its default, so a slot used before passes nothing of its old route on: init_slot)
    vital::Value *modPow[vital::kMaxModulationConnections] = {};
    vital::Value *modSt[vital::kMaxModulationConnections] = {};
    vital::Value *modByp[vital::kMaxModulationConnections] = {};
    std::string destJson; // ["key", ...] (resolve_controls)
    std::mutex modMu;
    struct ModOp {
        std::string src, dst; // a route by its source and knob (mod_set) ...
        float amount;         // ... its depth, 0 removing it
        int bip;              // its polarity: -1 the default, 0, 1
        int clear;            // or a slot emptied whatever it holds (mod_clear: 1..64), 0 for none
        bool make;            // a depth of 0 makes the route (or keeps it) instead of removing it ("make": the page)
    };
    std::vector<ModOp> modPending; // (modMu) in the order they came
    std::string baseRoutes;                                              // (infoMu)
};

// A control with what modulates it now, as the synth's editor reads it
// (Wavetable3d::getOutputsTotal): the knob where nothing modulates it (the
// engine then switches its readout off, and the readout keeps an old value),
// the voices' share while one sounds.
float total(const vital::Output *m, const vital::Output *p, const vital::Value *knob, int voices) {
    if (!m || !m->owner || !m->owner->enabled()) return knob ? knob->value() : 0.0f;
    float f = m->trigger_value[0];
    if (voices > 0 && p) f += p->trigger_value[0];
    return f;
}

void set_status(Instance *in, const std::string &s) {
    std::lock_guard<std::mutex> l(in->infoMu);
    in->status = s;
}

std::shared_ptr<const Heavy> heavy_of(Instance *in) {
    std::lock_guard<std::mutex> l(in->infoMu);
    return in->heavy;
}

inline float soft_limit(float v) {
    const float knee = 24576.f, room = 32767.f - knee;
    const float a = v < 0 ? -v : v;
    if (a <= knee) return v;
    const float o = knee + room * std::tanh((a - knee) / room);
    return v < 0 ? -o : o;
}

// ---- parameters: Pung's value <-> the engine's -------------------------------------

const vv::Param *find_param(const char *key, int *idx = nullptr) {
    static const std::unordered_map<std::string, int> map = [] {
        std::unordered_map<std::string, int> m;
        for (int i = 0; i < vv::kNumParams; i++) m.emplace(vv::kParams[i].key, i);
        return m;
    }();
    auto it = map.find(key);
    if (it == map.end()) return nullptr;
    if (idx) *idx = it->second;
    return &vv::kParams[it->second];
}

float to_engine(const vv::Param &p, float x) {
    x = std::max(p.pmin, std::min(p.pmax, x));
    switch (p.kind) {
    case vv::kEnum: return p.lo + std::round(x);
    case vv::kInt: return std::round(x);
    case vv::kPos: return p.lo + (p.hi - p.lo) * (x - p.pmin) / (p.pmax - p.pmin);
    default: return x;
    }
}

float from_engine(const vv::Param &p, float v) {
    switch (p.kind) {
    case vv::kEnum: return std::max(p.pmin, std::min(p.pmax, std::round(v - p.lo)));
    case vv::kInt: return std::max(p.pmin, std::min(p.pmax, std::round(v)));
    case vv::kPos: return p.hi > p.lo ? p.pmin + (p.pmax - p.pmin) * (v - p.lo) / (p.hi - p.lo) : p.pmin;
    default: return v;
    }
}

int filter_type_of(float model, float style) {
    const int m = int(std::round(model)), s = int(std::round(style));
    for (int i = 0; i < vv::kNumFilterTypes; i++)
        if (vv::kFilterTypeModel[i] == m && vv::kFilterTypeStyle[i] == s) return i;
    for (int i = 0; i < vv::kNumFilterTypes; i++)
        if (vv::kFilterTypeModel[i] == m) return i;
    return 0;
}

// Pung's value of parameter i, as text (the engine's controls read as they are)
int param_text(Instance *in, int i, char *buf, int len) {
    const vv::Param &p = vv::kParams[i];
    vital::Value *a = in->ctl[i][0];
    if (!a) return -1;
    if (p.kind == vv::kType) return snprintf(buf, size_t(len), "%d", filter_type_of(a->value(), in->ctl[i][1]->value()));
    if (!strcmp(p.key, "polyphony")) return snprintf(buf, size_t(len), "%d", in->userPolyphony);
    const float x = from_engine(p, a->value());
    if (p.kind == vv::kEnum || p.kind == vv::kInt) return snprintf(buf, size_t(len), "%d", int(x));
    return snprintf(buf, size_t(len), "%.4f", x);
}

void param_set(Instance *in, int i, const char *val) {
    const vv::Param &p = vv::kParams[i];
    vital::Value *a = in->ctl[i][0];
    if (!a) return;
    // An option by its name first: Pung writes Live's values as the option's
    // name, and "1/16" read as a number is 1 (another option); a number only
    // where no name is (2026-11-22, found on Vavra's filter types).
    char *end = nullptr;
    float x = 0;
    int k = -1;
    if (p.list >= 0 && (p.kind == vv::kEnum || p.kind == vv::kType))
        for (int j = 0; j < vv::kListLen[p.list]; j++)
            if (!strcasecmp(vv::kLists[p.list][j], val)) k = j;
    if (k >= 0) {
        x = float(k);
    } else {
        x = strtof(val, &end);
        if (end == val) return; // neither a name nor a number
    }
    if (p.kind == vv::kType) {
        const int t = std::max(0, std::min(vv::kNumFilterTypes - 1, int(std::round(x))));
        a->set(vv::kFilterTypeModel[t]);
        in->ctl[i][1]->set(vv::kFilterTypeStyle[t]);
        return;
    }
    float v = to_engine(p, x);
    if (!strcmp(p.key, "polyphony")) { // within the machine's means, as a loaded sound is (fit_sound)
        v = std::max(1.0f, std::min(float(MEANS.voices), v));
        std::lock_guard<std::mutex> l(in->infoMu);
        in->userPolyphony = int(v);
        in->askedVoices = int(v);
        in->keepAnew = true;
    }
    if (!strcmp(p.key, "oversampling")) v = std::min(v, float(MEANS.oversampling));
    a->set(v);
    if (!strcmp(p.key, "oversampling")) in->oversampleCheck = true;
}

// ---- after a load: what the screens and the state need ----------------------------

const char *source_name(const std::string &s, std::string &tmp) {
    static const std::pair<const char *, const char *> fixed[] = {
        {"velocity", "Velocity"}, {"note", "Note"}, {"note_in_octave", "Octave Note"}, {"aftertouch", "Aftertouch"},
        {"slide", "Slide"}, {"lift", "Lift"}, {"mod_wheel", "Mod Wheel"}, {"pitch_wheel", "Pitch Wheel"},
        {"random", "Voice Random"}, {"stereo", "Stereo"}, {"pitch", "Pitch"}};
    for (auto &f : fixed)
        if (s == f.first) return f.second;
    int n = 0;
    if (sscanf(s.c_str(), "env_%d", &n) == 1) tmp = "Env " + std::to_string(n);
    else if (sscanf(s.c_str(), "lfo_%d", &n) == 1) tmp = "LFO " + std::to_string(n);
    else if (sscanf(s.c_str(), "random_%d", &n) == 1) tmp = "Random " + std::to_string(n);
    else if (sscanf(s.c_str(), "macro_control_%d", &n) == 1) tmp = "Macro " + std::to_string(n);
    else tmp = s;
    return tmp.c_str();
}

std::string dest_name(const std::string &d) {
    if (vital::Parameters::isParameter(d)) {
        int i = -1;
        if (find_param(d.c_str(), &i)) return vv::kParams[i].name;
        return vital::Parameters::getDisplayName(d);
    }
    return d;
}

// An LFO's shape, by the names Pung draws (g.lfo), when it is one of the
// synth's own starting shapes, point for point; else Custom (drawn by hand
// in the sound)
bool same_line(LineGenerator *a, LineGenerator *b) {
    if (a->getNumPoints() != b->getNumPoints() || a->smooth() != b->smooth()) return false;
    for (int i = 0; i < a->getNumPoints(); i++) {
        if (std::fabs(a->getPoint(i).first - b->getPoint(i).first) > 1e-3f) return false;
        if (std::fabs(a->getPoint(i).second - b->getPoint(i).second) > 1e-3f) return false;
        if (std::fabs(a->getPower(i) - b->getPower(i)) > 1e-3f) return false;
    }
    return true;
}

std::string lfo_shape(LineGenerator *g) {
    LineGenerator r(64);
    r.initTriangle();
    if (same_line(g, &r)) return "Triangle";
    r.initSin();
    if (same_line(g, &r)) return "Sine";
    r.initSawUp();
    if (same_line(g, &r)) return "Saw Up";
    r.initSawDown();
    if (same_line(g, &r)) return "Saw Down";
    r.initSquare();
    if (same_line(g, &r)) return "Square";
    return "Custom";
}

// The controls the routes reach, each once, with the engine's readouts of
// them (the engine held).
void set_taps(Instance *in, vital::ModulationConnectionBank &bank) {
    in->modN.store(0);
    vital::output_map &mono = in->synth->eng()->getMonoModulations(), &poly = in->synth->eng()->getPolyModulations();
    int n = 0;
    for (int i = 0; i < vital::kMaxModulationConnections && n < Instance::kMaxTaps; i++) {
        vital::ModulationConnection *c = bank.atIndex(i);
        if (!c || c->source_name.empty() || c->destination_name.empty()) continue;
        int k = -1;
        for (int j = 0; j < vv::kNumParams && k < 0; j++)
            if (vv::kParams[j].kind != vv::kType && c->destination_name == vv::kParams[j].engine) k = j;
        if (k < 0 || !mono.count(c->destination_name)) continue; // not a knob of Pung's (a route's own amount)
        bool dup = false;
        for (int t = 0; t < n; t++) dup = dup || in->taps[t].param == k;
        if (dup) continue;
        in->taps[n].param = k;
        in->taps[n].mono = mono[c->destination_name];
        in->taps[n].poly = poly.count(c->destination_name) ? poly[c->destination_name] : nullptr;
        in->modParam[n].store(k);
        in->modVal[n].store(0);
        n++;
    }
    in->ntaps = n;
    in->modN.store(n);
}

// The io thread, the engine held: everything only a load changes.
void refresh_heavy(Instance *in) {
    Engine &s = *in->synth;
    std::shared_ptr<Heavy> h = std::make_shared<Heavy>();
    json info = json::object();
    info["preset_name"] = s.getPresetName().toStdString();
    info["author"] = s.getAuthor().toStdString();
    info["comments"] = s.getComments().toStdString();
    info["preset_style"] = s.getStyle().toStdString();
    for (int i = 0; i < vital::kNumMacros; i++) info["macro" + std::to_string(i + 1)] = s.getMacroName(i).toStdString();
    h->info = info.dump();
    h->info = h->info.substr(1, h->info.size() - 2); // the members, for patch_info

    // the wavetables, for the screens: 17 frames across each table, 64
    // points a frame, a byte a point (hex)
    std::string w = "{\"tables\":[";
    for (int o = 0; o < vital::kNumOscillators; o++) {
        vital::Wavetable *t = s.getWavetable(o);
        const int nf = t ? t->numFrames() : 0;
        const int k = std::min(17, std::max(1, nf));
        char hdr[64];
        snprintf(hdr, sizeof(hdr), "%s{\"frames\":%d,\"k\":%d,\"w\":\"", o ? "," : "", nf, k);
        w += hdr;
        for (int f = 0; f < k && t; f++) {
            const int fi = k == 1 ? 0 : int(std::lround(double(f) * (nf - 1) / (k - 1)));
            const float *b = t->getBuffer(fi);
            for (int i = 0; i < 64; i++) {
                float v = 0;
                for (int j = 0; j < 32; j++) v += b[i * 32 + j]; // the mean of each 32nd
                v /= 32;
                const int q = std::max(0, std::min(255, int(std::lround(v * 127.0f + 128.0f))));
                char hx[3];
                snprintf(hx, sizeof(hx), "%02x", q);
                w += hx;
            }
        }
        w += "\"}";
    }
    w += "]}";
    h->waveView = w;

    std::string names = "[";
    for (int o = 0; o < vital::kNumOscillators; o++) {
        WavetableCreator *c = s.getWavetableCreator(o);
        names += std::string(o ? "," : "") + "\"" + jesc(c ? c->getName() : "") + "\"";
    }
    h->tables = names + "]";

    std::string r = "[";
    vital::ModulationConnectionBank &bank = s.getModulationBank();
    bool first = true;
    for (int i = 0; i < vital::kMaxModulationConnections; i++) {
        vital::ModulationConnection *c = bank.atIndex(i);
        if (!c || c->source_name.empty() || c->destination_name.empty()) continue;
        std::string tmp;
        char b[400];
        snprintf(b, sizeof(b), "%s{\"i\":%d,\"src\":\"%s\",\"dst\":\"%s\",\"source\":\"%s\",\"dest\":\"%s\"}", first ? "" : ",", i + 1,
                 jesc(c->source_name).c_str(), jesc(c->destination_name).c_str(), jesc(source_name(c->source_name, tmp)).c_str(),
                 jesc(dest_name(c->destination_name)).c_str());
        r += b;
        first = false;
    }
    h->routes = r + "]";
    for (int i = 0; i < vital::kMaxModulationConnections; i++) {
        vital::ModulationConnection *c = bank.atIndex(i);
        if (!c || c->source_name.empty() || c->destination_name.empty()) continue;
        h->mods.emplace_back(i + 1, c->source_name, c->destination_name);
        h->modSig += std::to_string(i + 1) + ":" + c->source_name + ">" + c->destination_name + ";";
    }
    set_taps(in, bank);

    std::string l = "[";
    for (int i = 0; i < vital::kNumLfos; i++) l += std::string(i ? "," : "") + "\"" + lfo_shape(s.getLfoSource(i)) + "\"";
    h->lfoShapes = l + "]";

    std::lock_guard<std::mutex> lk(in->infoMu);
    in->heavy = h;
    in->remoteDirty = true;
}

// A loaded sound within what a Push can play (docs/NATIVE-MODULES.md, Vivace):
// the voices and the oversampling to the machine's means (MEANS).
void fit_sound(Instance *in) {
    vital::control_map &c = in->synth->getControls();
    const int poly = int(std::lround(c["polyphony"]->value()));
    {
        std::lock_guard<std::mutex> l(in->infoMu);
        in->userPolyphony = std::max(1, std::min(MEANS.voices, poly));
        in->askedVoices = in->userPolyphony;
        in->keepAnew = true;
    }
    c["polyphony"]->set(float(std::max(1, std::min(MEANS.voices, poly))));
    if (c["oversampling"]->value() > float(MEANS.oversampling)) c["oversampling"]->set(float(MEANS.oversampling));
    in->synth->checkOversampling();
}

// the engine's controls as they stand: what a state's edits are measured from (io thread, engine held)
void take_baseline(Instance *in) {
    std::vector<float> b(in->allControls.size());
    for (size_t i = 0; i < b.size(); i++) b[i] = in->allControls[i].second->value();
    std::lock_guard<std::mutex> l(in->infoMu);
    in->baseline = b;
}

// warm: a chord rendered unheard for this many blocks, then every voice and every effect's tail let go
// (allSoundsOff resets the effects too): what a sound's first notes need is in memory before anybody plays
// (the engine held by the caller)
void warm(Instance *in, int blocks) {
    AudioSampleBuffer b(2, BLOCK);
    MidiBuffer m;
    const uint8_t notes[] = {48, 55, 60, 64, 67, 72};
    for (uint8_t n : notes) in->synth->eng()->noteOn(n, 0.7f, 0, 0);
    for (int i = 0; i < blocks; i++) in->synth->block(b, m, BLOCK, 0);
    in->synth->eng()->allSoundsOff();
}

bool load_json(Instance *in, const json &j, std::string &err, const json *edits = nullptr) {
    in->soundLoads++;
    const int64_t t0 = now_us();
    bool ok = false;
    in->synth->pauseProcessing(true);
    try {
        ok = in->synth->load(j);
        if (!ok) err = "This preset was made with a newer version of the synth";
    } catch (const std::exception &e) {
        err = std::string("The preset could not be read: ") + e.what();
    }
    if (!ok) {
        try {
            in->synth->loadInitPreset();
        } catch (...) {
        }
    }
    fit_sound(in);
    take_baseline(in);
    { // the routes the file brought: a state names its own only where they differ
        vital::ModulationConnectionBank &bank = in->synth->getModulationBank();
        std::string sig;
        for (int i = 0; i < vital::kMaxModulationConnections; i++) {
            vital::ModulationConnection *c = bank.atIndex(i);
            if (c && !c->source_name.empty() && !c->destination_name.empty())
                sig += std::to_string(i + 1) + ":" + c->source_name + ">" + c->destination_name + ";";
        }
        std::lock_guard<std::mutex> l(in->infoMu);
        in->baseRoutes = sig;
    }
    // each oscillator's table as the sound brought it ("Preset" in the table chooser)
    for (int o = 0; o < vital::kNumOscillators; o++) {
        WavetableCreator *c = in->synth->getWavetableCreator(o);
        in->presetTables[o] = c ? c->stateToJson() : json();
        in->wtDirty[o] = false;
    }
    {
        std::lock_guard<std::mutex> l(in->infoMu);
        for (int o = 0; o < vital::kNumOscillators; o++) in->wtClass[o] = in->wtTable[o] = 0;
    }
    if (edits && edits->is_object()) { // a state's edits, over the sound as its file has it
        vital::control_map &c = in->synth->getControls();
        for (auto it = edits->begin(); it != edits->end(); ++it) {
            auto ci = c.find(it.key());
            if (ci != c.end() && it.value().is_number()) ci->second->set(it.value().get<float>());
        }
        fit_sound(in);
        if (c.count("polyphony") && edits->count("polyphony")) {
            std::lock_guard<std::mutex> l(in->infoMu);
            in->userPolyphony = std::max(1, std::min(MEANS.voices, int(std::lround((*edits)["polyphony"].get<float>()))));
            in->askedVoices = in->userPolyphony;
        }
    }
    refresh_heavy(in);
    // the new sound's first notes find their memory touched, as the first sound's do at the start (warm): a sound
    // changed while playing ran its first blocks slow and dropped out (2026-12-09, on a Move, 0.3 s after a change)
    if (in->ready.load() && MEANS.warmLoad) warm(in, 44100 / 8 / BLOCK);
    in->synth->pauseProcessing(false);
    in->soundLoads--;
    in->loadMs = uint32_t((now_us() - t0) / 1000);
    return ok;
}

bool read_preset(const std::string &file, json &j, std::string &err) {
    std::string text;
    if (!read_sound_text(file, text)) {
        err = "The preset file could not be read";
        return false;
    }
    try {
        j = json::parse(text);
    } catch (const std::exception &e) {
        err = "The preset file is not a preset";
        return false;
    }
    return true;
}

// a file's place in the module's folder, as a state keeps it (the folder
// moves with an update; the place in it does not)
std::string rel_path(Instance *in, const std::string &file) {
    const std::string d = in->dir + "/";
    return file.compare(0, d.size(), d) == 0 ? file.substr(d.size()) : file;
}

void loaded(Instance *in, int bank, int preset, const std::string &name, const std::string &file, const std::string &err) {
    if (err.empty()) {
        in->synth->setPresetName(name); // the name a file has, as the synth's own browser shows it
        std::shared_ptr<Heavy> h = std::make_shared<Heavy>(*heavy_of(in));
        json info = json::parse("{" + h->info + "}");
        info["preset_name"] = name;
        h->info = info.dump();
        h->info = h->info.substr(1, h->info.size() - 2);
        std::lock_guard<std::mutex> l(in->infoMu);
        in->heavy = h;
        in->remoteDirty = true;
    }
    std::lock_guard<std::mutex> l(in->infoMu);
    // A sound from outside the banks (a carried one) is in no place. On a Move the host's own preset list steps
    // through the bank Vivace says it is in, and "no bank" left it nothing to step through (the owner,
    // 2026-12-08: "why can't I change the presets for Vivace on the Move?"): there the bank it was in stays.
    if (bank < 0 && MEANS.remote) {
        bank = in->bank >= 0 && in->bank < int(in->banks.size()) ? in->bank : 0;
        preset = -1;
    }
    in->bank = bank;
    in->preset = preset;
    in->presetName = name;
    in->file = rel_path(in, file);
    in->error = err;
    if (!err.empty()) plog("%s: %s", file.c_str(), err.c_str());
}

// a sound by its path, where it is in no bank (carried/): the bank and place are none
bool load_file(Instance *in, const std::string &file, const json *edits) {
    std::string err;
    json j;
    if (read_preset(file, j, err)) load_json(in, j, err, edits);
    loaded(in, -1, -1, stem(file), file, err);
    return err.empty();
}

void load_state(Instance *in, const std::string &text);

bool load_preset(Instance *in, int bank, int preset, const json *edits = nullptr) {
    std::string file, name;
    {
        std::lock_guard<std::mutex> l(in->infoMu);
        if (bank < 0 || bank >= int(in->banks.size())) return false;
        const Bank &b = in->banks[size_t(bank)];
        if (preset < 0 || preset >= int(b.files.size())) return false;
        file = b.files[size_t(preset)];
        name = b.names[size_t(preset)];
    }
    if (ends_with(file, ".json")) { // the Library: a preset file of the host's, its state with the sound it carries
        std::string text;
        json d;
        if (!read_text(file, text)) return false;
        try {
            d = json::parse(text);
        } catch (...) {
            plog("%s: not a preset file", file.c_str());
            return false;
        }
        json st = d.count("state") ? d["state"] : json();
        if (st.is_string()) {
            try {
                st = json::parse(st.get<std::string>());
            } catch (...) {
                st = json();
            }
        }
        if (!st.is_object()) return false;
        st["bank"] = -1; // (the maker's places mean nothing here: the file, the sound carried, else Init)
        st["preset"] = -1;
        if (!st.count("name") || !st["name"].is_string() || st["name"].get<std::string>().empty()) st["name"] = name;
        load_state(in, st.dump());
        std::lock_guard<std::mutex> l(in->infoMu);
        in->bank = bank;
        in->preset = preset;
        in->remoteDirty = true;
        return true;
    }
    std::string err;
    json j;
    if (read_preset(file, j, err)) load_json(in, j, err, edits);
    loaded(in, bank, preset, name, file, err);
    return err.empty();
}

// the most tables a category offers (osc_N_wt: 0..191, one table a detent:
// Pung's model.go steps an int of up to 191 by one)
constexpr int kMaxTables = 192;

// the class of "From Presets": after the library's categories
int from_presets(const Instance *in) { return int(in->lib.categories.size()) + 1; }

// what the screens list: the library's categories, then From Presets (infoMu held)
void update_names(Instance *in) {
    json j = json::parse(in->lib.names());
    json t = json::array();
    for (const auto &h : in->harvested) t.push_back(h.name + " (" + stem(h.file) + ")");
    j["categories"].push_back({{"name", "From Presets"}, {"tables", t}});
    in->libNames = j.dump();
}

// every table the preset files carry, each once (the io thread's: it reads files)
void harvest(Instance *in) {
    std::vector<std::string> files;
    {
        std::lock_guard<std::mutex> l(in->infoMu);
        for (const Bank &b : in->banks) files.insert(files.end(), b.files.begin(), b.files.end());
    }
    std::vector<Instance::Harvest> out;
    std::unordered_map<size_t, bool> seen;
    for (const std::string &f : files) {
        if (out.size() >= size_t(kMaxTables)) break;
        json j;
        std::string err;
        if (!read_preset(f, j, err) || !j.count("settings") || !j["settings"].count("wavetables")) continue;
        const json &w = j["settings"]["wavetables"];
        for (int o = 0; o < vital::kNumOscillators && o < int(w.size()); o++) {
            if (!w[size_t(o)].is_object()) continue;
            const size_t h = std::hash<std::string>{}(w[size_t(o)].dump());
            if (seen.count(h)) continue;
            seen[h] = true;
            std::string name = w[size_t(o)].value("name", std::string());
            if (name.empty()) name = "Table";
            out.push_back({name, f, o});
        }
    }
    in->harvestedOnce = true;
    std::lock_guard<std::mutex> l(in->infoMu);
    // an oscillator on a table from a sound file keeps that table (its file and
    // oscillator), wherever the new list has it; one whose file is gone goes
    // back to the sound's own table
    for (int o = 0; o < vital::kNumOscillators; o++) {
        if (in->wtClass[o] != from_presets(in) || in->wtTable[o] < 0 || in->wtTable[o] >= int(in->harvested.size())) continue;
        const Instance::Harvest &was = in->harvested[size_t(in->wtTable[o])];
        int now = -1;
        for (size_t i = 0; i < out.size() && now < 0; i++)
            if (out[i].file == was.file && out[i].osc == was.osc) now = int(i);
        if (now >= 0) {
            in->wtTable[o] = now;
        } else {
            in->wtClass[o] = in->wtTable[o] = 0;
            in->wtDirty[o] = true;
            plog("osc %d: its table's sound file is gone: the sound's own table", o + 1);
        }
    }
    in->harvested = out;
    update_names(in);
    plog("from presets: %d tables", int(out.size()));
}

// Oscillator o's table as chosen (wtClass, wtTable): the preset's own, the
// library's, or one from a preset file. The io thread's; it holds the engine
// while the table renders.
void apply_table(Instance *in, int o) {
    int c, t;
    {
        std::lock_guard<std::mutex> l(in->infoMu);
        c = in->wtClass[o];
        t = in->wtTable[o];
    }
    WavetableCreator *cr = in->synth->getWavetableCreator(o);
    if (!cr) return;
    json fromFile; // a table from a preset file (From Presets)
    if (c == from_presets(in)) {
        Instance::Harvest h;
        {
            std::lock_guard<std::mutex> l(in->infoMu);
            if (t < 0 || t >= int(in->harvested.size())) return;
            h = in->harvested[size_t(t)];
        }
        json j;
        std::string err;
        if (!read_preset(h.file, j, err) || !j.count("settings") || !j["settings"].count("wavetables") ||
            h.osc >= int(j["settings"]["wavetables"].size())) {
            plog("osc %d: %s has no table %d any more", o + 1, h.file.c_str(), h.osc + 1);
            return;
        }
        fromFile = j["settings"]["wavetables"][size_t(h.osc)];
    }
    std::vector<float> frames;
    const wtlib::Table *tb = c > 0 && fromFile.is_null() ? in->lib.table(c - 1, t) : nullptr;
    if (c > 0 && fromFile.is_null() && (!tb || !in->lib.read(c - 1, t, frames))) {
        plog("osc %d: no table %d of category %d in the library", o + 1, t, c);
        return;
    }
    in->soundLoads++;
    in->synth->pauseProcessing(true);
    try {
        if (fromFile.is_object()) {
            cr->jsonToState(fromFile);
            cr->render();
        } else if (c > 0) wtlib::apply(cr, tb->name, frames, tb->frames);
        else if (in->presetTables[o].is_object()) {
            cr->jsonToState(in->presetTables[o]);
            cr->render();
        }
    } catch (const std::exception &e) {
        plog("osc %d: the table did not load: %s", o + 1, e.what());
    }
    refresh_heavy(in);
    in->synth->pauseProcessing(false);
    in->soundLoads--;
}

// a choice by category and table name (a state's), else left as it is
void choose_table(Instance *in, int o, const std::string &cat, const std::string &name) {
    int c = 0, t = 0;
    if (cat == "From Presets") { // name: "<table>|<file in the module's folder>|<oscillator>"
        if (!in->harvestedOnce) harvest(in); // a state restored before the first harvest
        const size_t a = name.find('|'), b = name.rfind('|');
        if (a == std::string::npos || b == a) return;
        const std::string rel = name.substr(a + 1, b - a - 1);
        const int osc = atoi(name.c_str() + b + 1);
        std::lock_guard<std::mutex> l(in->infoMu);
        for (size_t i = 0; i < in->harvested.size(); i++)
            if (rel_path(in, in->harvested[i].file) == rel && in->harvested[i].osc == osc) c = from_presets(in), t = int(i);
        if (c == 0) {
            plog("osc %d: no table from %s any more: the preset's own", o + 1, rel.c_str());
            return;
        }
        in->wtClass[o] = c;
        in->wtTable[o] = t;
    } else if (!cat.empty() && cat != "Preset") {
        for (size_t i = 0; i < in->lib.categories.size(); i++)
            if (in->lib.categories[i].name == cat) {
                for (size_t k = 0; k < in->lib.categories[i].tables.size(); k++)
                    if (in->lib.categories[i].tables[k].name == name) c = int(i) + 1, t = int(k);
            }
        if (c == 0) {
            plog("osc %d: the library has no table %s / %s: the preset's own", o + 1, cat.c_str(), name.c_str());
            return;
        }
    }
    if (cat != "From Presets") {
        std::lock_guard<std::mutex> l(in->infoMu);
        in->wtClass[o] = c;
        in->wtTable[o] = t;
    }
    apply_table(in, o);
}

// the state's tables, after its sound ({"tables":[[category, table], ...]})
void state_tables(Instance *in, const json &s) {
    if (!s.count("tables") || !s["tables"].is_array()) return;
    for (int o = 0; o < vital::kNumOscillators && o < int(s["tables"].size()); o++) {
        const json &e = s["tables"][size_t(o)];
        if (e.is_array() && e.size() == 2 && e[0].is_string() && e[1].is_string() && e[0].get<std::string>() != "Preset")
            choose_table(in, o, e[0].get<std::string>(), e[1].get<std::string>());
    }
}

void state_mods(Instance *in, const json &s); // (below: the routes a state names)

// A state Pung kept (docs/NATIVE-MODULES.md, Vivace): {"v":2, file, bank,
// preset, name, gain, edits}. The chain host carries a state of at most 16 KB,
// and a sound with its wavetables is ten times that: so the state names the
// preset file the sound came from (its place in the module's folder) and
// holds every control that differs from it. A file that is gone: its bank
// and number, else the Init sound, with the edits.
// ---- a sound that travels with its preset ----------------------------------------------
//
// A state names its sound by its file (rel_path) and keeps only the edits on top, so that a device's state
// stays small: Live keeps it in the Set, and the chain host restores it through a patch with room for 16 KB.
// A preset that goes to another Pung needs the sound itself, which that Pung may not have (the player's own
// files in presets/). So Pung saves a preset with preset_state: the state and, where it names a file of the
// player's, that file's sound ("sound"). Where such a state arrives and the file is not here, load_state files
// the sound where the state says (under presets/, else presets/Shared/), and the device's state is the small
// one again from then on. Factory sounds come with Vivace and are never carried. (The owner, 2026-12-07: a
// Vivace preset shared on the network named a file only its maker had, and played another sound elsewhere.)

int state_text(Instance *in, char *buf, int len);
void rescan(Instance *in);

void make_dirs(const std::string &dir) {
    for (size_t i = 1; i <= dir.size(); i++)
        if (i == dir.size() || dir[i] == '/') mkdir(dir.substr(0, i).c_str(), 0755);
}

// a name fit for a file: no folders, nothing a file system refuses, not hidden
std::string file_part(std::string n) {
    for (char &c : n)
        if (c == '/' || c == '\\' || c == ':' || c == '*' || c == '?' || c == '"' || c == '<' || c == '>' || c == '|' || (unsigned char)c < 32) c = '_';
    while (!n.empty() && (n[0] == '.' || n[0] == ' ')) n.erase(0, 1);
    while (!n.empty() && (n.back() == ' ' || n.back() == '.')) n.pop_back();
    if (n.size() > 120) n.resize(120);
    return n.empty() ? std::string("Sound") : n;
}

// where a carried sound goes, relative to the module's folder: carried/, never presets/. A sound heard from the
// network before it is taken is not the player's (Pung's word: nothing is written to the library by hearing it),
// and a taken one is the player's as a preset in Pung's store, not as a bank of Vivace's: carried/ is no bank,
// is not offered to the player's other Pungs (their presets bring the sound themselves), and is where a Set
// finds the sound again. The state's own place is kept below it (carried/<its folders>/<its name>.vital) where
// it was under presets/ or carried/, else carried/Shared/<its name>.vital.
std::string sound_place(const std::string &rel, const std::string &name) {
    for (const char *root : {"presets/", "carried/"}) {
        const size_t rl = strlen(root);
        if (rel.compare(0, rl, root) != 0 || !ends_with(rel, ".vital")) continue;
        std::string out = "carried", part;
        bool ok = true;
        size_t a = rl;
        while (a <= rel.size()) {
            size_t e = rel.find('/', a);
            if (e == std::string::npos) e = rel.size();
            part = rel.substr(a, e - a);
            if (part.empty() || part == "." || part == "..") {
                ok = false;
                break;
            }
            out += "/" + file_part(e == rel.size() ? stem(part) : part);
            a = e + 1;
        }
        if (ok && std::count(out.begin(), out.end(), '/') <= 4) return out + ".vital";
    }
    return "carried/Shared/" + file_part(name.empty() ? stem(rel) : name) + ".vital";
}

// files the sound and answers its full path ("" where it could not be written). A file already there with the
// same sound is the one; one with another sound is left alone and the new one gets the next free name.
std::string file_sound(Instance *in, const std::string &rel, const std::string &name, const json &sound) {
    const std::string place = sound_place(rel, name);
    const std::string base = in->dir + "/" + place.substr(0, place.size() - 6); // (without ".vital")
    for (int k = 1; k < 100; k++) {
        const std::string full = k == 1 ? base + ".vital" : base + " " + std::to_string(k) + ".vital";
        json have;
        std::string err;
        struct stat st;
        if (stat(full.c_str(), &st) == 0) {
            if (read_preset(full, have, err) && have == sound) return full;
            continue;
        }
        make_dirs(full.substr(0, full.rfind('/')));
        const std::string tmp = full + ".part";
        FILE *f = fopen(tmp.c_str(), "wb");
        if (!f) {
            plog("%s: cannot write a carried sound there", full.c_str());
            return "";
        }
        const std::string text = sound.dump();
        const bool ok = fwrite(text.data(), 1, text.size(), f) == text.size();
        if (fclose(f) != 0 || !ok || rename(tmp.c_str(), full.c_str()) != 0) {
            remove(tmp.c_str());
            plog("%s: cannot write a carried sound there", full.c_str());
            return "";
        }
        plog("filed a carried sound: %s", rel_path(in, full).c_str());
        return full;
    }
    return "";
}

// preset_state: the state, with the sound it names where that is a file of the player's (presets/). A buffer too
// small for it is answered with its own length, which makes Pung ask again with a bigger one (engine.go, cGet).
int preset_state_text(Instance *in, char *buf, int len) {
    std::vector<char> tmp(65536);
    const int n = state_text(in, tmp.data(), int(tmp.size()));
    if (n < 0) return -1;
    std::string out(tmp.data(), size_t(n));
    std::string file;
    {
        std::lock_guard<std::mutex> l(in->infoMu);
        file = in->file;
    }
    if ((file.compare(0, 8, "presets/") == 0 || file.compare(0, 8, "carried/") == 0) && !out.empty() && out.back() == '}') {
        std::string text;
        if (read_text(in->dir + "/" + file, text)) {
            try {
                const json j = json::parse(text);
                if (j.is_object()) {
                    out.pop_back();
                    out += ",\"sound\":" + j.dump() + "}";
                }
            } catch (...) {
            }
        }
    }
    if (int(out.size()) + 1 > len) return len;
    memcpy(buf, out.data(), out.size());
    buf[out.size()] = 0;
    return int(out.size());
}

void load_state(Instance *in, const std::string &given) {
    std::string text = given;
    if (!expand_pieces(text, std::string())) {
        plog("a state whose sound is stored once, and a piece of it is missing: ignored");
        return;
    }
    json s;
    try {
        s = json::parse(text);
    } catch (...) {
        plog("a state that is not JSON: ignored");
        return;
    }
    // {"preset_file": <a preset file of the host's>}: Pung loading one of the host's presets into this slot whose state
    // is too big for the host's parameter path (schwungslots.go); the file is read here, as the Library bank reads it
    if (s.count("preset_file") && s["preset_file"].is_string()) {
        const std::string f = s["preset_file"].get<std::string>();
        std::string text;
        json d;
        if (ends_with(f, ".json") && f.find("/../") == std::string::npos && read_sound_text(f, text)) {
            try {
                d = json::parse(text);
            } catch (...) {
                d = json();
            }
        }
        json st = d.is_object() && d.count("state") ? d["state"] : json();
        if (st.is_string()) {
            try {
                st = json::parse(st.get<std::string>());
            } catch (...) {
                st = json();
            }
        }
        if (!st.is_object() || st.count("preset_file")) {
            plog("%s: not a preset file of Vivace's", f.c_str());
            return;
        }
        st["bank"] = -1;
        st["preset"] = -1;
        if ((!st.count("name") || !st["name"].is_string()) && d.count("name") && d["name"].is_string()) st["name"] = d["name"];
        load_state(in, st.dump());
        // a file of the host's presets: its place in the Library bank, where the host's list steps from it
        rescan(in);
        auto real = [](const std::string &x) { // (the Library is reached through "..": compared as the paths they are)
            char r[PATH_MAX];
            return realpath(x.c_str(), r) ? std::string(r) : x;
        };
        const std::string rf = real(f);
        std::lock_guard<std::mutex> l(in->infoMu);
        for (size_t b = 0; b < in->banks.size(); b++)
            for (size_t k = 0; k < in->banks[b].files.size(); k++)
                if (in->banks[b].name == "Library" && real(in->banks[b].files[k]) == rf) {
                    in->bank = int(b);
                    in->preset = int(k);
                    in->remoteDirty = true;
                }
        return;
    }
    if (s.count("gain") && s["gain"].is_number()) in->gain = std::max(0.01f, std::min(2.0f, s["gain"].get<float>() / 100.0f));
    int bank = s.value("bank", 0), preset = s.value("preset", 0);
    const json edits = s.count("edits") ? s["edits"] : json::object();
    const std::string rel = s.value("file", std::string());
    const bool carried = s.count("sound") && s["sound"].is_object();
    // the file named, unless the state carries a sound and the file here is another one (a carried sound wins)
    bool local = !rel.empty();
    if (local && carried) {
        json have;
        std::string err;
        local = read_preset(rel[0] == '/' ? rel : in->dir + "/" + rel, have, err) && have == s["sound"];
    }
    if (local) { // the file, wherever the library has it now
        const std::string full = rel[0] == '/' ? rel : in->dir + "/" + rel;
        int fb = -1, fp = -1;
        {
            std::lock_guard<std::mutex> l(in->infoMu);
            for (size_t b = 0; b < in->banks.size() && fb < 0; b++)
                for (size_t k = 0; k < in->banks[b].files.size(); k++)
                    if (in->banks[b].files[k] == full) {
                        fb = int(b);
                        fp = int(k);
                        break;
                    }
        }
        struct stat st;
        if (fb >= 0 || stat(full.c_str(), &st) == 0) { // (in no bank: a carried sound, by its path)
            if (fb >= 0) load_preset(in, fb, fp, &edits);
            else load_file(in, full, &edits);
            state_tables(in, s);
            state_mods(in, s);
            return;
        }
        if (!carried) plog("the state's preset %s is gone: its bank and number, else Init", rel.c_str());
    }
    if (carried) { // the sound itself, carried by a shared preset (preset_state)
        const std::string got = file_sound(in, rel, s.value("name", std::string()), s["sound"]);
        if (!got.empty() && load_file(in, got, &edits)) {
            state_tables(in, s);
            state_mods(in, s);
            return;
        }
    }
    if (load_preset(in, bank, preset, &edits)) {
        state_tables(in, s);
        state_mods(in, s);
        return;
    }
    std::string err;
    in->synth->pauseProcessing(true);
    in->synth->loadInitPreset();
    in->synth->pauseProcessing(false);
    load_json(in, in->synth->save(), err, &edits);
    loaded(in, 0, 0, s.value("name", std::string("Init")), "", "");
    state_tables(in, s);
    state_mods(in, s);
}

void rescan(Instance *in) {
    std::vector<Bank> banks;
    {
        Bank f;
        f.name = "Factory";
        f.dir = in->dir + "/factory";
        read_bank(f);
        banks.push_back(f);
    }
    std::vector<Bank> user;
    add_tree(user, in->dir + "/presets", "Presets", 0);
    banks.insert(banks.end(), user.begin(), user.end());
    if (MEANS.remote) { // the host's preset files for Vivace, by their file names
        Bank lib;
        lib.name = "Library";
        lib.dir = library_dir(in->dir);
        std::vector<std::string> fs;
        if (DIR *d = opendir(lib.dir.c_str())) {
            while (dirent *e = readdir(d)) {
                const std::string n = e->d_name;
                if (n[0] != '.' && ends_with(n, ".json")) fs.push_back(n);
            }
            closedir(d);
        }
        std::sort(fs.begin(), fs.end(), [](const std::string &a, const std::string &c) { return strcasecmp(a.c_str(), c.c_str()) < 0; });
        for (const std::string &f : fs) {
            lib.files.push_back(lib.dir + "/" + f);
            lib.names.push_back(f.substr(0, f.size() - 5));
        }
        if (!lib.files.empty()) banks.push_back(lib);
    }
    std::lock_guard<std::mutex> l(in->infoMu);
    // the sound keeps its place when the list around it changes
    std::string cur;
    if (in->bank >= 0 && in->bank < int(in->banks.size())) cur = in->banks[size_t(in->bank)].name;
    in->banks = banks;
    for (size_t i = 0; i < banks.size(); i++)
        if (banks[i].name == cur) in->bank = int(i);
    in->remoteDirty = true;
}

// ---- the threads ----------------------------------------------------------------------

void remote_write(Instance *in);

// The engine within real time (MEANS.keep). A sound that asks for more than the machine has would drop out for
// as long as it is played. Instead its voices are held to what fits: two fewer at a time (the engine computes
// voices in pairs, so one fewer saves nothing), never under two, for this sound until it changes. They are given
// back, two at a time, when the sound at its limit shows room for two more. What the player set, what the
// screen says and what a state keeps are the player's own number (userPolyphony): only the engine's control
// is lowered. us: what the block just rendered took.
void keep_within(Instance *in, uint32_t us) {
    vital::control_map &c = in->synth->getControls();
    const auto pc = c.find("polyphony");
    if (pc == c.end()) return;
    const int asked = in->askedVoices.load(std::memory_order_relaxed);
    if (in->keepAnew.exchange(false)) { // a new sound, or the player's own number: as asked again
        in->heldVoices.store(0, std::memory_order_relaxed);
        in->load = 0.0f;
        in->sounding = false;
        in->loweredAt = in->roomSince = 0;
        return;
    }
    const int nv = in->voices.load(std::memory_order_relaxed);
    if (nv <= 0) {
        in->sounding = false;
        in->roomSince = 0;
        return;
    }
    const float x = float(us) / (float(BLOCK) * 1e6f / 44100.0f);
    // a note's first block is long by itself (new voices): it starts the average, held to what one block may say
    if (!in->sounding) in->load = std::min(x, 0.8f);
    else in->load += (x - in->load) * 0.1f;
    in->sounding = true;
    const int64_t now = now_us();
    const int held = in->heldVoices.load(std::memory_order_relaxed);
    const int limit = held > 0 ? std::min(held, asked) : asked;
    if (in->load > 0.97f && nv > 2 && now - in->loweredAt > 60000) {
        const int next = std::max(2, (std::min(nv, limit) - 1) & ~1);
        if (next < limit) {
            in->heldVoices.store(next, std::memory_order_relaxed);
            pc->second->set(float(next));
            in->loweredAt = now;
            in->roomSince = 0;
            in->load *= float(next) / float(nv); // what is expected of it, until the blocks say
            plog("held to %d voices: %d took %.0f%% of real time", next, nv, double(x * 100.0f));
        }
        return;
    }
    if (held > 0 && held < asked && nv >= held && in->load * float(held + 2) / float(held) < 0.8f) {
        if (!in->roomSince) in->roomSince = now;
        if (now - in->roomSince > 2000000 && now - in->loweredAt > 5000000) {
            const int next = held + 2 >= asked ? 0 : held + 2;
            in->heldVoices.store(next, std::memory_order_relaxed);
            pc->second->set(float(next > 0 ? next : asked));
            in->roomSince = 0;
            plog("room again: %d voices", next > 0 ? next : asked);
        }
    } else {
        in->roomSince = 0;
    }
}

// One block of the engine into the ring (the render thread's, or the host's call with VIVACE_SYNC); false where the
// engine is held by another thread (a sound going in, a route, a table) and nothing was written. The ring plays on
// meanwhile; a hold longer than the ring runs it dry, and v2_render fades out what was there and the next in.
// (Until 2026-12-09 a block of zeros was written then: a cut in the middle of the sound, a click at every sound
// change and every route made, on every platform; the owner heard it on his Move.)
bool render_one(Instance *in, AudioSampleBuffer &buf, MidiBuffer &midi) {
    const double dt = double(BLOCK) / 44100.0;
    const int64_t t0 = now_us();
    bool heard = false;
    // The rest: a silent engine still works through its effects and its modulation, a quarter of a core on a
    // Move for nothing, on a battery. After two seconds with no voice and nothing to hear it is left alone
    // and silence is written, until a note, a knob or a sound comes. Its clock goes on (in->secs), so an LFO
    // that runs free is where it would have been.
    if (in->touched.exchange(false) || in->mqR.load(std::memory_order_relaxed) != in->mqW.load(std::memory_order_acquire) ||
        in->oversampleCheck.load() || in->panic.load() || in->soundLoads.load() > 0)
        in->quiet = 0;
    // the host's time that passed in silence (v2_render): the engine's clock goes on through it, so an LFO that runs
    // free stands where it would have (a sound change measured as before: 2026-12-09, up to 3.9 dB otherwise)
    if (const uint32_t lost = in->lostFrames.exchange(0, std::memory_order_relaxed)) in->secs += double(lost) / 44100.0;
    const bool rest = MEANS.rest && in->quiet >= uint32_t(2 * 44100 / BLOCK);
    in->resting.store(rest, std::memory_order_relaxed);
    const int mute = SYNC ? 0 : in->mute.load(std::memory_order_acquire);
    if (mute == 2) { // hushed while a sound goes in: silence, the engine left alone (it is being replaced)
        buf.clear();
        heard = true;
    } else if (rest) {
        buf.clear();
        heard = true; // (silence, and meant)
        if (mute == 1) in->mute.store(2, std::memory_order_release);
    } else if (SYNC ? (in->synth->lock(), true) : in->synth->tryLock()) {
        if (in->oversampleCheck.exchange(false)) in->synth->notifyOversamplingChanged();
        if (in->panic.exchange(false)) in->synth->eng()->allNotesOff(0);
        midi.clear();
        // The MPE switch (mpe_enabled): on, every channel is a finger of its own, as the engine reads them; off, the
        // channels are one, and the newest finger's bend, pressure and slide are the sound's (mpefold.h)
        const bool mpe = in->mpeCtl->value() > 0.5f;
        if (mpe != in->mpeOn) {
            in->synth->eng()->allNotesOff(0); // (a key taken on one way is not let go the other)
            in->synth->setMpeEnabled(mpe);
            mpefold_init(&in->fold);
            in->mpeOn = mpe;
        }
        for (uint32_t r = in->mqR.load(std::memory_order_relaxed); r != in->mqW.load(std::memory_order_acquire); r++) {
            const MidiEv &e = in->mq[r & (MIDIQ - 1)];
            if (mpe) {
                midi.addEvent(e.b, e.len, 0);
            } else {
                const uint8_t m[3] = {e.b[0], uint8_t(e.len > 1 ? e.b[1] : 0), uint8_t(e.len > 2 ? e.b[2] : 0)};
                uint8_t out[MPEFOLD_OUT][3];
                const int n = mpefold_msg(&in->fold, m, 0, out);
                for (int i = 0; i < n; i++) {
                    const int st = out[i][0] & 0xf0;
                    midi.addEvent(out[i], st == 0xc0 || st == 0xd0 ? 2 : 3, 0);
                }
            }
            in->mqR.store(r + 1, std::memory_order_release);
        }
        // Live's tempo, and its beat when it plays (a synced LFO
        // or delay follows the song); else the engine's own clock
        if (g_host && g_host->get_bpm) {
            const float bpm = g_host->get_bpm();
            if (bpm > 20 && bpm < 999) in->synth->eng()->setBpm(bpm);
            if (g_host->get_clock_status && g_host->get_beat_position &&
                g_host->get_clock_status() == MOVE_CLOCK_STATUS_RUNNING && bpm > 20)
                in->secs = g_host->get_beat_position() * 60.0 / bpm;
        }
        in->synth->block(buf, midi, BLOCK, in->secs);
        if (mute == 1) { // the sound going out: faded over this block, silence after it
            buf.applyGainRamp(0, BLOCK, 1.0f, 0.0f);
            in->mute.store(2, std::memory_order_release);
        } else if (in->fadeIn.exchange(false)) {
            buf.applyGainRamp(0, BLOCK, 0.0f, 1.0f); // the new sound coming in
        }
        const int nv = in->synth->eng()->getNumActiveVoices();
        in->voices.store(nv, std::memory_order_relaxed);
        // where each oscillator is in its table: the frame with its
        // modulations, as the engine's readouts hold it after the block
        for (int o = 0; o < vital::kNumOscillators; o++) {
            if (!in->frameMono[o] || !in->oscOn[o] || in->oscOn[o]->value() < 0.5f) {
                in->wavePos[o].store(2.0f, std::memory_order_relaxed);
                continue;
            }
            const float f = total(in->frameMono[o], in->framePoly[o], in->ov[o].frame, nv);
            in->wavePos[o].store(std::max(0.0f, std::min(1.0f, f / float(vital::kNumOscillatorWaveFrames - 1))), std::memory_order_relaxed);
        }
        // every modulated control where the sound has it now, in the knob's units
        if (nv > 0)
            for (int t = 0; t < in->ntaps; t++) {
                const Instance::Tap &tp = in->taps[t];
                const float f = total(tp.mono, tp.poly, in->ctl[tp.param][0], nv);
                const vv::Param &pp = vv::kParams[tp.param]; // past its range the engine holds it at the end
                in->modVal[t].store(std::max(pp.pmin, std::min(pp.pmax, from_engine(pp, f))), std::memory_order_relaxed);
            }
        in->modSounding.store(nv > 0, std::memory_order_relaxed);
        in->synth->unlock();
        heard = true;
        if (nv > 0) in->quiet = 0;
    } else {
        in->quiet = 0;
        return false;
    }
    in->secs += dt;
    const float g = in->gain.load(std::memory_order_relaxed) * 0.5f * 32767.0f; // 6 dB of headroom
    const uint32_t w = in->wr.load(std::memory_order_relaxed);
    const float *l = buf.getReadPointer(0), *r = buf.getReadPointer(1);
    int any = 0;
    for (int i = 0; i < BLOCK; i++) {
        const uint32_t k = (w + uint32_t(i)) & (RING - 1);
        in->ring[k * 2] = heard ? int16_t(lrintf(soft_limit(l[i] * g))) : 0;
        in->ring[k * 2 + 1] = heard ? int16_t(lrintf(soft_limit(r[i] * g))) : 0;
        any |= in->ring[k * 2] | in->ring[k * 2 + 1];
    }
    // nothing to hear: every sample given to the host was zero (what is left of a tail is under what the
    // host's 16 bits carry)
    in->quiet = any ? 0 : in->quiet + 1;
    in->wr.store(w + BLOCK, std::memory_order_release);
    const uint32_t us = uint32_t(now_us() - t0);
    in->blockUs.store(us, std::memory_order_relaxed);
    if (heard && in->voices.load(std::memory_order_relaxed) > 0) {
        in->busyUs.fetch_add(us, std::memory_order_relaxed);
        in->busyFrames.fetch_add(uint64_t(BLOCK), std::memory_order_relaxed);
    }
    if (us > in->blockMaxUs.load(std::memory_order_relaxed)) in->blockMaxUs.store(us, std::memory_order_relaxed);
    if (MEANS.keep && !SYNC && heard && !rest) keep_within(in, us); // (not in a test's exact run: it goes by the clock)
    return true;
}

void render_main(Instance *in) {
    pthread_setname_np(pthread_self(), "vivace");
    // Below the host's audio threads (70) and Pung's engine (60), above
    // everything ordinary (docs/NATIVE-MODULES.md, rule 2).
    sched_param sp{};
    sp.sched_priority = 45;
    if (sched_setscheduler(0, SCHED_FIFO, &sp) != 0) plog("no realtime priority for the engine (%s)", strerror(errno));
    FloatVectorOperations::disableDenormalisedNumberSupport();

    AudioSampleBuffer buf(2, BLOCK);
    MidiBuffer midi;
    midi.ensureSize(MIDIQ * 4);
    while (!in->quit.load(std::memory_order_relaxed)) {
        uint32_t fill = in->wr.load(std::memory_order_relaxed) - in->rd.load(std::memory_order_acquire);
        const int64_t tnow = now_us(), miss = in->missAt.load(std::memory_order_relaxed);
        const uint32_t target = (miss && tnow - miss < MISS_DEEP_US) ? uint32_t(AHEAD_DEEP) : uint32_t(AHEAD);
        while (fill < target && !in->quit.load(std::memory_order_relaxed)) {
            if (!render_one(in, buf, midi)) break; // (held elsewhere: tried again shortly)
            fill = in->wr.load(std::memory_order_relaxed) - in->rd.load(std::memory_order_acquire);
        }
        timespec ts;
        clock_gettime(CLOCK_REALTIME, &ts);
        ts.tv_nsec += 2000000;
        if (ts.tv_nsec >= 1000000000) {
            ts.tv_sec++;
            ts.tv_nsec -= 1000000000;
        }
        sem_timedwait(&in->wake, &ts);
    }
}

void resolve_controls(Instance *in) {
    vital::control_map &c = in->synth->getControls();
    for (int i = 0; i < vv::kNumParams; i++) {
        const vv::Param &p = vv::kParams[i];
        if (p.kind == vv::kType) {
            in->ctl[i][0] = c[std::string(p.engine) + "_model"];
            in->ctl[i][1] = c[std::string(p.engine) + "_style"];
        } else {
            auto it = c.find(p.engine);
            in->ctl[i][0] = it == c.end() ? nullptr : it->second;
            if (!in->ctl[i][0]) plog("no control %s", p.engine);
        }
    }
    for (auto &kv : c) in->allControls.emplace_back(kv.first, kv.second);
    for (int i = 0; i < vital::kMaxModulationConnections; i++) {
        auto it = c.find("modulation_" + std::to_string(i + 1) + "_amount");
        in->modAmt[i] = it == c.end() ? nullptr : it->second;
        auto bp = c.find("modulation_" + std::to_string(i + 1) + "_bipolar");
        in->modBip[i] = bp == c.end() ? nullptr : bp->second;
        auto pw = c.find("modulation_" + std::to_string(i + 1) + "_power");
        in->modPow[i] = pw == c.end() ? nullptr : pw->second;
        auto st = c.find("modulation_" + std::to_string(i + 1) + "_stereo");
        in->modSt[i] = st == c.end() ? nullptr : st->second;
        auto by = c.find("modulation_" + std::to_string(i + 1) + "_bypass");
        in->modByp[i] = by == c.end() ? nullptr : by->second;
    }
    vital::output_map &mono = in->synth->eng()->getMonoModulations(), &poly = in->synth->eng()->getPolyModulations();
    for (int o = 0; o < vital::kNumOscillators; o++) {
        const std::string f = "osc_" + std::to_string(o + 1) + "_wave_frame", on = "osc_" + std::to_string(o + 1) + "_on";
        in->frameMono[o] = mono.count(f) ? mono[f] : nullptr;
        in->framePoly[o] = poly.count(f) ? poly[f] : nullptr;
        in->oscOn[o] = c.count(on) ? c[on] : nullptr;
        const std::string pre = "osc_" + std::to_string(o + 1) + "_";
        auto val = [&](const char *k) { return c.count(pre + k) ? c[pre + k] : nullptr; };
        auto mo = [&](const char *k) { return mono.count(pre + k) ? mono[pre + k] : nullptr; };
        auto po = [&](const char *k) { return poly.count(pre + k) ? poly[pre + k] : nullptr; };
        Instance::OscView &v = in->ov[o];
        v.frame = val("wave_frame"), v.morphType = val("spectral_morph_type"), v.morph = val("spectral_morph_amount");
        v.distType = val("distortion_type"), v.dist = val("distortion_amount"), v.phase = val("distortion_phase");
        v.frameM = in->frameMono[o], v.frameP = in->framePoly[o];
        v.morphM = mo("spectral_morph_amount"), v.morphP = po("spectral_morph_amount");
        v.distM = mo("distortion_amount"), v.distP = po("distortion_amount");
        v.phaseM = mo("distortion_phase"), v.phaseP = po("distortion_phase");
        if (!in->frameMono[o]) plog("no readout of %s", f.c_str());
        in->wavePos[o] = 2.0f;
    }
    // the knobs a route may reach: every one the engine has a modulation readout of
    std::string d = "[";
    for (int i = 0; i < vv::kNumParams; i++) {
        const vv::Param &p = vv::kParams[i];
        if (p.kind == vv::kType || p.kind == vv::kEnum || !mono.count(p.engine)) continue;
        d += std::string(d.size() > 1 ? "," : "") + "\"" + p.key + "\"";
    }
    in->destJson = d + "]";
}

// The sources a route can start from, in the order the assign screen offers
// them: what a player reaches for first (Pung's assign.go)
const char *const kModSources[] = {"lfo_1", "lfo_2", "lfo_3", "lfo_4", "env_2", "env_3", "velocity",
                                   "mod_wheel", "aftertouch", "macro_control_1", "macro_control_2", "macro_control_3", "macro_control_4", "note",
                                   "random_1", "random_2", "env_4", "env_5", "env_6", "env_1", "lfo_5",
                                   "lfo_6", "lfo_7", "lfo_8", "random_3", "random_4", "pitch_wheel", "random",
                                   "stereo", "slide", "lift", "note_in_octave"};
bool is_mod_source(const std::string &s) {
    for (const char *k : kModSources)
        if (s == k) return true;
    return false;
}

#define AP(...)                                                                    \
    do {                                                                           \
        if (off < len) off += snprintf(buf + off, size_t(len - off), __VA_ARGS__); \
    } while (0)
// The modulation map (get_param("mod_map")): the sources, the knobs a route
// may reach, every route with its depth (-1..1 of the knob's range)
int mod_map(Instance *in, char *buf, int len) {
    int off = 0;
    AP("{\"sources\":[");
    std::string tmp;
    for (size_t i = 0; i < sizeof(kModSources) / sizeof(kModSources[0]); i++)
        AP("%s{\"id\":\"%s\",\"name\":\"%s\"}", i ? "," : "", kModSources[i], source_name(kModSources[i], tmp));
    AP("],\"dests\":%s,\"routes\":[", in->destJson.empty() ? "[]" : in->destJson.c_str());
    const std::shared_ptr<const Heavy> h = heavy_of(in);
    bool first = true;
    for (const auto &m : h->mods) {
        const int i = std::get<0>(m) - 1;
        const bool ok = i >= 0 && i < vital::kMaxModulationConnections;
        const float a = ok && in->modAmt[i] ? in->modAmt[i]->value() : 0.0f;
        const bool bip = ok && in->modBip[i] && in->modBip[i]->value() > 0.5f;
        AP("%s{\"src\":\"%s\",\"dst\":\"%s\",\"amount\":%.4f,\"bipolar\":%s}", first ? "" : ",", jesc(std::get<1>(m)).c_str(),
           jesc(std::get<2>(m)).c_str(), double(a), bip ? "true" : "false");
        first = false;
    }
    AP("]}");
    return off; // past len: Pung asks again with room for it all (engine.go cGet)
}
#undef AP

// A route from Pung's assign screen (set_param("mod_set")): a depth on a
// route the sound has is a control, set here; a new route or one removed
// goes to the io thread (the engine held)
void mod_set(Instance *in, const char *val) {
    json j;
    try {
        j = json::parse(val);
    } catch (...) {
        return;
    }
    const std::string src = j.value("src", std::string()), dst = j.value("dst", std::string());
    const float a = std::max(-1.0f, std::min(1.0f, j.value("amount", 0.0f)));
    const int bip = j.count("bipolar") && j["bipolar"].is_boolean() ? (j["bipolar"].get<bool>() ? 1 : 0) : -1;
    const bool make = j.count("make") && j["make"].is_boolean() && j["make"].get<bool>(); // (the page's: 0 is a depth, not a removal)
    if (!is_mod_source(src) || in->destJson.find("\"" + dst + "\"") == std::string::npos) return;
    bool queued = false; // a removal or a new route of it waiting for the io thread: this goes behind it, in order
    {
        std::lock_guard<std::mutex> l(in->modMu);
        for (const auto &t : in->modPending) queued = queued || t.clear > 0 || (t.src == src && t.dst == dst);
    }
    if ((a != 0.0f || make) && !queued) {
        for (const auto &m : heavy_of(in)->mods) {
            const int i = std::get<0>(m) - 1;
            if (std::get<1>(m) == src && std::get<2>(m) == dst && i >= 0 && i < vital::kMaxModulationConnections && in->modAmt[i]) {
                in->modAmt[i]->set(a);
                if (bip >= 0 && in->modBip[i]) in->modBip[i]->set(float(bip));
                return;
            }
        }
    }
    {
        std::lock_guard<std::mutex> l(in->modMu);
        in->modPending.push_back({src, dst, a, bip, 0, make});
    }
    in->reqCv.notify_one();
}

// A slot as the synth's own editor leaves a route it makes or removes: a straight curve, and its depth, power,
// polarity, stereo and bypass at their defaults (the engine's disconnect empties the names alone, so a route made
// in a slot used before took over the old route's curve and switches). With the engine held.
void init_slot(Instance *in, int i) {
    if (i < 0 || i >= vital::kMaxModulationConnections) return;
    if (vital::ModulationConnection *c = in->synth->getModulationBank().atIndex(i))
        if (c->modulation_processor && c->modulation_processor->lineMapGenerator()) c->modulation_processor->lineMapGenerator()->initLinear();
    for (vital::Value *v : {in->modAmt[i], in->modPow[i], in->modBip[i], in->modSt[i], in->modByp[i]})
        if (v) v->set(0.0f);
}

// the io thread: the routes waiting, made or removed with the engine held, in the order they came
void apply_mod_sets(Instance *in) {
    std::vector<Instance::ModOp> todo;
    {
        std::lock_guard<std::mutex> l(in->modMu);
        todo.swap(in->modPending);
    }
    if (todo.empty() || !in->synth) return;
    in->synth->pauseProcessing(true);
    for (const auto &t : todo) {
        if (t.clear > 0) { // a slot emptied (the page's remove): whatever route it holds, wherever that leads
            const int i = t.clear - 1;
            vital::ModulationConnection *c = in->synth->getModulationBank().atIndex(i);
            if (c && !c->source_name.empty()) {
                in->synth->disconnectModulation(c);
                init_slot(in, i);
            }
            continue;
        }
        int i = in->synth->getConnectionIndex(t.src, t.dst);
        if (t.amount == 0.0f && !t.make) {
            if (i >= 0) {
                in->synth->disconnectModulation(t.src, t.dst);
                init_slot(in, i);
            }
            continue;
        }
        if (i < 0) {
            in->synth->connectModulation(t.src, t.dst);
            i = in->synth->getConnectionIndex(t.src, t.dst);
            if (i >= 0) init_slot(in, i); // (a new route: nothing of the slot's last one)
        }
        if (i < 0) {
            plog("no free modulation slot for %s > %s", t.src.c_str(), t.dst.c_str());
            continue;
        }
        if (in->modAmt[i]) in->modAmt[i]->set(t.amount);
        if (t.bip >= 0 && in->modBip[i]) in->modBip[i]->set(float(t.bip));
    }
    refresh_heavy(in);
    in->synth->pauseProcessing(false);
}

// A state's routes ("mods": [[slot, source, destination], ...]) over the sound
// as its file has them: each slot made what the state says, the rest emptied
// (the io thread's, after the sound: its depths came with the edits)
void state_mods(Instance *in, const json &s) {
    if (!s.count("mods") || !s["mods"].is_array() || !in->synth) return;
    std::vector<std::pair<std::string, std::string>> want(vital::kMaxModulationConnections);
    for (const json &m : s["mods"])
        if (m.is_array() && m.size() == 3 && m[0].is_number_integer() && m[1].is_string() && m[2].is_string()) {
            const int i = m[0].get<int>() - 1;
            if (i >= 0 && i < vital::kMaxModulationConnections) want[size_t(i)] = {m[1].get<std::string>(), m[2].get<std::string>()};
        }
    in->synth->pauseProcessing(true);
    vital::ModulationConnectionBank &bank = in->synth->getModulationBank();
    for (int i = 0; i < vital::kMaxModulationConnections; i++) {
        vital::ModulationConnection *c = bank.atIndex(i);
        if (!c) continue;
        const auto &w = want[size_t(i)];
        if (c->source_name == w.first && c->destination_name == w.second) continue;
        if (!c->source_name.empty()) in->synth->disconnectModulation(c);
        if (!w.first.empty()) {
            c->resetConnection(w.first, w.second);
            in->synth->connectModulation(c);
        }
    }
    refresh_heavy(in);
    in->synth->pauseProcessing(false);
}

// The tables as the oscillators play them (wave_play), when what shapes them
// changed: 17 frames a table, 64 points a frame, a byte a point in hex (as
// wave_view). The io thread's.
void update_play(Instance *in) {
    if (!in->ready.load() || !in->synth) return;
    using SO = vital::SynthOscillator;
    // scratch of this io thread's own (two Vivaces draw at once: no shared buffer)
    static thread_local vital::FourierTransform transform(vital::WaveFrame::kWaveformBits);
    alignas(16) static thread_local vital::poly_float wave[SO::kSpectralBufferSize];
    const int nv = in->voices.load();
    struct Shape {
        const vital::Wavetable::WavetableData *data;
        int frames, mt, dt;
        float morph, dist, phase;
    } sh[vital::kNumOscillators];
    char hv[32];
    snprintf(hv, sizeof(hv), "%p|", (const void *)heavy_of(in).get()); // a new sound or table: drawn again
    std::string sig = hv;
    for (int o = 0; o < vital::kNumOscillators; o++) {
        const Instance::OscView &v = in->ov[o];
        vital::Wavetable *t = in->synth->getWavetable(o);
        Shape &x = sh[o];
        x.data = t ? t->getAllData() : nullptr;
        x.frames = x.data ? x.data->num_frames : 0;
        x.mt = v.morphType ? int(std::lround(v.morphType->value())) : 0;
        x.dt = v.distType ? int(std::lround(v.distType->value())) : 0;
        x.morph = std::max(0.0f, std::min(1.0f, total(v.morphM, v.morphP, v.morph, nv)));
        x.dist = std::max(0.0f, std::min(1.0f, total(v.distM, v.distP, v.dist, nv)));
        x.phase = total(v.phaseM, v.phaseP, v.phase, nv);
        char b[160];
        snprintf(b, sizeof(b), "%p,%d,%d,%d,%d,%d,%d|", (const void *)x.data, x.frames, x.mt, int(x.morph * 400), x.dt, int(x.dist * 400),
                 int(x.phase * 400));
        sig += b;
    }
    if (sig == in->playSig) return;
    in->playSig = sig;
    std::string w = "{\"seq\":" + std::to_string(++in->playSeq) + ",\"tables\":[";
    for (int o = 0; o < vital::kNumOscillators; o++) {
        const Shape &x = sh[o];
        const int nf = x.frames, k = std::min(17, std::max(1, nf));
        char hdr[64];
        snprintf(hdr, sizeof(hdr), "%s{\"frames\":%d,\"k\":%d,\"w\":\"", o ? "," : "", nf, k);
        w += hdr;
        vital::poly_float mv = x.morph, dv = x.dist;
        SO::setSpectralMorphValues(SO::SpectralMorph(x.mt), &mv, 1, false);
        SO::setDistortionValues(SO::DistortionType(x.dt), &dv, 1, false);
        const vital::poly_int dphase = SO::usesDistortionPhase(SO::DistortionType(x.dt))
                                           ? vital::utils::toInt(vital::poly_float(x.phase) * float(UINT_MAX) - float(INT_MAX))
                                           : vital::poly_int(0);
        for (int f = 0; f < k && x.data; f++) {
            const int fi = k == 1 ? 0 : int(std::lround(double(f) * (nf - 1) / (k - 1)));
            memset(wave, 0, sizeof(wave));
            SO::runSpectralMorph(SO::SpectralMorph(x.mt), mv[0], x.data, fi, wave, &transform);
            const float *buf = reinterpret_cast<const float *>(wave + 1);
            const vital::poly_float spread(0.5f, 1.5f, 2.5f, 3.5f);
            for (int i = 0; i < 64; i += vital::poly_float::kSize) { // (Wavetable3d::warpPhase, at 64 points)
                const vital::poly_float tt = (spread + float(i)) * (1.0f / 64.0f);
                const vital::poly_int ph = vital::utils::toInt(tt * float(UINT_MAX) - float(INT_MAX)) + vital::poly_int(INT_MAX);
                vital::poly_int adj = SO::adjustPhase(SO::DistortionType(x.dt), ph, dv, dphase);
                const vital::poly_float win = SO::getPhaseWindow(SO::DistortionType(x.dt), ph, adj);
                adj += dphase;
                const vital::poly_float val = win * SO::interpolate(buf, adj);
                for (int j = 0; j < vital::poly_float::kSize; j++) {
                    const int q = std::max(0, std::min(255, int(std::lround(val[j] * 127.0f + 128.0f))));
                    char hx[3];
                    snprintf(hx, sizeof(hx), "%02x", q);
                    w += hx;
                }
            }
        }
        w += "\"}";
    }
    w += "]}";
    std::lock_guard<std::mutex> l(in->playMu);
    in->wavePlay = w;
}

// ---- answers prepared ahead (MEANS.remote) ----------------------------------------------
// Schwung serves a parameter request inside the Move's audio callback, one a frame, so an answer that is built
// when asked costs that frame its time: chain_params, ui_hierarchy and value_lists took 0.3 to 2 ms on a fast
// machine and several times that on a Move, the state a fifth of a millisecond, and a sound change asks for them
// (on the owner's Move, 2026-12-08: "clicks whenever I change a sound"). So these are made once, or on the io
// thread when they change, and an answer is a copy.
std::string text_of(const std::function<int(char *, int)> &f) {
    std::string out(size_t(65536), '\0');
    const int n = f(&out[0], int(out.size()));
    out.resize(n > 0 ? size_t(n) : 0);
    return out;
}
int answer_copy(const std::shared_ptr<const std::string> &a, char *buf, int len) {
    if (!a) return -1;
    if (int(a->size()) >= len) return -1;
    memcpy(buf, a->data(), a->size());
    buf[a->size()] = 0;
    return int(a->size());
}
const std::string &constant_answer(int which, const std::string &dir); // chain_params 0, ui_hierarchy 1, value_lists 2
int ui_state_text(Instance *in, char *buf, int len);
void prepare_answers(Instance *in) {
    if (!MEANS.page || !in->ready.load()) return;
    const int64_t now = now_us();
    if (in->stateDirty.exchange(false) || now - in->ansStateAt > 250000) {
        if (MEANS.remote) {
            auto st = std::make_shared<const std::string>(text_of([in](char *b, int l) { return state_text(in, b, l); }));
            std::atomic_store(&in->ansState, st);
        } else { // (the page's fields alone: a Move's are in the state above)
            auto ui = std::make_shared<const std::string>(text_of([in](char *b, int l) { return ui_state_text(in, b, l); }));
            std::atomic_store(&in->ansUi, ui);
        }
        in->ansStateAt = now;
    }
    // (mod_map is not prepared: it carries the routes' amounts as they are, and only Pung's own view asks for it)
}

// hush: before a sound change, the sound that plays is faded out over one block by the render thread, and silence
// is written until unhush; waited for (a block, a few ms) so the load never cuts a sound in the middle. A sound load
// kills the engine's voices and resets its effects at once: without this the output stepped to zero, a click at
// every sound change (heard on the owner's Move, 2026-12-09; on every platform). Not in a test's exact run, and not
// waited for long where no host is pulling blocks.
void hush(Instance *in) {
    if (SYNC || !in->ready.load()) return;
    in->mute.store(1, std::memory_order_release);
    sem_post(&in->wake);
    for (int i = 0; i < 30 && in->mute.load(std::memory_order_acquire) == 1; i++) usleep(1000);
}

void unhush(Instance *in) {
    if (in->mute.exchange(0) != 0) {
        in->fadeIn.store(true);
        sem_post(&in->wake);
    }
}

void io_main(Instance *in) {
    pthread_setname_np(pthread_self(), "vivace-io");
    set_status(in, "Starting the engine");
    try {
        in->synth.reset(new Engine());
        in->mpeCtl = in->synth->getControls()["mpe_enabled"];
        mpefold_init(&in->fold);
        in->synth->loadInitPreset();
    } catch (const std::exception &e) {
        std::lock_guard<std::mutex> l(in->infoMu);
        in->error = std::string("The engine did not start: ") + e.what();
        in->status = "Failed";
        in->loading = 0;
        return;
    }
    resolve_controls(in);
    if (!in->lib.load(in->dir + "/wavetables")) plog("no wavetable library in %s/wavetables", in->dir.c_str());
    {
        std::lock_guard<std::mutex> l(in->infoMu);
        update_names(in);
    }
    rescan(in);
    std::string stamp = library_stamp(in->dir, MEANS.remote);
    Request first;
    {
        std::lock_guard<std::mutex> l(in->reqMu);
        first = in->req;
        in->req = Request();
    }
    set_status(in, "Reading the sound");
    if (first.kind == Request::kState) load_state(in, first.state);
    else load_preset(in, first.kind == Request::kPreset ? first.bank : 0, first.kind == Request::kPreset ? first.preset : 0);
    // the first notes find their memory touched: a chord rendered unheard
    in->synth->pauseProcessing(true);
    warm(in, 44100 / 4 / BLOCK);
    in->synth->pauseProcessing(false);
    in->wr = 0;
    in->rd = 0;
    if (SYNC) {
        in->syncBuf = std::make_unique<AudioSampleBuffer>(2, BLOCK);
        in->syncMidi.ensureSize(MIDIQ * 4);
    } else {
        in->render = std::thread(render_main, in);
    }
    {
        std::lock_guard<std::mutex> l(in->earlyMu); // (one that comes now waits, and is set after these)
        for (const auto &e : in->early) param_set(in, e.first, e.second.c_str());
        if (!in->early.empty()) in->stateDirty = true;
        in->early.clear();
        in->ready = true;
    }
    in->loading = 0;
    set_status(in, "Vivace");
    harvest(in); // (after the sound: the player hears it first)
    if (MEANS.remote) { // (the answers that never change, made before anybody asks)
        constant_answer(0, in->dir);
        constant_answer(1, in->dir);
        constant_answer(2, in->dir);
        prepare_answers(in);
    }
    plog("running: %d banks", int(in->banks.size()));

    int64_t lastScan = now_us();
    while (!in->quit.load()) {
        Request r;
        uint32_t taken = 0;
        {
            std::unique_lock<std::mutex> l(in->reqMu);
            in->reqCv.wait_for(l, std::chrono::milliseconds(40), [&] { // (40 ms: the tables as they play, update_play)
                bool wt = false;
                for (int o = 0; o < vital::kNumOscillators; o++) wt = wt || in->wtDirty[o].load();
                std::lock_guard<std::mutex> ml(in->modMu);
                return in->quit.load() || in->req.kind != Request::kNone || wt || !in->modPending.empty();
            });
            r = std::move(in->req);
            in->req = Request();
            taken = in->asked.load();
        }
        if (in->quit.load()) break;
        if (r.kind == Request::kPreset || r.kind == Request::kState || r.kind == Request::kLibrary) hush(in);
        if (r.kind == Request::kPreset) load_preset(in, r.bank, r.preset);
        else if (r.kind == Request::kState) load_state(in, r.state);
        else if (r.kind == Request::kLibrary) {
            rescan(in);
            int b = -1, n = -1;
            {
                std::lock_guard<std::mutex> l(in->infoMu);
                for (size_t k = 0; k < in->banks.size() && b < 0; k++)
                    if (in->banks[k].name == "Library")
                        for (size_t j = 0; j < in->banks[k].names.size(); j++)
                            if (in->banks[k].names[j] == r.state) {
                                b = int(k);
                                n = int(j);
                                break;
                            }
            }
            if (b >= 0) load_preset(in, b, n);
            else plog("no sound \"%s\" in the Library", r.state.c_str());
        }
        unhush(in);
        if (r.kind != Request::kNone) in->stateDirty = true; // (a new sound: the prepared state follows at once)
        for (int o = 0; o < vital::kNumOscillators; o++) // a table chosen meanwhile
            if (in->wtDirty[o].exchange(false)) apply_table(in, o);
        apply_mod_sets(in);
        remote_write(in);
        prepare_answers(in);
        slow_report(in->dir);
        in->done.store(taken);
        update_play(in);
        if (now_us() - lastScan > 2000000) { // the library, when a folder changed
            lastScan = now_us();
            std::string s = library_stamp(in->dir, MEANS.remote);
            if (s != stamp) {
                stamp = s;
                rescan(in);
                harvest(in);
            }
        }
    }
}

void post(Instance *in, Request r) {
    if (!in->ready.load()) { // (a sound that comes after them is the newer word)
        std::lock_guard<std::mutex> l(in->earlyMu);
        in->early.clear();
    }
    {
        std::lock_guard<std::mutex> l(in->reqMu);
        in->req = std::move(r); // the latest wins: a turn through ten sounds loads the last
        in->asked.fetch_add(1);
    }
    in->syncGo = true;
    in->reqCv.notify_one();
}

// ---- the plugin API ---------------------------------------------------------------------

void *v2_create(const char *module_dir, const char *) {
    Instance *in = new Instance();
    in->dir = module_dir ? module_dir : ".";
    std::call_once(g_pieces_once, [in] { g_pieces = library_dir(in->dir) + "/.pieces"; });
    memset(in->ring, 0, sizeof(in->ring));
    sem_init(&in->wake, 0, 0);
    in->io = std::thread(io_main, in);
    return in;
}

void v2_destroy(void *instance) {
    Instance *in = static_cast<Instance *>(instance);
    if (!in) return;
    in->quit = true;
    in->reqCv.notify_all();
    sem_post(&in->wake);
    if (in->io.joinable()) in->io.join();
    if (in->render.joinable()) in->render.join();
    if (!in->remoteFile.empty()) unlink((in->dir + "/" + in->remoteFile).c_str());
    in->synth.reset();
    sem_destroy(&in->wake);
    delete in;
}

void on_midi_timed(void *instance, const uint8_t *msg, int len, int);
void v2_on_midi(void *instance, const uint8_t *msg, int len, int src) {
    const int64_t t0 = now_us();
    on_midi_timed(instance, msg, len, src);
    slow_note('m', "on_midi", now_us() - t0);
}
void on_midi_timed(void *instance, const uint8_t *msg, int len, int) {
    Instance *in = static_cast<Instance *>(instance);
    if (!in || len < 1 || !in->ready.load()) return;
    const uint8_t st = msg[0] & 0xf0;
    if (st < 0x80 || st == 0xf0) return; // channel messages only
    const int need = (st == 0xc0 || st == 0xd0) ? 2 : 3;
    if (len < need) return;
    const uint32_t w = in->mqW.load(std::memory_order_relaxed);
    if (w - in->mqR.load(std::memory_order_acquire) >= uint32_t(MIDIQ)) return; // full: dropped
    MidiEv &e = in->mq[w & (MIDIQ - 1)];
    e.b[0] = msg[0];
    e.b[1] = msg[1] & 0x7f;
    e.b[2] = need > 2 ? (msg[2] & 0x7f) : 0;
    e.len = uint8_t(need);
    in->mqW.store(w + 1, std::memory_order_release);
    sem_post(&in->wake);
}

// osc_N_wt_class / osc_N_wt: the oscillator (0-based), else -1
int wt_key(const char *key) {
    int n = 0, used = 0;
    if (sscanf(key, "osc_%d_wt%n", &n, &used) != 1 || n < 1 || n > vital::kNumOscillators) return -1;
    const char *rest = key + used;
    return (!*rest || !strcmp(rest, "_class")) ? n - 1 : -1;
}

// the library as chain_params lists it (a probe asks before an instance has
// read it): its categories, and the most tables a category has
const wtlib::Library &library_of(const std::string &dir) {
    static std::mutex mu;
    static std::string at;
    static wtlib::Library lib;
    std::lock_guard<std::mutex> l(mu);
    if (at != dir) {
        lib.load(dir + "/wavetables");
        at = dir;
    }
    return lib;
}

void set_param_timed(void *instance, const char *key, const char *val);
void v2_set_param(void *instance, const char *key, const char *val) {
    const int64_t t0 = now_us();
    set_param_timed(instance, key, val);
    slow_note('s', key, now_us() - t0);
}
void set_param_timed(void *instance, const char *key, const char *val) {
    Instance *in = static_cast<Instance *>(instance);
    if (!in || !key || !val) return;
    in->touched.store(true, std::memory_order_relaxed); // (a resting engine looks again: render_one)
    in->stateDirty.store(true, std::memory_order_relaxed);
    int i = -1;
    if (find_param(key, &i)) {
        if (!in->ready.load()) {
            std::lock_guard<std::mutex> l(in->earlyMu);
            if (!in->ready.load()) {
                in->early[i] = val;
                return;
            }
        }
        param_set(in, i, val);
        return;
    }
    if (!strcmp(key, "state")) {
        Request r;
        r.kind = Request::kState;
        r.state = val;
        post(in, std::move(r));
    } else if (!strcmp(key, "load_library")) { // a sound of the host's presets by its name (the page, after a take)
        if (!MEANS.remote || !*val || strlen(val) > 200) return;
        Request r;
        r.kind = Request::kLibrary;
        r.state = val;
        post(in, std::move(r));
    } else if (!strcmp(key, "ui_set")) {
        // the page's parameters a Move's host is not told of, "key=value;key=value" (above, "what a Move's host
        // is told of"): each is set as a write of its own key would
        if (!in->ready.load()) return;
        char one[96];
        for (const char *p = val; *p;) {
            const char *e = strchr(p, ';');
            const size_t n = e ? size_t(e - p) : strlen(p);
            if (n > 0 && n < sizeof(one)) {
                memcpy(one, p, n);
                one[n] = 0;
                if (char *eq = strchr(one, '=')) {
                    *eq = 0;
                    int k = -1;
                    if (find_param(one, &k)) param_set(in, k, eq + 1);
                }
            }
            if (!e) break;
            p = e + 1;
        }
    } else if (!strcmp(key, "ui_poke")) {
        // (the page's: a write makes a host read the state again; nothing to do here)
    } else if (!strcmp(key, "load")) { // "<bank>:<sound>", both by number: the page's browser, one write a sound
        int b = -1, n = -1;
        if (sscanf(val, "%d:%d", &b, &n) != 2) return;
        Request r;
        r.kind = Request::kPreset;
        {
            std::lock_guard<std::mutex> l(in->infoMu);
            if (b < 0 || b >= int(in->banks.size()) || n < 0 || n >= int(in->banks[size_t(b)].names.size())) return;
            in->bank = b;
            in->preset = n;
            in->presetName = in->banks[size_t(b)].names[size_t(n)];
        }
        r.bank = b;
        r.preset = n;
        post(in, std::move(r));
    } else if (!strcmp(key, "preset")) {
        char *end = nullptr;
        const int n = int(strtol(val, &end, 10));
        if (end == val) return;
        Request r;
        r.kind = Request::kPreset;
        {
            // the list and the name follow the choice at once; the sound
            // follows when the io thread has loaded it
            std::lock_guard<std::mutex> l(in->infoMu);
            r.bank = in->bank;
            if (in->bank >= 0 && in->bank < int(in->banks.size()) && n >= 0 && n < int(in->banks[size_t(in->bank)].names.size())) {
                in->preset = n;
                in->presetName = in->banks[size_t(in->bank)].names[size_t(n)];
            }
        }
        r.preset = n;
        post(in, std::move(r));
    } else if (!strcmp(key, "bank_index") || !strcmp(key, "bank_select") || !strcmp(key, "bank")) {
        int n = -1;
        {
            std::lock_guard<std::mutex> l(in->infoMu);
            for (size_t b = 0; b < in->banks.size(); b++)
                if (in->banks[b].name == val) n = int(b);
        }
        if (n < 0) {
            char *end = nullptr;
            n = int(strtol(val, &end, 10));
            if (end == val) return;
        }
        Request r;
        r.kind = Request::kPreset;
        r.bank = n;
        r.preset = 0; // a bank's first sound, so the list and the sound agree
        post(in, std::move(r));
    } else if (int o = wt_key(key); o >= 0) {
        // osc_N_wt_class: Preset, or a category (by name or number); osc_N_wt: its table
        const bool cls = strstr(key, "_wt_class") != nullptr;
        int n = -1;
        if (cls) {
            if (!strcasecmp(val, "Preset")) n = 0;
            if (!strcasecmp(val, "From Presets")) n = from_presets(in);
            for (size_t i = 0; i < in->lib.categories.size() && n < 0; i++)
                if (!strcasecmp(in->lib.categories[i].name.c_str(), val)) n = int(i) + 1;
        }
        if (n < 0) {
            char *end = nullptr;
            n = int(std::lround(strtod(val, &end)));
            if (end == val) return;
        }
        {
            std::lock_guard<std::mutex> l(in->infoMu);
            if (cls) {
                n = std::max(0, std::min(from_presets(in), n));
                if (n == in->wtClass[o]) return;
                in->wtClass[o] = n;
                in->wtTable[o] = 0; // a category's first table, as a bank's first sound
            } else {
                const int c = in->wtClass[o];
                const int count = c == from_presets(in) ? int(in->harvested.size())
                                  : c > 0                  ? int(in->lib.categories[size_t(c - 1)].tables.size())
                                                           : 1;
                if (count == 0) return;
                n = std::max(0, std::min(count - 1, n));
                if (n == in->wtTable[o]) return;
                in->wtTable[o] = n;
            }
        }
        in->wtDirty[o] = true;
        in->reqCv.notify_one();
    } else if (!strcmp(key, "mod_set")) {
        if (in->ready.load()) mod_set(in, val);
    } else if (!strcmp(key, "mod_amount") || !strcmp(key, "mod_bipolar")) {
        // a route's depth (-1..1) or polarity (0, 1) by its slot ("<slot>,<value>"; the page's matrix): every slot,
        // where the controls the host lists reach the first 16, and whatever knob or control the route leads to
        int slot = 0;
        double x = 0;
        if (in->ready.load() && sscanf(val, "%d,%lf", &slot, &x) == 2 && slot >= 1 && slot <= vital::kMaxModulationConnections) {
            vital::Value *v = key[4] == 'a' ? in->modAmt[slot - 1] : in->modBip[slot - 1];
            if (v) v->set(key[4] == 'a' ? float(std::max(-1.0, std::min(1.0, x))) : (x > 0.5 ? 1.0f : 0.0f));
        }
    } else if (!strcmp(key, "mod_clear")) { // a slot emptied (the page's matrix), by the io thread
        const int slot = atoi(val);
        if (in->ready.load() && slot >= 1 && slot <= vital::kMaxModulationConnections) {
            {
                std::lock_guard<std::mutex> l(in->modMu);
                in->modPending.push_back({std::string(), std::string(), 0.0f, -1, slot, false});
            }
            in->reqCv.notify_one();
        }
    } else if (!strcmp(key, "gain")) {
        in->gain = std::max(0.01f, std::min(2.0f, float(atof(val)) / 100.0f));
    } else if (!strcmp(key, "all_notes_off")) {
        in->panic = true;
    }
}

#define AP(...)                                                                    \
    do {                                                                           \
        if (off < len) off += snprintf(buf + off, size_t(len - off), __VA_ARGS__); \
    } while (0)

// ---- what a Move's host is told of (MEANS.remote) -----------------------------------------------------------
// Schwung's chain host keeps the first 256 parameters a module declares (MAX_CHAIN_PARAMS) and no more. A write
// whose key is not among them - a later parameter, or a key of the page's own - makes it ask for chain_params
// again and parse the whole answer, inside the Move's audio callback: 47 ms on a Move for Vivace's list, where a
// frame is 2.7 ms. Measured on the owner's Move, 2026-12-13 ("as soon as i use the web interface to change sounds
// i am getting drop outs"): a sound change from the page wrote "load" and then "ui_poke" seven times, each a
// dropout of the whole device; a declared parameter up to the 254th cost nothing, the 262nd 47 ms. The same holds
// for a knob of the Move's own pages past the 254th.
//
// So on a Move Vivace declares 256 at most, on purpose: the keys a host or the page writes that are no parameter
// (kMoveControls), each oscillator's two table keys, and the parameters of the pages the Move's own screen keeps
// (kMovePages: 239 of the 444, the pages a player turns by hand). The page reaches every other parameter through
// ONE declared key, "ui_set" ("key=value;key=value"), so the host never meets a key it does not know; what the
// host knows the page writes by its own key, so that the host's modulation and step locks follow it (ui_nat in the
// state says which). cp_asks in debug_info counts how often the host asked for chain_params: a test holds it
// still while every key the page can write is written (the one that would have caught this).
const char *const kMoveControls[] = {"ui_poke", "ui_set", "load", "load_library", "mod_set", "mod_amount", "mod_bipolar",
                                      "mod_clear", "bank_select"};
const char *const kMovePages[] = {"Play", "Osc 1", "Osc 2", "Osc 3", "Sources", "Filter 1", "Filter 2", "Env 1", "Env 2", "Env 3",
                                   "LFO 1", "LFO 2", "Chorus", "Delay", "Reverb", "Osc 1 Shape", "Osc 2 Shape", "Osc 3 Shape",
                                   "Osc 1 Unison", "Osc 2 Unison", "Osc 3 Unison", "Filter 1 +", "LFO 3", "LFO 4", "Distortion",
                                   "EQ", "Flanger", "Phaser", "Matrix 1-8", "Voice"};
const int kHostKnows = 256; // Schwung's MAX_CHAIN_PARAMS
std::atomic<uint32_t> g_cpAsks{0};
bool move_page(int i) {
    for (const char *l : kMovePages)
        if (!strcmp(vv::kPages[i].label, l)) return true;
    return false;
}
// native: for each parameter, whether a Move's host is told of it (made once)
const std::vector<bool> &move_native() {
    static const std::vector<bool> made = [] {
        std::vector<bool> n(size_t(vv::kNumParams), false);
        // preset, gain, the controls and the six table keys come first and are never the ones left out
        int room = kHostKnows - 2 - int(sizeof(kMoveControls) / sizeof(kMoveControls[0])) - 2 * vital::kNumOscillators;
        for (int pg = 0; pg < vv::kNumPages; pg++) {
            if (!move_page(pg)) continue;
            for (const char *k : vv::kPages[pg].keys) {
                if (!k) continue;
                for (int i = 0; i < vv::kNumParams; i++)
                    if (!strcmp(vv::kParams[i].key, k) && !n[size_t(i)] && room > 0) n[size_t(i)] = true, room--;
            }
        }
        return n;
    }();
    return made;
}
bool page_fits_move(int pg) { // every knob of it is one the host is told of
    if (!move_page(pg)) return false;
    const std::vector<bool> &n = move_native();
    for (const char *k : vv::kPages[pg].keys) {
        if (!k) continue;
        bool known = false;
        for (int i = 0; i < vv::kNumParams; i++)
            if (!strcmp(vv::kParams[i].key, k)) known = n[size_t(i)];
        if (!known) return false;
    }
    return true;
}

int chain_params(const std::string &dir, char *buf, int len) {
    int off = 0;
    const bool move = MEANS.remote;
    AP("[{\"key\":\"preset\",\"name\":\"Sound\",\"type\":\"int\",\"min\":0,\"max\":1023}");
    AP(",{\"key\":\"gain\",\"name\":\"Output Gain\",\"type\":\"int\",\"min\":1,\"max\":200,\"unit\":\"%%\"}");
    if (move) { // the keys that are no parameter, declared so that a write of one is a key the host knows
        for (const char *k : kMoveControls) AP(",{\"key\":\"%s\",\"name\":\"%s\",\"type\":\"int\",\"min\":0,\"max\":2147483647}", k, k);
        const wtlib::Library &lib0 = library_of(dir);
        for (int o = 1; o <= vital::kNumOscillators; o++) {
            AP(",{\"key\":\"osc_%d_wt_class\",\"name\":\"Osc %d Table Type\",\"short\":\"Type\",\"type\":\"enum\",\"selector\":true,\"options\":[\"Preset\"", o, o);
            for (const auto &c : lib0.categories) AP(",\"%s\"", jesc(c.name).c_str());
            AP(",\"From Presets\"]}");
            AP(",{\"key\":\"osc_%d_wt\",\"name\":\"Osc %d Table\",\"short\":\"Table\",\"type\":\"int\",\"min\":0,\"max\":%d}", o, o, kMaxTables - 1);
        }
    }
    for (int i = 0; i < vv::kNumParams; i++) {
        if (move && !move_native()[size_t(i)]) continue;
        const vv::Param &p = vv::kParams[i];
        AP(",{\"key\":\"%s\",\"name\":\"%s\",\"short\":\"%s\"", p.key, jesc(p.name).c_str(), jesc(p.short_).c_str());
        switch (p.kind) {
        case vv::kEnum:
        case vv::kType:
            AP(",\"type\":\"enum\",\"options\":[");
            for (int j = 0; j < vv::kListLen[p.list]; j++) AP("%s\"%s\"", j ? "," : "", jesc(vv::kLists[p.list][j]).c_str());
            AP("]}");
            break;
        case vv::kInt:
            AP(",\"type\":\"int\",\"min\":%d,\"max\":%d", int(p.pmin), int(p.pmax));
            if (p.unit[0]) AP(",\"unit\":\"%s\"", p.unit);
            if (p.list >= 0) AP(",\"value_labels\":\"L%d\"", p.list);
            AP("}");
            break;
        case vv::kPos:
            AP(",\"type\":\"float\",\"min\":%g,\"max\":%g,\"value_labels\":\"L%d\"}", p.pmin, p.pmax, p.list);
            break;
        default:
            AP(",\"type\":\"float\",\"min\":%g,\"max\":%g,\"display_format\":\"%%.0f\"}", p.pmin, p.pmax);
        }
    }
    // each oscillator's table from the library (after every other: a Set's
    // automation keeps its place, Pung's stablelayout.go; on a Move they are among the first, above)
    const wtlib::Library &lib = library_of(dir);
    for (int o = 1; o <= (move ? 0 : vital::kNumOscillators); o++) {
        AP(",{\"key\":\"osc_%d_wt_class\",\"name\":\"Osc %d Table Type\",\"short\":\"Type\",\"type\":\"enum\",\"selector\":true,\"options\":[\"Preset\"", o, o);
        for (const auto &c : lib.categories) AP(",\"%s\"", jesc(c.name).c_str());
        AP(",\"From Presets\"]}");
        // a fixed range: a preset folder that grows must not change the parameter
        AP(",{\"key\":\"osc_%d_wt\",\"name\":\"Osc %d Table\",\"short\":\"Table\",\"type\":\"int\",\"min\":0,\"max\":%d}", o, o, kMaxTables - 1);
    }
    AP("]");
    return off < len ? off : -1;
}

int value_lists(char *buf, int len) {
    std::vector<bool> used(sizeof(vv::kListLen) / sizeof(vv::kListLen[0]));
    for (int i = 0; i < vv::kNumParams; i++)
        if ((vv::kParams[i].kind == vv::kPos || vv::kParams[i].kind == vv::kInt) && vv::kParams[i].list >= 0)
            used[size_t(vv::kParams[i].list)] = true;
    int off = 0;
    AP("{");
    bool first = true;
    for (size_t l = 0; l < used.size(); l++) {
        if (!used[l]) continue;
        AP("%s\"L%d\":[", first ? "" : ",", int(l));
        first = false;
        for (int j = 0; j < vv::kListLen[l]; j++) AP("%s\"%s\"", j ? "," : "", jesc(vv::kLists[l][j]).c_str());
        AP("]");
    }
    AP("}");
    return off < len ? off : -1;
}

int ui_hierarchy(char *buf, int len) {
    int off = 0;
    auto knobs = [&](const vv::Page &pg) {
        AP("[");
        bool f = true;
        for (const char *k : pg.keys)
            if (k) {
                AP("%s\"%s\"", f ? "" : ",", k);
                f = false;
            }
        AP("]");
    };
    AP("{\"modes\":null,\"levels\":{\"root\":{\"list_param\":\"preset\",\"count_param\":\"preset_count\","
       "\"name_param\":\"preset_name\",\"children\":null,\"knobs\":");
    knobs(vv::kPages[0]);
    AP(",\"params\":[{\"level\":\"banks\",\"label\":\"Bank\"}");
    // (a Move's own screen: the pages whose every knob its host is told of, move_native; the rest are the page's)
    auto shown = [](int i) { return !MEANS.remote || page_fits_move(i); };
    for (int i = 1; i < vv::kNumPages; i++)
        if (shown(i)) AP(",{\"level\":\"p%d\",\"label\":\"%s\"}", i, vv::kPages[i].label);
    for (int o = 1; o <= vital::kNumOscillators; o++) AP(",{\"level\":\"wt%d\",\"label\":\"Osc %d Table\"}", o, o);
    AP(",{\"level\":\"out\",\"label\":\"Output\"}]}");
    AP(",\"banks\":{\"label\":\"Bank\",\"items_param\":\"bank_list\",\"select_param\":\"bank_select\","
       "\"navigate_to\":\"root\",\"children\":null,\"knobs\":[],\"params\":[]}");
    for (int i = 1; i < vv::kNumPages; i++) {
        if (!shown(i)) continue;
        AP(",\"p%d\":{\"label\":\"%s\",\"children\":null,\"knobs\":", i, vv::kPages[i].label);
        knobs(vv::kPages[i]);
        AP(",\"params\":[");
        bool f = true;
        for (const char *k : vv::kPages[i].keys)
            if (const vv::Param *p = k ? find_param(k) : nullptr) {
                AP("%s{\"key\":\"%s\",\"label\":\"%s\"}", f ? "" : ",", k, jesc(p->name).c_str());
                f = false;
            }
        AP("]}");
    }
    for (int o = 1; o <= vital::kNumOscillators; o++)
        AP(",\"wt%d\":{\"label\":\"Osc %d Table\",\"children\":null,\"knobs\":[\"osc_%d_wt_class\",\"osc_%d_wt\"],"
           "\"params\":[{\"key\":\"osc_%d_wt_class\",\"label\":\"Osc %d Table Type\"},{\"key\":\"osc_%d_wt\",\"label\":\"Osc %d Table\"}]}",
           o, o, o, o, o, o, o, o);
    AP(",\"out\":{\"label\":\"Output\",\"children\":null,\"knobs\":[\"gain\"],"
       "\"params\":[{\"key\":\"gain\",\"label\":\"Output Gain\"}]}}}");
    return off < len ? off : -1;
}

const std::string &constant_answer(int which, const std::string &dir) {
    static std::mutex mu;
    static std::string made[3];
    static bool have[3] = {false, false, false};
    std::lock_guard<std::mutex> l(mu);
    if (!have[which]) {
        if (which == 0) made[0] = text_of([&dir](char *b, int n) { return chain_params(dir, b, n); });
        else if (which == 1) made[1] = text_of([](char *b, int n) { return ui_hierarchy(b, n); });
        else made[2] = text_of([](char *b, int n) { return value_lists(b, n); });
        have[which] = true;
    }
    return made[which];
}
int constant_copy(int which, const std::string &dir, char *buf, int len) {
    const std::string &a = constant_answer(which, dir);
    if (a.empty() || int(a.size()) >= len) return -1;
    memcpy(buf, a.data(), a.size());
    buf[a.size()] = 0;
    return int(a.size());
}

// The page's fields (MEANS.page), after `off` in buf: every control's value as one field, in vv::kParams' order, with
// which file holds what only a load changes (remote_write), how often that was written, whether a sound is on its
// way in, and every route's depth. On a Move they are part of the state, since Schwung hands a page the state's
// fields and nothing else; elsewhere they are answered as "ui_state" (Pung's page adds its fields to the state's),
// never in the state a host saves: ui_dbg changes with every reading, and a state that did would make every sound
// look edited and every preset saved from it another one.
int page_fields(Instance *in, char *buf, int len, int off) {
    // ui_dbg: how it runs here, for the page's head and for whoever looks into a complaint: the dropouts so far,
    // the longest block since the last reading (us), the engine's share of real time while a voice sounds (%),
    // the frames the host takes at a time, the fewest it found ready since the last reading, and how many are kept
    const uint64_t bf = in->busyFrames.load(), bu = in->busyUs.load();
    const uint32_t mf = in->minFill.exchange(0xffffffffu);
    if (MEANS.remote) { // which parameters the host is told of, in vv::kParams' order: the page writes the others through ui_set
        AP(",\"ui_nat\":\"");
        const std::vector<bool> &n = move_native();
        for (int i = 0; i < vv::kNumParams; i++) AP("%c", n[size_t(i)] ? '1' : '0');
        AP("\"");
    }
    AP(",\"ui_rev\":%u,\"ui_busy\":%d,\"ui_held\":%d,\"ui_file\":\"%s\",\"ui_dbg\":\"%u,%u,%d,%u,%d,%d\",\"ui\":\"", in->remoteRev.load(),
       in->loading.load() || in->soundLoads.load() > 0 || in->done.load() != in->asked.load() ? 1 : 0, in->heldVoices.load(),
       jesc(in->remoteFile).c_str(), in->underruns.load(), in->blockMaxUs.exchange(0),
       bf ? int(100.0 * double(bu) / (double(bf) * 1e6 / 44100.0)) : 0, in->hostFrames.load(), mf == 0xffffffffu ? -1 : int(mf), AHEAD);
    char one[32];
    for (int i = 0; i < vv::kNumParams; i++) {
        if (param_text(in, i, one, sizeof(one)) < 0) one[0] = 0;
        // (a position reads as 12.0000: the page needs no more than a hundredth)
        if (char *dot = strchr(one, '.')) {
            char *end = dot + strlen(dot) - 1;
            if (end > dot + 2) end = dot + 2, end[1] = 0;
            while (end > dot && *end == '0') *end-- = 0;
            if (end == dot) *end = 0;
        }
        AP("%s%s", i ? "," : "", one);
    }
    AP("\"");
    // every route's depth and polarity, by slot (the controls above reach the first 16 slots; a sound may fill all
    // 64): "<slot>:<depth -1..1>[:1 where both ways];..." (at most 64 x 11 bytes: the edits above leave room for it)
    AP(",\"ui_mod\":\"");
    {
        const std::shared_ptr<const Heavy> h = heavy_of(in);
        bool first = true;
        for (const auto &m : h->mods) {
            const int i = std::get<0>(m) - 1;
            if (i < 0 || i >= vital::kMaxModulationConnections) continue;
            AP("%s%d:%.2f%s", first ? "" : ";", i + 1, in->modAmt[i] ? double(in->modAmt[i]->value()) : 0.0,
               in->modBip[i] && in->modBip[i]->value() > 0.5f ? ":1" : "");
            first = false;
        }
    }
    AP("\"");
    return off;
}

// The page's fields as an object of their own ("ui_state"): prepared by the io thread (prepare_answers)
int ui_state_text(Instance *in, char *buf, int len) {
    int off = snprintf(buf, size_t(len), "{\"page\":1");
    off = page_fields(in, buf, len, off);
    if (off < len) off += snprintf(buf + off, size_t(len - off), "}");
    return off < len ? off : -1;
}

// The state: the preset file the sound came from and every control that
// differs from it (load_state: at most 16 KB, the chain host's limit).
int state_text(Instance *in, char *buf, int len) {
    std::vector<float> base;
    int bank, preset, poly;
    std::string file, name;
    {
        std::lock_guard<std::mutex> l(in->infoMu);
        base = in->baseline;
        bank = in->bank;
        preset = in->preset;
        poly = in->userPolyphony;
        file = in->file;
        name = in->presetName;
    }
    int off = 0;
    AP("{\"v\":2,\"file\":\"%s\",\"bank\":%d,\"preset\":%d,\"name\":\"%s\",\"gain\":%d,\"edits\":{", jesc(file).c_str(), bank, preset,
       jesc(name).c_str(), int(std::lround(in->gain.load() * 100)));
    bool first = true;
    for (size_t i = 0; i < in->allControls.size() && off < (MEANS.remote ? 10300 : 15000); i++) {
        const auto &c = in->allControls[i];
        const float v = c.first == "polyphony" ? float(poly) : c.second->value();
        if (i < base.size() && std::fabs(v - base[i]) <= 1e-6f * std::max(1.0f, std::fabs(v))) continue;
        AP("%s\"%s\":%.7g", first ? "" : ",", c.first.c_str(), double(v));
        first = false;
    }
    AP("},\"tables\":[");
    for (int o = 0; o < vital::kNumOscillators; o++) {
        int c, t;
        {
            std::lock_guard<std::mutex> l(in->infoMu);
            c = in->wtClass[o];
            t = in->wtTable[o];
        }
        Instance::Harvest h;
        bool fp = false;
        if (c == from_presets(in)) {
            std::lock_guard<std::mutex> l(in->infoMu);
            if (t >= 0 && t < int(in->harvested.size())) h = in->harvested[size_t(t)], fp = true;
        }
        const wtlib::Table *tb = c > 0 && !fp ? in->lib.table(c - 1, t) : nullptr;
        if (fp)
            AP("%s[\"From Presets\",\"%s|%s|%d\"]", o ? "," : "", jesc(h.name).c_str(), jesc(rel_path(in, h.file)).c_str(), h.osc);
        else if (tb) AP("%s[\"%s\",\"%s\"]", o ? "," : "", jesc(in->lib.categories[size_t(c - 1)].name).c_str(), jesc(tb->name).c_str());
        else AP("%s[\"Preset\",\"\"]", o ? "," : "");
    }
    AP("]");
    { // the routes, where they are not the file's (assigned on Pung's screen)
        const std::shared_ptr<const Heavy> h = heavy_of(in);
        std::string base;
        {
            std::lock_guard<std::mutex> l(in->infoMu);
            base = in->baseRoutes;
        }
        if (h->modSig != base) {
            AP(",\"mods\":[");
            bool first = true;
            for (const auto &m : h->mods) {
                AP("%s[%d,\"%s\",\"%s\"]", first ? "" : ",", std::get<0>(m), jesc(std::get<1>(m)).c_str(), jesc(std::get<2>(m)).c_str());
                first = false;
            }
            AP("]");
        }
    }
    if (MEANS.remote) off = page_fields(in, buf, len, off); // (Schwung hands a page the state's fields and nothing else)
    AP("}");
    return off < len ? off : -1;
}

// What only a load changes, for the page (MEANS.page): the sound's info, the wavetables' frames, the LFO shapes,
// the routes, the tables' names, and every bank with its sounds, as one file of this instance's under remote/
// (the host serves a module's files to its page; it answers no question of the page's). Written by the io
// thread when one of them changed, under a temporary name first.
void remote_write(Instance *in) {
    if (!MEANS.page || !in->remoteDirty.exchange(false)) return;
    const std::shared_ptr<const Heavy> h = heavy_of(in);
    std::string o = "{\"info\":{" + h->info + "},\"wave\":" + (h->waveView.empty() ? "null" : h->waveView) +
                    ",\"lfos\":" + (h->lfoShapes.empty() ? "null" : h->lfoShapes) + ",\"routes\":" + (h->routes.empty() ? "null" : h->routes) +
                    ",\"tables\":" + (h->tables.empty() ? "null" : h->tables);
    { // what a route may start from (in the order the assign screen offers them) and the knobs it may reach
        std::string ms = "[", tmp;
        for (size_t i = 0; i < sizeof(kModSources) / sizeof(kModSources[0]); i++)
            ms += std::string(i ? "," : "") + "[\"" + kModSources[i] + "\",\"" + jesc(source_name(kModSources[i], tmp)) + "\"]";
        o += ",\"mod_sources\":" + ms + "],\"mod_dests\":" + (in->destJson.empty() ? std::string("[]") : in->destJson);
    }
    {
        std::lock_guard<std::mutex> l(in->infoMu);
        o += ",\"wt_lib\":" + (in->libNames.empty() ? std::string("null") : in->libNames);
        o += ",\"bank\":" + std::to_string(in->bank) + ",\"preset\":" + std::to_string(in->preset) + ",\"banks\":[";
        for (size_t b = 0; b < in->banks.size(); b++) {
            o += std::string(b ? "," : "") + "{\"name\":\"" + jesc(in->banks[b].name) + "\",\"sounds\":[";
            for (size_t k = 0; k < in->banks[b].names.size(); k++) o += std::string(k ? "," : "") + "\"" + jesc(in->banks[b].names[k]) + "\"";
            o += "]}";
        }
        o += "]";
    }
    const uint32_t rev = in->remoteRev.load() + 1;
    o += ",\"rev\":" + std::to_string(rev) + "}";
    if (in->remoteFile.empty()) {
        static std::atomic<int> made{0};
        char n[64];
        snprintf(n, sizeof(n), "remote/live-%d-%d.json", int(getpid()), made.fetch_add(1));
        in->remoteFile = n;
        mkdir((in->dir + "/remote").c_str(), 0755);
        // what an earlier run of the host left: no instance of this one writes them
        if (DIR *d = opendir((in->dir + "/remote").c_str())) {
            char mine[32];
            snprintf(mine, sizeof(mine), "live-%d-", int(getpid()));
            while (dirent *e = readdir(d)) {
                const std::string f = e->d_name;
                if (f.compare(0, 5, "live-") == 0 && f.compare(0, strlen(mine), mine) != 0) unlink((in->dir + "/remote/" + f).c_str());
            }
            closedir(d);
        }
    }
    const std::string full = in->dir + "/" + in->remoteFile, tmp = full + ".tmp";
    if (FILE *f = fopen(tmp.c_str(), "wb")) {
        const bool ok = fwrite(o.data(), 1, o.size(), f) == o.size();
        fclose(f);
        if (ok && rename(tmp.c_str(), full.c_str()) == 0) {
            in->remoteRev.store(rev);
            return;
        }
    }
    unlink(tmp.c_str());
    plog("%s: cannot write the page's file there", full.c_str());
}

int get_param_timed(void *instance, const char *key, char *buf, int len);
int v2_get_param(void *instance, const char *key, char *buf, int len) {
    const int64_t t0 = now_us();
    const int n = get_param_timed(instance, key, buf, len);
    slow_note('g', key, now_us() - t0);
    return n;
}
int get_param_timed(void *instance, const char *key, char *buf, int len) {
    Instance *in = static_cast<Instance *>(instance);
    if (!in || !key || !buf || len <= 0) return -1;
    int i = -1;
    if (find_param(key, &i)) return in->ready.load() ? param_text(in, i, buf, len) : -1;
    if (!strcmp(key, "debug_info"))
        return snprintf(buf, size_t(len), "underruns=%u block_us=%u block_max_us=%u fill=%u voices=%d load_ms=%u busy_us=%llu busy_frames=%llu rest=%d held=%d cp_asks=%u calls=%u",
                        in->underruns.load(), in->blockUs.load(), in->blockMaxUs.exchange(0), in->wr.load() - in->rd.load(),
                        in->voices.load(), in->loadMs.load(), (unsigned long long)in->busyUs.load(),
                        (unsigned long long)in->busyFrames.load(), in->resting.load() ? 1 : 0, in->heldVoices.load(),
                        g_cpAsks.load(), g_calls.load());
    if (!strcmp(key, "live_voices")) return snprintf(buf, size_t(len), "%d", in->voices.load());
    if (!strcmp(key, "chain_params")) {
        g_cpAsks.fetch_add(1, std::memory_order_relaxed);
        return MEANS.remote ? constant_copy(0, in->dir, buf, len) : chain_params(in->dir, buf, len);
    }
    // (the keys of kMoveControls are declared so that a Move's host knows them as keys; they hold nothing to read, and
    // are answered as before, with nothing: a host that keeps what it can read of a module - a scene - keeps none of them)
    if (int o = wt_key(key); o >= 0) {
        std::lock_guard<std::mutex> l(in->infoMu);
        return snprintf(buf, size_t(len), "%d", strstr(key, "_wt_class") ? in->wtClass[o] : in->wtTable[o]);
    }
    if (!strcmp(key, "wt_lib")) {
        std::lock_guard<std::mutex> l(in->infoMu);
        return snprintf(buf, size_t(len), "%s", in->libNames.c_str());
    }
    if (!strcmp(key, "wave_pos")) { // each oscillator's place in its table as it plays, 0..1 (2: off), and the voices
        return snprintf(buf, size_t(len), "{\"pos\":[%.4f,%.4f,%.4f],\"voices\":%d}", double(in->wavePos[0].load()),
                        double(in->wavePos[1].load()), double(in->wavePos[2].load()), in->voices.load());
    }
    if (!strcmp(key, "live_mod")) { // every modulated control where the sound has it now; {} at rest
        int off = 0;
        AP("{");
        const int n = in->modSounding.load() ? in->modN.load() : 0;
        for (int t = 0, k = 0; t < n; t++) {
            const int p = in->modParam[t].load();
            if (p < 0 || p >= vv::kNumParams) continue;
            AP("%s\"%s\":%.4f", k++ ? "," : "", vv::kParams[p].key, double(in->modVal[t].load()));
        }
        AP("}");
        return off < len ? off : -1;
    }
    if (!strcmp(key, "mod_map")) return in->ready.load() ? mod_map(in, buf, len) : -1; // (its tables come with the engine)
    if (!strcmp(key, "value_lists")) return MEANS.remote ? constant_copy(2, in->dir, buf, len) : value_lists(buf, len);
    if (!strcmp(key, "ui_hierarchy")) return MEANS.remote ? constant_copy(1, in->dir, buf, len) : ui_hierarchy(buf, len);
    if (!strcmp(key, "gain")) return snprintf(buf, size_t(len), "%d", int(std::lround(in->gain.load() * 100)));
    if (!strcmp(key, "state")) {
        if (!in->ready.load()) return -1;
        if (MEANS.remote && !SYNC) {
            const auto a = std::atomic_load(&in->ansState);
            if (a) return answer_copy(a, buf, len);
        }
        return state_text(in, buf, len);
    }
    if (!strcmp(key, "ui_state")) { // the page's fields (Pung's page; a Move's are in the state)
        if (!MEANS.page || !in->ready.load()) return -1;
        if (MEANS.remote) return ui_state_text(in, buf, len);
        const auto a = std::atomic_load(&in->ansUi);
        return a ? answer_copy(a, buf, len) : -1;
    }
    if (!strcmp(key, "preset_state")) return in->ready.load() ? preset_state_text(in, buf, len) : -1;
    if (!strcmp(key, "wave_play")) {
        std::lock_guard<std::mutex> l(in->playMu);
        return snprintf(buf, size_t(len), "%s", in->wavePlay.c_str());
    }
    if (!strcmp(key, "wave_view")) return snprintf(buf, size_t(len), "%s", heavy_of(in)->waveView.c_str());
    if (!strcmp(key, "mod_routes")) return snprintf(buf, size_t(len), "%s", heavy_of(in)->routes.c_str());
    if (!strcmp(key, "lfo_shapes")) return snprintf(buf, size_t(len), "%s", heavy_of(in)->lfoShapes.c_str());
    if (!strcmp(key, "wavetable_names")) return snprintf(buf, size_t(len), "%s", heavy_of(in)->tables.c_str());
    std::lock_guard<std::mutex> l(in->infoMu);
    const int nb = int(in->banks.size());
    static const Bank none;
    const Bank &b = in->bank >= 0 && in->bank < nb ? in->banks[size_t(in->bank)] : none;
    if (!strcmp(key, "status")) return snprintf(buf, size_t(len), "%s", in->status.c_str());
    if (!strcmp(key, "load_error")) return snprintf(buf, size_t(len), "%s", in->error.c_str());
    if (!strcmp(key, "is_loading")) return snprintf(buf, size_t(len), "%d", in->loading.load() || in->soundLoads.load() ? 1 : 0);
    if (!strcmp(key, "preset")) return snprintf(buf, size_t(len), "%d", in->preset);
    if (!strcmp(key, "preset_count")) return snprintf(buf, size_t(len), "%d", int(b.names.size()));
    if (!strcmp(key, "preset_name")) return snprintf(buf, size_t(len), "%s", jesc(in->presetName).c_str());
    if (!strcmp(key, "bank_index") || !strcmp(key, "bank_select") || !strcmp(key, "bank")) return snprintf(buf, size_t(len), "%d", in->bank);
    if (!strcmp(key, "bank_count")) return snprintf(buf, size_t(len), "%d", nb);
    if (!strcmp(key, "bank_name")) return snprintf(buf, size_t(len), "%s", jesc(b.name).c_str());
    if (!strcmp(key, "bank_list")) {
        // rows as the module format has them, a number and a label: its hosts name and choose a bank by these (plain names show as "Item 1" there)
        int off = 0;
        AP("[");
        for (int k = 0; k < nb; k++) AP("%s{\"index\":%d,\"label\":\"%s\"}", k ? "," : "", k, jesc(in->banks[size_t(k)].name).c_str());
        AP("]");
        return off < len ? off : -1;
    }
    if (!strcmp(key, "preset_names")) {
        int off = 0;
        AP("[");
        for (size_t k = 0; k < b.names.size(); k++) AP("%s\"%s\"", k ? "," : "", jesc(b.names[k]).c_str());
        AP("]");
        return off < len ? off : -1;
    }
    // any bank's sounds, chosen or not: how many, and their names (Pung's browser: src/sounds_banks.go)
    if (!strncmp(key, "bank_sounds_", 12)) {
        const int j = atoi(key + 12);
        if (j < 0 || j >= nb) return -1;
        const auto &names = in->banks[size_t(j)].names;
        int off = 0;
        AP("[");
        for (size_t k = 0; k < names.size(); k++) AP("%s\"%s\"", k ? "," : "", jesc(names[k]).c_str());
        AP("]");
        return off < len ? off : -1;
    }
    if (!strncmp(key, "preset_name_", 12)) {
        const int k = atoi(key + 12);
        return snprintf(buf, size_t(len), "%s", k >= 0 && k < int(b.names.size()) ? jesc(b.names[size_t(k)]).c_str() : "");
    }
    if (!strcmp(key, "macro_names") || !strcmp(key, "patch_info")) {
        // {"preset_name":..,"author":..,"preset_style":..,"macro1":..}: the save info as the sound has it
        return snprintf(buf, size_t(len), "{%s}", in->heavy->info.c_str());
    }
    return -1;
}

int v2_get_error(void *instance, char *buf, int len) {
    Instance *in = static_cast<Instance *>(instance);
    if (!in || !buf || len <= 0) return 0;
    std::lock_guard<std::mutex> l(in->infoMu);
    // a preset that did not load is said in load_error; only an engine that
    // did not start is the module's error
    if (in->status != "Failed") {
        buf[0] = 0;
        return 0;
    }
    return snprintf(buf, size_t(len), "%s", in->error.c_str());
}

void render_timed(void *instance, int16_t *out, int frames);
void v2_render(void *instance, int16_t *out, int frames) {
    const int64_t t0 = now_us();
    render_timed(instance, out, frames);
    slow_note('r', "render_block", now_us() - t0);
}
void render_timed(void *instance, int16_t *out, int frames) {
    Instance *in = static_cast<Instance *>(instance);
    if (!out || frames <= 0) return;
    if (!in || !in->ready.load(std::memory_order_relaxed)) {
        memset(out, 0, size_t(frames) * 2 * sizeof(int16_t));
        return;
    }
    if (SYNC && in->syncGo.load()) { // (a test) the engine's blocks now, when the sound asked for is in
        while (in->done.load() != in->asked.load() || in->soundLoads.load() > 0) usleep(500);
        while (in->wr.load() - in->rd.load() < uint32_t(frames)) render_one(in, *in->syncBuf, in->syncMidi);
    }
    const bool wasHole = in->hole; // (a gap that goes on is one gap)
    const uint32_t r = in->rd.load(std::memory_order_relaxed);
    const uint32_t have = in->wr.load(std::memory_order_acquire) - r;
    const uint32_t n = std::min<uint32_t>(have, uint32_t(frames));
    if (have < in->minFill.load(std::memory_order_relaxed)) in->minFill.store(have, std::memory_order_relaxed);
    in->hostFrames.store(uint32_t(frames), std::memory_order_relaxed);
    for (uint32_t i = 0; i < n; i++) {
        const uint32_t k = (r + i) & (RING - 1);
        out[i * 2] = in->ring[k * 2];
        out[i * 2 + 1] = in->ring[k * 2 + 1];
    }
    if (in->hole && n > 0) { // the block before ended short: back in with a fade
        const uint32_t f = std::min<uint32_t>(n, FADE);
        for (uint32_t i = 0; i < f; i++) {
            out[i * 2] = int16_t(int32_t(out[i * 2]) * int32_t(i) / int32_t(f));
            out[i * 2 + 1] = int16_t(int32_t(out[i * 2 + 1]) * int32_t(i) / int32_t(f));
        }
        in->hole = false;
    }
    if (n < uint32_t(frames)) {
        const uint32_t f = std::min<uint32_t>(n, FADE);
        for (uint32_t i = 0; i < f; i++) { // out with a fade, not a cut
            const uint32_t k = n - f + i;
            out[k * 2] = int16_t(int32_t(out[k * 2]) * int32_t(f - 1 - i) / int32_t(f));
            out[k * 2 + 1] = int16_t(int32_t(out[k * 2 + 1]) * int32_t(f - 1 - i) / int32_t(f));
        }
        memset(out + n * 2, 0, size_t(uint32_t(frames) - n) * 2 * sizeof(int16_t));
        in->hole = true;
        in->lostFrames.fetch_add(uint32_t(frames) - n, std::memory_order_relaxed);
        // a dropout is a gap that began while the engine was free; one that began while it was held (a sound going
        // in, a route, a table) is meant, and so is its end, the ring filling again after the hold
        if (!wasHole && !in->synth->heldElsewhere() && in->soundLoads.load(std::memory_order_relaxed) == 0) {
            in->underruns.fetch_add(1, std::memory_order_relaxed);
            in->missAt.store(now_us(), std::memory_order_relaxed);
        }
    }
    in->rd.store(r + n, std::memory_order_release);
    sem_post(&in->wake);
}

plugin_api_v2_t g_api;

} // namespace

extern "C" __attribute__((visibility("default"))) plugin_api_v2_t *move_plugin_init_v2(const host_api_v1_t *host) {
    g_host = host;
    memset(&g_api, 0, sizeof(g_api));
    g_api.api_version = 2;
    g_api.create_instance = v2_create;
    g_api.destroy_instance = v2_destroy;
    g_api.on_midi = v2_on_midi;
    g_api.set_param = v2_set_param;
    g_api.get_param = v2_get_param;
    g_api.get_error = v2_get_error;
    g_api.render_block = v2_render;
    return &g_api;
}

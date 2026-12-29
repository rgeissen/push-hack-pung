// Sextant: Pung's six-operator FM instrument, behind the module format's plugin interface (plugin_api_v1.h).
// The voices are sx_core.h, the effects sx_fx.h, the controls sx_params.h, its sounds sx_factory.h.
//
// render_block neither allocates nor waits: the engine is made for a 32-frame tick and costs a few hundredths of a
// core. The player's own banks (.syx, the published bulk formats of six-operator synths) are read on a thread of
// the module's own and handed over under a lock held for a pointer's exchange.
#include "host/plugin_api_v1.h"
#include "sx_core.h"
#include "sx_factory.h"
#include "sx_fx.h"
#include "sx_params.h"
#include <atomic>
#include <chrono>
#include <condition_variable>
#include <cstdarg>
#include <cstdio>
#include <cstdlib>
#include <dirent.h>
#include <memory>
#include <mutex>
#include <string>
#include <sys/stat.h>
#include <thread>
#if defined(__SSE__) || defined(__x86_64__)
#include <immintrin.h>
#endif

namespace {
using namespace sx;
float (*g_bpm)(void) = nullptr; // (the host's function, never its interface: that may go with a device)
const int NP = int(params().size());

struct Sound { std::string name; std::vector<float> v; };
struct Bank { std::string name; std::vector<Sound> sounds; };
typedef std::vector<Bank> Banks;

std::vector<float> defaults() { std::vector<float> v; for (const Param &p : params()) v.push_back(p.def); return v; }
float fit(const Param &p, float x) { if (!std::isfinite(x)) x = p.def; x = std::clamp(x, p.min, p.max); return p.type == 'f' ? x : std::round(x); }
void put(std::vector<float> &v, const std::string &k, float x) { const int i = param_index(k.c_str()); if (i >= 0) v[size_t(i)] = fit(params()[size_t(i)], x); }
bool value_of(const Param &p, const char *s, float &x) { // a number, or a choice by its name ('_' for a space)
    char *end; x = strtof(s, &end);
    if (p.type == 'e') for (size_t i = 0; i < p.opts.size(); i++) {
        const char *a = p.opts[i], *b = s;
        while (*a && (*a == *b || (*a == ' ' && *b == '_'))) a++, b++;
        if (!*a && !*b) { x = float(i); return true; }
    }
    if (end == s || *end) return false; // ("1/16" is no number)
    x = fit(p, x);
    return true;
}
Sound factory_sound(const char *line) {
    Sound s; s.v = defaults();
    const char *bar = strchr(line, '|');
    s.name.assign(line, size_t(bar - line));
    std::string rest = bar + 1; size_t at = 0;
    while (at < rest.size()) {
        size_t e = rest.find(' ', at); if (e == std::string::npos) e = rest.size();
        const std::string t = rest.substr(at, e - at); at = e + 1;
        const size_t q = t.find('='); if (q == std::string::npos) continue;
        const std::string k = t.substr(0, q), val = t.substr(q + 1);
        if (k.size() == 2 && (k[0] == 'o' || k[0] == 'e')) {
            static const char *const O[] = {"level", "coarse", "fine", "detune"}, *const E[] = {"rate1", "rate2", "rate3", "rate4", "level1", "level2", "level3", "level4"};
            const char *c = val.c_str();
            for (int n = 0; *c && n < (k[0] == 'o' ? 4 : 8); n++) { char *z; const float x = strtof(c, &z); put(s.v, std::string("op") + k[1] + "_" + (k[0] == 'o' ? O[n] : E[n]), x); c = *z == ',' ? z + 1 : z; if (z == c && *z) break; }
        } else {
            const int i = param_index(k.c_str()); float x;
            if (i >= 0 && value_of(params()[size_t(i)], val.c_str(), x)) s.v[size_t(i)] = x;
            else fprintf(stderr, "sextant: %s: %s?\n", s.name.c_str(), t.c_str());
        }
    }
    return s;
}
std::shared_ptr<const Banks> factory() {
    static const std::shared_ptr<const Banks> made = [] {
        auto b = std::make_shared<Banks>();
        for (const FactoryBank &f : kFactory) { b->push_back({f.name, {}}); for (int i = 0; i < f.count; i++) b->back().sounds.push_back(factory_sound(f.sounds[i])); }
        return b;
    }();
    return made;
}

// ---- six-operator bulk formats: 32 packed voices (4096 bytes), or one unpacked (155) ----------------------------
Sound voice155(const uint8_t *d) {
    Sound s; s.v = defaults();
    for (int e = 0; e < 6; e++) {
        const uint8_t *o = d + e * 21; const std::string k = "op" + std::to_string(6 - e) + "_";
        for (int i = 0; i < 4; i++) put(s.v, k + "rate" + char('1' + i), o[i]), put(s.v, k + "level" + char('1' + i), o[4 + i]);
        static const char *const K[] = {"break", "left_depth", "right_depth", "left_curve", "right_curve", "rate_scale", "amp_mod", "velocity", "level", "mode", "coarse", "fine"};
        for (int i = 0; i < 12; i++) put(s.v, k + K[i], o[8 + i]);
        put(s.v, k + "detune", float(o[20]) - 7);
    }
    for (int i = 0; i < 4; i++) put(s.v, std::string("pitch_rate") + char('1' + i), d[126 + i]), put(s.v, std::string("pitch_level") + char('1' + i), d[130 + i]);
    put(s.v, "algorithm", float(d[134] & 31) + 1);
    static const char *const K[] = {"feedback", "osc_sync", "lfo_speed", "lfo_delay", "lfo_pitch", "lfo_amp", "lfo_sync"};
    for (int i = 0; i < 7; i++) put(s.v, K[i], d[135 + i]);
    static const int W[] = {0, 1, 2, 3, 4, 5};
    put(s.v, "lfo_wave", float(W[std::min<int>(d[142], 5)])), put(s.v, "pitch_sens", d[143]), put(s.v, "transpose", float(d[144]) - 24);
    for (int i = 0; i < 10; i++) { const char c = char(d[145 + i] & 127); s.name += c >= 32 && c < 127 && c != '"' && c != '\\' ? c : ' '; }
    while (!s.name.empty() && s.name.back() == ' ') s.name.pop_back();
    if (s.name.empty()) s.name = "Untitled";
    return s;
}
Sound voice128(const uint8_t *p) {
    uint8_t d[155];
    for (int e = 0; e < 6; e++) {
        const uint8_t *q = p + e * 17; uint8_t *o = d + e * 21;
        for (int i = 0; i < 11; i++) o[i] = q[i] & 127;
        o[11] = q[11] & 3, o[12] = (q[11] >> 2) & 3, o[13] = q[12] & 7, o[20] = (q[12] >> 3) & 15, o[14] = q[13] & 3, o[15] = (q[13] >> 2) & 7;
        o[16] = q[14] & 127, o[17] = q[15] & 1, o[18] = (q[15] >> 1) & 31, o[19] = q[16] & 127;
    }
    for (int i = 0; i < 8; i++) d[126 + i] = p[102 + i] & 127;
    d[134] = p[110] & 31, d[135] = p[111] & 7, d[136] = (p[111] >> 3) & 1;
    for (int i = 0; i < 4; i++) d[137 + i] = p[112 + i] & 127;
    d[141] = p[116] & 1, d[142] = (p[116] >> 1) & 7, d[143] = (p[116] >> 4) & 7, d[144] = p[117] & 127;
    memcpy(d + 145, p + 118, 10);
    return voice155(d);
}
void read_syx(const std::string &path, const std::string &name, Banks &out) {
    FILE *f = fopen(path.c_str(), "rb"); if (!f) return;
    std::vector<uint8_t> b(size_t(1) << 20); b.resize(fread(b.data(), 1, b.size(), f)); fclose(f);
    std::vector<Bank> got; Bank singles; singles.name = name;
    for (size_t i = 0; i + 6 <= b.size(); i++) {
        if (b[i] != 0xf0 || b[i + 1] != 0x43 || (b[i + 2] & 0xf0)) continue;
        if (b[i + 3] == 9 && i + 6 + 4096 <= b.size()) { Bank k; k.name = name; for (int v = 0; v < 32; v++) k.sounds.push_back(voice128(&b[i + 6 + size_t(v) * 128])); got.push_back(k); i += 4101; }
        else if (b[i + 3] == 0 && i + 6 + 155 <= b.size()) singles.sounds.push_back(voice155(&b[i + 6])), i += 160;
    }
    if (got.empty() && singles.sounds.empty() && b.size() == 4096) { Bank k; k.name = name; for (int v = 0; v < 32; v++) k.sounds.push_back(voice128(&b[size_t(v) * 128])); got.push_back(k); } // the voices alone
    for (size_t i = 0; i < got.size(); i++) { if (got.size() > 1) got[i].name += " " + std::to_string(i + 1); out.push_back(got[i]); }
    if (!singles.sounds.empty()) out.push_back(singles);
}
void scan(const std::string &dir, const std::string &under, Banks &out, int deep) {
    DIR *d = opendir(dir.c_str()); if (!d) return;
    std::vector<std::string> n; while (dirent *e = readdir(d)) if (e->d_name[0] != '.') n.push_back(e->d_name);
    closedir(d); std::sort(n.begin(), n.end());
    for (const std::string &x : n) {
        if (out.size() > 2000) return;
        const std::string p = dir + "/" + x; struct stat st; if (stat(p.c_str(), &st)) continue;
        if (S_ISDIR(st.st_mode)) { if (deep < 3) scan(p, under + x + " / ", out, deep + 1); }
        else if (x.size() > 4 && (x.substr(x.size() - 4) == ".syx" || x.substr(x.size() - 4) == ".SYX")) read_syx(p, under + x.substr(0, x.size() - 4), out);
    }
}

struct Instance {
    Core core; Fx fx{44100}; std::vector<float> v = defaults();
    std::string dir, name = "Init"; int bank = 0, preset = 0;
    std::shared_ptr<const Banks> own; std::mutex mu; std::condition_variable cv; std::thread io; bool quit = false, look = true; std::atomic<bool> busy{true};
    float L[TICK], R[TICK]; int have = 0; uint32_t noise = 1; int quiet = 0; bool resting = false;
    float scope[1024] = {}; uint32_t sw = 0;
    Core::Shot ask; bool asked = false; std::string partials; // the harmonics' picture, worked out beside the sound

    void reader() {
        std::unique_lock<std::mutex> l(mu);
        while (!quit) {
            if (asked) {
                const Core::Shot s = ask; asked = false; l.unlock();
                std::string a = picture(s); l.lock(); partials.swap(a); cv.wait_for(l, std::chrono::milliseconds(45), [this] { return quit; }); continue; // twenty pictures a second are enough
            }
            if (!look) { cv.wait(l); continue; }
            look = false, busy = true; l.unlock();
            auto b = std::make_shared<Banks>(); scan(dir + "/banks", "", *b, 0);
            l.lock(); own = b, busy = false;
        }
    }
    // "L" (now) or "S" (as set), then nine signs a partial: its place (16 to an octave from half the note), its level, who
    // makes it (1..6, 0: nobody alone), and its level with operator 1..6 silenced; a sign is 0..63
    static std::string picture(const Core::Shot &s) {
        static const char A[] = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz-_";
        std::string r = s.live ? "L" : "S";
        for (const Core::Partial &q : Core::partials(s)) {
            const int at = int(std::lround(16 * std::log2(q.at * 2))); if (at < 0 || at > 96) continue;
            r += A[at >> 1], r += A[(at & 1) * 32 + int(std::lround(q.level * 31))], r += A[q.by < 0 ? 0 : 6 - q.by];
            for (int e = OPS - 1; e >= 0; e--) r += A[std::lround(q.without[e] * 63)];
        }
        return r;
    }
    std::shared_ptr<const Banks> mine() { std::lock_guard<std::mutex> l(mu); return own; }
    int bank_count() { return kFactoryBanks + int(mine()->size()); }
    template <class F> auto with_bank(int i, F f) { auto fac = factory(); auto o = mine(); static const Bank none; const int k = i - kFactoryBanks;
        return f(i >= 0 && i < kFactoryBanks ? (*fac)[size_t(i)] : k >= 0 && k < int(o->size()) ? (*o)[size_t(k)] : none); }
    float g(const char *k) const { return v[size_t(param_index(k))]; }
    void apply();
    void load(const Sound &s) { v = s.v, name = s.name; apply(); }
};

// where each control sits in the list, found once
struct At {
    int op[6][24], g[64];
    enum G { BRIGHT, ATTACK, DECAY, RELEASE, FB, CUT, CHORUS, REVERB, ALG, VOL, TRANSP, CONV, FT, RESO, FENV, FKEY, FVEL, FLFO, DRIVE, FA, FD, FS, FR, LW, LS, LD, LP, LA, PS, LK, OK, VM, UNI_, DET, SPR, GLIDE, BEND, VEL, WV, WB, PV, PB, CR, CD, DL, DT, DF, DTO, RD, RDA, PR, NG = PR + 8 };
    At() {
        static const char *const G_[] = {"brightness", "attack", "decay", "release", "feedback", "cutoff", "chorus", "reverb", "algorithm", "volume", "transpose", "converter", "filter_type", "resonance", "filter_env", "filter_key", "filter_velocity", "filter_lfo", "drive", "filter_attack", "filter_decay", "filter_sustain", "filter_release", "lfo_wave", "lfo_speed", "lfo_delay", "lfo_pitch", "lfo_amp", "pitch_sens", "lfo_sync", "osc_sync", "voice_mode", "unison", "detune", "spread", "glide", "bend_range", "velocity", "wheel_vibrato", "wheel_bright", "press_vibrato", "press_bright", "chorus_rate", "chorus_depth", "delay", "delay_time", "delay_feedback", "delay_tone", "reverb_decay", "reverb_damp", "pitch_rate1", "pitch_rate2", "pitch_rate3", "pitch_rate4", "pitch_level1", "pitch_level2", "pitch_level3", "pitch_level4"};
        static_assert(sizeof(G_) / sizeof(G_[0]) == NG, "a control without a place");
        for (int i = 0; i < NG; i++) g[i] = param_index(G_[i]);
        static const char *const O[] = {"level", "coarse", "fine", "detune", "mode", "wave", "velocity", "rate_scale", "amp_mod", "break", "left_depth", "right_depth", "left_curve", "right_curve", "rate1", "rate2", "rate3", "rate4", "level1", "level2", "level3", "level4"};
        for (int e = 0; e < 6; e++) for (int i = 0; i < 22; i++) op[e][i] = param_index(("op" + std::to_string(6 - e) + "_" + O[i]).c_str());
    }
};
const At &at() { static const At a; return a; }
float knob_seconds(float x) { return 0.001f * std::pow(10000.f, x / 100); } // 1 ms to 10 s

void Instance::apply() {
    const At &a = at(); Patch &p = core.p;
    auto G = [&](int i) { return v[size_t(a.g[i])]; };
    for (int e = 0; e < 6; e++) {
        auto O = [&](int i) { return int(v[size_t(a.op[e][i])]); }; OpPatch &o = p.op[e];
        o.level = O(0), o.coarse = O(1), o.fine = O(2), o.detune = O(3) + 7, o.mode = O(4), o.wave = O(5), o.vs = O(6), o.rs = O(7), o.ams = O(8), o.bp = O(9), o.ld = O(10), o.rd = O(11), o.lc = O(12), o.rc = O(13);
        for (int i = 0; i < 4; i++) o.r[i] = O(14 + i), o.l[i] = O(18 + i);
    }
    p.alg = int(G(At::ALG)) - 1, p.fb = int(G(At::FB)), p.keysync = int(G(At::OK)), p.transpose = int(G(At::TRANSP));
    for (int i = 0; i < 4; i++) p.pr[i] = int(G(At::PR + i)), p.pl[i] = int(G(At::PR + 4 + i));
    p.lfoSpeed = int(G(At::LS)), p.lfoDelay = int(G(At::LD)), p.pmd = int(G(At::LP)), p.amd = int(G(At::LA)), p.lfoSync = int(G(At::LK)), p.lfoWave = int(G(At::LW)), p.pms = int(G(At::PS));
    p.bright = G(At::BRIGHT), p.attack = G(At::ATTACK), p.decay = G(At::DECAY), p.release = G(At::RELEASE), p.velAmt = G(At::VEL) / 100, p.bend = G(At::BEND);
    p.glide = G(At::GLIDE) <= 0 ? 0 : 0.01f * std::pow(300.f, G(At::GLIDE) / 100);
    p.mode = int(G(At::VM)), p.unison = int(G(At::UNI_)), p.detune = G(At::DET) / 100, p.spread = G(At::SPR) / 100;
    p.ftype = int(G(At::FT)), p.cutoff = G(At::CUT) / 100, p.reso = G(At::RESO) / 100, p.fenv = G(At::FENV) / 100, p.fkey = G(At::FKEY) / 100, p.fvel = G(At::FVEL) / 100, p.flfo = G(At::FLFO) / 100, p.drive = G(At::DRIVE) / 100;
    p.fa = knob_seconds(G(At::FA)), p.fd = knob_seconds(G(At::FD)), p.fs = G(At::FS) / 100, p.fr = knob_seconds(G(At::FR));
    p.wheelVib = G(At::WV) / 100, p.wheelBright = G(At::WB) / 100, p.pressVib = G(At::PV) / 100, p.pressBright = G(At::PB) / 100;
    FxSet &s = fx.s;
    s.chorus = G(At::CHORUS) / 100, s.chRate = 0.08f * std::pow(80.f, G(At::CR) / 100), s.chDepth = G(At::CD) / 100, s.delay = G(At::DL) / 100, s.dlFb = G(At::DF) / 100, s.dlTone = G(At::DTO) / 100;
    s.reverb = G(At::REVERB) / 100, s.rvDecay = G(At::RD) / 100, s.rvDamp = G(At::RDA) / 100, s.converter = int(G(At::CONV)), s.gain = G(At::VOL) / 100 * 0.45f;
    core.edited(), resting = false, quiet = 0;
}

int say(char *b, int n, const char *f, ...) { va_list a; va_start(a, f); const int r = vsnprintf(b, size_t(n), f, a); va_end(a); return r; }
int say(char *b, int n, const std::string &s) { return say(b, n, "%s", s.c_str()); }
std::string fmt(const char *f, ...) { char b[512]; va_list a; va_start(a, f); vsnprintf(b, sizeof b, f, a); va_end(a); return b; }
std::string esc(const std::string &s) { std::string r; for (char c : s) { if (c == '"' || c == '\\') r += '\\'; if (uint8_t(c) >= 32) r += c; } return r; }
std::string num(const Param &p, float x) { return p.type == 'f' ? fmt("%.6g", double(x)) : fmt("%d", int(x)); }

const std::string &chain_params() {
    static const std::string made = [] {
        std::string s = "[{\"key\":\"preset\",\"name\":\"Sound\",\"type\":\"int\",\"min\":0,\"max\":1023}";
        for (const Param &p : params()) {
            s += fmt(",{\"key\":\"%s\",\"name\":\"%s\",\"short\":\"%s\",", p.key.c_str(), p.name.c_str(), p.abbr.c_str());
            if (p.type == 'e') { s += "\"type\":\"enum\",\"options\":["; for (size_t i = 0; i < p.opts.size(); i++) s += fmt("%s\"%s\"", i ? "," : "", p.opts[i]); s += fmt("],\"default\":%d}", int(p.def)); }
            else s += fmt("\"type\":\"%s\",\"min\":%g,\"max\":%g,\"step\":%s,\"default\":%g%s%s%s}", p.type == 'i' ? "int" : "float", double(p.min), double(p.max), p.type == 'i' ? "1" : "0.5", double(p.def), *p.unit ? ",\"unit\":\"" : "", p.unit, *p.unit ? "\"" : "");
        }
        return s + "]";
    }();
    return made;
}
const std::string &hierarchy() {
    static const std::string made = [] {
        const auto &P = params(); const auto &G = pages();
        auto knobs = [&](int g) { std::string s = "["; for (const Param &p : P) if (p.page == g) s += (s.size() > 1 ? ",\"" : "\"") + p.key + "\""; return s + "]"; };
        std::string s = "{\"modes\":null,\"levels\":{\"root\":{\"list_param\":\"preset\",\"count_param\":\"preset_count\",\"name_param\":\"preset_name\",\"children\":null,\"knobs\":" + knobs(0) + ",\"params\":[{\"level\":\"banks\",\"label\":\"Bank\"}";
        for (size_t i = 1; i < G.size(); i++) s += fmt(",{\"level\":\"p%d\",\"label\":\"%s\"}", int(i), G[i].c_str());
        s += "]},\"banks\":{\"label\":\"Bank\",\"items_param\":\"bank_list\",\"select_param\":\"bank_select\",\"navigate_to\":\"root\",\"children\":null,\"knobs\":[],\"params\":[]}";
        for (size_t i = 1; i < G.size(); i++) {
            s += fmt(",\"p%d\":{\"label\":\"%s\",\"children\":null,\"knobs\":", int(i), G[i].c_str()) + knobs(int(i)) + ",\"params\":["; bool f = true;
            for (const Param &p : P) if (p.page == int(i)) s += fmt("%s{\"key\":\"%s\",\"label\":\"%s\"}", f ? "" : ",", p.key.c_str(), p.name.c_str()), f = false;
            s += "]}";
        }
        return s + "}}";
    }();
    return made;
}

// ---- the plugin ---------------------------------------------------------------------------------------------------
void *create(const char *dir, const char *) {
    chain_params(), hierarchy(), at(); // made here once, not under a block
    Instance *in = new Instance; in->dir = dir ? dir : ".", in->own = std::make_shared<Banks>();
    in->load((*factory())[0].sounds[0]);
    in->io = std::thread([in] { in->reader(); });
    return in;
}
void destroy(void *p) { Instance *in = static_cast<Instance *>(p); if (!in) return; { std::lock_guard<std::mutex> l(in->mu); in->quit = true; } in->cv.notify_all(); in->io.join(); delete in; }
void on_midi(void *p, const uint8_t *m, int n, int) {
    Instance *in = static_cast<Instance *>(p); if (!in || n < 2) return;
    Core &c = in->core; const int ch = m[0] & 15, a = m[1] & 127, b = n > 2 ? m[2] & 127 : 0;
    switch (m[0] & 0xf0) {
    case 0x90: if (b) in->resting = false, in->quiet = 0; c.note_on(a, b, ch); break;
    case 0x80: c.note_off(a, ch); break;
    case 0xa0: c.poly_pressure(a, ch, b / 127.f); break;
    case 0xd0: c.pressure(ch, a / 127.f); break;
    case 0xe0: c.bend(ch, float(((b << 7) | a) - 8192) / 8192); break;
    case 0xb0: if (a == 1) c.wheel(b / 127.f); else if (a == 64) c.sustain(b >= 64); else if (a == 120) c.all_off(true); else if (a == 123) c.all_off(false);
    }
}
void set_state(Instance *in, const char *s) {
    std::vector<float> v = defaults(); const char *ps = strstr(s, "\"p\":{"); if (!ps) return;
    for (const char *c = ps + 5; (c = strchr(c, '"'));) {
        const char *e = strchr(c + 1, '"'); if (!e || e[1] != ':') break;
        const std::string k(c + 1, size_t(e - c - 1)); put(v, k, strtof(e + 2, nullptr));
        c = e + 2; while (*c && *c != ',' && *c != '}') c++;
        if (*c != ',') break;
    }
    in->v = v;
    if (const char *b = strstr(s, "\"bank\":")) in->bank = std::max(0, atoi(b + 7));
    if (const char *b = strstr(s, "\"preset\":")) in->preset = std::max(0, atoi(b + 9));
    if (const char *n = strstr(s, "\"name\":\"")) { std::string r; for (n += 8; *n && *n != '"' && r.size() < 64; n++) { if (*n == '\\' && n[1]) n++; r += *n; } in->name = r; }
    in->apply();
}
void set_param(void *p, const char *k, const char *val) {
    Instance *in = static_cast<Instance *>(p); if (!in || !k || !val) return;
    const int i = param_index(k); float x;
    if (i >= 0) { if (value_of(params()[size_t(i)], val, x)) in->v[size_t(i)] = x, in->apply(); return; }
    if (!strcmp(k, "state")) return set_state(in, val);
    if (!strcmp(k, "preset")) { const int n = atoi(val); in->with_bank(in->bank, [&](const Bank &b) { if (n >= 0 && n < int(b.sounds.size())) in->preset = n, in->load(b.sounds[size_t(n)]); return 0; }); return; }
    if (!strcmp(k, "bank_select") || !strcmp(k, "bank_index") || !strcmp(k, "bank")) {
        char *e; int n = int(strtol(val, &e, 10)); const int all = in->bank_count();
        if (e == val || *e) { n = -1; for (int b = 0; b < all && n < 0; b++) if (in->with_bank(b, [&](const Bank &q) { return q.name == val; })) n = b; }
        // a bank's first sound comes with it, as with every instrument in banks: the list and the sound agree
        if (n >= 0 && n < all && n != in->bank) in->bank = n, in->with_bank(n, [&](const Bank &q) { if (!q.sounds.empty()) in->preset = 0, in->load(q.sounds[0]); return 0; });
        return;
    }
    if (!strcmp(k, "rescan")) { std::lock_guard<std::mutex> l(in->mu); in->look = true; in->cv.notify_all(); return; }
    if (!strcmp(k, "all_notes_off")) in->core.all_off(false);
}
int get_param(void *p, const char *k, char *b, int n) {
    Instance *in = static_cast<Instance *>(p); if (!in || !k || !b || n <= 0) return -1;
    const int i = param_index(k);
    if (i >= 0) return say(b, n, num(params()[size_t(i)], in->v[size_t(i)]));
    if (!strcmp(k, "op_live")) { // each operator's level as the newest voice has it, 0..99 as its knob counts; operator 1 first
        int l[6]; for (int o = 0; o < 6; o++) { const float g = in->core.level[5 - o]; l[o] = g < 1e-4f ? 0 : std::clamp(int(99.5f + 8 * std::log2(g)), 0, 99); }
        return say(b, n, "%d,%d,%d,%d,%d,%d", l[0], l[1], l[2], l[3], l[4], l[5]);
    }
    if (!strcmp(k, "op_stage")) { const int *s = in->core.envStage; return say(b, n, "%d,%d,%d,%d,%d,%d", s[5], s[4], s[3], s[2], s[1], s[0]); }
    if (!strcmp(k, "scope")) { // 96 points of what is heard, from where it last rose through zero
        const float *s = in->scope; const uint32_t w = in->sw; uint32_t from = w - 600; float pk = 1e-4f;
        for (uint32_t j = w - 1000; j != w; j++) pk = std::max(pk, std::fabs(s[j & 1023]));
        for (uint32_t j = w - 1000; j != w - 600; j++) if (s[j & 1023] <= 0 && s[(j + 1) & 1023] > 0) { from = j; break; }
        int off = 0; for (int j = 0; j < 96 && off < n; j++) off += snprintf(b + off, size_t(n - off), "%s%d", j ? "," : "", pk < 0.0005f ? 0 : int(s[(from + uint32_t(j) * 6) & 1023] / pk * 99));
        return off < n ? off : -1;
    }
    if (!strcmp(k, "partials")) { // asks for the next and answers the last: the reader's thread does the work
        const Core::Shot s = in->core.shot();
        std::unique_lock<std::mutex> l(in->mu, std::try_to_lock); if (!l.owns_lock()) return say(b, n, "");
        if (memcmp(&s, &in->ask, sizeof s)) in->ask = s, in->asked = true, in->cv.notify_all();
        return say(b, n, in->partials);
    }
    if (!strcmp(k, "live_mod")) {
        const Core &c = in->core; std::string s = "{";
        if (c.voices) {
            if (c.p.ftype && std::fabs(c.cutNow - c.p.cutoff) > 0.002f) s += fmt("\"cutoff\":%.2f", double(c.cutNow * 100));
            if (std::fabs(c.brightNow - c.p.bright) > 0.1f) s += fmt("%s\"brightness\":%.2f", s.size() > 1 ? "," : "", double(c.brightNow));
        }
        return say(b, n, s + "}");
    }
    if (!strcmp(k, "chain_params")) return say(b, n, chain_params());
    if (!strcmp(k, "ui_hierarchy")) return say(b, n, hierarchy());
    if (!strcmp(k, "state")) {
        std::string s = fmt("{\"v\":1,\"bank\":%d,\"preset\":%d,\"name\":\"%s\",\"p\":{", in->bank, in->preset, esc(in->name).c_str());
        for (int j = 0; j < NP; j++) s += (j ? ",\"" : "\"") + params()[size_t(j)].key + "\":" + num(params()[size_t(j)], in->v[size_t(j)]);
        return say(b, n, s + "}}");
    }
    if (!strcmp(k, "preset")) return say(b, n, "%d", in->preset);
    if (!strcmp(k, "preset_name")) return say(b, n, in->name);
    if (!strcmp(k, "preset_count")) return say(b, n, "%d", in->with_bank(in->bank, [](const Bank &q) { return int(q.sounds.size()); }));
    if (!strcmp(k, "bank_index") || !strcmp(k, "bank_select") || !strcmp(k, "bank")) return say(b, n, "%d", in->bank);
    if (!strcmp(k, "bank_count")) return say(b, n, "%d", in->bank_count());
    if (!strcmp(k, "bank_name")) return say(b, n, in->with_bank(in->bank, [](const Bank &q) { return q.name; }));
    if (!strcmp(k, "bank_list")) { std::string s = "["; const int all = in->bank_count(); for (int j = 0; j < all; j++) s += (j ? ",{\"index\":" : "{\"index\":") + std::to_string(j) + ",\"label\":\"" + esc(in->with_bank(j, [](const Bank &q) { return q.name; })) + "\"}"; return say(b, n, s + "]"); } // (rows as the module format has them: a number and a label)
    if (!strcmp(k, "preset_names")) return say(b, n, in->with_bank(in->bank, [](const Bank &q) { std::string s = "["; for (const Sound &x : q.sounds) s += (s.size() > 1 ? ",\"" : "\"") + esc(x.name) + "\""; return s + "]"; }));
    if (!strncmp(k, "preset_name_", 12)) { const int j = atoi(k + 12); return say(b, n, in->with_bank(in->bank, [&](const Bank &q) { return j >= 0 && j < int(q.sounds.size()) ? q.sounds[size_t(j)].name : std::string(); })); }
    if (!strncmp(k, "bank_sounds_", 12)) { // any bank's sounds, chosen or not: how many, and their names (Pung's browser)
        const int j = atoi(k + 12); if (j < 0 || j >= in->bank_count()) return -1;
        return say(b, n, in->with_bank(j, [](const Bank &q) { std::string s = "["; for (const Sound &x : q.sounds) s += (s.size() > 1 ? ",\"" : "\"") + esc(x.name) + "\""; return s + "]"; }));
    }
    if (!strcmp(k, "is_loading")) return say(b, n, "%d", in->busy.load() ? 1 : 0);
    if (!strcmp(k, "status")) return say(b, n, "Ready");
    if (!strcmp(k, "load_error")) { b[0] = 0; return 0; }
    if (!strcmp(k, "live_voices")) return say(b, n, "%d", in->core.voices);
    if (!strcmp(k, "resting")) return say(b, n, "%d", in->resting ? 1 : 0);
    return -1;
}
int get_error(void *, char *b, int n) { if (b && n > 0) b[0] = 0; return 0; }
void render(void *p, int16_t *out, int frames) {
    Instance *in = static_cast<Instance *>(p); if (!out || frames <= 0) return;
    if (!in || (in->resting && in->core.silent())) { memset(out, 0, size_t(frames) * 4); return; }
#if defined(__SSE__) || defined(__x86_64__)
    const unsigned csr = _mm_getcsr(); _mm_setcsr(csr | 0x8040);
#elif defined(__aarch64__)
    uint64_t csr; __asm__ volatile("mrs %0, fpcr" : "=r"(csr)); __asm__ volatile("msr fpcr, %0" : : "r"(csr | (1ull << 24)));
#endif
    static const float beats[] = {0.125f, 1 / 6.f, 0.25f, 1 / 3.f, 0.375f, 0.5f, 2 / 3.f, 0.75f, 1, 1.5f, 2};
    const float bpm = g_bpm ? g_bpm() : 120.f;
    in->fx.s.dlSeconds = beats[std::clamp(int(in->v[size_t(at().g[At::DT])]), 0, 10)] * 60 / (bpm > 20 && bpm < 400 ? bpm : 120);
    int done = 0; float pk = 0;
    while (done < frames) {
        if (!in->have) { in->core.render(in->L, in->R); in->fx.run(in->L, in->R, TICK); in->have = TICK; for (int i = 0; i < TICK; i++) in->scope[in->sw++ & 1023] = (in->L[i] + in->R[i]) * 0.5f; }
        const int n = std::min(frames - done, in->have), from = TICK - in->have;
        for (int i = 0; i < n; i++) for (int c = 0; c < 2; c++) {
            const float x = c ? in->R[from + i] : in->L[from + i]; pk = std::max(pk, std::fabs(x));
            float d = 0; if (std::fabs(x) > 1e-6f) for (int j = 0; j < 2; j++) in->noise = in->noise * 1664525u + 1013904223u, d += float(in->noise >> 8) * 5.9604645e-8f - 0.5f; // dither, while it sounds
            out[(done + i) * 2 + c] = int16_t(std::clamp(int(std::lrintf(x * 32767 + d)), -32768, 32767));
        }
        in->have -= n, done += n;
    }
    if (in->core.silent() && pk < 1.5e-5f) { if ((in->quiet += frames) > 44100 * 5 / 2) { in->fx.clear(); in->resting = true; } } else in->quiet = 0; // (longer than the longest echo)
#if defined(__SSE__) || defined(__x86_64__)
    _mm_setcsr(csr);
#elif defined(__aarch64__)
    __asm__ volatile("msr fpcr, %0" : : "r"(csr));
#endif
}
plugin_api_v2_t g_api;
} // namespace

extern "C" __attribute__((visibility("default"))) plugin_api_v2_t *move_plugin_init_v2(const host_api_v1_t *host) {
    g_bpm = host ? host->get_bpm : nullptr;
    g_api = {};
    g_api.api_version = 2, g_api.create_instance = create, g_api.destroy_instance = destroy, g_api.on_midi = on_midi;
    g_api.set_param = set_param, g_api.get_param = get_param, g_api.get_error = get_error, g_api.render_block = render;
    return &g_api;
}

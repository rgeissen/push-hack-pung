// Sextant's voice engine: six operators, 32 algorithms, 4x oversampled, in floating point.
//
// The laws that make an FM voice read like the classic one (envelope rates and levels, keyboard and velocity
// scaling, operator frequencies, the LFO, the pitch envelope, the algorithm table) are taken from
//   music-synthesizer-for-android, Copyright 2012-2013 Google Inc., Apache License 2.0 (licenses/),
//   env.cc, dx7note.cc, lfo.cc, pitchenv.cc, fm_core.cc at f67d41d.
// CHANGED from it: the laws run in floating point on a 32-sample tick and at the original's 49096 Hz whatever
// the host's rate; the operators are new (float, SIMD across voices, 4x oversampled); feedback keeps the
// original's delay in time and runs through two- and three-operator loops; carriers are scaled by their number;
// amplitude modulation, waves, filter, unison and everything after the operators are new.
// Copyright 2026 the Pung project for the changes, under the same licence.
#pragma once
#include <algorithm>
#include <array>
#include <complex>
#include <vector>
#include <cmath>
#include <cstdint>
#include <cstring>

namespace sx {

constexpr int OPS = 6, SLOTS = 24, UNI = 4, VW = 8, GROUPS = SLOTS / VW;
constexpr int TICK = 32, OS = 4, OST = TICK * OS;
constexpr double DXRATE = 49096.0;

typedef float vf __attribute__((vector_size(32)));
typedef int32_t vi __attribute__((vector_size(32)));
typedef uint32_t vu __attribute__((vector_size(32)));
static inline vf vset(float x) { return vf{x, x, x, x, x, x, x, x}; }
static inline vf vsel(vi m, vf a, vf b) { return (vf)((m & (vi)a) | (~m & (vi)b)); }
static inline vf vabs(vf a) { return (vf)((vi)a & 0x7fffffff); }
static inline vf vmin(vf a, vf b) { return vsel(a < b, a, b); }
static inline vf vld(const float *p) { vf r; memcpy(&r, p, 32); return r; }
static inline void vst(float *p, vf a) { memcpy(p, &a, 32); }

// ---- laws (from Google's code, see above) ----------------------------------------------------------------
static const uint8_t kAlg[32][6] = { // operator 6 first; bits: 1,2 to a bus, 4 add, 10,20 from a bus, 40 fb in, 80 fb out
    {0xc1, 0x11, 0x11, 0x14, 0x01, 0x14}, {0x01, 0x11, 0x11, 0x14, 0xc1, 0x14}, {0xc1, 0x11, 0x14, 0x01, 0x11, 0x14},
    {0x41, 0x11, 0x94, 0x01, 0x11, 0x14}, {0xc1, 0x14, 0x01, 0x14, 0x01, 0x14}, {0x41, 0x94, 0x01, 0x14, 0x01, 0x14},
    {0xc1, 0x11, 0x05, 0x14, 0x01, 0x14}, {0x01, 0x11, 0xc5, 0x14, 0x01, 0x14}, {0x01, 0x11, 0x05, 0x14, 0xc1, 0x14},
    {0x01, 0x05, 0x14, 0xc1, 0x11, 0x14}, {0xc1, 0x05, 0x14, 0x01, 0x11, 0x14}, {0x01, 0x05, 0x05, 0x14, 0xc1, 0x14},
    {0xc1, 0x05, 0x05, 0x14, 0x01, 0x14}, {0xc1, 0x05, 0x11, 0x14, 0x01, 0x14}, {0x01, 0x05, 0x11, 0x14, 0xc1, 0x14},
    {0xc1, 0x11, 0x02, 0x25, 0x05, 0x14}, {0x01, 0x11, 0x02, 0x25, 0xc5, 0x14}, {0x01, 0x11, 0x11, 0xc5, 0x05, 0x14},
    {0xc1, 0x14, 0x14, 0x01, 0x11, 0x14}, {0x01, 0x05, 0x14, 0xc1, 0x14, 0x14}, {0x01, 0x14, 0x14, 0xc1, 0x14, 0x14},
    {0xc1, 0x14, 0x14, 0x14, 0x01, 0x14}, {0xc1, 0x14, 0x14, 0x01, 0x14, 0x04}, {0xc1, 0x14, 0x14, 0x14, 0x04, 0x04},
    {0xc1, 0x14, 0x14, 0x04, 0x04, 0x04}, {0xc1, 0x05, 0x14, 0x01, 0x14, 0x04}, {0x01, 0x05, 0x14, 0xc1, 0x14, 0x04},
    {0x04, 0xc1, 0x11, 0x14, 0x01, 0x14}, {0xc1, 0x14, 0x01, 0x14, 0x04, 0x04}, {0x04, 0xc1, 0x11, 0x14, 0x04, 0x04},
    {0xc1, 0x14, 0x04, 0x04, 0x04, 0x04}, {0xc4, 0x04, 0x04, 0x04, 0x04, 0x04}};
static inline bool carrier(int alg, int e) { return (kAlg[alg][e] & 7) == 4; }
static inline int carriers(int alg) { int n = 0; for (int e = 0; e < OPS; e++) n += carrier(alg, e); return n; }

static inline int scale_out(int l) {
    static const int lut[] = {0, 5, 9, 13, 17, 20, 23, 25, 27, 29, 31, 33, 35, 37, 39, 41, 42, 43, 45, 46};
    return l >= 20 ? 28 + l : lut[std::max(0, l)];
}
static inline int scale_velocity(int vel, int sens) {
    static const uint8_t t[64] = {0, 70, 86, 97, 106, 114, 121, 126, 132, 138, 142, 148, 152, 156, 160, 163, 166, 170, 173, 174, 178, 181,
        184, 186, 189, 190, 194, 196, 198, 200, 202, 205, 206, 209, 211, 214, 216, 218, 220, 222, 224, 225, 227, 229, 230, 232, 233, 235,
        237, 238, 240, 241, 242, 243, 244, 246, 246, 248, 249, 250, 251, 252, 253, 254};
    return ((sens * (int(t[std::clamp(vel, 0, 127) >> 1]) - 239) + 7) >> 3) * 16;
}
static inline int scale_rate(int note, int sens) { return (sens * std::clamp(note / 3 - 7, 0, 31)) >> 3; }
static inline int scale_curve(int group, int depth, int curve) {
    static const uint8_t t[33] = {0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 11, 14, 16, 19, 23, 27, 33, 39, 47, 56, 66, 80, 94, 110, 126, 142, 158, 174,
        190, 206, 222, 238, 250};
    const int s = (curve == 0 || curve == 3) ? (group * depth * 329) >> 12 : (t[std::min(group, 32)] * depth * 329) >> 15;
    return curve < 2 ? -s : s;
}
static inline int scale_level(int note, int bp, int ld, int rd, int lc, int rc) {
    const int o = note - bp - 17;
    return o >= 0 ? scale_curve(o / 3, rd, rc) : scale_curve(-o / 3, ld, lc);
}
static const uint8_t kPitchRate[100] = {1, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13, 14, 14, 15, 16, 16, 17,
    18, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 30, 31, 33, 34, 36, 37, 38, 39, 41, 42, 44, 46, 47, 49, 51, 53, 54, 56, 58, 60, 62, 64,
    66, 68, 70, 72, 74, 76, 79, 82, 85, 88, 91, 94, 98, 102, 106, 110, 115, 120, 125, 130, 135, 141, 147, 153, 159, 165, 171, 178, 185, 193,
    202, 211, 232, 243, 254, 255};
static const int8_t kPitchLevel[100] = {-128, -116, -104, -95, -85, -76, -68, -61, -56, -52, -49, -46, -43, -41, -39, -37, -35, -33, -32, -31,
    -30, -29, -28, -27, -26, -25, -24, -23, -22, -21, -20, -19, -18, -17, -16, -15, -14, -13, -12, -11, -10, -9, -8, -7, -6, -5, -4, -3, -2,
    -1, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35,
    38, 40, 43, 46, 49, 53, 58, 65, 73, 82, 92, 103, 115, 127};
static const uint8_t kPms[8] = {0, 10, 20, 33, 55, 92, 153, 255};
static const float kAms[4] = {0.f, 0.2588f, 0.4274f, 1.f};

// ---- the sound ---------------------------------------------------------------------------------------------
enum Wave { SINE, HALF, FULL, PULSE, SAWISH, SQUARISH, DOUBLE, ALTERN, WAVES };
enum FType { F_OFF, F_LP12, F_LP24, F_BP, F_HP };
struct OpPatch {
    int level = 0, coarse = 1, fine = 0, detune = 7, mode = 0, wave = 0;
    int r[4] = {99, 99, 99, 99}, l[4] = {99, 99, 99, 0};
    int vs = 0, rs = 0, ams = 0, bp = 39, ld = 0, rd = 0, lc = 0, rc = 0;
};
struct Patch {
    OpPatch op[OPS]; // operator 6 first, as the algorithm table is
    int alg = 0, fb = 0, keysync = 1;
    int pr[4] = {99, 99, 99, 99}, pl[4] = {50, 50, 50, 50};
    int lfoSpeed = 35, lfoDelay = 0, pmd = 0, amd = 0, lfoSync = 1, lfoWave = 0, pms = 3, transpose = 0;
    float bright = 0, attack = 0, decay = 0, release = 0;     // -50..50
    float velAmt = 1, glide = 0, bend = 2;                    // 0..1, seconds, semitones
    int mode = 0, unison = 1;                                 // poly, mono, legato
    float detune = 0.2f, spread = 0.5f;
    int ftype = 0; float cutoff = 1, reso = 0, fenv = 0, fkey = 0, fvel = 0, flfo = 0, drive = 0; // cutoff 0..1: 20 Hz to 20 kHz
    float fa = 0.001f, fd = 0.3f, fs = 0, fr = 0.3f;          // seconds, level
    float wheelVib = 0.3f, wheelBright = 0, pressVib = 0, pressBright = 0.3f;
};

struct Env { // one operator's, level in octaves above 2^-14
    double lev = 0, target = 0, inc = 0; int ix = 0; bool rising = false, down = true; int out = 0, rs = 0;
    void advance(int n, const OpPatch &p) {
        ix = n;
        if (n > 3) return;
        target = std::max(16, ((scale_out(p.l[n]) >> 1) << 6) + out - 4256) / 256.0;
        rising = target > lev;
        const int q = std::min(63, ((p.r[n] * 41) >> 6) + rs);
        inc = double((4 + (q & 3)) << (8 + (q >> 2))) / 16777216.0;
    }
    void start(const OpPatch &p, int o, int r) { out = o, rs = r, lev = 0, down = true; advance(0, p); }
    double step(const OpPatch &p, double k) { // k: how much of the original's 64-sample step this tick is
        if (ix < 3 || (ix == 3 && !down)) {
            if (rising) {
                lev = std::max(lev, 1716 / 256.0);
                lev += std::floor(17.0 - lev) * inc * k;
                if (lev >= target) { lev = target; advance(ix + 1, p); }
            } else if ((lev -= inc * k) <= target) { lev = target; advance(ix + 1, p); }
        }
        return lev;
    }
    void release(const OpPatch &p) { if (down) down = false, advance(3, p); }
    void edited(const OpPatch &p) { if (ix < 4) advance(ix == 3 && down ? 2 : ix, p); }
};
struct PitchEnv { // octaves
    double lev = 0, target = 0, inc = 0; int ix = 0; bool rising = false, down = true;
    void advance(int n, const Patch &p) {
        ix = n;
        if (n > 3) return;
        target = kPitchLevel[p.pl[n]] / 32.0, rising = target > lev, inc = kPitchRate[p.pr[n]] / 21.3;
    }
    void start(const Patch &p) { lev = kPitchLevel[p.pl[3]] / 32.0, down = true; advance(0, p); }
    double step(const Patch &p, double dt) {
        if (ix < 3 || (ix == 3 && !down)) {
            lev += rising ? inc * dt : -inc * dt;
            if (rising ? lev >= target : lev <= target) lev = target, advance(ix + 1, p);
        }
        return lev;
    }
    void release(const Patch &p) { if (down) down = false, advance(3, p); }
};

struct Voice {
    bool on = false, held = false, sustained = false, dying = false;
    int note = 60, vel = 100, ch = 0; uint32_t age = 0; float kill = 1;
    Env env[OPS]; PitchEnv penv;
    float off[OPS] = {}, gain[OPS] = {};
    double pitch = 60, delay = 0; // the glide's place in semitones; the LFO's delay 0..1 (its second half fades in)
    float fe = 0, press = 0, cut = 1; int fstage = 0; // the filter envelope: attack, decay, release
    float gf = 0; // the filter's coefficient, as it stands
};

class Core {
public:
    Patch p;
    float level[OPS] = {}; // for the screen: operator 6 first, the newest voice's gain 0..1
    float cutNow = 1, lfoNow = 0, brightNow = 0, pitchNow = 0; int voices = 0;
    int envStage[OPS] = {};

    explicit Core(double rate = 44100) : sr(rate) {
        dt = TICK / sr, envk = dt / (64 / DXRATE), fbd = float(sr * OS / DXRATE);
        // the way down to the host's rate: a linear-phase lowpass, flat to 20 kHz, 100 dB down where it would fold there
        const double fc = 0.5 * (20000 + sr - 20000) / (sr * OS), beta = 9.6;
        double sum = 0;
        auto i0 = [](double x) { double s = 1, t = 1; for (int k = 1; k < 40; k++) t *= (x / (2 * k)) * (x / (2 * k)), s += t; return s; };
        for (int i = 0; i < TAPS; i++) {
            const double x = i - (TAPS - 1) / 2.0, w = 2.0 * i / (TAPS - 1) - 1;
            const double h = (std::fabs(x) < 1e-9 ? 2 * fc : std::sin(2 * M_PI * fc * x) / (M_PI * x)) * i0(beta * std::sqrt(std::max(0.0, 1 - w * w))) / i0(beta);
            fir[i] = float(h), sum += h;
        }
        for (float &c : fir) c = float(c / sum);
    }

    void edited() { dirty = true; }
    void note_on(int note, int vel, int ch) {
        if (vel == 0) return note_off(note, ch);
        const bool mono = p.mode != 0;
        if (mono) {
            if (nstack < 16) stack[nstack++] = {uint8_t(note), uint8_t(vel)};
            for (Voice &v : vs)
                if (v.on && !v.dying && (v.held || v.sustained)) {
                    v.note = note, v.ch = ch, v.held = true, v.sustained = false, last = note;
                    if (p.mode == 1) strike(v, vel, false);
                    return;
                }
        }
        int live = 0; Voice *freev = nullptr, *worst = nullptr;
        for (Voice &v : vs) {
            if (!v.on) { if (!freev) freev = &v; continue; }
            if (v.dying) continue;
            if (v.note == note && v.ch == ch && !mono) { v.dying = true; continue; } // struck again: the old one makes way
            live++;
            if (!worst || rank(v) < rank(*worst)) worst = &v;
        }
        if (live >= (mono ? 1 : 16) && worst) worst->dying = true;
        if (!freev) { // every place taken, the dying ones too: the one nearest its end
            freev = &vs[0];
            for (Voice &v : vs) if (v.dying && (!freev->dying || v.kill < freev->kill)) freev = &v;
        }
        Voice &v = *freev;
        v = Voice();
        v.on = v.held = true, v.note = note, v.ch = ch, v.age = ++clock;
        v.pitch = p.glide > 0.0005f && last >= 0 ? last : note, last = note;
        const int s = int(&v - vs);
        for (int u = 0; u < UNI; u++) {
            for (int e = 0; e < OPS; e++) phase[u][e][s] = p.keysync && u == 0 ? 0 : p.keysync ? uint32_t(u) * 0x35a1c3e7u : rnd();
            for (auto &z : filt[u]) z[s] = 0;
            for (auto &h : fbh[u]) h[s] = 0;
        }
        strike(v, vel, true);
        if (p.lfoSync && live == 0) lfo = 0.5;
    }
    void note_off(int note, int ch) {
        if (p.mode) {
            for (int i = nstack - 1; i >= 0; i--)
                if (stack[i].note == note) { memmove(stack + i, stack + i + 1, size_t(nstack - 1 - i) * sizeof(stack[0])); nstack--; break; }
            if (nstack) {
                for (Voice &v : vs) if (v.on && !v.dying && v.held) v.note = stack[nstack - 1].note, last = v.note;
                return;
            }
        }
        for (Voice &v : vs)
            if (v.on && v.held && v.note == note && v.ch == ch) { v.held = false; if (pedal) v.sustained = true; else let_go(v); }
    }
    void sustain(bool d) { pedal = d; if (!d) for (Voice &v : vs) if (v.on && v.sustained) v.sustained = false, let_go(v); }
    void bend(int ch, float x) { bends[ch & 15] = x; }
    void pressure(int ch, float x) { chp[ch & 15] = x; }
    void poly_pressure(int note, int ch, float x) { for (Voice &v : vs) if (v.on && v.note == note && v.ch == ch) v.press = x; }
    void wheel(float x) { mw = x; }
    void all_off(bool now) { nstack = 0, pedal = false; for (Voice &v : vs) if (v.on) { if (now) v.dying = true; else if (v.held || v.sustained) v.held = v.sustained = false, let_go(v); } }

    // TICK stereo samples
    void render(float *L, float *R) {
        float *oL = hist[0] + TAPS - 1, *oR = hist[1] + TAPS - 1;
        memset(oL, 0, OST * sizeof(float)), memset(oR, 0, OST * sizeof(float));
        tick();
        const int un = std::clamp(p.unison, 1, UNI);
        for (int g = 0; g < GROUPS; g++) {
            bool any = false;
            for (int i = 0; i < VW; i++) any |= vs[g * VW + i].on;
            if (any) for (int u = 0; u < un; u++) lanes(g, u, un, oL, oR);
        }
        for (Voice &v : vs) if (v.on && done(v)) v.on = false;
        for (int c = 0; c < 2; c++) {
            float *o = c ? R : L;
            for (int i = 0; i < TICK; i++) {
                const float *h = hist[c] + i * OS + OS - 1;
                vf a = vset(0);
                for (int k = 0; k < TAPS; k += VW) a += vld(h + k) * vld(fir + k);
                o[i] = a[0] + a[1] + a[2] + a[3] + a[4] + a[5] + a[6] + a[7];
            }
            memmove(hist[c], hist[c] + OST, (TAPS - 1) * sizeof(float));
        }
    }
    bool silent() const { for (const Voice &v : vs) if (v.on) return false; return true; }
    double lfo_phase() const { return lfo; }

private:
    static constexpr int TAPS = 256;
    struct N { uint8_t note, vel; };
    double sr, dt, envk; float fbd;
    Voice vs[SLOTS]; N stack[16]; int nstack = 0, last = -1; uint32_t clock = 0, seed = 0x1234567;
    bool pedal = false, dirty = false; float bends[16] = {}, chp[16] = {}, mw = 0; double lfo = 0; float sh = 0;
    alignas(32) uint32_t phase[UNI][OPS][SLOTS] = {}; alignas(32) uint32_t inc[UNI][OPS][SLOTS] = {};
    alignas(32) float g0[OPS][SLOTS] = {}, g1[OPS][SLOTS] = {}, c0[SLOTS] = {}, c1[SLOTS] = {};
    alignas(32) float filt[UNI][4][SLOTS] = {}, fbh[UNI][32][SLOTS] = {}; int fbw[UNI][GROUPS] = {};
    alignas(32) float fir[TAPS]; float hist[2][TAPS - 1 + OST] = {};

    uint32_t rnd() { seed ^= seed << 13, seed ^= seed >> 17, seed ^= seed << 5; return seed; }
    static double rank(const Voice &v) { return (v.held ? 2e9 : v.sustained ? 1e9 : 0) + v.age; } // the released first, then the oldest
    int key_of(const Voice &v) const { return std::clamp(v.note + p.transpose, 0, 127); } // the key a transposed sound is scaled by, as the original's
    int out_of(const OpPatch &o, const Voice &v) const {
        int l = std::min(127, scale_out(o.level) + scale_level(key_of(v), o.bp, o.ld, o.rd, o.lc, o.rc)) * 32;
        return std::max(0, l + scale_velocity(int(100 + (v.vel - 100) * p.velAmt), o.vs));
    }
    void strike(Voice &v, int vel, bool fresh) {
        v.vel = vel;
        for (int e = 0; e < OPS; e++) {
            const double was = v.env[e].lev;
            v.env[e].start(p.op[e], out_of(p.op[e], v), scale_rate(key_of(v), p.op[e].rs));
            if (!fresh) v.env[e].lev = was, v.env[e].advance(0, p.op[e]); // a mono voice struck again goes on from where it is
            v.off[e] = bright_of(e, v);
        }
        v.penv.start(p), v.fstage = 0;
        if (fresh) v.delay = 0;
    }
    void let_go(Voice &v) { for (int e = 0; e < OPS; e++) v.env[e].release(p.op[e]); v.penv.release(p); v.fstage = 2; }
    float bright_of(int e, const Voice &v) const { // octaves more or less out of a modulator; feedback's own operator too
        if (carrier(p.alg, e)) return 0;
        const float press = std::max(v.press, chp[v.ch & 15]);
        return std::clamp(p.bright / 50 + mw * p.wheelBright + press * p.pressBright, -1.5f, 1.5f) * 3.f;
    }
    bool done(Voice &v) const {
        if (v.dying) return v.kill <= 0;
        if (v.held || v.sustained) return false;
        for (int e = 0; e < OPS; e++) if (carrier(p.alg, e) && (v.gain[e] > 0 || v.env[e].ix < 4)) return false;
        return true;
    }
    void tick() {
        if (dirty) {
            dirty = false;
            for (Voice &v : vs) if (v.on) for (int e = 0; e < OPS; e++) v.env[e].edited(p.op[e]);
        }
        // the LFO, one for all voices, as the original's
        int s = p.lfoSpeed == 0 ? 1 : (165 * p.lfoSpeed) >> 6;
        s *= s < 160 ? 11 : 11 + ((s - 160) >> 4);
        lfo += 25190424.0 * s / 4294967296.0 * dt;
        if (lfo >= 1) lfo -= std::floor(lfo), sh = float(rnd() & 0xff) / 127.5f - 1;
        const float t = float(lfo); float w = 0;
        switch (p.lfoWave) {
        case 0: w = t < 0.5f ? 4 * t - 1 : 3 - 4 * t; break;
        case 1: w = 1 - 2 * (t < 0.5f ? t + 0.5f : t - 0.5f); break;
        case 2: w = 2 * (t < 0.5f ? t + 0.5f : t - 0.5f) - 1; break;
        case 3: w = t < 0.5f ? 1 : -1; break;
        case 4: w = std::sin(2 * float(M_PI) * t); break;
        default: w = sh;
        }
        lfoNow = w;
        int da = 99 - p.lfoDelay, da2;
        if (da == 99) da = da2 = 1 << 24;
        else da = (16 + (da & 15)) << (1 + (da >> 4)), da2 = std::max(0x80, da & 0xff80);
        const double u = 25190424.0 / 4294967296.0 * dt;
        const float pmd = float((p.pmd * 165) >> 6) / 256, amd = p.amd / 99.f, pms = kPms[p.pms & 7] / 256.f;
        const float com = 1.f / carriers(p.alg);
        const Voice *top = nullptr; voices = 0;
        for (int i = 0; i < SLOTS; i++) {
            Voice &v = vs[i];
            for (int e = 0; e < OPS; e++) g0[e][i] = g1[e][i];
            c0[i] = c1[i];
            if (!v.on) { for (int e = 0; e < OPS; e++) g0[e][i] = g1[e][i] = 0; continue; }
            const bool born = v.gf == 0;
            if (!v.dying) { voices++; if (!top || v.age > top->age) top = &v; }
            v.delay = std::min(1.0, v.delay + u * (v.delay < 0.5 ? da : da2));
            const float fade = v.delay < 0.5 ? 0 : float(v.delay * 2 - 1), press = std::max(v.press, chp[v.ch & 15]);
            const float vib = std::min(1.f, pmd * fade + mw * p.wheelVib + press * p.pressVib);
            const float sens = std::max(pms, mw * p.wheelVib + press * p.pressVib > 0 ? 0.13f : 0.f); // a wheel's vibrato is heard whatever the sound's sensitivity
            if (p.glide > 0.0005f) v.pitch += (v.note - v.pitch) * (1 - std::exp(-dt * 4 / p.glide)); else v.pitch = v.note;
            const double mod = v.penv.step(p, dt) + vib * sens * w + bends[v.ch & 15] * p.bend / 12;
            const double base = std::log2(440.0) + (v.pitch - 69 + p.transpose) / 12 + mod;
            const float am = amd * fade * (1 - w) * 0.5f;
            const double speed[4] = {std::exp2(-p.attack / 10), std::exp2(-p.decay / 10), std::exp2(-p.decay / 10), std::exp2(-p.release / 10)};
            if (v.dying) v.kill = std::max(0.f, v.kill - float(dt / 0.003));
            for (int e = 0; e < OPS; e++) {
                const OpPatch &o = p.op[e];
                Env &en = v.env[e];
                const double lev = en.step(o, envk * speed[std::min(en.ix, 3)]);
                const float want = float(out_of(o, v) - en.out) / 256 + bright_of(e, v); // what was turned since the note began, and the brightness
                v.off[e] += (want - v.off[e]) * 0.15f;
                float x = float(lev) + v.off[e] - am * kAms[o.ams & 3] * 8;
                if (!carrier(p.alg, e)) x = std::min(x, 15.6f);
                float g = std::max(0.f, std::exp2(x - 14) - 0.00013f) * v.kill;
                if (o.level == 0 && v.off[e] <= 0 ) g = 0;
                v.gain[e] = g, g1[e][i] = carrier(p.alg, e) ? g * com : g;
                double f;
                if (o.mode == 0) f = base + (o.coarse ? std::log2(double(o.coarse)) : -1) + std::log2(1 + 0.01 * o.fine) + 12606.0 / 16777216 * (o.detune - 7);
                else f = std::log2(10.0) * ((o.coarse & 3) + o.fine * 0.01) + (o.detune > 7 ? 13457.0 / 16777216 * (o.detune - 7) : 0) + mod;
                const double hz = std::min(std::exp2(f), 20000.0);
                const int un = std::clamp(p.unison, 1, UNI);
                for (int k = 0; k < un; k++) {
                    static const float place[UNI][UNI] = {{0}, {-1, 1}, {0, -1, 1}, {-1, 0.35f, -0.35f, 1}};
                    const double d = p.detune * p.detune * 60 / 1200 * place[un - 1][k];
                    inc[k][e][i] = uint32_t(int64_t(hz * std::exp2(d) / (sr * OS) * 4294967296.0));
                }
            }
            // the filter's envelope and place
            const float at = 1 - std::exp(float(-dt) * 3 / std::max(0.0005f, p.fa));
            if (v.fstage == 0) { v.fe += (1.05f - v.fe) * at; if (v.fe >= 1) v.fe = 1, v.fstage = 1; }
            else v.fe += ((v.fstage == 1 ? p.fs : 0) - v.fe) * (1 - std::exp(float(-dt) * 4 / std::max(0.002f, v.fstage == 1 ? p.fd : p.fr)));
            v.cut = std::clamp(p.cutoff + (p.fenv * v.fe * 7 + p.fkey * (float(v.pitch) - 60) / 12 + p.fvel * (v.vel - 100) / 127.f * 4 + p.flfo * w * 3) / 9.966f, 0.f, 1.f);
            v.gf = std::tan(float(M_PI) * std::min(20.f * std::pow(1000.f, v.cut), 20000.f) / float(sr * OS));
            c1[i] = v.gf;
            if (born) c0[i] = v.gf;
        }
        if (top) {
            for (int e = 0; e < OPS; e++) level[e] = std::min(1.f, top->gain[e] / 2), envStage[e] = top->env[e].ix;
            cutNow = top->cut, pitchNow = float(top->penv.lev);
            brightNow = std::clamp(p.bright + 50 * (mw * p.wheelBright + std::max(top->press, chp[top->ch & 15]) * p.pressBright), -50.f, 50.f);
        } else for (float &x : level) x = 0;
    }

public:
    // ---- the picture of the harmonics: which operator makes what ----
    struct Shot { int alg = 0, fb = 0, ftype = 0, live = 0; int wave[OPS] = {}; float ratio[OPS] = {}, gain[OPS] = {}, ph[OPS] = {}, fc = 1, q = 1.4f, q2 = 1.4f; }; // fc in fundamentals
    // the newest voice as it stands; at rest, the sound as a C3 begins it
    Shot shot() const {
        Shot s; s.alg = p.alg, s.fb = p.fb, s.ftype = p.ftype;
        const Voice *top = nullptr;
        for (const Voice &v : vs) if (v.on && !v.dying && (!top || v.age > top->age)) top = &v;
        const double base = 440 * std::exp2(((top ? top->pitch : 48.0) - 69 + p.transpose) / 12);
        float peak = 0;
        for (int e = 0; e < OPS; e++) {
            const OpPatch &o = p.op[e]; const bool car = carrier(p.alg, e);
            s.wave[e] = std::clamp(o.wave, 0, WAVES - 1);
            s.ratio[e] = o.mode ? float(std::pow(10.0, (o.coarse & 3) + o.fine * 0.01) / base) : (o.coarse ? float(o.coarse) : 0.5f) * (1 + 0.01f * o.fine);
            if (top) s.gain[e] = top->gain[e], s.ratio[e] *= float(std::exp2(o.mode ? 0 : 12606.0 / 16777216 * (o.detune - 7))), s.ph[e] = float(phase[0][e][top - vs]) * 2.3283064e-10f;
            else if (o.level > 0) s.gain[e] = float(std::exp2((((scale_out(o.l[0]) >> 1) << 6) + scale_out(o.level) * 32 - 4256) / 256.0 - 14 + (car ? 0 : std::min(1.5f, p.bright / 50) * 3)));
            s.gain[e] = std::round(s.gain[e] * 512) / 512; // (a picture need not be worked out again for less)
            if (car) peak = std::max(peak, s.gain[e]);
        }
        s.live = top && peak > 0;
        const float cut = top ? top->cut : std::clamp(p.cutoff + std::max(0.f, p.fenv) * 0.7f, 0.f, 1.f);
        s.fc = std::round(float(20 * std::pow(1000.0, double(cut)) / base) * 16) / 16;
        s.q = 1.414f - 1.38f * p.reso, s.q2 = 1.848f;
        if (p.ftype == F_LP24) s.q = 0.765f - 0.735f * p.reso;
        return s;
    }
    struct Partial { float at, level, without[OPS]; int by; }; // at in fundamentals; levels 0..1 over 48 dB; without: with operator e silenced
    // eight cycles, seven times over side by side: whole, and once without each operator. Not for the audio thread.
    static std::vector<Partial> partials(const Shot &s) {
        constexpr int N = 2048, CYC = 8; static_assert(VW >= 1 + OPS, "a lane for each operator");
        const uint8_t *alg = kAlg[s.alg]; vf mute[OPS]; std::vector<std::array<float, VW>> out(N);
        for (int e = 0; e < OPS; e++) { mute[e] = vset(s.gain[e]); mute[e][1 + e] = 0; }
        const float k = s.fb ? std::ldexp(1.f, s.fb - 9) : 0; vf h1 = vset(0), h2 = vset(0);
        for (int i = -N / CYC; i < N; i++) {
            vf bus[3] = {vset(0), vset(0), vset(0)}, tap = vset(0);
            for (int e = 0; e < OPS; e++) {
                const int fl = alg[e], ib = (fl >> 4) & 3, ob = fl & 3;
                const double x = double(s.ratio[e]) * i * CYC / N + s.ph[e]; vf m = vset(float(x - std::floor(x)));
                if (ib) m += bus[ib];
                if (fl & 0x40) m += (h1 + h2) * k;
                const vf y = wave(s.wave[e], m) * mute[e];
                if (fl & 0x80) tap = y;
                bus[ob] = fl & 4 ? bus[ob] + y : y;
            }
            h2 = h1, h1 = tap;
            if (i >= 0) { const float w = float(0.5 - 0.5 * std::cos(2 * M_PI * i / N)); const vf y = bus[0] * w; memcpy(out[size_t(i)].data(), &y, sizeof y); }
        }
        std::vector<std::array<float, N / 2>> mag(1 + OPS);
        std::vector<std::complex<float>> f(N);
        static const std::vector<std::complex<float>> turn = [] { std::vector<std::complex<float>> t(N / 2); for (int i = 0; i < N / 2; i++) t[size_t(i)] = std::polar(1.f, float(-2 * M_PI * i / N)); return t; }();
        static const std::vector<int> back = [] { std::vector<int> t(N); for (int i = 0; i < N; i++) { int j = 0; for (int b = 1; b < N; b <<= 1) j = j << 1 | ((i & b) != 0); t[size_t(i)] = j; } return t; }();
        for (int a = 0; a < 1 + OPS; a += 2) { // two real ones at a time
            for (int i = 0; i < N; i++) f[size_t(back[size_t(i)])] = {out[size_t(i)][size_t(a)], out[size_t(i)][size_t(a + 1)]};
            for (int len = 2; len <= N; len <<= 1) for (int h = 0; h < len / 2; h++) {
                const std::complex<float> t = turn[size_t(h * (N / len))];
                for (int i = h; i < N; i += len) { const auto u = f[size_t(i)], z = f[size_t(i + len / 2)]; const std::complex<float> v(z.real() * t.real() - z.imag() * t.imag(), z.real() * t.imag() + z.imag() * t.real()); f[size_t(i)] = u + v, f[size_t(i + len / 2)] = u - v; }
            }
            for (int i = 1; i < N / 2; i++) {
                const auto x = f[size_t(i)], y = std::conj(f[size_t(N - i)]); const float g = pass(s, float(i) / CYC);
                mag[size_t(a)][size_t(i)] = std::abs(x + y) * g; if (a + 1 < 1 + OPS) mag[size_t(a + 1)][size_t(i)] = std::abs(x - y) * g;
            }
        }
        int up[OPS]; // how far above the foot each stands
        { int bd[3] = {0, 0, 0}; std::vector<int> in[OPS], bus[3];
          for (int e = 0; e < OPS; e++) { const int fl = alg[e], ib = (fl >> 4) & 3, ob = fl & 3; if (ib) in[e] = bus[ib]; if (!(fl & 4)) bus[ob].clear(); bus[ob].push_back(e); }
          (void)bd; for (int &u : up) u = 0;
          for (int e = OPS - 1; e >= 0; e--) for (int m : in[e]) up[m] = std::max(up[m], up[e] + 1); }
        const auto &all = mag[0]; float pk = 1e-9f; for (int i = 3; i < N / 2 - 2; i++) pk = std::max(pk, all[size_t(i)]);
        auto db = [&](float m) { return std::clamp(1 + 20 * std::log10(m / pk + 1e-9f) / 48, 0.f, 1.f); };
        std::vector<Partial> r;
        for (int i = 4; i < 32 * CYC + 4; i++) {
            const float m = all[size_t(i)]; if (m < all[size_t(i - 1)] || m <= all[size_t(i + 1)] || db(m) <= 0.03f) continue;
            const float l = all[size_t(i - 1)], h = all[size_t(i + 1)], d = 2 * m - l - h; // (between two bins)
            Partial q; q.at = (float(i) + (d > 0 ? 0.5f * (h - l) / d : 0)) / CYC, q.level = db(m), q.by = -1; float best = 0;
            for (int e = 0; e < OPS; e++) {
                float w = 0; for (int j = -2; j <= 2; j++) w = std::max(w, mag[size_t(1 + e)][size_t(i + j)]);
                if (std::fabs(w - m) < 0.02f * m) w = m;
                q.without[e] = db(w);
                const float drop = (m - w) / m; // whoever stands highest among those it needs
                if (drop > 0.5f && (q.by < 0 || up[e] > up[q.by] || (up[e] == up[q.by] && drop > best))) q.by = e, best = drop;
            }
            if (q.by < 0) for (int e = 0; e < OPS; e++) if (q.level - q.without[e] > best) best = q.level - q.without[e], q.by = e;
            r.push_back(q);
        }
        if (r.size() > 48) { std::nth_element(r.begin(), r.begin() + 48, r.end(), [](const Partial &a, const Partial &b) { return a.level > b.level; }); r.resize(48); std::sort(r.begin(), r.end(), [](const Partial &a, const Partial &b) { return a.at < b.at; }); }
        return r;
    }
private:
    static float pass(const Shot &s, float f) { // the filter, at f fundamentals
        const float w = f / std::max(0.01f, s.fc), a = 1 - w * w, n = std::sqrt(a * a + s.q * s.q * w * w);
        switch (s.ftype) {
        case F_LP12: return 1 / n;
        case F_LP24: return 1 / n / std::sqrt(a * a + s.q2 * s.q2 * w * w);
        case F_BP: return s.q * w / n;
        case F_HP: return w * w / n;
        }
        return 1;
    }
    static inline vf sine(vf x) { // of x cycles
        x -= __builtin_convertvector(__builtin_convertvector(x, vi), vf);
        const vf a = vabs(x), one = vset(1), half = vset(0.5f);
        vf b = vsel(a > half, one - a, a);                       // 0..0.5, the sign turned past the half
        const vi neg = (vi)(x < vset(0)) ^ (vi)(a > half);
        b = vmin(b, half - b);
        const vf z = b * b;
        vf y = b * (6.283185160f + z * (-41.34167747f + z * (81.60097386f + z * (-76.56786388f + z * 39.63039172f))));
        return (vf)((vi)y ^ (neg & (vi)vset(-0.f)));
    }
    static inline vf wave(int w, vf x) {
        switch (w) {
        case SINE: return sine(x);
        case HALF: { const vf y = sine(x); return vsel(y > vset(0), y, vset(0)) * 1.27f - 0.4043f; }
        case FULL: return vabs(sine(x)) * 1.6f - 1.0186f;
        case PULSE: { const vf y = sine(x) * 0.5f + 0.5f, z = y * y; return z * z * 1.5f - 0.4102f; }
        case SAWISH: return sine(x + sine(x) * 0.18f);
        case SQUARISH: { const vf y = sine(x) * 2.2f; return y / (1 + vabs(y)) * 1.4f; }
        case DOUBLE: return (sine(x) + sine(x * 2)) * 0.57f;
        default: { const vf y = sine(x); return y * vabs(y); }
        }
    }

    void lanes(int g, int u, int un, float *oL, float *oR) {
        const int at = g * VW; const uint8_t *alg = kAlg[p.alg];
        vu ph[OPS], in[OPS]; vf ga[OPS], dg[OPS]; int wv[OPS]; bool sounding[OPS];
        const float k = 1.f / OST;
        for (int e = 0; e < OPS; e++) {
            memcpy(&ph[e], phase[u][e] + at, 32), memcpy(&in[e], inc[u][e] + at, 32);
            ga[e] = vld(g0[e] + at), dg[e] = (vld(g1[e] + at) - ga[e]) * k, wv[e] = std::clamp(p.op[e].wave, 0, WAVES - 1);
            sounding[e] = false;
            for (int i = 0; i < VW; i++) sounding[e] |= g0[e][at + i] > 0 || g1[e][at + i] > 0;
        }
        const float fbk = p.fb ? std::ldexp(1.f, p.fb - 9) : 0;
        const int d1 = int(fbd), d2 = int(2 * fbd); const float f1 = fbd - d1, f2 = 2 * fbd - d2;
        int w = fbw[u][g];
        auto tap = [&](int d) { return vld(fbh[u][(w - d) & 31] + at); };
        static const float place[UNI][UNI] = {{0}, {-1, 1}, {0, -1, 1}, {-0.6f, 1, -1, 0.6f}};
        const float pan = p.spread * place[un - 1][u], amp = 0.5f / std::sqrt(float(un));
        const vf pl = vset(amp * std::sqrt(1 - pan)), pr = vset(amp * std::sqrt(1 + pan));
        const int ft = p.ftype; const bool drv = p.drive > 0.001f; const float dr = 1 + p.drive * p.drive * 24, mk = 1 / std::sqrt(dr);
        vf c = vld(c0 + at), dc = (vld(c1 + at) - c) * k;
        vf z0 = vld(filt[u][0] + at), z1 = vld(filt[u][1] + at), z2 = vld(filt[u][2] + at), z3 = vld(filt[u][3] + at);
        const float q = 1.414f - 1.38f * p.reso, qb = ft == F_LP24 ? 1.848f : q, qa = ft == F_LP24 ? 0.765f - 0.735f * p.reso : q;
        for (int n = 0; n < OST; n++) {
            vf bus[3] = {vset(0), vset(0), vset(0)};
            for (int e = 0; e < OPS; e++) {
                const int fl = alg[e], ib = (fl >> 4) & 3, ob = fl & 3;
                const vf src = ib ? bus[ib] : vset(0);
                if (!sounding[e]) {
                    if (!(fl & 4)) bus[ob] = vset(0);
                    if (fl & 0x80) vst(fbh[u][w & 31] + at, vset(0));
                } else {
                    vf m = src;
                    if ((fl & 0x40) && fbk > 0) m += (tap(d1) * (1 - f1) + tap(d1 + 1) * f1 + tap(d2) * (1 - f2) + tap(d2 + 1) * f2) * fbk;
                    const vf y = wave(wv[e], __builtin_convertvector((vi)ph[e], vf) * 2.3283064365386963e-10f + m) * ga[e];
                    if (fl & 0x80) vst(fbh[u][w & 31] + at, y);
                    bus[ob] = fl & 4 ? bus[ob] + y : y;
                }
                ph[e] += in[e], ga[e] += dg[e];
            }
            w++;
            vf x = bus[0];
            if (drv) x *= dr, x = x / (1 + vabs(x)) * (mk * 1.5f);
            if (ft) {
                c += dc;
                const vf a1 = 1 / (1 + c * (c + qa)), hp = (x - (qa + c) * z0 - z1) * a1, bp = c * hp + z0, lp = c * bp + z1;
                z0 = c * hp + bp, z1 = c * bp + lp;
                if (ft == F_LP24) {
                    const vf b1 = 1 / (1 + c * (c + qb)), h2 = (lp - (qb + c) * z2 - z3) * b1, p2 = c * h2 + z2, l2 = c * p2 + z3;
                    z2 = c * h2 + p2, z3 = c * p2 + l2, x = l2;
                } else x = ft == F_LP12 ? lp : ft == F_BP ? bp * q : hp;
            }
            const vf l = x * pl, r = x * pr;
            oL[n] += l[0] + l[1] + l[2] + l[3] + l[4] + l[5] + l[6] + l[7];
            oR[n] += r[0] + r[1] + r[2] + r[3] + r[4] + r[5] + r[6] + r[7];
        }
        fbw[u][g] = w & 31;
        for (int e = 0; e < OPS; e++) memcpy(phase[u][e] + at, &ph[e], 32);
        vst(filt[u][0] + at, z0), vst(filt[u][1] + at, z1), vst(filt[u][2] + at, z2), vst(filt[u][3] + at, z3);
    }
};
} // namespace sx

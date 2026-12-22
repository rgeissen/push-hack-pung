// Sextant's effects, at the host's rate: the converter, chorus, delay, reverb and the output stage.
#pragma once
#include <algorithm>
#include <cmath>
#include <cstdint>
#include <cstring>
#include <vector>
namespace sx {
struct Line { // a delay line read between its samples (cubic)
    std::vector<float> b; uint32_t m = 0, w = 0;
    void size(int n) { uint32_t s = 1; while (s < uint32_t(n) + 8) s <<= 1; b.assign(s, 0), m = s - 1; }
    void put(float x) { b[++w & m] = x; }
    float at(uint32_t d) const { return b[(w - d) & m]; }
    float read(float d) const {
        const uint32_t i = uint32_t(d); const float f = d - float(i), a = at(i ? i - 1 : 0), p = at(i), q = at(i + 1), z = at(i + 2);
        const float c1 = 0.5f * (q - a), c2 = a - 2.5f * p + 2 * q - 0.5f * z, c3 = 0.5f * (z - a) + 1.5f * (p - q);
        return ((c3 * f + c2) * f + c1) * f + p;
    }
    void clear() { std::fill(b.begin(), b.end(), 0.f); }
};
struct FxSet {
    float chorus = 0, chRate = 0.3f, chDepth = 0.5f, delay = 0, dlSeconds = 0.375f, dlFb = 0.35f, dlTone = 0.6f, reverb = 0, rvDecay = 0.45f, rvDamp = 0.4f, gain = 1;
    int converter = 0;
};
class Fx {
public:
    FxSet s;
    explicit Fx(float rate) : sr(rate) {
        ch.size(int(sr * 0.05f)); for (auto &l : dl) l.size(int(sr * 2.2f));
        static const float ms[8] = {31.71f, 37.11f, 40.23f, 44.14f, 50.37f, 56.21f, 61.93f, 68.77f}, ap[4] = {4.77f, 3.59f, 12.73f, 9.31f};
        for (int i = 0; i < 8; i++) len[i] = ms[i] * sr / 1000, rv[i].size(int(len[i]) + 64);
        for (int i = 0; i < 4; i++) for (auto &c : dif) c[i].size(int(ap[i] * sr / 1000) + 8), apl[i] = uint32_t(ap[i] * sr / 1000);
        pre.size(int(sr * 0.05f));
        for (int i = 0; i < 1024; i++) sn[i] = std::sin(2 * float(M_PI) * i / 1024);
    }
    void clear() { ch.clear(); for (auto &l : dl) l.clear(); for (auto &l : rv) l.clear(); for (auto &c : dif) for (auto &l : c) l.clear(); pre.clear(); memset(lp, 0, sizeof lp); fresh = true; }
    void run(float *L, float *R, int n) {
        const float k = 1 - std::exp(-1 / (0.02f * sr)), dc = 1 - 2 * float(M_PI) * 5 / sr;
        const float tone = 1 - std::exp(-2 * float(M_PI) * 600 * std::pow(28.f, s.dlTone) / sr), damp = 1 - std::exp(-2 * float(M_PI) * 14000 * std::pow(0.09f, s.rvDamp) / sr);
        const float t60 = 0.35f * std::pow(40.f, s.rvDecay); float g[8];
        for (int i = 0; i < 8; i++) g[i] = std::pow(10.f, -3 * len[i] / sr / t60);
        const float target = std::min(s.dlSeconds, 2.f) * sr;
        if (fresh) fresh = false, mc = s.chorus, md = s.delay, mr = s.reverb, mg = s.gain, dt = target; // from silence nothing glides: a first note is as loud as the next
        for (int i = 0; i < n; i++) {
            mc += (s.chorus - mc) * k, md += (s.delay - md) * k, mr += (s.reverb - mr) * k, mg += (s.gain - mg) * k;
            dt += (target - dt) * k * 0.25f;
            float l = L[i], r = R[i];
            dcl = l - dx[0] + dc * dcl, dx[0] = l, l = dcl; dcr = r - dx[1] + dc * dcr, dx[1] = r, r = dcr;
            if (s.converter) l = conv(l, hold[0]), r = conv(r, hold[1]);
            const float in = (l + r) * 0.5f;
            if (mc > 1e-4f) { // three taps a third of a turn apart, so the pitch of the whole stands still
                ch.put(in); a1 += s.chRate / sr, a1 -= std::floor(a1); a2 += s.chRate * 0.37f / sr, a2 -= std::floor(a2);
                float t[3];
                for (int j = 0; j < 3; j++) t[j] = ch.read((8.f + (sine(a1 + j / 3.f) * 2.6f + sine(a2 * 3 + j / 3.f) * 0.5f) * s.chDepth) * sr / 1000);
                const float dry = 1 - 0.4f * mc;
                l = l * dry + (t[0] + 0.55f * t[1] - 0.35f * t[2]) * 0.75f * mc, r = r * dry + (t[2] + 0.55f * t[1] - 0.35f * t[0]) * 0.75f * mc;
            }
            float el = 0, er = 0;
            if (md > 1e-4f) { // from side to side
                el = dl[0].read(std::max(4.f, dt)), er = dl[1].read(std::max(4.f, dt));
                lp[8] += (el - lp[8]) * tone, lp[9] += (er - lp[9]) * tone;
                dl[0].put(sat((l + r) * 0.5f + lp[9] * s.dlFb)), dl[1].put(sat(lp[8] * std::max(0.25f, s.dlFb)));
            }
            const float wl = l + el * md, wr = r + er * md;
            float ol = wl, orr = wr;
            if (mr > 1e-4f) {
                pre.put(0); pre.b[pre.w & pre.m] = (wl + wr) * 0.5f;
                float x = pre.at(uint32_t(0.012f * sr)), xl = x + (wl - wr) * 0.25f, xr = x - (wl - wr) * 0.25f;
                for (int j = 0; j < 4; j++) xl = allpass(dif[0][j], apl[j], xl, j < 2 ? 0.7f : 0.6f), xr = allpass(dif[1][j], apl[j] + 7, xr, j < 2 ? 0.7f : 0.6f);
                rl += 0.41f / sr, rl -= std::floor(rl);
                float d[8], sum = 0;
                for (int j = 0; j < 8; j++) {
                    d[j] = rv[j].read(len[j] - 20 + (j & 1 ? sine(rl + j * 0.125f) : sine(1 - rl + j * 0.125f)) * 9);
                    lp[j] += (d[j] * g[j] - lp[j]) * damp, d[j] = lp[j], sum += d[j];
                }
                for (int j = 0; j < 8; j++) rv[j].put((j & 1 ? xr : xl) * 0.35f + d[(j + 1) & 7] - sum * 0.25f);
                const float wet = mr * 1.15f, dry = 1 - 0.35f * mr;
                ol = wl * dry + (d[0] - d[2] + d[4] - d[6]) * wet, orr = wr * dry + (d[1] - d[3] + d[5] - d[7]) * wet;
            }
            L[i] = knee(ol * mg), R[i] = knee(orr * mg);
        }
    }
private:
    bool fresh = true; float sr, len[8], sn[1024], mc = 0, md = 0, mr = 0, mg = 1, dt = 8000, dcl = 0, dcr = 0, dx[2] = {}, lp[10] = {}, a1 = 0, a2 = 0, rl = 0, hold[2] = {};
    Line ch, dl[2], rv[8], dif[2][4], pre; uint32_t apl[4];
    float sine(float p) const { p -= std::floor(p); const float x = p * 1024; const int i = int(x); return sn[i & 1023] + (sn[(i + 1) & 1023] - sn[i & 1023]) * (x - float(i)); }
    static float sat(float x) { return x / std::sqrt(1 + 0.12f * x * x); }
    static float allpass(Line &l, uint32_t d, float x, float g) { const float y = l.at(d - 1), v = x + y * g; l.put(v); return y - v * g; }
    static float knee(float x) { const float a = std::fabs(x); return a <= 0.7f ? x : std::copysign(0.7f + 0.29f * std::tanh((a - 0.7f) / 0.29f), x); } // clean below -3 dB
    static float conv(float x, float &h) { // a twelve-bit mantissa with four gain steps, as the converters of the time had, and their gentle top
        const float a = std::fabs(x); const float s = 2048.f * (a < 0.125f ? 8 : a < 0.25f ? 4 : a < 0.5f ? 2 : 1);
        return h += (std::floor(x * s + 0.5f) / s - h) * 0.86f;
    }
};
} // namespace sx

// Sextant's parameters, in the order a host is given them. A key keeps its name, its meaning and its place for good.
#pragma once
#include <string>
#include <vector>
namespace sx {
struct Param { std::string key, name, abbr; char type; float min, max, def; const char *unit; std::vector<const char *> opts; int page; }; // type f, i, e
inline std::vector<std::string> &pages() { static std::vector<std::string> p; return p; }
inline const std::vector<Param> &params() {
    static const std::vector<Param> all = [] {
        std::vector<Param> v; auto &pg = pages(); int at = 0;
        auto page = [&](const char *n) { pg.push_back(n), at = int(pg.size()) - 1; };
        auto f = [&](std::string k, std::string n, const char *s, float a, float b, float d, const char *u = "") { v.push_back({k, n, s, 'f', a, b, d, u, {}, at}); };
        auto i = [&](std::string k, std::string n, const char *s, int a, int b, int d, const char *u = "") { v.push_back({k, n, s, 'i', float(a), float(b), float(d), u, {}, at}); };
        auto e = [&](std::string k, std::string n, const char *s, std::vector<const char *> o, int d) { v.push_back({k, n, s, 'e', 0, float(o.size() - 1), float(d), "", o, at}); };
        page("Play");
        f("brightness", "Brightness", "Bright", -50, 50, 0), f("attack", "Attack", "Attack", -50, 50, 0), f("decay", "Decay", "Decay", -50, 50, 0), f("release", "Release", "Release", -50, 50, 0);
        i("feedback", "Feedback", "Fdbk", 0, 7, 0), f("cutoff", "Cutoff", "Cutoff", 0, 100, 100), f("chorus", "Chorus", "Chorus", 0, 100, 0, "%"), f("reverb", "Reverb", "Reverb", 0, 100, 0, "%");
        page("Levels");
        for (int o = 1; o <= 6; o++) { const std::string n = std::to_string(o); i("op" + n + "_level", "Op " + n + " Level", ("Op " + n).c_str(), 0, 99, o == 1 ? 99 : 0); v.back().abbr = "Op " + n; }
        i("algorithm", "Algorithm", "Algo", 1, 32, 1), f("volume", "Volume", "Volume", 0, 200, 100, "%");
        page("Ratios");
        for (int o = 1; o <= 6; o++) { const std::string n = std::to_string(o); i("op" + n + "_coarse", "Op " + n + " Ratio", "", 0, 31, 1); v.back().abbr = "Op " + n; }
        i("transpose", "Transpose", "Transp", -24, 24, 0, "st"), e("converter", "Converter", "Conv", {"Clean", "Vintage"}, 0);
        page("Filter");
        e("filter_type", "Filter Type", "Type", {"Off", "LP 12 dB", "LP 24 dB", "Band Pass", "High Pass"}, 0), f("resonance", "Resonance", "Reso", 0, 100, 0, "%");
        f("filter_env", "Filter Env", "Env", -100, 100, 0, "%"), f("filter_key", "Filter Keys", "Key", 0, 100, 0, "%"), f("filter_velocity", "Filter Vel", "Vel", 0, 100, 0, "%");
        f("filter_lfo", "Filter LFO", "LFO", -100, 100, 0, "%"), f("drive", "Drive", "Drive", 0, 100, 0, "%");
        page("Filter Env");
        f("filter_attack", "Filter Attack", "Attack", 0, 100, 0), f("filter_decay", "Filter Decay", "Decay", 0, 100, 55), f("filter_sustain", "Filter Sustain", "Sustain", 0, 100, 0, "%"), f("filter_release", "Filter Release", "Release", 0, 100, 50);
        page("LFO");
        e("lfo_wave", "LFO Wave", "Wave", {"Triangle", "Saw Down", "Saw Up", "Square", "Sine", "S&H"}, 0), i("lfo_speed", "LFO Speed", "Speed", 0, 99, 35), i("lfo_delay", "LFO Delay", "Delay", 0, 99, 0);
        i("lfo_pitch", "LFO Pitch", "Pitch", 0, 99, 0), i("lfo_amp", "LFO Amp", "Amp", 0, 99, 0), i("pitch_sens", "Pitch Sens", "P Sens", 0, 7, 3), e("lfo_sync", "LFO Key Sync", "Sync", {"Off", "On"}, 1), e("osc_sync", "Key Restart", "Op Sync", {"Off", "On"}, 1);
        page("Pitch Env");
        for (int s = 1; s <= 4; s++) i("pitch_rate" + std::to_string(s), "Pitch Rate " + std::to_string(s), "", 0, 99, 99), v.back().abbr = "Rate " + std::to_string(s);
        for (int s = 1; s <= 4; s++) i("pitch_level" + std::to_string(s), "Pitch Level " + std::to_string(s), "", 0, 99, 50), v.back().abbr = "Level " + std::to_string(s);
        page("Voice");
        e("voice_mode", "Voice Mode", "Mode", {"Poly", "Mono", "Legato"}, 0), i("unison", "Unison", "Unison", 1, 4, 1), f("detune", "Unison Detune", "Detune", 0, 100, 20, "%"), f("spread", "Unison Spread", "Spread", 0, 100, 60, "%");
        f("glide", "Glide", "Glide", 0, 100, 0), i("bend_range", "Bend Range", "Bend", 0, 48, 2, "st"), f("velocity", "Velocity", "Vel", 0, 100, 100, "%");
        page("Expression");
        f("wheel_vibrato", "Wheel Vibrato", "Whl Vib", 0, 100, 30, "%"), f("wheel_bright", "Wheel Bright", "Whl Brt", -100, 100, 0, "%"), f("press_vibrato", "Press Vibrato", "Prs Vib", 0, 100, 0, "%"), f("press_bright", "Press Bright", "Prs Brt", -100, 100, 25, "%");
        page("Effects");
        f("chorus_rate", "Chorus Rate", "Ch Rate", 0, 100, 35), f("chorus_depth", "Chorus Depth", "Ch Dep", 0, 100, 50, "%"), f("delay", "Delay", "Delay", 0, 100, 0, "%");
        e("delay_time", "Delay Time", "Time", {"1/32", "1/16T", "1/16", "1/8T", "1/16D", "1/8", "1/4T", "1/8D", "1/4", "1/4D", "1/2"}, 7), f("delay_feedback", "Delay Feedback", "Fdbk", 0, 95, 35, "%"), f("delay_tone", "Delay Tone", "Tone", 0, 100, 60, "%");
        f("reverb_decay", "Reverb Decay", "Rv Dec", 0, 100, 45), f("reverb_damp", "Reverb Damp", "Rv Damp", 0, 100, 40, "%");
        for (int o = 1; o <= 6; o++) {
            const std::string n = std::to_string(o), k = "op" + n + "_", N = "Op " + n + " ";
            page((N + "Tone").c_str());
            e(k + "wave", N + "Wave", "Wave", {"Sine", "Half", "Full", "Pulse", "Saw", "Square", "Double", "Rounded"}, 0), e(k + "mode", N + "Mode", "Mode", {"Ratio", "Fixed"}, 0), i(k + "fine", N + "Fine", "Fine", 0, 99, 0), i(k + "detune", N + "Detune", "Detune", -7, 7, 0);
            i(k + "velocity", N + "Velocity", "Vel", 0, 7, o == 1 ? 2 : 0), i(k + "amp_mod", N + "Amp Mod", "Amp Mod", 0, 3, 0);
            page((N + "Env").c_str());
            for (int s = 1; s <= 4; s++) i(k + "rate" + std::to_string(s), N + "Rate " + std::to_string(s), "", 0, 99, s == 4 ? 60 : 99), v.back().abbr = "Rate " + std::to_string(s);
            for (int s = 1; s <= 4; s++) i(k + "level" + std::to_string(s), N + "Level " + std::to_string(s), "", 0, 99, s == 4 ? 0 : 99), v.back().abbr = "Level " + std::to_string(s);
            page((N + "Keys").c_str());
            i(k + "break", N + "Break Point", "Break", 0, 99, 39), i(k + "left_depth", N + "Left Depth", "L Depth", 0, 99, 0), i(k + "right_depth", N + "Right Depth", "R Depth", 0, 99, 0);
            e(k + "left_curve", N + "Left Curve", "L Curve", {"-Lin", "-Exp", "+Exp", "+Lin"}, 0), e(k + "right_curve", N + "Right Curve", "R Curve", {"-Lin", "-Exp", "+Exp", "+Lin"}, 0), i(k + "rate_scale", N + "Rate Scaling", "R Scale", 0, 7, 0);
        }
        return v;
    }();
    return all;
}
inline int param_index(const char *k) {
    const auto &v = params();
    for (size_t i = 0; i < v.size(); i++) if (v[i].key == k) return int(i);
    return -1;
}
} // namespace sx

// auplay: hosts one of Pung's Audio Units as Logic or GarageBand would and
// checks real sound through its Pung: notes into an instrument, a tone through
// an effect, notes out of a MIDI effect. Then what a project keeps: a control
// is set, the unit's state taken, the unit closed, a second one made from that
// state, and the control read again. The Audio Unit's counterpart of core's
// playtest (which does the same through the VST3).
//
//   auplay <type> <subtype> <manufacturer> [blocks] [frames] [rate]
//
// Exit: 0 it sounds (or, a MIDI effect, gives notes) and its state comes back,
// 1 it could not be made, 3 neither sound nor notes, 4 a state that did not come back.
#import <AudioToolbox/AudioToolbox.h>
#import <CoreFoundation/CoreFoundation.h>
#import <Foundation/Foundation.h>

#include <chrono>
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <thread>
#include <vector>

// wait: the main thread's run loop goes on while this test waits, as a host's does (the unit hears what
// its instrument reports on a timer there: a test that only slept never saw a state's values arrive)
static void wait(long us) {
    if (us > 0) CFRunLoopRunInMode(kCFRunLoopDefaultMode, us / 1e6, false);
}

static OSType code(const char* s) {
    return ((OSType)(unsigned char)s[0] << 24) | ((OSType)(unsigned char)s[1] << 16) | ((OSType)(unsigned char)s[2] << 8) |
           (OSType)(unsigned char)s[3];
}

struct Tone {
    double phase = 0, rate = 44100;
};

// what an effect is given: a quiet tone
static OSStatus feed(void* ref, AudioUnitRenderActionFlags*, const AudioTimeStamp*, UInt32, UInt32 frames, AudioBufferList* io) {
    Tone* t = (Tone*)ref;
    for (UInt32 i = 0; i < frames; i++) {
        float v = 0.25f * (float)std::sin(t->phase);
        t->phase += 2 * M_PI * 220.0 / t->rate;
        for (UInt32 b = 0; b < io->mNumberBuffers; b++) ((float*)io->mBuffers[b].mData)[i] = v;
    }
    return noErr;
}

static int gNotesOut = 0;
static OSStatus midiOut(void*, const AudioTimeStamp*, UInt32, const MIDIPacketList* pl) {
    const MIDIPacket* p = &pl->packet[0];
    for (UInt32 i = 0; i < pl->numPackets; i++) {
        for (UInt16 k = 0; k < p->length; k += 3)
            if ((p->data[k] & 0xF0) == 0x90 && k + 2 < p->length && p->data[k + 2] > 0) gNotesOut++;
        p = MIDIPacketNext(p);
    }
    return noErr;
}

struct Unit {
    AudioUnit au = nullptr;
    bool effect = false;
    Tone tone;
    double rate = 44100;
    UInt32 frames = 512;
    Float64 at = 0;
    std::vector<float> l, r;

    bool open(const AudioComponentDescription& d) {
        AudioComponent c = AudioComponentFindNext(nullptr, &d);
        if (!c) { std::fprintf(stderr, "no such Audio Unit\n"); return false; }
        OSStatus e = AudioComponentInstanceNew(c, &au);
        if (e || !au) { std::fprintf(stderr, "it could not be made (%d)\n", (int)e); return false; }
        effect = d.componentType == kAudioUnitType_Effect || d.componentType == kAudioUnitType_MusicEffect;
        return true;
    }
    bool start() {
        AudioStreamBasicDescription f{};
        f.mSampleRate = rate;
        f.mFormatID = kAudioFormatLinearPCM;
        f.mFormatFlags = kAudioFormatFlagsNativeFloatPacked | kAudioFormatFlagIsNonInterleaved;
        f.mChannelsPerFrame = 2;
        f.mBitsPerChannel = 32;
        f.mBytesPerFrame = f.mBytesPerPacket = 4;
        f.mFramesPerPacket = 1;
        OSStatus e = AudioUnitSetProperty(au, kAudioUnitProperty_StreamFormat, kAudioUnitScope_Output, 0, &f, sizeof f);
        if (e) { std::fprintf(stderr, "the output's format was refused (%d)\n", (int)e); return false; }
        if (effect) {
            e = AudioUnitSetProperty(au, kAudioUnitProperty_StreamFormat, kAudioUnitScope_Input, 0, &f, sizeof f);
            if (e) { std::fprintf(stderr, "the input's format was refused (%d)\n", (int)e); return false; }
            tone.rate = rate;
            AURenderCallbackStruct cb{feed, &tone};
            e = AudioUnitSetProperty(au, kAudioUnitProperty_SetRenderCallback, kAudioUnitScope_Input, 0, &cb, sizeof cb);
            if (e) { std::fprintf(stderr, "no input could be given (%d)\n", (int)e); return false; }
        }
        AudioUnitSetProperty(au, kAudioUnitProperty_MaximumFramesPerSlice, kAudioUnitScope_Global, 0, &frames, sizeof frames);
        AUMIDIOutputCallbackStruct mo{midiOut, nullptr};
        AudioUnitSetProperty(au, kAudioUnitProperty_MIDIOutputCallback, kAudioUnitScope_Global, 0, &mo, sizeof mo);
        e = AudioUnitInitialize(au);
        if (e) { std::fprintf(stderr, "it did not initialize (%d)\n", (int)e); return false; }
        l.assign(frames, 0);
        r.assign(frames, 0);
        return true;
    }
    // one block; its peak, or -1 when the unit refused it
    double block() {
        struct { AudioBufferList list; AudioBuffer second; } b;
        b.list.mNumberBuffers = 2;
        b.list.mBuffers[0] = {1, frames * 4, l.data()};
        b.list.mBuffers[1] = {1, frames * 4, r.data()};
        AudioTimeStamp ts{};
        ts.mFlags = kAudioTimeStampSampleTimeValid;
        ts.mSampleTime = at;
        AudioUnitRenderActionFlags fl = 0;
        OSStatus e = AudioUnitRender(au, &fl, &ts, 0, frames, &b.list);
        at += frames;
        if (e) return -1;
        double p = 0;
        const float* L = (const float*)b.list.mBuffers[0].mData;
        const float* R = (const float*)b.list.mBuffers[1].mData;
        for (UInt32 i = 0; i < frames; i++) p = std::fmax(p, std::fmax(std::fabs(L[i]), std::fabs(R[i])));
        return p;
    }
    void close() {
        if (!au) return;
        AudioUnitUninitialize(au);
        AudioComponentInstanceDispose(au);
        au = nullptr;
    }
    std::vector<AudioUnitParameterID> params() {
        UInt32 size = 0;
        if (AudioUnitGetPropertyInfo(au, kAudioUnitProperty_ParameterList, kAudioUnitScope_Global, 0, &size, nullptr) || !size) return {};
        std::vector<AudioUnitParameterID> ids(size / sizeof(AudioUnitParameterID));
        AudioUnitGetProperty(au, kAudioUnitProperty_ParameterList, kAudioUnitScope_Global, 0, ids.data(), &size);
        return ids;
    }
};

int main(int argc, char** argv) {
    @autoreleasepool {
        if (argc < 4) {
            std::fprintf(stderr, "usage: %s <type> <subtype> <manufacturer> [blocks] [frames] [rate]\n", argv[0]);
            return 1;
        }
        AudioComponentDescription d{};
        d.componentType = code(argv[1]);
        d.componentSubType = code(argv[2]);
        d.componentManufacturer = code(argv[3]);
        const int blocks = argc > 4 ? std::atoi(argv[4]) : 600;
        Unit u;
        u.frames = argc > 5 ? (UInt32)std::atoi(argv[5]) : 512;
        u.rate = argc > 6 ? std::atof(argv[6]) : 44100;
        if (!u.open(d)) return 1;

        CFStringRef nameRef = nullptr;
        AudioComponentCopyName(AudioComponentInstanceGetComponent(u.au), &nameRef);
        NSString* name = nameRef ? (__bridge_transfer NSString*)nameRef : @"?";
        if (!u.start()) return 1;
        auto ids = u.params();
        std::printf("%s: %zu controls\n", name.UTF8String, ids.size());

        // the device is made in Pung a moment after the unit: give it the time a host gives
        wait(1500 * 1000L);
        const long blockUs = (long)(1e6 * u.frames / u.rate);
        double peak = 0, worst = 0;
        int sounding = 0, refused = 0;
        for (int b = 0; b < blocks; b++) {
            if (b % 100 == 0) MusicDeviceMIDIEvent(u.au, 0x90, 48 + (b / 100) % 12, 110, 0);
            if (b % 100 == 60) MusicDeviceMIDIEvent(u.au, 0x80, 48 + (b / 100) % 12, 0, 0);
            auto t0 = std::chrono::steady_clock::now();
            double p = u.block();
            double us = std::chrono::duration<double, std::micro>(std::chrono::steady_clock::now() - t0).count();
            if (p < 0) { refused++; continue; }
            worst = std::fmax(worst, us);
            peak = std::fmax(peak, p);
            if (p > 0.001) sounding++;
            if (us < blockUs) wait(blockUs - (long)us);
        }
        std::printf("%s: peak %.3f, %d of %d blocks sound, %d refused, %d notes out, slowest block %.0f us (a block is %ld us)\n",
                    name.UTF8String, peak, sounding, blocks, refused, gNotesOut, worst, blockUs);

        // what a project keeps: a control set, the state taken, a second unit made from it
        int stateOK = 1;
        if (!ids.empty()) {
            // a control that has more than one setting: one whose only setting has one name (a table
            // selector with no table but "Init", Tablor's) can show nothing about a state
            AudioUnitParameterID id = ids[ids.size() > 1 ? 1 : 0];
            for (size_t k = 0; k < ids.size() && k < 16; k++) {
                AudioUnitParameterID c = ids[(k + 1) % ids.size()];
                AudioUnitParameterInfo ci{};
                UInt32 csz = sizeof ci;
                if (AudioUnitGetProperty(u.au, kAudioUnitProperty_ParameterInfo, kAudioUnitScope_Global, c, &ci, &csz)) continue;
                AudioUnitParameterValue lo = ci.minValue, hi = ci.maxValue;
                AudioUnitParameterStringFromValue a{c, &lo, nullptr}, b{c, &hi, nullptr};
                UInt32 ssz2 = sizeof a;
                bool named = !AudioUnitGetProperty(u.au, kAudioUnitProperty_ParameterStringFromValue, kAudioUnitScope_Global, 0, &a, &ssz2) &&
                             !AudioUnitGetProperty(u.au, kAudioUnitProperty_ParameterStringFromValue, kAudioUnitScope_Global, 0, &b, &ssz2);
                bool same = named && a.outString && b.outString && CFStringCompare(a.outString, b.outString, 0) == kCFCompareEqualTo;
                if (a.outString) CFRelease(a.outString);
                if (b.outString) CFRelease(b.outString);
                if (!same) { id = c; break; }
            }
            AudioUnitParameterInfo info{};
            UInt32 isz = sizeof info;
            AudioUnitGetProperty(u.au, kAudioUnitProperty_ParameterInfo, kAudioUnitScope_Global, id, &info, &isz);
            AudioUnitParameterValue before = 0, want = 0, after = 0;
            AudioUnitGetParameter(u.au, id, kAudioUnitScope_Global, 0, &before);
            // (the far end of its range: a control with steps takes it exactly, where 0.83 would become the nearest step)
            want = std::fabs(before - info.minValue) < (info.maxValue - info.minValue) / 2 ? info.maxValue : info.minValue;
            AudioUnitSetParameter(u.au, id, kAudioUnitScope_Global, 0, want, 0);
            for (int b = 0; b < 40; b++) { u.block(); wait(blockUs); }
            wait(700 * 1000L); // (Pung files a device's state once it is quiet)
            CFPropertyListRef state = nullptr;
            UInt32 ssz = sizeof state;
            OSStatus e = AudioUnitGetProperty(u.au, kAudioUnitProperty_ClassInfo, kAudioUnitScope_Global, 0, &state, &ssz);
            if (e || !state) {
                std::printf("%s: no state was given (%d)\n", name.UTF8String, (int)e);
                stateOK = 0;
            } else {
                u.close();
                Unit v;
                v.frames = u.frames;
                v.rate = u.rate;
                if (!v.open(d)) return 1;
                e = AudioUnitSetProperty(v.au, kAudioUnitProperty_ClassInfo, kAudioUnitScope_Global, 0, &state, sizeof state);
                if (e) { std::printf("%s: the state was refused (%d)\n", name.UTF8String, (int)e); stateOK = 0; }
                if (!v.start()) return 1;
                // (an emulator takes its state in once its firmware has started: JE-8086 needs about 6 s on an M-series
                // Mac, as it needs RENDER_LATE on a Push; AUPLAY_SETTLE_MS gives it that time)
                wait((getenv("AUPLAY_SETTLE_MS") ? atol(getenv("AUPLAY_SETTLE_MS")) : 1500) * 1000L);
                for (int b = 0; b < 60; b++) { v.block(); wait(blockUs); }
                AudioUnitGetParameter(v.au, id, kAudioUnitScope_Global, 0, &after);
                char pname[128] = "?";
                if (info.cfNameString) CFStringGetCString(info.cfNameString, pname, sizeof pname, kCFStringEncodingUTF8);
                bool back = std::fabs(after - want) <= (info.maxValue - info.minValue) * 0.02f + 1e-6f;
                std::printf("%s: %s was %.3f, set to %.3f, after the state came back %.3f: %s\n", name.UTF8String, pname, before, want, after,
                            back ? "kept" : "NOT kept");
                if (!back) stateOK = 0;
                v.close();
                CFRelease(state);
            }
        }
        u.close();
        if (!stateOK) return 4;
        return peak > 0.001 || gNotesOut > 0 ? 0 : 3; // (a MIDI effect gives notes, not sound)
    }
}

/* loopback-level.c: what Windows plays out of an output device, heard back.
 *
 *   loopback-level <milliseconds> [device-number]
 *
 * Records the device's own mix through WASAPI loopback (the default output, or
 * the one whose number the Rack's device list gives, rackaudio_windows.c
 * id_of) for that long and prints one line of JSON: its peak and RMS, and how
 * many 50 ms windows were louder than -50 dBFS. windows/rack-check.sh uses it
 * to prove that the Rack's notes reach the device, not only the Rack's own
 * recording. Built by that script with llvm-mingw; no library beyond Windows'.
 */
#define COBJMACROS
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <initguid.h>
#include <mmdeviceapi.h>
#include <audioclient.h>
#include <math.h>
#include <stdio.h>
#include <stdlib.h>

DEFINE_GUID(L_CLSID_MMDeviceEnumerator, 0xBCDE0395, 0xE52F, 0x467C, 0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E);
DEFINE_GUID(L_IID_IMMDeviceEnumerator, 0xA95664D2, 0x9614, 0x4F35, 0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6);
DEFINE_GUID(L_IID_IAudioClient, 0x1CB9AD4C, 0xDBFA, 0x4C32, 0xB1, 0x78, 0xC2, 0xF5, 0x68, 0xA7, 0x03, 0xB2);
DEFINE_GUID(L_IID_IAudioCaptureClient, 0xC8ADBD64, 0xE71E, 0x48A0, 0xA4, 0xDE, 0x18, 0x5C, 0x39, 0x5C, 0xD3, 0x17);

static unsigned id_of(const WCHAR *w) { /* as rackaudio_windows.c */
    unsigned h = 2166136261u;
    for (; w && *w; w++) { h ^= (unsigned)*w; h *= 16777619u; }
    return h ? h : 1;
}

static int die(const char *what, HRESULT h) {
    printf("{\"ok\":false,\"error\":\"%s (0x%08lx)\"}\n", what, (unsigned long)h);
    return 1;
}

int main(int argc, char **argv) {
    int ms = argc > 1 ? atoi(argv[1]) : 2000;
    unsigned want = argc > 2 ? (unsigned)strtoul(argv[2], NULL, 10) : 0;
    CoInitializeEx(NULL, COINIT_MULTITHREADED);
    IMMDeviceEnumerator *e = NULL;
    IMMDevice *d = NULL;
    HRESULT h = CoCreateInstance(&L_CLSID_MMDeviceEnumerator, NULL, CLSCTX_ALL, &L_IID_IMMDeviceEnumerator, (void **)&e);
    if (FAILED(h)) return die("no device enumerator", h);
    if (!want) {
        if (FAILED(h = IMMDeviceEnumerator_GetDefaultAudioEndpoint(e, eRender, eConsole, &d))) return die("no default output", h);
    } else {
        IMMDeviceCollection *c = NULL;
        UINT n = 0;
        IMMDeviceEnumerator_EnumAudioEndpoints(e, eRender, DEVICE_STATE_ACTIVE, &c);
        if (c) IMMDeviceCollection_GetCount(c, &n);
        for (UINT i = 0; i < n && !d; i++) {
            IMMDevice *x = NULL;
            LPWSTR w = NULL;
            if (FAILED(IMMDeviceCollection_Item(c, i, &x))) continue;
            if (SUCCEEDED(IMMDevice_GetId(x, &w)) && id_of(w) == want) d = x;
            else IMMDevice_Release(x);
            CoTaskMemFree(w);
        }
        if (c) IMMDeviceCollection_Release(c);
        if (!d) return die("no such device", 0);
    }
    IAudioClient *ac = NULL;
    if (FAILED(h = IMMDevice_Activate(d, &L_IID_IAudioClient, CLSCTX_ALL, NULL, (void **)&ac))) return die("activate", h);
    WAVEFORMATEX *f = NULL;
    if (FAILED(h = IAudioClient_GetMixFormat(ac, &f))) return die("mix format", h);
    if (f->wBitsPerSample != 32) return die("the mix is not 32-bit float", 0);
    if (FAILED(h = IAudioClient_Initialize(ac, AUDCLNT_SHAREMODE_SHARED, AUDCLNT_STREAMFLAGS_LOOPBACK, 2000000, 0, f, NULL)))
        return die("loopback", h);
    IAudioCaptureClient *cc = NULL;
    if (FAILED(h = IAudioClient_GetService(ac, &L_IID_IAudioCaptureClient, (void **)&cc))) return die("capture client", h);
    IAudioClient_Start(ac);
    int ch = f->nChannels, rate = (int)f->nSamplesPerSec, win = rate / 20;
    double peak = 0, sum = 0, wsum = 0;
    long long frames = 0, wframes = 0;
    int loud = 0, windows = 0;
    DWORD end = GetTickCount() + (DWORD)ms;
    while ((int)(end - GetTickCount()) > 0) {
        Sleep(5);
        UINT32 n = 0;
        while (SUCCEEDED(IAudioCaptureClient_GetNextPacketSize(cc, &n)) && n) {
            BYTE *data = NULL;
            DWORD flags = 0;
            if (FAILED(IAudioCaptureClient_GetBuffer(cc, &data, &n, &flags, NULL, NULL))) break;
            const float *s = (const float *)data;
            for (UINT32 i = 0; i < n; i++) {
                double v = 0;
                if (!(flags & AUDCLNT_BUFFERFLAGS_SILENT))
                    for (int k = 0; k < ch && k < 2; k++) { double x = fabs(s[(size_t)i * ch + k]); if (x > v) v = x; }
                if (v > peak) peak = v;
                sum += v * v;
                wsum += v * v;
                frames++;
                if (++wframes == win) {
                    windows++;
                    if (sqrt(wsum / win) > 0.00316) loud++; /* -50 dBFS */
                    wsum = 0;
                    wframes = 0;
                }
            }
            IAudioCaptureClient_ReleaseBuffer(cc, n);
        }
    }
    IAudioClient_Stop(ac);
    printf("{\"ok\":true,\"rate\":%d,\"frames\":%lld,\"peak\":%.4f,\"rms\":%.5f,\"windows\":%d,\"loud\":%d}\n", rate, frames, peak,
           frames ? sqrt(sum / frames) : 0, windows, loud);
    return 0;
}

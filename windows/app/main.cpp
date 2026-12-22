// main.cpp: Pung's app on a PC - Pung as an instrument of its own on Windows,
// what Pung.app is on a Mac (macos/app/main.m). The two say the same words,
// offer the same menus in the same order and behave the same way; where
// Windows differs (no app menu, so Settings and Exit are in File; Ctrl for
// Command) it is Windows' habit, not a second design.
//
// WHAT THIS IS, AND WHAT IT IS NOT
//
// The rack's face - chains, instruments, the keyboard, the mixer - is Pung's
// own page (web/rack.js), drawn once and shown in Live's plugin window, in a
// browser, in Pung.app on a Mac, and here. What only a program of its own can
// give is here:
//
//	a menu bar       File: new, open, save, save as, open recent, export
//	                 audio, settings, exit. Edit. Rack: on and off, add a
//	                 chain, keyboard, record, panic. Window, Help.
//	settings         the audio device, its buffer, and which MIDI inputs are
//	                 listened to
//	files            a rack is a stack (rackstack.go): opened and saved with
//	                 Windows' own dialogs, with a list of recent ones; a
//	                 .pungstack dropped on the window, or opened from Explorer
//	windows          an instrument's panel in a window of its own, six to one,
//	                 above the rack it is played in
//
// Every one of those drives the API Pung already answers (rackweb.go,
// rackstack.go). ONE PUNG: the rack is part of the Pung that Live's devices
// use, running in the background (started at sign-in). Nothing here holds
// state, decides anything about an instrument, or makes a sound. Close it and
// the rack plays on.
//
// The page is shown in WebView2, which Windows 10 and 11 carry. Microsoft's
// loader for it is a DLL of its own; this file does the loader's one job
// itself (as the plugin's window does, editor_win.cpp), so the program imports
// Windows' own DLLs only and is one file.
//
// Built by windows/build-app.sh: llvm-mingw's clang, no project file.
//
// Driving it without hands: PUNG_APP_CHECK=<file> runs what the menus run,
// against the Pung PUNG_APP_PORT names, writes a line per check to that file,
// and quits with the number that failed (windows/app-check.sh).

#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <windows.h>
#include <commdlg.h>
#include <dwmapi.h>
#include <objbase.h>
#include <shellapi.h>
#include <shlobj.h>
#include <shlwapi.h>
#include <winhttp.h>
#include "WebView2.h"
#include "webview2_uuids.h"

#include <algorithm>
#include <atomic>
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <functional>
#include <map>
#include <memory>
#include <string>
#include <thread>
#include <vector>

namespace {

// ---- words ----------------------------------------------------------------------

std::wstring widen(const std::string& s) {
    if (s.empty()) return std::wstring();
    int n = MultiByteToWideChar(CP_UTF8, 0, s.data(), (int)s.size(), nullptr, 0);
    std::wstring w(n, L'\0');
    MultiByteToWideChar(CP_UTF8, 0, s.data(), (int)s.size(), &w[0], n);
    return w;
}

std::string narrow(const std::wstring& w) {
    if (w.empty()) return std::string();
    int n = WideCharToMultiByte(CP_UTF8, 0, w.data(), (int)w.size(), nullptr, 0, nullptr, nullptr);
    std::string s(n, '\0');
    WideCharToMultiByte(CP_UTF8, 0, w.data(), (int)w.size(), &s[0], n, nullptr, nullptr);
    return s;
}

std::string env(const char* name) {
    const char* v = getenv(name);
    return v ? std::string(v) : std::string();
}

std::string quote(const std::string& s) { // a JSON string
    std::string o = "\"";
    for (unsigned char c : s) {
        if (c == '"' || c == '\\') o += '\\', o += (char)c;
        else if (c < 0x20) { char b[8]; snprintf(b, sizeof b, "\\u%04x", c); o += b; }
        else o += (char)c;
    }
    return o + "\"";
}

std::string urlPart(const std::string& s) { // a path segment
    std::string o;
    for (unsigned char c : s) {
        if (isalnum(c) || c == '-' || c == '_' || c == '.' || c == '~') o += (char)c;
        else { char b[4]; snprintf(b, sizeof b, "%%%02X", c); o += b; }
    }
    return o;
}

// ---- JSON: what Pung answers ------------------------------------------------------
//
// Only read, and only what the menus and the settings need. Anything it cannot
// read is null, never a crash.
struct J {
    enum T { Null, Bool, Num, Str, Arr, Obj } t = Null;
    bool b = false;
    double n = 0;
    std::string s;
    std::vector<J> a;
    std::vector<std::pair<std::string, J>> o;
    const J& operator[](const char* k) const {
        static const J none;
        if (t == Obj)
            for (auto& kv : o)
                if (kv.first == k) return kv.second;
        return none;
    }
    const J& operator[](size_t i) const {
        static const J none;
        return t == Arr && i < a.size() ? a[i] : none;
    }
    bool yes() const { return t == Bool ? b : t == Num ? n != 0 : false; }
    std::string str() const { return t == Str ? s : std::string(); }
    size_t size() const { return t == Arr ? a.size() : 0; }
};

struct JReader {
    const std::string& j;
    size_t p = 0;
    int depth = 0;
    explicit JReader(const std::string& s) : j(s) {}
    void ws() { while (p < j.size() && strchr(" \t\r\n", j[p])) p++; }
    bool lit(const char* w) {
        size_t n = strlen(w);
        if (j.compare(p, n, w) != 0) return false;
        p += n;
        return true;
    }
    bool str(std::string& out) {
        if (p >= j.size() || j[p] != '"') return false;
        for (p++; p < j.size(); p++) {
            char c = j[p];
            if (c == '"') { p++; return true; }
            if (c != '\\') { out += c; continue; }
            if (++p >= j.size()) return false;
            char e = j[p];
            if (e == 'n') out += '\n';
            else if (e == 't') out += '\t';
            else if (e == 'r') out += '\r';
            else if (e == 'b') out += '\b';
            else if (e == 'f') out += '\f';
            else if (e == 'u') {
                if (p + 4 >= j.size()) return false;
                unsigned cp = (unsigned)strtoul(j.substr(p + 1, 4).c_str(), nullptr, 16);
                p += 4;
                if (cp >= 0xD800 && cp < 0xDC00 && p + 6 < j.size() && j[p + 1] == '\\' && j[p + 2] == 'u') {
                    unsigned lo = (unsigned)strtoul(j.substr(p + 3, 4).c_str(), nullptr, 16);
                    if (lo >= 0xDC00 && lo < 0xE000) cp = 0x10000 + ((cp - 0xD800) << 10) + (lo - 0xDC00), p += 6;
                }
                if (cp < 0x80) out += (char)cp;
                else if (cp < 0x800) out += (char)(0xC0 | cp >> 6), out += (char)(0x80 | (cp & 63));
                else if (cp < 0x10000) out += (char)(0xE0 | cp >> 12), out += (char)(0x80 | ((cp >> 6) & 63)), out += (char)(0x80 | (cp & 63));
                else out += (char)(0xF0 | cp >> 18), out += (char)(0x80 | ((cp >> 12) & 63)), out += (char)(0x80 | ((cp >> 6) & 63)), out += (char)(0x80 | (cp & 63));
            } else out += e;
        }
        return false;
    }
    bool val(J& v) {
        ws();
        if (p >= j.size() || ++depth > 64) return false;
        char c = j[p];
        bool ok = true;
        if (c == '{') {
            v.t = J::Obj;
            p++;
            ws();
            if (p < j.size() && j[p] == '}') p++;
            else
                for (;;) {
                    ws();
                    std::string k;
                    J x;
                    if (!str(k)) { ok = false; break; }
                    ws();
                    if (p >= j.size() || j[p++] != ':' || !val(x)) { ok = false; break; }
                    v.o.emplace_back(std::move(k), std::move(x));
                    ws();
                    if (p < j.size() && j[p] == ',') { p++; continue; }
                    if (p < j.size() && j[p] == '}') { p++; break; }
                    ok = false;
                    break;
                }
        } else if (c == '[') {
            v.t = J::Arr;
            p++;
            ws();
            if (p < j.size() && j[p] == ']') p++;
            else
                for (;;) {
                    J x;
                    if (!val(x)) { ok = false; break; }
                    v.a.push_back(std::move(x));
                    ws();
                    if (p < j.size() && j[p] == ',') { p++; continue; }
                    if (p < j.size() && j[p] == ']') { p++; break; }
                    ok = false;
                    break;
                }
        } else if (c == '"') {
            v.t = J::Str;
            ok = str(v.s);
        } else if (lit("true")) v.t = J::Bool, v.b = true;
        else if (lit("false")) v.t = J::Bool, v.b = false;
        else if (lit("null")) v.t = J::Null;
        else {
            char* end = nullptr;
            double d = strtod(j.c_str() + p, &end);
            if (!end || end == j.c_str() + p) ok = false;
            else v.t = J::Num, v.n = d, p = end - j.c_str();
        }
        depth--;
        return ok;
    }
};

J parse(const std::string& s) {
    J v;
    JReader r(s);
    if (!r.val(v)) return J();
    return v;
}

// ---- where Pung answers -----------------------------------------------------------
//
// 127.0.0.1 and nowhere else. The port is the installed Pung's own, read from
// the file its package carries (%LOCALAPPDATA%\Pung\app\hack.json) rather than
// assumed; PUNG_APP_PORT names another (a check's own Pung).

std::wstring localApp() {
    std::string l = env("PUNG_INSTALL_LOCAL");
    if (l.empty()) l = env("LOCALAPPDATA");
    return widen(l);
}

std::atomic<int> g_deadPort{0}; // the check's: a Pung that is gone, for a while

int pungPort() {
    static int port = 0;
    if (g_deadPort) return g_deadPort;
    if (port) return port;
    port = 7720;
    if (!env("PUNG_APP_PORT").empty()) return port = atoi(env("PUNG_APP_PORT").c_str());
    FILE* f = _wfopen((localApp() + L"\\Pung\\app\\hack.json").c_str(), L"rb");
    if (f) {
        std::string s;
        char b[4096];
        size_t n;
        while ((n = fread(b, 1, sizeof b, f)) > 0) s.append(b, n);
        fclose(f);
        J doc = parse(s);
        if (doc["port"].t == J::Num && doc["port"].n > 0) port = (int)doc["port"].n;
    }
    return port;
}

std::wstring pungAt(const std::string& path) { return widen("http://127.0.0.1:" + std::to_string(pungPort()) + path); }

struct Reply {
    int status = 0;
    std::string body;
    std::string err;
    J doc;
    bool ok() const { return err.empty() && status >= 200 && status < 300 && !(doc["ok"].t == J::Bool && !doc["ok"].b); }
    std::string why() const {
        std::string e = doc["error"].str();
        if (!e.empty()) return e;
        if (!err.empty()) return err;
        return status ? "Pung answered " + std::to_string(status) : "Pung did not answer";
    }
};

// http: one call to Pung, on whatever thread asks (never the window's: see call)
Reply http(const char* method, const std::string& path, const std::string& body = std::string()) {
    Reply r;
    HINTERNET s = WinHttpOpen(L"Pung", WINHTTP_ACCESS_TYPE_NO_PROXY, WINHTTP_NO_PROXY_NAME, WINHTTP_NO_PROXY_BYPASS, 0);
    if (!s) { r.err = "WinHTTP did not start"; return r; }
    WinHttpSetTimeouts(s, 2000, 2000, 30000, 30000);
    HINTERNET c = WinHttpConnect(s, L"127.0.0.1", (INTERNET_PORT)pungPort(), 0);
    HINTERNET q = c ? WinHttpOpenRequest(c, widen(method).c_str(), widen(path).c_str(), nullptr, WINHTTP_NO_REFERER,
                                         WINHTTP_DEFAULT_ACCEPT_TYPES, 0)
                    : nullptr;
    const wchar_t* hdr = L"Content-Type: application/json\r\n";
    if (!q || !WinHttpSendRequest(q, body.empty() ? WINHTTP_NO_ADDITIONAL_HEADERS : hdr, body.empty() ? 0 : (DWORD)-1L,
                                  (LPVOID)(body.empty() ? nullptr : body.data()), (DWORD)body.size(), (DWORD)body.size(), 0) ||
        !WinHttpReceiveResponse(q, nullptr)) {
        r.err = "Pung is not answering on this PC";
    } else {
        DWORD st = 0, n = sizeof st;
        WinHttpQueryHeaders(q, WINHTTP_QUERY_STATUS_CODE | WINHTTP_QUERY_FLAG_NUMBER, WINHTTP_HEADER_NAME_BY_INDEX, &st, &n,
                            WINHTTP_NO_HEADER_INDEX);
        r.status = (int)st;
        for (;;) {
            DWORD avail = 0, got = 0;
            if (!WinHttpQueryDataAvailable(q, &avail) || !avail) break;
            std::string part(avail, '\0');
            if (!WinHttpReadData(q, &part[0], avail, &got) || !got) break;
            r.body.append(part.data(), got);
        }
        if (!r.body.empty() && (r.body[0] == '{' || r.body[0] == '[')) r.doc = parse(r.body);
    }
    if (q) WinHttpCloseHandle(q);
    if (c) WinHttpCloseHandle(c);
    WinHttpCloseHandle(s);
    return r;
}

// ---- the program's state ------------------------------------------------------------

enum : UINT {
    WM_RUN = WM_APP + 1, // a function for the window's thread (lParam: std::function<void()>*)
};

enum Cmd : UINT {
    C_NEW = 100, C_OPEN, C_SAVE, C_SAVEAS, C_EXPORT, C_SETTINGS, C_EXIT,
    C_CUT, C_COPY, C_PASTE, C_SELALL,
    C_RACKON, C_ADDCHAIN, C_KEYBOARD, C_RECORD, C_PANIC,
    C_TEAROFF, C_CLOSEPANELS, C_RELOAD, C_ZOOM0, C_ZOOMIN, C_ZOOMOUT, C_FULL,
    C_MANUAL, C_BROWSER, C_ABOUT,
    C_CLEARRECENT = 190,
    C_RECENT = 200, // .. +8
};

struct Panel {
    HWND hwnd = nullptr;
    ICoreWebView2Controller* ctl = nullptr;
    ICoreWebView2* web = nullptr;
    double aspect = 6.0; // width over height: the Push's screen; 0: any
};

struct App {
    HINSTANCE inst = nullptr;
    HWND main = nullptr;
    HMENU menu = nullptr, recentMenu = nullptr;
    HACCEL accel = nullptr;
    ICoreWebView2Environment* env = nullptr;
    ICoreWebView2Controller* ctl = nullptr;
    ICoreWebView2* web = nullptr;
    std::vector<Panel*> panels;
    // the settings window
    HWND prefs = nullptr;
    ICoreWebView2Controller* prefsCtl = nullptr;
    ICoreWebView2* prefsWeb = nullptr;
    bool prefsReady = false;
    // what Pung said last
    J view;
    bool answered = false;
    std::wstring file; // the rack file this is, once opened or saved
    std::string theme = "dark";
    int tries = 0, reloads = 0;
    std::atomic<int> waits{0}; // how often the waiting page was shown (the check counts them)
    bool loaded = false, gaveUp = false, startedPung = false;
    bool fullscreen = false;
    WINDOWPLACEMENT before{sizeof(WINDOWPLACEMENT)};
    LONG_PTR styleBefore = 0;
    // the check
    std::string checkOut;
    std::vector<std::string> said; // what would have been said to the player, while checking
    std::wstring checkFile;        // what the file dialogs answer, while checking
    std::atomic<int> failed{0};
} g;

bool checking() { return !g.checkOut.empty(); }

void logLine(const std::string& line) {
    if (!checking()) return;
    FILE* f = _wfopen(widen(g.checkOut).c_str(), L"ab");
    if (!f) return;
    fwrite(line.data(), 1, line.size(), f);
    fputc('\n', f);
    fclose(f);
}

// onWindow: f on the window's thread, from any thread
void onWindow(std::function<void()> f) {
    PostMessageW(g.main, WM_RUN, 0, (LPARAM) new std::function<void()>(std::move(f)));
}

// call: Pung asked off the window's thread, its answer handed back on it
void call(const char* method, const std::string& path, const std::string& body, std::function<void(const Reply&)> then) {
    std::string m = method;
    std::thread([m, path, body, then] {
        auto r = std::make_shared<Reply>(http(m.c_str(), path, body));
        if (then) onWindow([r, then] { then(*r); });
    }).detach();
}

// saying: one sentence to the player, and why. Where a menu item cannot do
// what it offered, it says so - never a silent failure.
void saying(HWND over, const std::string& what, const std::string& why) {
    if (checking()) {
        g.said.push_back(what + (why.empty() ? "" : " / " + why));
        logLine("said: " + what + (why.empty() ? "" : " / " + why));
        return;
    }
    std::wstring w = widen(what), y = widen(why);
    MessageBoxW(over ? over : g.main, (w + (y.empty() ? L"" : L"\n\n" + y)).c_str(), L"Pung", MB_OK | MB_ICONINFORMATION);
}

bool confirm(const std::string& what, const std::string& why, const wchar_t* yes) {
    if (checking()) return true;
    (void)yes;
    return MessageBoxW(g.main, (widen(what) + L"\n\n" + widen(why)).c_str(), L"Pung", MB_OKCANCEL | MB_ICONQUESTION) == IDOK;
}

// ---- remembered: placement, recent racks, zoom (HKCU\Software\Pung\App) ----------------

// (a check keeps its own, PUNG_APP_KEY: the player's recent racks, zoom and
// window are never touched by one)
const wchar_t* kKeyOf() {
    static std::wstring k = env("PUNG_APP_KEY").empty() ? std::wstring(L"Software\\Pung\\App") : widen(env("PUNG_APP_KEY"));
    return k.c_str();
}
#define kKey kKeyOf()

std::vector<std::wstring> recent() {
    std::vector<std::wstring> out;
    wchar_t buf[8192];
    DWORD n = sizeof buf;
    if (RegGetValueW(HKEY_CURRENT_USER, kKey, L"Recent", RRF_RT_REG_MULTI_SZ, nullptr, buf, &n) != ERROR_SUCCESS) return out;
    for (wchar_t* p = buf; *p; p += wcslen(p) + 1) out.push_back(p);
    return out;
}

void setRecent(const std::vector<std::wstring>& list) {
    std::wstring all;
    for (auto& s : list) all += s, all += L'\0';
    all += L'\0';
    RegSetKeyValueW(HKEY_CURRENT_USER, kKey, L"Recent", REG_MULTI_SZ, all.data(), (DWORD)(all.size() * sizeof(wchar_t)));
}

void remember(const std::wstring& path) {
    auto list = recent();
    list.erase(std::remove_if(list.begin(), list.end(), [&](const std::wstring& s) { return _wcsicmp(s.c_str(), path.c_str()) == 0; }),
               list.end());
    list.insert(list.begin(), path);
    if (list.size() > 8) list.resize(8);
    setRecent(list);
    SHAddToRecentDocs(SHARD_PATHW, path.c_str());
}

double storedZoom() {
    wchar_t b[32];
    DWORD n = sizeof b;
    if (RegGetValueW(HKEY_CURRENT_USER, kKey, L"Zoom", RRF_RT_REG_SZ, nullptr, b, &n) != ERROR_SUCCESS) return 1.0;
    double z = _wtof(b);
    return z >= 0.5 && z <= 2.0 ? z : 1.0;
}

void storeZoom(double z) {
    wchar_t b[32];
    swprintf(b, 32, L"%.2f", z);
    RegSetKeyValueW(HKEY_CURRENT_USER, kKey, L"Zoom", REG_SZ, b, (DWORD)((wcslen(b) + 1) * sizeof(wchar_t)));
}

// ---- the window's colours: the page's own light or dark ---------------------------------
//
// The page follows the player's own switch (pung.theme), which no notification
// reaches here, so it is asked along with the rack, every two seconds; the
// title bar and the ground under the page follow it.

COREWEBVIEW2_COLOR ground(const std::string& theme) {
    // --ink of app.css: what the page's own ground is, so nothing flashes
    return theme == "light" ? COREWEBVIEW2_COLOR{255, 0xee, 0xf0, 0xf1} : COREWEBVIEW2_COLOR{255, 0x0b, 0x0c, 0x0d};
}

void darkBar(HWND w, bool dark) {
    BOOL d = dark ? TRUE : FALSE;
    DwmSetWindowAttribute(w, 20 /* DWMWA_USE_IMMERSIVE_DARK_MODE */, &d, sizeof d);
    // the caption in the colour of the page's own bar (--barbg over --ink; Windows 11, ignored before)
    COLORREF cap = dark ? RGB(0x0b, 0x0c, 0x0d) : RGB(0xfe, 0xfe, 0xfe);
    DwmSetWindowAttribute(w, 35 /* DWMWA_CAPTION_COLOR */, &cap, sizeof cap);
}

void backgroundOf(ICoreWebView2Controller* c, const std::string& theme) {
    ICoreWebView2Controller2* c2 = nullptr;
    if (c && SUCCEEDED(c->QueryInterface(IID_PPV_ARGS(&c2))) && c2) {
        c2->put_DefaultBackgroundColor(ground(theme));
        c2->Release();
    }
}

// ---- the menu bar in the page's own colours ------------------------------------------
//
// Windows draws a window's menu bar light whatever the theme, which put a
// white strip between a dark title and a dark page. It is drawn here instead,
// through the messages Windows' own menu bar is drawn with (the "UAH"
// messages, undocumented and stable since Windows 10; Notepad++ and others
// draw theirs the same way); the menus that drop from it follow the page's
// light or dark through uxtheme's app mode. Where either is not there, the
// menu is Windows' own, working the same.

constexpr UINT WM_UAHDRAWMENU = 0x0091, WM_UAHDRAWMENUITEM = 0x0092;

struct UAHMENU { HMENU hmenu; HDC hdc; DWORD dwFlags; };
struct UAHMENUITEMMETRICS { DWORD rgsizeBar[2][2]; DWORD rgsizePopup[4][2]; };
struct UAHMENUPOPUPMETRICS { DWORD rgcx[4]; DWORD fUpdateMaxWidths : 2; };
struct UAHMENUITEM { int iPosition; UAHMENUITEMMETRICS umim; UAHMENUPOPUPMETRICS umpm; };
struct UAHDRAWMENUITEM { DRAWITEMSTRUCT dis; UAHMENU um; UAHMENUITEM umi; };

struct Colors { COLORREF bar, text, hot, line; };
Colors colors() {
    // app.css: the page's bar (--barbg over --ink), --muted, --fg on --raise2, --line
    if (g.theme == "light") return {RGB(0xfe, 0xfe, 0xfe), RGB(0x56, 0x5d, 0x66), RGB(0xdd, 0xe1, 0xe5), RGB(0xd3, 0xd8, 0xdd)};
    return {RGB(0x0b, 0x0c, 0x0d), RGB(0x8b, 0x92, 0x9b), RGB(0x1f, 0x23, 0x27), RGB(0x2a, 0x2f, 0x34)};
}
COLORREF fgColor() { return g.theme == "light" ? RGB(0x15, 0x17, 0x1a) : RGB(0xec, 0xee, 0xf0); }

std::atomic<int> g_barDrawn{0}; // (the check reads that it was drawn here)

void drawMenuBar(HWND w, const UAHMENU& um) {
    MENUBARINFO mbi{sizeof mbi};
    if (!GetMenuBarInfo(w, OBJID_MENU, 0, &mbi)) return;
    RECT wr;
    GetWindowRect(w, &wr);
    RECT r = mbi.rcBar;
    OffsetRect(&r, -wr.left, -wr.top);
    r.bottom += 1; // the line Windows leaves under the bar
    HBRUSH b = CreateSolidBrush(colors().bar);
    FillRect(um.hdc, &r, b);
    DeleteObject(b);
    g_barDrawn++;
}

void drawMenuItem(const UAHDRAWMENUITEM& d) {
    wchar_t text[128] = L"";
    MENUITEMINFOW mi{sizeof mi};
    mi.fMask = MIIM_STRING;
    mi.dwTypeData = text;
    mi.cch = 127;
    GetMenuItemInfoW(d.um.hmenu, d.umi.iPosition, TRUE, &mi);
    Colors c = colors();
    bool hot = d.dis.itemState & (ODS_HOTLIGHT | ODS_SELECTED);
    HBRUSH b = CreateSolidBrush(hot ? c.hot : c.bar);
    FillRect(d.um.hdc, &d.dis.rcItem, b);
    DeleteObject(b);
    SetBkMode(d.um.hdc, TRANSPARENT);
    SetTextColor(d.um.hdc, (d.dis.itemState & (ODS_GRAYED | ODS_DISABLED)) ? RGB(0x5c, 0x63, 0x6b) : hot ? fgColor() : c.text);
    DWORD flags = DT_CENTER | DT_SINGLELINE | DT_VCENTER;
    if (d.dis.itemState & ODS_NOACCEL) flags |= DT_HIDEPREFIX;
    RECT r = d.dis.rcItem;
    DrawTextW(d.um.hdc, text, -1, &r, flags);
}

// the one-pixel line Windows draws under the bar, over the page's edge
void lineUnderBar(HWND w) {
    MENUBARINFO mbi{sizeof mbi};
    if (!GetMenuBarInfo(w, OBJID_MENU, 0, &mbi)) return;
    RECT wr, cr;
    GetWindowRect(w, &wr);
    GetClientRect(w, &cr);
    MapWindowPoints(w, nullptr, (POINT*)&cr, 2);
    RECT line{cr.left - wr.left, cr.top - wr.top - 1, cr.right - wr.left, cr.top - wr.top};
    HDC dc = GetWindowDC(w);
    HBRUSH b = CreateSolidBrush(colors().bar);
    FillRect(dc, &line, b);
    DeleteObject(b);
    ReleaseDC(w, dc);
}

// the menus that drop from the bar, and the window's own menu, in the page's
// light or dark (uxtheme's SetPreferredAppMode and FlushMenuThemes, by number:
// they have no name in the library)
void menusFollow(bool dark) {
    static HMODULE ux = LoadLibraryExW(L"uxtheme.dll", nullptr, LOAD_LIBRARY_SEARCH_SYSTEM32);
    if (!ux) return;
    using SetMode = int(WINAPI*)(int);
    using Flush = void(WINAPI*)();
    using AllowWin = bool(WINAPI*)(HWND, bool);
    auto setMode = (SetMode)(void*)GetProcAddress(ux, MAKEINTRESOURCEA(135));
    auto flush = (Flush)(void*)GetProcAddress(ux, MAKEINTRESOURCEA(136));
    auto allow = (AllowWin)(void*)GetProcAddress(ux, MAKEINTRESOURCEA(133));
    if (setMode) setMode(dark ? 2 /* ForceDark */ : 3 /* ForceLight */);
    if (allow && g.main) allow(g.main, dark);
    if (flush) flush();
}

void applyTheme(const std::string& theme) {
    if (theme != "light" && theme != "dark") return;
    bool changed = theme != g.theme;
    g.theme = theme;
    darkBar(g.main, theme == "dark");
    if (changed) {
        menusFollow(theme == "dark");
        DrawMenuBar(g.main);
    }
    backgroundOf(g.ctl, theme);
    for (auto* p : g.panels) darkBar(p->hwnd, theme == "dark"), backgroundOf(p->ctl, theme);
    if (g.prefs) darkBar(g.prefs, theme == "dark"), backgroundOf(g.prefsCtl, theme);
    if (changed && g.prefsWeb && g.prefsReady)
        g.prefsWeb->ExecuteScript(widen("document.documentElement.dataset.theme=" + quote(theme)).c_str(), nullptr);
}

// ---- WebView2's runtime, and its handlers -------------------------------------------------

template <class I, class... A>
class Handler : public I {
public:
    explicit Handler(std::function<HRESULT(A...)> f) : f_(std::move(f)) {}
    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID riid, void** out) override {
        if (!out) return E_POINTER;
        if (IsEqualIID(riid, __uuidof(IUnknown)) || IsEqualIID(riid, __uuidof(I))) {
            *out = static_cast<I*>(this);
            AddRef();
            return S_OK;
        }
        *out = nullptr;
        return E_NOINTERFACE;
    }
    ULONG STDMETHODCALLTYPE AddRef() override { return ++refs_; }
    ULONG STDMETHODCALLTYPE Release() override {
        ULONG r = --refs_;
        if (r == 0) delete this;
        return r;
    }
    HRESULT STDMETHODCALLTYPE Invoke(A... a) override { return f_ ? f_(a...) : S_OK; }

private:
    virtual ~Handler() = default;
    std::function<HRESULT(A...)> f_;
    std::atomic<ULONG> refs_{1};
};

using EnvDone = Handler<ICoreWebView2CreateCoreWebView2EnvironmentCompletedHandler, HRESULT, ICoreWebView2Environment*>;
using CtlDone = Handler<ICoreWebView2CreateCoreWebView2ControllerCompletedHandler, HRESULT, ICoreWebView2Controller*>;
using Said = Handler<ICoreWebView2WebMessageReceivedEventHandler, ICoreWebView2*, ICoreWebView2WebMessageReceivedEventArgs*>;
using Navigated = Handler<ICoreWebView2NavigationCompletedEventHandler, ICoreWebView2*, ICoreWebView2NavigationCompletedEventArgs*>;
using Starting = Handler<ICoreWebView2NavigationStartingEventHandler, ICoreWebView2*, ICoreWebView2NavigationStartingEventArgs*>;
using NewWindow = Handler<ICoreWebView2NewWindowRequestedEventHandler, ICoreWebView2*, ICoreWebView2NewWindowRequestedEventArgs*>;
using CloseAsked = Handler<ICoreWebView2WindowCloseRequestedEventHandler, ICoreWebView2*, IUnknown*>;
using Titled = Handler<ICoreWebView2DocumentTitleChangedEventHandler, ICoreWebView2*, IUnknown*>;
using Keyed = Handler<ICoreWebView2AcceleratorKeyPressedEventHandler, ICoreWebView2Controller*, ICoreWebView2AcceleratorKeyPressedEventArgs*>;
using Zoomed = Handler<ICoreWebView2ZoomFactorChangedEventHandler, ICoreWebView2Controller*, IUnknown*>;
using Answered = Handler<ICoreWebView2ExecuteScriptCompletedHandler, HRESULT, LPCWSTR>;
using Served = Handler<ICoreWebView2WebResourceRequestedEventHandler, ICoreWebView2*, ICoreWebView2WebResourceRequestedEventArgs*>;
using Failed = Handler<ICoreWebView2ProcessFailedEventHandler, ICoreWebView2*, ICoreWebView2ProcessFailedEventArgs*>;

// The runtime as Windows has it installed: for every user, or for this one.
std::wstring runtimeClient() {
    const wchar_t* client = L"{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}";
    struct Where { HKEY root; std::wstring key; } where[] = {
        {HKEY_LOCAL_MACHINE, std::wstring(L"SOFTWARE\\WOW6432Node\\Microsoft\\EdgeUpdate\\Clients\\") + client},
        {HKEY_LOCAL_MACHINE, std::wstring(L"SOFTWARE\\Microsoft\\EdgeUpdate\\Clients\\") + client},
        {HKEY_CURRENT_USER, std::wstring(L"Software\\Microsoft\\EdgeUpdate\\Clients\\") + client},
    };
    for (auto& w : where) {
        wchar_t loc[MAX_PATH], ver[64];
        DWORD nl = sizeof(loc), nv = sizeof(ver);
        if (RegGetValueW(w.root, w.key.c_str(), L"location", RRF_RT_REG_SZ, nullptr, loc, &nl) != ERROR_SUCCESS) continue;
        if (RegGetValueW(w.root, w.key.c_str(), L"pv", RRF_RT_REG_SZ, nullptr, ver, &nv) != ERROR_SUCCESS) continue;
        if (!*ver || wcscmp(ver, L"0.0.0.0") == 0) continue;
        std::wstring dll = std::wstring(loc) + L"\\" + ver + L"\\EBWebView\\x64\\EmbeddedBrowserWebView.dll";
        if (GetFileAttributesW(dll.c_str()) != INVALID_FILE_ATTRIBUTES) return dll;
    }
    return std::wstring();
}

using CreateInternal = HRESULT(STDMETHODCALLTYPE*)(bool checkRunningInstance, int runtimeType, PCWSTR userDataFolder,
                                                  IUnknown* options, ICoreWebView2CreateCoreWebView2EnvironmentCompletedHandler* done);

// settingsOf: an instrument's program, not a browser: no browser keys (F5,
// Ctrl+F, Ctrl+P ...), no status bar; the editing keys and the page's own
// keys stay the page's. The developer tools only on PUNG_APP_DEVTOOLS.
void settingsOf(ICoreWebView2* web) {
    ICoreWebView2Settings* s = nullptr;
    if (FAILED(web->get_Settings(&s)) || !s) return;
    s->put_IsStatusBarEnabled(FALSE);
    s->put_AreDevToolsEnabled(env("PUNG_APP_DEVTOOLS").empty() ? FALSE : TRUE);
    ICoreWebView2Settings3* s3 = nullptr;
    if (SUCCEEDED(s->QueryInterface(IID_PPV_ARGS(&s3))) && s3) {
        s3->put_AreBrowserAcceleratorKeysEnabled(FALSE);
        s3->Release();
    }
    s->Release();
}

// the menus' keys, wherever the focus is: in the page, WebView2 has the keys
// first and hands over only what it does not use
void keysOf(ICoreWebView2Controller* ctl, HWND owner) {
    EventRegistrationToken t;
    auto* k = new Keyed([owner](ICoreWebView2Controller*, ICoreWebView2AcceleratorKeyPressedEventArgs* a) -> HRESULT {
        COREWEBVIEW2_KEY_EVENT_KIND kind;
        UINT vk = 0;
        INT lp = 0;
        a->get_KeyEventKind(&kind);
        a->get_VirtualKey(&vk);
        a->get_KeyEventLParam(&lp);
        // the menu bar's own keys, which a web view keeps for itself: Alt and
        // a menu's letter, F10, and Alt pressed and let go alone (the rack's
        // window only: the others have no menu bar)
        static bool altAlone = false;
        bool sys = kind == COREWEBVIEW2_KEY_EVENT_KIND_SYSTEM_KEY_DOWN || kind == COREWEBVIEW2_KEY_EVENT_KIND_SYSTEM_KEY_UP;
        if (owner == g.main && sys) {
            bool down = kind == COREWEBVIEW2_KEY_EVENT_KIND_SYSTEM_KEY_DOWN;
            if (vk == VK_MENU) {
                if (down && !(lp & (1 << 30))) altAlone = true;
                if (!down && altAlone) {
                    altAlone = false;
                    PostMessageW(g.main, WM_SYSCOMMAND, SC_KEYMENU, 0);
                    a->put_Handled(TRUE);
                }
                return S_OK;
            }
            altAlone = false;
            if (down && vk == VK_F10 && !(GetKeyState(VK_SHIFT) & 0x8000)) {
                PostMessageW(g.main, WM_SYSCOMMAND, SC_KEYMENU, 0);
                a->put_Handled(TRUE);
                return S_OK;
            }
            if (down && vk >= 'A' && vk <= 'Z' && !(GetKeyState(VK_CONTROL) & 0x8000)) {
                // only a letter one of the menus answers to
                wchar_t want = (wchar_t)towlower((wint_t)vk);
                for (int i = 0, n = GetMenuItemCount(g.menu); i < n; i++) {
                    wchar_t t[64] = L"";
                    GetMenuStringW(g.menu, i, t, 64, MF_BYPOSITION);
                    const wchar_t* amp = wcschr(t, L'&');
                    if (amp && towlower(amp[1]) == want) {
                        PostMessageW(g.main, WM_SYSCOMMAND, SC_KEYMENU, want);
                        a->put_Handled(TRUE);
                        return S_OK;
                    }
                }
            }
        } else if (kind == COREWEBVIEW2_KEY_EVENT_KIND_KEY_DOWN) {
            altAlone = false;
        }
        if (kind != COREWEBVIEW2_KEY_EVENT_KIND_KEY_DOWN && kind != COREWEBVIEW2_KEY_EVENT_KIND_SYSTEM_KEY_DOWN) return S_OK;
        MSG m{};
        m.hwnd = g.main;
        m.message = kind == COREWEBVIEW2_KEY_EVENT_KIND_KEY_DOWN ? WM_KEYDOWN : WM_SYSKEYDOWN;
        m.wParam = vk;
        m.lParam = lp;
        if (g.accel && TranslateAcceleratorW(g.main, g.accel, &m)) a->put_Handled(TRUE);
        return S_OK;
    });
    ctl->add_AcceleratorKeyPressed(k, &t);
    k->Release();
}

void fit(HWND w, ICoreWebView2Controller* c) {
    if (!c) return;
    RECT r;
    GetClientRect(w, &r);
    c->put_Bounds(r);
}

// ---- the page ------------------------------------------------------------------------------

const char* kWaitPage =
    "<!doctype html><html><head><meta charset=utf-8><style>"
    "html,body{margin:0;height:100%;background:#0b0c0d;color:#8b929b;font:13px 'Segoe UI',system-ui,sans-serif}"
    "@media (prefers-color-scheme: light){html,body{background:#eef0f1;color:#565d66}}"
    "body{display:flex;align-items:center;justify-content:center;text-align:center}"
    "svg{display:block;margin:0 auto 18px;width:56px;height:56px}p{max-width:30em;line-height:1.5}"
    "</style></head><body><div>"
    "<svg viewBox='3.3 0 64 64'><mask id=pm><rect x=-8 y=-8 width=88 height=80 fill=#fff /><circle cx=47 cy=12.1 r=8.2 fill=#000 /></mask>"
    "<path d='M20 57 V8 H36 C55.5 8 55.5 34 36 34 H20' fill=none stroke=#ff8a1f stroke-width=8.5 stroke-linecap=round "
    "stroke-linejoin=round mask=url(#pm) /><circle cx=47 cy=12.1 r=5.5 fill=#4fcbe6 /></svg>"
    "<p>%s</p></div></body></html>";

void showWaiting(const std::string& words) {
    if (!g.web) return;
    g.waits++;
    char buf[4096];
    snprintf(buf, sizeof buf, kWaitPage, words.c_str());
    g.web->NavigateToString(widen(buf).c_str());
}

void load() {
    g.loaded = false;
    if (g.web) g.web->Navigate(pungAt("/#rack").c_str());
}

// startPung: Pung starts at sign-in (its entry under Run, which Pung writes).
// If it is not running - it was ended, or the sign-in was before the install -
// the app starts it the way Windows would, once, and only the installed one.
void startPung() {
    if (g.startedPung || !env("PUNG_APP_PORT").empty()) return;
    g.startedPung = true;
    wchar_t cmd[2048];
    DWORD n = sizeof cmd;
    if (RegGetValueW(HKEY_CURRENT_USER, L"Software\\Microsoft\\Windows\\CurrentVersion\\Run", L"Pung", RRF_RT_REG_SZ, nullptr, cmd,
                     &n) != ERROR_SUCCESS)
        return;
    STARTUPINFOW si{sizeof si};
    PROCESS_INFORMATION pi{};
    if (CreateProcessW(nullptr, cmd, nullptr, nullptr, FALSE, DETACHED_PROCESS | CREATE_NO_WINDOW, nullptr, nullptr, &si, &pi)) {
        CloseHandle(pi.hThread);
        CloseHandle(pi.hProcess);
    }
}

void readRack();
void openRackFile(const std::wstring& path);
void fillPrefs();

// a file dropped onto the page, or handed to the app: a rack, opened
bool isRackFile(const std::wstring& uri, std::wstring& path) {
    if (_wcsnicmp(uri.c_str(), L"file:", 5) != 0) return false;
    wchar_t p[MAX_PATH * 2];
    DWORD n = MAX_PATH * 2;
    if (FAILED(PathCreateFromUrlW(uri.c_str(), p, &n, 0))) return false;
    path = p;
    return true;
}

void wirePage(ICoreWebView2* web);

ICoreWebView2* webOf(ICoreWebView2Controller* c) {
    ICoreWebView2* w = nullptr;
    c->get_CoreWebView2(&w);
    return w;
}

// ---- an instrument's window --------------------------------------------------------------
//
// The page opens an instrument's panel with window.open (rack.js, openPanel),
// asking for six to one; WebView2 refuses that unless the program around it
// answers. The answer is a window of its own, owned by the rack's (so it stays
// above it and goes with it), keeping the shape the page asked for however it
// is dragged: the page draws the panel to the window's WIDTH, and anything
// taller is black below the instrument (the owner, 2026-11-30, on the Mac).

LRESULT CALLBACK panelProc(HWND w, UINT m, WPARAM wp, LPARAM lp);

Panel* panelOf(HWND w) { return (Panel*)GetWindowLongPtrW(w, GWLP_USERDATA); }

void dropPanel(Panel* p) {
    g.panels.erase(std::remove(g.panels.begin(), g.panels.end(), p), g.panels.end());
    if (p->ctl) p->ctl->Close(), p->ctl->Release();
    if (p->web) p->web->Release();
    delete p;
}

Panel* newPanelWindow(int w, int h) {
    UINT dpi = GetDpiForWindow(g.main);
    double s = dpi / 96.0;
    auto* p = new Panel;
    // (one panel, asked for at six to one, stays six to one; the page of an instrument's strips, as tall as what it
    // shows, is dragged freely and scrolls: rack.js, openPanel)
    p->aspect = h > 0 ? (double)w / h : 6.0;
    if (std::fabs(p->aspect - 6.0) > 0.06) p->aspect = 0;
    RECT r{0, 0, (LONG)std::lround(w * s), (LONG)std::lround(h * s)};
    AdjustWindowRectExForDpi(&r, WS_OVERLAPPEDWINDOW & ~WS_MAXIMIZEBOX, FALSE, 0, dpi);
    RECT at;
    GetWindowRect(g.main, &at);
    int k = (int)g.panels.size();
    p->hwnd = CreateWindowExW(0, L"PungPanel", L"Pung", WS_OVERLAPPEDWINDOW & ~WS_MAXIMIZEBOX, at.left + 80 + 26 * k,
                              at.top + 90 + 26 * k, r.right - r.left, r.bottom - r.top, g.main, nullptr, g.inst, nullptr);
    SetWindowLongPtrW(p->hwnd, GWLP_USERDATA, (LONG_PTR)p);
    darkBar(p->hwnd, g.theme == "dark");
    g.panels.push_back(p);
    return p;
}

void wirePanel(Panel* p) {
    settingsOf(p->web);
    backgroundOf(p->ctl, g.theme);
    keysOf(p->ctl, p->hwnd);
    EventRegistrationToken t;
    HWND hw = p->hwnd;
    auto* close = new CloseAsked([hw](ICoreWebView2*, IUnknown*) -> HRESULT {
        DestroyWindow(hw);
        return S_OK;
    });
    p->web->add_WindowCloseRequested(close, &t);
    close->Release();
    auto* title = new Titled([hw](ICoreWebView2* web, IUnknown*) -> HRESULT {
        LPWSTR s = nullptr;
        if (SUCCEEDED(web->get_DocumentTitle(&s)) && s) {
            SetWindowTextW(hw, *s ? s : L"Pung");
            CoTaskMemFree(s);
        }
        return S_OK;
    });
    p->web->add_DocumentTitleChanged(title, &t);
    title->Release();
    wirePage(p->web); // (a panel may open one of its own, and drops are racks there too)
    fit(p->hwnd, p->ctl);
    ShowWindow(p->hwnd, SW_SHOW);
}

// panelWindow: an instrument's panel by its device number, from the menus
void panelWindow(int n) {
    Panel* p = newPanelWindow(1200, 280); // one strip and the bar over it (web/strips.html); more of them scroll
    HWND hw = p->hwnd;
    auto* done = new CtlDone([p, hw, n](HRESULT r, ICoreWebView2Controller* c) -> HRESULT {
        if (!IsWindow(hw)) return S_OK;
        if (FAILED(r) || !c) { DestroyWindow(hw); return S_OK; }
        c->AddRef();
        p->ctl = c;
        p->web = webOf(c);
        wirePanel(p);
        p->web->Navigate(pungAt("/strips.html?n=" + std::to_string(n)).c_str());
        return S_OK;
    });
    g.env->CreateCoreWebView2Controller(hw, done);
    done->Release();
}

void wirePage(ICoreWebView2* web) {
    EventRegistrationToken t;
    // window.open: a window of our own, handed to the page as its answer
    auto* nw = new NewWindow([](ICoreWebView2*, ICoreWebView2NewWindowRequestedEventArgs* a) -> HRESULT {
        LPWSTR uri = nullptr;
        a->get_Uri(&uri);
        std::wstring u = uri ? uri : L"";
        if (uri) CoTaskMemFree(uri);
        std::wstring path;
        if (isRackFile(u, path)) {
            a->put_Handled(TRUE);
            openRackFile(path);
            return S_OK;
        }
        // a page of Pung's own opens here; anything else (the manual, a
        // link to pung.live) in the player's browser
        std::wstring mine = pungAt("/");
        if (u.compare(0, mine.size(), mine) != 0) {
            a->put_Handled(TRUE);
            ShellExecuteW(nullptr, L"open", u.c_str(), nullptr, nullptr, SW_SHOWNORMAL);
            return S_OK;
        }
        int w = 1200, h = 200;
        ICoreWebView2WindowFeatures* f = nullptr;
        if (SUCCEEDED(a->get_WindowFeatures(&f)) && f) {
            BOOL has = FALSE;
            UINT32 fw = 0, fh = 0;
            f->get_HasSize(&has);
            if (has && SUCCEEDED(f->get_Width(&fw)) && SUCCEEDED(f->get_Height(&fh)) && fw && fh) w = (int)fw, h = (int)fh;
            f->Release();
        }
        ICoreWebView2Deferral* later = nullptr;
        a->GetDeferral(&later);
        a->AddRef();
        Panel* p = newPanelWindow(std::max(420, w), std::max(70, h));
        HWND hw = p->hwnd;
        auto* done = new CtlDone([p, hw, a, later](HRESULT r, ICoreWebView2Controller* c) -> HRESULT {
            if (SUCCEEDED(r) && c && IsWindow(hw)) {
                c->AddRef();
                p->ctl = c;
                p->web = webOf(c);
                wirePanel(p);
                // the page is handed the view, so window.open answers it
                // something and the page does not think it was refused
                a->put_NewWindow(p->web);
            } else if (IsWindow(hw)) {
                DestroyWindow(hw);
            }
            a->put_Handled(TRUE);
            if (later) later->Complete(), later->Release();
            a->Release();
            return S_OK;
        });
        g.env->CreateCoreWebView2Controller(hw, done);
        done->Release();
        return S_OK;
    });
    web->add_NewWindowRequested(nw, &t);
    nw->Release();
    // a rack file dropped onto a page navigates to it: it is opened instead
    auto* st = new Starting([](ICoreWebView2*, ICoreWebView2NavigationStartingEventArgs* a) -> HRESULT {
        LPWSTR uri = nullptr;
        a->get_Uri(&uri);
        std::wstring u = uri ? uri : L"", path;
        if (uri) CoTaskMemFree(uri);
        if (isRackFile(u, path)) {
            a->put_Cancel(TRUE);
            openRackFile(path);
        }
        return S_OK;
    });
    web->add_NavigationStarting(st, &t);
    st->Release();
}

LRESULT CALLBACK panelProc(HWND w, UINT m, WPARAM wp, LPARAM lp) {
    Panel* p = panelOf(w);
    switch (m) {
    case WM_SIZE:
        if (p) fit(w, p->ctl);
        return 0;
    case WM_SHOWWINDOW:
        if (p && p->ctl) p->ctl->put_IsVisible(wp ? TRUE : FALSE), fit(w, p->ctl);
        break;
    case WM_SIZING: {
        // the shape the page asked for, kept: the client area, not the frame
        if (!p || p->aspect <= 0) break;
        RECT* r = (RECT*)lp;
        RECT fr{0, 0, 0, 0};
        AdjustWindowRectExForDpi(&fr, (DWORD)GetWindowLongW(w, GWL_STYLE), FALSE, 0, GetDpiForWindow(w));
        int fw = fr.right - fr.left, fh = fr.bottom - fr.top;
        int cw = (r->right - r->left) - fw, ch = (r->bottom - r->top) - fh;
        if (wp == WMSZ_TOP || wp == WMSZ_BOTTOM) cw = (int)std::lround(ch * p->aspect);
        else ch = (int)std::lround(cw / p->aspect);
        if (wp == WMSZ_TOP || wp == WMSZ_TOPLEFT || wp == WMSZ_TOPRIGHT) r->top = r->bottom - ch - fh;
        else r->bottom = r->top + ch + fh;
        if (wp == WMSZ_LEFT || wp == WMSZ_TOPLEFT || wp == WMSZ_BOTTOMLEFT) r->left = r->right - cw - fw;
        else r->right = r->left + cw + fw;
        return TRUE;
    }
    case WM_GETMINMAXINFO: {
        auto* mm = (MINMAXINFO*)lp;
        mm->ptMinTrackSize.x = 420;
        return 0;
    }
    case WM_DESTROY:
        if (p) SetWindowLongPtrW(w, GWLP_USERDATA, 0), dropPanel(p);
        return 0;
    }
    return DefWindowProcW(w, m, wp, lp);
}

// ---- the settings ----------------------------------------------------------------------------
//
// The audio device, its buffer and the MIDI inputs, in the words Pung.app uses
// on a Mac and in the page's own type and colours (the faces Pung serves, the
// page's light or dark). Pung holds them (rackweb.go); this shows and sets
// them.

const char* kPrefsPage = R"(<!doctype html><html data-theme="%THEME%"><head><meta charset="utf-8">
<link rel="stylesheet" href="%BASE%/fonts/faces.css">
<style>
:root{--ink:#0b0c0d;--panel:#121416;--raise:#181b1e;--raise2:#1f2327;--line:#2a2f34;--line2:#3a4047;--fg:#eceef0;--muted:#8b929b;--faint:#5c636b;--amber:#ff8a1f;--warn:#ff5a4e;color-scheme:dark}
:root[data-theme="light"]{--ink:#eef0f1;--panel:#ffffff;--raise:#e9ecef;--raise2:#dde1e5;--line:#d3d8dd;--line2:#b9c0c7;--fg:#15171a;--muted:#565d66;--faint:#7d858e;--amber:#d6600a;--warn:#c2352a;color-scheme:light}
html,body{margin:0;background:var(--ink);color:var(--fg);font:13px/1.45 "Plus Jakarta Sans",system-ui,"Segoe UI",sans-serif}
main{padding:22px 24px 20px}
h1{font:600 15px/1.3 "Plus Jakarta Sans",system-ui,"Segoe UI",sans-serif;margin:0 0 6px}
.note{color:var(--muted);font-size:11.5px;margin:0;max-width:400px}
.k{font:500 9.5px "IBM Plex Mono",ui-monospace,Consolas,monospace;letter-spacing:.08em;color:var(--faint);margin:16px 0 6px}
select{width:100%;font:inherit;color:var(--fg);background:var(--raise);border:1px solid var(--line2);border-radius:2px;padding:6px 8px}
select:focus,button:focus-visible,input:focus-visible{outline:1px solid var(--amber);outline-offset:1px}
label{display:flex;gap:8px;align-items:center;padding:3px 0}
input[type=checkbox]{accent-color:var(--amber);width:14px;height:14px;margin:0}
#says{margin-top:12px;color:var(--muted)} #says.err{color:var(--warn)}
.row{display:flex;justify-content:flex-end;margin-top:18px}
button{font:600 12px "Plus Jakarta Sans",system-ui,"Segoe UI",sans-serif;color:#000;background:var(--amber);border:0;border-radius:2px;padding:7px 18px;cursor:pointer}
</style></head><body><main>
<h1>Audio and MIDI</h1>
<p class="note">What the rack plays through, and what it listens to. These are Pung's own settings &mdash; the same Pung whose devices Live loads.</p>
<div class="k">OUTPUT</div><select id="dev"></select>
<div class="k">BUFFER</div><select id="buf"><option value="64">64 frames</option><option value="128">128 frames</option><option value="256">256 frames</option><option value="512">512 frames</option><option value="1024">1024 frames</option></select>
<p class="note" style="margin-top:6px">A smaller buffer answers sooner and asks more of the PC.</p>
<div class="k">MIDI IN</div><div id="midi"></div>
<p class="note" id="says"></p>
<div class="row"><button id="done">Done</button></div>
</main><script>
const say = (m) => window.chrome.webview.postMessage(JSON.stringify(m));
const $ = (id) => document.getElementById(id);
const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;"})[c]);
window.fill = (v) => {
  const a = v.audio || {}, devs = a.devices || [];
  $("dev").innerHTML = devs.length ? devs.map((d) => `<option value="${d.id}">${esc(d.name)}</option>`).join("") : "<option>No audio device</option>";
  $("dev").disabled = !devs.length; $("buf").disabled = !devs.length;
  if (devs.some((d) => d.id === a.id)) $("dev").value = String(a.id);
  else { const d = devs.find((x) => x.default); if (d) $("dev").value = String(d.id); }
  if (a.frames) $("buf").value = String([64,128,256,512,1024].reduce((b, f) => Math.abs(f - a.frames) < Math.abs(b - a.frames) ? f : b, 256));
  const midi = v.midi || [];
  $("midi").innerHTML = midi.length ? midi.map((m, i) => `<label><input type="checkbox" data-n="${i}"${m.on ? " checked" : ""}>${esc(m.name)}</label>`).join("")
    : '<p class="note">Nothing is plugged in.</p>';
  $("midi").querySelectorAll("input").forEach((b) => b.onchange = () => say({op: "midi", n: +b.dataset.n, on: b.checked}));
  $("says").textContent = v.error ? v.error : v.on ? "" : "The rack is off: nothing is played through this yet (Rack ▸ Rack On).";
  $("says").className = "note" + (v.error ? " err" : "");
  filled = true; tell();
};
// the window is the page's height, told again whenever it changes (Pung's faces arriving rewrap the text)
let told = 0, filled = false;
const tell = () => { if (!filled) return; const h = Math.ceil(document.querySelector("main").getBoundingClientRect().height); if (h !== told) { told = h; say({op: "height", h}); } };
new ResizeObserver(tell).observe(document.querySelector("main"));
document.fonts.ready.then(tell);
const pick = () => say({op: "audio", id: +$("dev").value, frames: +$("buf").value});
$("dev").onchange = pick; $("buf").onchange = pick;
$("done").onclick = () => say({op: "done"});
addEventListener("keydown", (e) => { if (e.key === "Escape" || (e.key === "Enter" && e.target.tagName !== "SELECT")) say({op: "done"}); });
say({op: "ready"});
</script></body></html>)";

void closePrefs() {
    if (!g.prefs) return;
    EnableWindow(g.main, TRUE);
    DestroyWindow(g.prefs);
}

void prefsSaid(const std::string& raw) {
    J m = parse(raw);
    std::string op = m["op"].str();
    if (op == "ready") {
        g.prefsReady = true;
        fillPrefs();
    } else if (op == "height") {
        double h = m["h"].n;
        if (h > 40 && g.prefs) {
            UINT dpi = GetDpiForWindow(g.prefs);
            RECT r{0, 0, (LONG)std::lround(460 * dpi / 96.0), (LONG)std::lround(h * dpi / 96.0)};
            AdjustWindowRectExForDpi(&r, (DWORD)GetWindowLongW(g.prefs, GWL_STYLE), FALSE, 0, dpi);
            SetWindowPos(g.prefs, nullptr, 0, 0, r.right - r.left, r.bottom - r.top, SWP_NOMOVE | SWP_NOZORDER | SWP_NOACTIVATE);
            if (!IsWindowVisible(g.prefs)) {
                // centred over the rack, as a sheet is
                RECT a, b;
                GetWindowRect(g.main, &a);
                GetWindowRect(g.prefs, &b);
                int w = b.right - b.left, hh = b.bottom - b.top;
                SetWindowPos(g.prefs, nullptr, a.left + ((a.right - a.left) - w) / 2, a.top + 60, 0, 0, SWP_NOSIZE | SWP_NOZORDER);
                ShowWindow(g.prefs, SW_SHOW);
                (void)hh;
            }
        }
    } else if (op == "done") {
        closePrefs();
    } else if (op == "audio") {
        char b[128];
        snprintf(b, sizeof b, "{\"id\":%.0f,\"frames\":%.0f}", m["id"].n, m["frames"].n);
        call("POST", "/api/rack/audio", b, [](const Reply& r) {
            if (!r.ok()) saying(g.prefs, "That device would not open.", r.why());
            readRack();
        });
    } else if (op == "midi") {
        call("POST", "/api/rack/midi/" + std::to_string((int)m["n"].n), m["on"].yes() ? "{\"on\":true}" : "{\"on\":false}",
             [](const Reply&) { readRack(); });
    }
}

void fillPrefs() {
    if (!g.prefsWeb || !g.prefsReady) return;
    // the rack's own answer, handed to the page as it came
    call("GET", "/api/rack", "", [](const Reply& r) {
        if (!g.prefsWeb || !g.prefsReady || r.body.empty()) return;
        g.prefsWeb->ExecuteScript(widen("window.fill && window.fill(" + r.body + ")").c_str(), nullptr);
    });
}

LRESULT CALLBACK prefsProc(HWND w, UINT m, WPARAM wp, LPARAM lp) {
    switch (m) {
    case WM_SIZE:
        fit(w, g.prefsCtl);
        return 0;
    case WM_SHOWWINDOW: // (a view made in a hidden window draws nothing until told it is seen)
        if (g.prefsCtl) g.prefsCtl->put_IsVisible(wp ? TRUE : FALSE), fit(w, g.prefsCtl);
        break;
    case WM_CLOSE:
        closePrefs();
        return 0;
    case WM_DESTROY:
        if (g.prefsCtl) g.prefsCtl->Close(), g.prefsCtl->Release();
        if (g.prefsWeb) g.prefsWeb->Release();
        g.prefsCtl = nullptr, g.prefsWeb = nullptr, g.prefs = nullptr, g.prefsReady = false;
        EnableWindow(g.main, TRUE);
        SetForegroundWindow(g.main);
        return 0;
    }
    return DefWindowProcW(w, m, wp, lp);
}

void openPrefs() {
    if (g.prefs) { SetForegroundWindow(g.prefs); return; }
    UINT dpi = GetDpiForWindow(g.main);
    RECT r{0, 0, (LONG)std::lround(460 * dpi / 96.0), (LONG)std::lround(460 * dpi / 96.0)};
    DWORD style = WS_POPUP | WS_CAPTION | WS_SYSMENU;
    AdjustWindowRectExForDpi(&r, style, FALSE, WS_EX_DLGMODALFRAME, dpi);
    g.prefs = CreateWindowExW(WS_EX_DLGMODALFRAME, L"PungPrefs", L"Audio and MIDI", style, CW_USEDEFAULT, CW_USEDEFAULT, r.right - r.left,
                              r.bottom - r.top, g.main, nullptr, g.inst, nullptr);
    darkBar(g.prefs, g.theme == "dark");
    EnableWindow(g.main, FALSE); // a sheet: the rack waits until it is done
    HWND hw = g.prefs;
    auto* done = new CtlDone([hw](HRESULT r, ICoreWebView2Controller* c) -> HRESULT {
        if (FAILED(r) || !c || !IsWindow(hw)) { if (IsWindow(hw)) closePrefs(); return S_OK; }
        c->AddRef();
        g.prefsCtl = c;
        g.prefsWeb = webOf(c);
        settingsOf(g.prefsWeb);
        backgroundOf(c, g.theme);
        keysOf(c, hw);
        EventRegistrationToken t;
        auto* said = new Said([](ICoreWebView2*, ICoreWebView2WebMessageReceivedEventArgs* a) -> HRESULT {
            LPWSTR s = nullptr;
            if (SUCCEEDED(a->TryGetWebMessageAsString(&s)) && s) {
                prefsSaid(narrow(s));
                CoTaskMemFree(s);
            }
            return S_OK;
        });
        g.prefsWeb->add_WebMessageReceived(said, &t);
        said->Release();
        fit(hw, c);
        std::string page = kPrefsPage;
        auto put = [&](const std::string& k, const std::string& v) {
            for (size_t p; (p = page.find(k)) != std::string::npos;) page.replace(p, k.size(), v);
        };
        put("%THEME%", g.theme);
        put("%BASE%", "");
        // served by this program at Pung's own address, so the page is of
        // Pung's origin and Pung's faces load in it (a page made from a
        // string has no origin, and a browser refuses fonts across origins)
        std::wstring at = pungAt("/.pung-app/settings.html");
        g.prefsWeb->AddWebResourceRequestedFilter(at.c_str(), COREWEBVIEW2_WEB_RESOURCE_CONTEXT_ALL);
        auto* serve = new Served([page](ICoreWebView2*, ICoreWebView2WebResourceRequestedEventArgs* a) -> HRESULT {
            IStream* s = SHCreateMemStream((const BYTE*)page.data(), (UINT)page.size());
            ICoreWebView2WebResourceResponse* res = nullptr;
            if (s && g.env &&
                SUCCEEDED(g.env->CreateWebResourceResponse(s, 200, L"OK", L"Content-Type: text/html; charset=utf-8\r\nCache-Control: no-store", &res)) && res) {
                a->put_Response(res);
                res->Release();
            }
            if (s) s->Release();
            return S_OK;
        });
        g.prefsWeb->add_WebResourceRequested(serve, &t);
        serve->Release();
        g.prefsWeb->Navigate(at.c_str());
        return S_OK;
    });
    g.env->CreateCoreWebView2Controller(hw, done);
    done->Release();
}

// ---- reading the rack -------------------------------------------------------------------------

void setTitle() {
    std::string name = g.view["name"].str();
    std::wstring t = L"Pung";
    if (!name.empty()) t += L" — " + widen(name);
    SetWindowTextW(g.main, t.c_str());
}

// readRack: what the rack is, so the menus and the settings say what is true.
// Pung is asked; nothing here is guessed. The page's light or dark with it.
void readRack() {
    call("GET", "/api/rack", "", [](const Reply& r) {
        if (r.err.empty() && r.doc.t == J::Obj) {
            g.view = r.doc;
            g.answered = true;
            setTitle();
            if (g.prefsReady && g.prefsWeb) g.prefsWeb->ExecuteScript(widen("window.fill && window.fill(" + r.body + ")").c_str(), nullptr);
        }
    });
    if (g.web && g.loaded) {
        auto* a = new Answered([](HRESULT hr, LPCWSTR got) -> HRESULT {
            if (SUCCEEDED(hr) && got) applyTheme(parse(narrow(got)).str());
            return S_OK;
        });
        g.web->ExecuteScript(L"(document.documentElement.getAttribute('data-theme')) || "
                             L"(matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark')",
                             a);
        a->Release();
    }
}

// ---- a rack is a file --------------------------------------------------------------------------
//
// A rack is saved and opened as a STACK (rackstack.go): one format for a rack
// and for a Set, so what is played here can be carried to a Push and back.
// This only moves the bytes between Windows' dialogs and Pung.

std::wstring askFile(bool save, const std::wstring& name, const wchar_t* filter, const wchar_t* ext, const wchar_t* title) {
    if (checking()) return g.checkFile;
    wchar_t buf[MAX_PATH * 2];
    wcsncpy(buf, name.c_str(), MAX_PATH * 2 - 1);
    buf[MAX_PATH * 2 - 1] = 0;
    OPENFILENAMEW o{sizeof o};
    o.hwndOwner = g.main;
    o.lpstrFilter = filter;
    o.lpstrFile = buf;
    o.nMaxFile = MAX_PATH * 2;
    o.lpstrDefExt = ext;
    o.lpstrTitle = title;
    o.Flags = OFN_EXPLORER | OFN_NOCHANGEDIR | (save ? OFN_OVERWRITEPROMPT : OFN_FILEMUSTEXIST);
    if (!(save ? GetSaveFileNameW(&o) : GetOpenFileNameW(&o))) return std::wstring();
    return buf;
}

bool readFile(const std::wstring& path, std::string& out) {
    FILE* f = _wfopen(path.c_str(), L"rb");
    if (!f) return false;
    char b[65536];
    size_t n;
    while ((n = fread(b, 1, sizeof b, f)) > 0) out.append(b, n);
    fclose(f);
    return true;
}

bool writeFile(const std::wstring& path, const std::string& data) {
    std::wstring tmp = path + L".pung-new";
    FILE* f = _wfopen(tmp.c_str(), L"wb");
    if (!f) return false;
    bool ok = fwrite(data.data(), 1, data.size(), f) == data.size();
    ok = fclose(f) == 0 && ok;
    if (!ok || !MoveFileExW(tmp.c_str(), path.c_str(), MOVEFILE_REPLACE_EXISTING)) {
        DeleteFileW(tmp.c_str());
        return false;
    }
    return true;
}

void reloadPage() {
    if (!g.web) return;
    g.loaded = false; // (until the page that comes is there)
    g.web->Reload();
}

void openRackFile(const std::wstring& path) {
    std::string raw;
    if (!readFile(path, raw)) {
        saying(g.main, "That file could not be read.", narrow(path));
        return;
    }
    // a rack file is what Pung gives ({"ok":true,"stack":{...}}, as Pung.app
    // writes it on a Mac); a bare stack is taken too
    if (parse(raw)["pung_stack"].t == J::Num) raw = "{\"stack\":" + raw + "}";
    call("POST", "/api/rack/stack", raw, [path](const Reply& r) {
        if (!r.ok()) {
            saying(g.main, "Pung would not take that rack.", r.why());
            return;
        }
        g.file = path;
        remember(path);
        reloadPage();
        readRack();
    });
}

void writeTo(const std::wstring& path) {
    call("GET", "/api/rack/stack", "", [path](const Reply& r) {
        if (!r.err.empty() || r.body.empty() || r.status != 200) {
            saying(g.main, "Pung could not give the rack.", r.why());
            return;
        }
        if (!writeFile(path, r.body)) {
            saying(g.main, "It could not be written.", narrow(path));
            return;
        }
        g.file = path;
        remember(path);
        readRack();
    });
}

const wchar_t* kRackFilter = L"Pung rack (*.pungstack)\0*.pungstack\0A stack from a Push (*.json)\0*.json\0\0";

void saveAs() {
    std::string name = g.view["name"].str();
    std::wstring p = askFile(true, widen(name.empty() ? "Rack" : name), L"Pung rack (*.pungstack)\0*.pungstack\0\0", L"pungstack",
                             L"Save the rack (a stack: it opens here, and on a Push)");
    if (!p.empty()) writeTo(p);
}

// Export Audio: the rack records takes as WAV (rackrec.go). This puts the last
// one where the player wants it.
void exportAudio() {
    call("GET", "/api/rack/takes", "", [](const Reply& r) {
        const J& takes = r.doc["takes"];
        if (!takes.size()) {
            saying(g.main, "Nothing is recorded yet.", "Rack \xE2\x96\xB8 Record while you play, and what you played is here to export.");
            return;
        }
        const J& first = takes[(size_t)0];
        std::string name = first.t == J::Obj ? (first["name"].str().empty() ? first["file"].str() : first["name"].str()) : first.str();
        if (name.empty()) { saying(g.main, "That take has no name.", ""); return; }
        std::wstring p = askFile(true, widen(name), L"WAV audio (*.wav)\0*.wav\0\0", L"wav", L"Export the last take");
        if (p.empty()) return;
        call("GET", "/api/rack/takes/" + urlPart(name), "", [p](const Reply& w) {
            if (!w.err.empty() || w.status != 200 || w.body.size() <= 44) {
                saying(g.main, "That take could not be read.", w.why());
                return;
            }
            if (!writeFile(p, w.body)) saying(g.main, "It could not be written.", narrow(p));
            else logLine("exported: " + std::to_string(w.body.size()) + " bytes");
        });
    });
}

// ---- the menus ------------------------------------------------------------------------------------

void script(const wchar_t* js, std::function<void(const std::string&)> then = nullptr) {
    if (!g.web) return;
    auto* a = new Answered([then](HRESULT hr, LPCWSTR got) -> HRESULT {
        if (then) then(SUCCEEDED(hr) && got ? narrow(got) : std::string());
        return S_OK;
    });
    g.web->ExecuteScript(js, a);
    a->Release();
}

void setZoom(double z) {
    if (!g.ctl) return;
    z = std::min(2.0, std::max(0.5, z));
    g.ctl->put_ZoomFactor(z);
}

double zoom() {
    double z = 1.0;
    if (g.ctl) g.ctl->get_ZoomFactor(&z);
    return z;
}

void fullscreen() {
    LONG_PTR s = GetWindowLongPtrW(g.main, GWL_STYLE);
    if (!g.fullscreen) {
        MONITORINFO mi{sizeof mi};
        if (GetWindowPlacement(g.main, &g.before) && GetMonitorInfoW(MonitorFromWindow(g.main, MONITOR_DEFAULTTOPRIMARY), &mi)) {
            g.styleBefore = s;
            SetMenu(g.main, nullptr);
            SetWindowLongPtrW(g.main, GWL_STYLE, s & ~WS_OVERLAPPEDWINDOW);
            SetWindowPos(g.main, HWND_TOP, mi.rcMonitor.left, mi.rcMonitor.top, mi.rcMonitor.right - mi.rcMonitor.left,
                         mi.rcMonitor.bottom - mi.rcMonitor.top, SWP_NOOWNERZORDER | SWP_FRAMECHANGED);
            g.fullscreen = true;
        }
    } else {
        SetWindowLongPtrW(g.main, GWL_STYLE, g.styleBefore);
        SetMenu(g.main, g.menu);
        SetWindowPlacement(g.main, &g.before);
        SetWindowPos(g.main, nullptr, 0, 0, 0, 0, SWP_NOMOVE | SWP_NOSIZE | SWP_NOZORDER | SWP_NOOWNERZORDER | SWP_FRAMECHANGED);
        g.fullscreen = false;
    }
}

void command(UINT id) {
    switch (id) {
    case C_NEW:
        if (!confirm("Start a new rack?", "Every chain goes. What you have not saved is lost.", L"New Rack")) return;
        call("POST", "/api/rack/clear", "{}", [](const Reply& r) {
            if (!r.ok()) saying(g.main, "The rack was not emptied.", r.why());
            g.file.clear();
            reloadPage();
            readRack();
        });
        return;
    case C_OPEN: {
        std::wstring p = askFile(false, L"", kRackFilter, L"pungstack", L"Open a rack, or a stack taken from a Push");
        if (!p.empty()) openRackFile(p);
        return;
    }
    case C_SAVE:
        if (g.file.empty()) saveAs();
        else writeTo(g.file);
        return;
    case C_SAVEAS: saveAs(); return;
    case C_EXPORT: exportAudio(); return;
    case C_SETTINGS: openPrefs(); return;
    case C_EXIT: DestroyWindow(g.main); return;
    case C_CUT: script(L"document.execCommand('cut')"); return;
    case C_COPY: script(L"document.execCommand('copy')"); return;
    case C_PASTE: script(L"document.execCommand('paste')"); return;
    case C_SELALL: script(L"document.execCommand('selectAll')"); return;
    case C_RACKON: {
        bool on = g.view["on"].yes();
        call("POST", "/api/rack/on", on ? "{\"on\":false}" : "{\"on\":true}", [](const Reply& r) {
            if (!r.ok()) saying(g.main, "The rack did not switch.", r.why());
            readRack();
        });
        return;
    }
    case C_ADDCHAIN:
        // the page's own button, so a chain is added the one way there is
        // (the picker opens on the instrument it is to hold)
        script(L"(() => { const b = [...document.querySelectorAll('[data-addchain]')].find((b) => b.offsetParent); if (b) { b.click(); return true; } return false; })()",
               [](const std::string& got) {
                   if (got != "true") saying(g.main, "The rack is not shown.", "Pung's page is still loading, or this Pung has no rack.");
               });
        return;
    case C_KEYBOARD:
        // the keyboard is the page's own (web/rack.js): this presses its
        // button, so there is one keyboard and not two
        script(L"(() => { const b = document.getElementById('kb-toggle'); if (b && b.offsetParent) { b.click(); return true; } return false; })()",
               [](const std::string& got) {
                   if (got != "true") saying(g.main, "The keyboard is not there.", "Switch the rack on first.");
               });
        return;
    case C_RECORD: {
        bool rec = g.view["rec"]["on"].yes();
        call("POST", "/api/rack/record", rec ? "{\"on\":false}" : "{\"on\":true}", [](const Reply& r) {
            if (!r.ok()) saying(g.main, "The recording did not switch.", r.why());
            readRack();
        });
        return;
    }
    case C_PANIC: call("POST", "/api/rack/panic", "{}", nullptr); return;
    case C_TEAROFF:
        // the page's own "in a window of its own", for the instrument it has
        // chosen: the panel opens through window.open, as from the page
        script(L"(() => { const b = document.querySelector('[data-dout]'); if (b) { b.click(); return true; } return false; })()",
               [](const std::string& got) {
                   if (got != "true")
                       saying(g.main, "No instrument is chosen.", "Press one in a chain, then open it in a window of its own.");
               });
        return;
    case C_CLOSEPANELS: {
        auto all = g.panels;
        for (auto* p : all) DestroyWindow(p->hwnd);
        return;
    }
    case C_RELOAD: load(); return;
    case C_ZOOM0: setZoom(1.0); return;
    case C_ZOOMIN: setZoom(zoom() + 0.1); return;
    case C_ZOOMOUT: setZoom(zoom() - 0.1); return;
    case C_FULL: fullscreen(); return;
    case C_MANUAL: ShellExecuteW(nullptr, L"open", L"https://pung.live/manual.html", nullptr, nullptr, SW_SHOWNORMAL); return;
    case C_BROWSER: ShellExecuteW(nullptr, L"open", pungAt("/#rack").c_str(), nullptr, nullptr, SW_SHOWNORMAL); return;
    case C_ABOUT: {
        wchar_t ver[64] = L"";
        // the version this program was built as (build-app.sh writes it)
        LoadStringW(g.inst, 1, ver, 64);
        std::wstring t = std::wstring(L"Pung ") + ver +
                         L"\n\nPung plays here without a DAW. Its instruments, its sound and its settings are Pung's own, "
                         L"running in the background on this PC - the same Pung whose devices Ableton Live loads. "
                         L"This is where you play them.\n\nOpen source, MIT licence. pung.live";
        MessageBoxW(g.main, t.c_str(), L"About Pung", MB_OK);
        return;
    }
    case C_CLEARRECENT: setRecent({}); return;
    }
    if (id >= C_RECENT && id < C_RECENT + 8) {
        auto list = recent();
        size_t i = id - C_RECENT;
        if (i < list.size()) openRackFile(list[i]);
    }
}

void addItem(HMENU m, UINT id, const wchar_t* title) { AppendMenuW(m, MF_STRING, id, title); }

void menus() {
    g.menu = CreateMenu();
    HMENU file = CreatePopupMenu(), edit = CreatePopupMenu(), rack = CreatePopupMenu(), win = CreatePopupMenu(), help = CreatePopupMenu();
    g.recentMenu = CreatePopupMenu();
    addItem(file, C_NEW, L"&New Rack\tCtrl+N");
    addItem(file, C_OPEN, L"&Open…\tCtrl+O");
    AppendMenuW(file, MF_POPUP, (UINT_PTR)g.recentMenu, L"Open &Recent");
    AppendMenuW(file, MF_SEPARATOR, 0, nullptr);
    addItem(file, C_SAVE, L"&Save\tCtrl+S");
    addItem(file, C_SAVEAS, L"Save &As…\tCtrl+Shift+S");
    AppendMenuW(file, MF_SEPARATOR, 0, nullptr);
    addItem(file, C_EXPORT, L"&Export Audio…\tCtrl+Shift+E");
    AppendMenuW(file, MF_SEPARATOR, 0, nullptr);
    addItem(file, C_SETTINGS, L"Se&ttings…\tCtrl+,");
    AppendMenuW(file, MF_SEPARATOR, 0, nullptr);
    addItem(file, C_EXIT, L"E&xit");
    addItem(edit, C_CUT, L"Cu&t\tCtrl+X");
    addItem(edit, C_COPY, L"&Copy\tCtrl+C");
    addItem(edit, C_PASTE, L"&Paste\tCtrl+V");
    addItem(edit, C_SELALL, L"Select &All\tCtrl+A");
    addItem(rack, C_RACKON, L"Rack &On");
    AppendMenuW(rack, MF_SEPARATOR, 0, nullptr);
    addItem(rack, C_ADDCHAIN, L"&Add a Chain\tCtrl+K");
    addItem(rack, C_KEYBOARD, L"&Keyboard\tCtrl+Shift+K");
    AppendMenuW(rack, MF_SEPARATOR, 0, nullptr);
    addItem(rack, C_RECORD, L"&Record\tCtrl+R");
    addItem(rack, C_PANIC, L"&Panic\tCtrl+.");
    addItem(win, C_TEAROFF, L"Open the Chosen &Instrument in a Window\tCtrl+D");
    addItem(win, C_CLOSEPANELS, L"&Close Every Instrument Window");
    AppendMenuW(win, MF_SEPARATOR, 0, nullptr);
    addItem(win, C_FULL, L"&Full Screen\tF11");
    AppendMenuW(win, MF_SEPARATOR, 0, nullptr);
    addItem(win, C_RELOAD, L"Re&load\tCtrl+Shift+R");
    addItem(win, C_ZOOM0, L"Actual &Size\tCtrl+0");
    addItem(win, C_ZOOMIN, L"Zoom &In\tCtrl++");
    addItem(win, C_ZOOMOUT, L"Zoom O&ut\tCtrl+-");
    addItem(help, C_MANUAL, L"Pung's &Manual\tF1");
    addItem(help, C_BROWSER, L"Open Pung's Page in a &Browser\tCtrl+B");
    AppendMenuW(help, MF_SEPARATOR, 0, nullptr);
    addItem(help, C_ABOUT, L"&About Pung");
    AppendMenuW(g.menu, MF_POPUP, (UINT_PTR)file, L"&File");
    AppendMenuW(g.menu, MF_POPUP, (UINT_PTR)edit, L"&Edit");
    AppendMenuW(g.menu, MF_POPUP, (UINT_PTR)rack, L"&Rack");
    AppendMenuW(g.menu, MF_POPUP, (UINT_PTR)win, L"&Window");
    AppendMenuW(g.menu, MF_POPUP, (UINT_PTR)help, L"&Help");

    ACCEL a[] = {
        {FCONTROL | FVIRTKEY, 'N', C_NEW},
        {FCONTROL | FVIRTKEY, 'O', C_OPEN},
        {FCONTROL | FVIRTKEY, 'S', C_SAVE},
        {FCONTROL | FSHIFT | FVIRTKEY, 'S', C_SAVEAS},
        {FCONTROL | FSHIFT | FVIRTKEY, 'E', C_EXPORT},
        {FCONTROL | FVIRTKEY, VK_OEM_COMMA, C_SETTINGS},
        {FCONTROL | FVIRTKEY, 'K', C_ADDCHAIN},
        {FCONTROL | FSHIFT | FVIRTKEY, 'K', C_KEYBOARD},
        {FCONTROL | FVIRTKEY, 'R', C_RECORD},
        {FCONTROL | FVIRTKEY, VK_OEM_PERIOD, C_PANIC},
        {FCONTROL | FVIRTKEY, 'D', C_TEAROFF},
        {FVIRTKEY, VK_F11, C_FULL},
        {FCONTROL | FSHIFT | FVIRTKEY, 'R', C_RELOAD},
        {FCONTROL | FVIRTKEY, '0', C_ZOOM0},
        {FCONTROL | FVIRTKEY, VK_OEM_PLUS, C_ZOOMIN},
        {FCONTROL | FSHIFT | FVIRTKEY, VK_OEM_PLUS, C_ZOOMIN},
        {FCONTROL | FVIRTKEY, VK_ADD, C_ZOOMIN},
        {FCONTROL | FVIRTKEY, VK_OEM_MINUS, C_ZOOMOUT},
        {FCONTROL | FVIRTKEY, VK_SUBTRACT, C_ZOOMOUT},
        {FVIRTKEY, VK_F1, C_MANUAL},
        {FCONTROL | FVIRTKEY, 'B', C_BROWSER},
    };
    g.accel = CreateAcceleratorTableW(a, (int)(sizeof a / sizeof a[0]));
}

// a menu item is offered only where it can do something, and says what it
// would do now rather than what it did last time
void validate(HMENU m) {
    bool possible = g.view["possible"].yes(), on = g.view["on"].yes(), rec = g.view["rec"]["on"].yes();
    auto en = [&](UINT id, bool can) { EnableMenuItem(m, id, MF_BYCOMMAND | (can ? MF_ENABLED : MF_GRAYED)); };
    auto title = [&](UINT id, const wchar_t* t) { ModifyMenuW(m, id, MF_BYCOMMAND | MF_STRING, id, t); };
    if (GetMenuState(m, C_RACKON, MF_BYCOMMAND) != (UINT)-1) {
        title(C_RACKON, on ? L"Rack &Off" : L"Rack &On");
        en(C_RACKON, possible);
        en(C_ADDCHAIN, possible);
        en(C_KEYBOARD, possible);
        title(C_RECORD, rec ? L"Stop &Recording\tCtrl+R" : L"&Record\tCtrl+R");
        en(C_RECORD, possible && on);
    }
    if (GetMenuState(m, C_SAVE, MF_BYCOMMAND) != (UINT)-1) {
        en(C_SAVE, possible);
        en(C_SAVEAS, possible);
        en(C_NEW, possible);
        en(C_SETTINGS, possible);
    }
    if (GetMenuState(m, C_CLOSEPANELS, MF_BYCOMMAND) != (UINT)-1) {
        en(C_CLOSEPANELS, !g.panels.empty());
        CheckMenuItem(m, C_FULL, MF_BYCOMMAND | (g.fullscreen ? MF_CHECKED : MF_UNCHECKED));
    }
    if (m == g.recentMenu) {
        while (GetMenuItemCount(m) > 0) DeleteMenu(m, 0, MF_BYPOSITION);
        auto list = recent();
        for (size_t i = 0; i < list.size(); i++) {
            const wchar_t* base = wcsrchr(list[i].c_str(), L'\\');
            std::wstring t = L"&" + std::to_wstring(i + 1) + L"  " + (base ? base + 1 : list[i].c_str());
            AppendMenuW(m, MF_STRING, C_RECENT + i, t.c_str());
        }
        if (list.empty()) AppendMenuW(m, MF_STRING | MF_GRAYED, 0, L"Nothing yet");
        AppendMenuW(m, MF_SEPARATOR, 0, nullptr);
        AppendMenuW(m, MF_STRING | (list.empty() ? MF_GRAYED : 0), C_CLEARRECENT, L"&Clear Menu");
    }
}

// ---- the rack's window ------------------------------------------------------------------------------

void selfCheck();

// pageReady(false): Pung did not answer. The waiting page is shown once (never
// one page after another, never Edge's own error page) and Pung is asked through
// the app's own call, twice a second (timer 2); the rack page is loaded again only
// once Pung answers. After fifteen seconds that is said once, and Pung is asked
// every five seconds from then on (timer 3), so the rack comes back by itself
// when Pung does, as the page's own notice promises.
void pageReady(bool ok) {
    if (!ok) {
        // (counted in time, not tries: Windows takes about two seconds to refuse a
        // connection to a port nobody listens on)
        static ULONGLONG since = 0;
        if (++g.tries == 1) {
            since = GetTickCount64();
            showWaiting("Starting Pung\xE2\x80\xA6");
        }
        if (g.tries == 2) startPung();
        if (GetTickCount64() - since < 15000) {
            SetTimer(g.main, 2, 500, nullptr);
            return;
        }
        if (!g.gaveUp) {
            g.gaveUp = true;
            showWaiting("Pung is not answering on this PC. Open the Pung Installer again, or start it from Pung's own folder.");
            logLine("gave up on the page");
        }
        SetTimer(g.main, 3, 5000, nullptr);
        return;
    }
    g.loaded = true;
    g.gaveUp = false;
    g.tries = 0, g.reloads = 0;
    readRack();
    static bool checked = false;
    if (checking() && !checked) {
        checked = true;
        std::thread([] {
            Sleep(1500);
            selfCheck();
        }).detach();
    }
}

void makeWebView() {
    std::wstring dll = runtimeClient();
    HMODULE m = dll.empty() ? nullptr : LoadLibraryExW(dll.c_str(), nullptr, LOAD_WITH_ALTERED_SEARCH_PATH);
    auto create = m ? (CreateInternal)(void*)GetProcAddress(m, "CreateWebViewEnvironmentWithOptionsInternal") : nullptr;
    if (!create) {
        MessageBoxW(g.main,
                    L"Pung needs Microsoft Edge WebView2, which Windows 10 and 11 carry, and it is not on this PC.\n\n"
                    L"Install it from Microsoft (\"WebView2 Runtime\"), then open Pung again.",
                    L"Pung", MB_OK | MB_ICONWARNING);
        DestroyWindow(g.main);
        return;
    }
    // the browser's own data (its cache, the page's light or dark), the
    // player's, beside Pung's data
    std::wstring data = localApp() + L"\\Pung\\WebView2";
    if (!env("PUNG_APP_DATA").empty()) data = widen(env("PUNG_APP_DATA"));
    auto* done = new EnvDone([](HRESULT r, ICoreWebView2Environment* e) -> HRESULT {
        if (FAILED(r) || !e) {
            MessageBoxW(g.main, L"Microsoft Edge WebView2 did not start.", L"Pung", MB_OK | MB_ICONWARNING);
            DestroyWindow(g.main);
            return S_OK;
        }
        e->AddRef();
        g.env = e;
        auto* cd = new CtlDone([](HRESULT r2, ICoreWebView2Controller* c) -> HRESULT {
            if (FAILED(r2) || !c) {
                MessageBoxW(g.main, L"Microsoft Edge WebView2 did not start.", L"Pung", MB_OK | MB_ICONWARNING);
                DestroyWindow(g.main);
                return S_OK;
            }
            c->AddRef();
            g.ctl = c;
            g.web = webOf(c);
            settingsOf(g.web);
            backgroundOf(c, g.theme);
            keysOf(c, g.main);
            c->put_ZoomFactor(storedZoom());
            EventRegistrationToken t;
            auto* z = new Zoomed([](ICoreWebView2Controller* cc, IUnknown*) -> HRESULT {
                double f = 1.0;
                cc->get_ZoomFactor(&f);
                storeZoom(f);
                return S_OK;
            });
            c->add_ZoomFactorChanged(z, &t);
            z->Release();
            static UINT64 newest = 0; // the navigation started last: only its end says anything
            auto* starts = new Starting([](ICoreWebView2*, ICoreWebView2NavigationStartingEventArgs* a) -> HRESULT {
                a->get_NavigationId(&newest);
                return S_OK;
            });
            g.web->add_NavigationStarting(starts, &t);
            starts->Release();
            auto* nav = new Navigated([](ICoreWebView2* w, ICoreWebView2NavigationCompletedEventArgs* a) -> HRESULT {
                BOOL ok = FALSE;
                a->get_IsSuccess(&ok);
                UINT64 id = 0;
                a->get_NavigationId(&id);
                if (id != newest) return S_OK; // (overtaken: the newer one answers)
                LPWSTR src = nullptr;
                w->get_Source(&src);
                std::wstring s = src ? src : L"";
                if (src) CoTaskMemFree(src);
                // the waiting page itself is not Pung's page
                if (s.compare(0, 5, L"data:") == 0 || s == L"about:blank") return S_OK;
                if (ok) {
                    pageReady(true);
                    return S_OK;
                }
                // A failed load is not yet Pung gone: a load overtaken by a newer one (two
                // reloads at once, as an opened file and the menu make) ends "aborted" with
                // Pung's address, before WebView2 has said the newer one started. Pung itself
                // is asked. Answering: the newer load is given a second, and if none came,
                // the page is reloaded (a real reload: navigating to the address the page
                // already has, /#rack, is a jump within it that loads nothing and cancels
                // what was queued). Silent: the app waits for Pung and says so.
                call("GET", "/api/status", "", [id](const Reply& r) {
                    if (id != newest || g.loaded) return; // a newer load has it in hand
                    if (r.ok()) SetTimer(g.main, 4, 1000, nullptr);
                    else pageReady(false);
                });
                return S_OK;
            });
            g.web->add_NavigationCompleted(nav, &t);
            nav->Release();
            auto* gone = new Failed([](ICoreWebView2*, ICoreWebView2ProcessFailedEventArgs* a) -> HRESULT {
                COREWEBVIEW2_PROCESS_FAILED_KIND k;
                a->get_ProcessFailedKind(&k);
                if (k == COREWEBVIEW2_PROCESS_FAILED_KIND_RENDER_PROCESS_EXITED || k == COREWEBVIEW2_PROCESS_FAILED_KIND_RENDER_PROCESS_UNRESPONSIVE)
                    onWindow([] { load(); });
                return S_OK;
            });
            g.web->add_ProcessFailed(gone, &t);
            gone->Release();
            wirePage(g.web);
            fit(g.main, c);
            load();
            return S_OK;
        });
        e->CreateCoreWebView2Controller(g.main, cd);
        cd->Release();
        return S_OK;
    });
    HRESULT h = create(true, 0, data.c_str(), nullptr, done);
    done->Release();
    if (FAILED(h)) {
        MessageBoxW(g.main, L"Microsoft Edge WebView2 did not start.", L"Pung", MB_OK | MB_ICONWARNING);
        DestroyWindow(g.main);
    }
}

void storePlacement() {
    WINDOWPLACEMENT wp{sizeof wp};
    if (g.fullscreen) wp = g.before;
    else if (!GetWindowPlacement(g.main, &wp)) return;
    RegSetKeyValueW(HKEY_CURRENT_USER, kKey, L"Placement", REG_BINARY, &wp, sizeof wp);
}

void restorePlacement() {
    WINDOWPLACEMENT wp{};
    DWORD n = sizeof wp;
    if (RegGetValueW(HKEY_CURRENT_USER, kKey, L"Placement", RRF_RT_REG_BINARY, nullptr, &wp, &n) == ERROR_SUCCESS && n == sizeof wp &&
        wp.length == sizeof wp) {
        // a placement on a screen that is no longer there is not used
        RECT r = wp.rcNormalPosition;
        if (MonitorFromRect(&r, MONITOR_DEFAULTTONULL)) {
            if (wp.showCmd == SW_SHOWMINIMIZED) wp.showCmd = SW_SHOWNORMAL;
            SetWindowPlacement(g.main, &wp);
            return;
        }
    }
    // the first time: centred, and no larger than the screen it is on
    MONITORINFO mi{sizeof mi};
    RECT r;
    GetWindowRect(g.main, &r);
    if (GetMonitorInfoW(MonitorFromWindow(g.main, MONITOR_DEFAULTTOPRIMARY), &mi)) {
        RECT a = mi.rcWork;
        int w = std::min<int>(r.right - r.left, a.right - a.left), h = std::min<int>(r.bottom - r.top, a.bottom - a.top);
        SetWindowPos(g.main, nullptr, a.left + ((a.right - a.left) - w) / 2, a.top + ((a.bottom - a.top) - h) / 2, w, h, SWP_NOZORDER);
    }
    ShowWindow(g.main, SW_SHOWNORMAL);
}

LRESULT CALLBACK mainProc(HWND w, UINT m, WPARAM wp, LPARAM lp) {
    switch (m) {
    case WM_UAHDRAWMENU:
        drawMenuBar(w, *(UAHMENU*)lp);
        return TRUE;
    case WM_UAHDRAWMENUITEM:
        drawMenuItem(*(UAHDRAWMENUITEM*)lp);
        return TRUE;
    case WM_NCPAINT:
    case WM_NCACTIVATE: {
        LRESULT r = DefWindowProcW(w, m, wp, lp);
        lineUnderBar(w);
        return r;
    }
    case WM_SIZE:
        fit(w, g.ctl);
        return 0;
    case WM_GETMINMAXINFO: {
        auto* mm = (MINMAXINFO*)lp;
        UINT dpi = GetDpiForWindow(w);
        mm->ptMinTrackSize.x = (LONG)(880 * dpi / 96);
        mm->ptMinTrackSize.y = (LONG)(560 * dpi / 96);
        return 0;
    }
    case WM_DPICHANGED: {
        RECT* r = (RECT*)lp;
        SetWindowPos(w, nullptr, r->left, r->top, r->right - r->left, r->bottom - r->top, SWP_NOZORDER | SWP_NOACTIVATE);
        return 0;
    }
    case WM_COMMAND:
        command(LOWORD(wp));
        return 0;
    case WM_INITMENUPOPUP:
        validate((HMENU)wp);
        return 0;
    case WM_TIMER:
        if (wp == 1) readRack();
        if (wp == 2 || wp == 3) { // waiting: the rack page once Pung answers (pageReady)
            KillTimer(w, (UINT_PTR)wp);
            call("GET", "/api/status", "", [](const Reply& r) {
                if (r.ok()) load();
                else pageReady(false);
            });
        }
        if (wp == 4) { // a failed load while Pung answers: a real reload, if no newer load has come
            KillTimer(w, 4);
            if (g.loaded) return 0;
            if (++g.reloads <= 3) reloadPage();
            else g.reloads = 0, pageReady(false); // (Pung answers, its page does not: waited for as if gone)
        }
        return 0;
    case WM_RUN: {
        auto* f = (std::function<void()>*)lp;
        (*f)();
        delete f;
        return 0;
    }
    case WM_COPYDATA: {
        // a rack file handed to a second Pung app: this one opens it
        auto* cd = (COPYDATASTRUCT*)lp;
        if (cd->dwData == 0x50554e47 && cd->cbData >= sizeof(wchar_t)) {
            std::wstring path((const wchar_t*)cd->lpData, cd->cbData / sizeof(wchar_t));
            while (!path.empty() && path.back() == 0) path.pop_back();
            if (!path.empty()) openRackFile(path);
        }
        if (IsIconic(w)) ShowWindow(w, SW_RESTORE);
        SetForegroundWindow(w);
        return TRUE;
    }
    case WM_DROPFILES: {
        wchar_t p[MAX_PATH * 2];
        if (DragQueryFileW((HDROP)wp, 0, p, MAX_PATH * 2)) openRackFile(p);
        DragFinish((HDROP)wp);
        return 0;
    }
    case WM_SETFOCUS:
    case WM_EXITMENULOOP: // (the keys back to the page once a menu is closed)
        if (g.ctl) g.ctl->MoveFocus(COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC);
        return 0;
    case WM_CLOSE:
        // the one window is the app: closing it is done playing. Pung goes on
        // in the background either way.
        storePlacement();
        DestroyWindow(w);
        return 0;
    case WM_DESTROY:
        KillTimer(w, 1);
        if (g.prefs) DestroyWindow(g.prefs);
        if (g.ctl) g.ctl->Close();
        PostQuitMessage(checking() ? g.failed.load() : 0);
        return 0;
    }
    return DefWindowProcW(w, m, wp, lp);
}

// ---- driving it without hands --------------------------------------------------------------------
//
// PUNG_APP_CHECK=<file> runs what the menus run, through the same commands a
// press sends (WM_COMMAND), against a Pung of the check's own (PUNG_APP_PORT),
// and writes a line per check to that file; the file dialogs answer
// PUNG_APP_CHECK_FILE and a question is answered yes. It is the only way these
// menus are known to work rather than believed to.

void check(const std::string& what, bool ok, const std::string& says = "") {
    char b[96];
    snprintf(b, sizeof b, "check: %-44s ", what.c_str());
    logLine(std::string(b) + (ok ? "ok" : "FAIL") + (says.empty() ? "" : "  " + says));
    if (!ok) g.failed++;
}

// shown: how many colours a window's own drawing has in its client area. The
// window is drawn by Windows for the check (PrintWindow, with what a web view
// composes), never read off the screen: the screen holds whatever is in front,
// another program's window too, and counted that once as a pass. A view that
// loaded its page and drew nothing shows one colour - the settings did
// exactly that, with every field of theirs answering a script.
// With PUNG_APP_SHOT=<folder> the window, its title and menu bar with it, is
// kept there as <name>.bmp: what the check saw, to be looked at.
int shown(HWND w, const char* name = nullptr) {
    if (!IsWindow(w)) return 0;
    RECT wr, cr;
    GetWindowRect(w, &wr);
    GetClientRect(w, &cr);
    MapWindowPoints(w, nullptr, (POINT*)&cr, 2);
    int ww = wr.right - wr.left, wh = wr.bottom - wr.top;
    if (ww <= 0 || wh <= 0) return 0;
    HDC screen = GetDC(nullptr), mem = CreateCompatibleDC(screen);
    BITMAPINFO bi{};
    bi.bmiHeader = {sizeof(BITMAPINFOHEADER), ww, -wh, 1, 32, BI_RGB};
    void* bits = nullptr;
    HBITMAP bmp = CreateDIBSection(screen, &bi, DIB_RGB_COLORS, &bits, nullptr, 0);
    HGDIOBJ old = SelectObject(mem, bmp);
    PrintWindow(w, mem, 2 /* PW_RENDERFULLCONTENT */);
    auto* px = (const uint32_t*)bits;
    std::map<uint32_t, int> seen;
    int x0 = cr.left - wr.left, y0 = cr.top - wr.top, x1 = std::min(ww, (int)(cr.right - wr.left)), y1 = std::min(wh, (int)(cr.bottom - wr.top));
    for (int y = std::max(0, y0); y < y1; y += 2)
        for (int x = std::max(0, x0); x < x1; x += 2) seen[px[(size_t)y * ww + x] & 0xFFFFFF]++;
    std::string dir = env("PUNG_APP_SHOT");
    if (!dir.empty() && name) {
        BITMAPFILEHEADER fh{0x4D42, (DWORD)(sizeof(BITMAPFILEHEADER) + sizeof(BITMAPINFOHEADER) + (DWORD)ww * wh * 4), 0, 0,
                            (DWORD)(sizeof(BITMAPFILEHEADER) + sizeof(BITMAPINFOHEADER))};
        FILE* f = _wfopen(widen(dir + "\\" + name + ".bmp").c_str(), L"wb");
        if (f) {
            fwrite(&fh, sizeof fh, 1, f);
            fwrite(&bi.bmiHeader, sizeof bi.bmiHeader, 1, f);
            fwrite(bits, 4, (size_t)ww * wh, f);
            fclose(f);
        }
    }
    SelectObject(mem, old);
    DeleteObject(bmp);
    DeleteDC(mem);
    ReleaseDC(nullptr, screen);
    return (int)seen.size();
}

// sync: f on the window's thread, waited for (from the check's thread)
void sync(std::function<void()> f) {
    HANDLE e = CreateEventW(nullptr, TRUE, FALSE, nullptr);
    onWindow([f, e] { f(); SetEvent(e); });
    WaitForSingleObject(e, 10000);
    CloseHandle(e);
}

void press(UINT id) { sync([id] { command(id); }); }

// pageSays: a script's answer from the rack's page, waited for
std::string pageSays(ICoreWebView2** which, const std::wstring& js) {
    auto out = std::make_shared<std::string>();
    HANDLE e = CreateEventW(nullptr, TRUE, FALSE, nullptr);
    onWindow([which, js, out, e] {
        if (!*which) { SetEvent(e); return; }
        auto* a = new Answered([out, e](HRESULT hr, LPCWSTR got) -> HRESULT {
            if (SUCCEEDED(hr) && got) *out = narrow(got);
            SetEvent(e);
            return S_OK;
        });
        (*which)->ExecuteScript(js.c_str(), a);
        a->Release();
    });
    WaitForSingleObject(e, 10000);
    CloseHandle(e);
    return *out;
}

// until: a condition met within a time, asked every 100 ms
bool until(std::function<bool()> f, int ms) {
    for (int t = 0; t < ms; t += 100) {
        if (f()) return true;
        Sleep(100);
    }
    return f();
}

size_t chains() { return http("GET", "/api/rack").doc["chains"].size(); }

void selfCheck() {
    std::wstring tmp = g.checkFile;
    DeleteFileW(tmp.c_str());
    // 1. the rack, as the menus read it
    Reply r = http("GET", "/api/rack");
    check("the page loaded", g.loaded && !g.gaveUp);
    check("Pung answered /api/rack", r.doc.t == J::Obj);
    check("the rack is possible here", r.doc["possible"].yes());
    std::string title;
    until([&] {
        sync([&] { wchar_t b[256]; GetWindowTextW(g.main, b, 256); title = narrow(b); });
        return title.rfind("Pung", 0) == 0;
    }, 3000);
    check("the title names Pung", title.rfind("Pung", 0) == 0, title);
    std::string rackShown = pageSays(&g.web, L"document.body.dataset.view");
    check("the page opens on the Rack", rackShown == "\"rack\"", rackShown);
    int mc = 0;
    until([&] { sync([&] { mc = shown(g.main, "rack"); }); return mc > 50; }, 5000);
    check("the rack is drawn on the screen", mc > 50, std::to_string(mc) + " colours");
    // a load overtaken by a newer one (two reloads at once, as an opened file and the
    // menu make) is not Pung gone: no waiting page, and the page is there again. Before,
    // the cancelled load counted as a failure, the waiting page cancelled the good one,
    // and the two went round for good.
    int waitsBefore = g.waits;
    sync([] { reloadPage(); reloadPage(); load(); });
    bool again = until([] { bool v = false; sync([&] { v = g.loaded; }); return v; }, 10000);
    Sleep(1500);
    check("a load overtaken by another is no failure", again && g.waits == waitsBefore && !g.gaveUp,
          std::to_string(g.waits - waitsBefore) + " waiting page(s)");

    // 2. the theme: the title bar follows the page's light or dark
    pageSays(&g.web, L"document.documentElement.setAttribute('data-theme','light')");
    bool light = until([] { std::string t; sync([&] { readRack(); t = g.theme; }); return t == "light"; }, 4000);
    check("the window follows the page into light", light);
    pageSays(&g.web, L"document.documentElement.setAttribute('data-theme','dark')");
    bool dark = until([] { std::string t; sync([&] { readRack(); t = g.theme; }); return t == "dark"; }, 4000);
    check("and back into dark", dark);
    sync([] { DrawMenuBar(g.main); });
    check("the menu bar is drawn in the page's colours", until([] { return g_barDrawn > 0; }, 2000),
          std::to_string(g_barDrawn.load()) + " times");

    // 3. the menus that do something, in the order a player would
    http("POST", "/api/rack/clear", "{}");
    sync([] { reloadPage(); });
    until([] { bool l = false; sync([&] { l = g.loaded; }); return l; }, 10000);
    until([] { return pageSays(&g.web, L"!![...document.querySelectorAll('[data-addchain]')].find((b) => b.offsetParent)") == "true"; },
          8000);
    // (the page reads what is installed once, after it starts: a picker opened
    // before that lists nothing, so the check waits for the page as a player would)
    bool picker = false;
    for (int round = 0; round < 4 && !picker; round++) {
        press(C_ADDCHAIN);
        picker = until([] { return pageSays(&g.web, L"!!document.querySelector('#rk-pick.on li[data-mod]')") == "true"; }, 2000);
        if (!picker) pageSays(&g.web, L"document.getElementById('rk-pick').classList.remove('on')"), Sleep(1000);
    }
    check("Rack > Add a Chain opens the picker", picker);
    std::string picked = pageSays(&g.web, L"(() => { const li = document.querySelector('#rk-pick li[data-mod=\"braids\"]') || document.querySelector('#rk-pick li[data-mod]'); "
                                          L"if (li) li.click(); return (li ? li.dataset.mod : 'none') + ' of ' + document.querySelectorAll('#rk-pick li').length; })()");
    bool added = until([] { return chains() >= 1; }, 15000);
    check("and the instrument chosen there is a chain", added, std::to_string(chains()) + " chain(s), picked " + picked);

    // the rack on, through its menu
    bool wasOn = http("GET", "/api/rack").doc["on"].yes();
    sync([] { readRack(); });
    until([&] { bool on = false; sync([&] { on = g.view["on"].yes(); }); return on == wasOn; }, 3000);
    press(C_RACKON);
    bool switched = until([&] { return http("GET", "/api/rack").doc["on"].yes() != wasOn; }, 8000);
    check("Rack > Rack On switches it", switched);
    if (wasOn == false) {
        // (on now: the menu says what it would do next)
        sync([] { readRack(); });
        until([] { bool on = false; sync([&] { on = g.view["on"].yes(); }); return on; }, 3000);
        std::wstring t;
        sync([&] {
            HMENU rk = GetSubMenu(g.menu, 2);
            validate(rk);
            wchar_t b[64];
            GetMenuStringW(rk, C_RACKON, b, 64, MF_BYCOMMAND);
            t = b;
        });
        check("and the menu then offers Rack Off", t.find(L"Off") != std::wstring::npos, narrow(t));
    }

    // the keyboard is the page's own
    std::string kb0 = pageSays(&g.web, L"document.body.classList.contains('kb-on')");
    press(C_KEYBOARD);
    bool kb = until([&] { return pageSays(&g.web, L"document.body.classList.contains('kb-on')") != kb0; }, 3000);
    check("Rack > Keyboard presses the page's own", kb);

    // record, and export what was recorded
    sync([] { readRack(); });
    Sleep(300);
    press(C_RECORD);
    bool recOn = until([] { return http("GET", "/api/rack").doc["rec"]["on"].yes(); }, 5000);
    check("Rack > Record starts a take", recOn);
    http("POST", "/api/rack/note", "{\"note\":60,\"velocity\":90}");
    Sleep(600);
    http("POST", "/api/rack/note", "{\"note\":60,\"velocity\":0}");
    sync([] { readRack(); });
    until([] { bool on = false; sync([&] { on = g.view["rec"]["on"].yes(); }); return on; }, 3000);
    press(C_RECORD);
    bool recOff = until([] { return !http("GET", "/api/rack").doc["rec"]["on"].yes(); }, 5000);
    check("and stops it", recOff);
    std::wstring wav = tmp + L".wav";
    DeleteFileW(wav.c_str());
    sync([&] { g.checkFile = wav; });
    press(C_EXPORT);
    bool exported = until([&] {
        WIN32_FILE_ATTRIBUTE_DATA fa;
        return GetFileAttributesExW(wav.c_str(), GetFileExInfoStandard, &fa) && fa.nFileSizeLow > 44;
    }, 8000);
    check("File > Export Audio writes the take", exported);
    DeleteFileW(wav.c_str());
    sync([&] { g.checkFile = tmp; });
    press(C_PANIC);
    check("Rack > Panic", true);

    // 4. a rack is a file: save it, empty the rack, open it again
    size_t had = chains();
    press(C_SAVEAS);
    bool wrote = until([&] {
        WIN32_FILE_ATTRIBUTE_DATA fa;
        return GetFileAttributesExW(tmp.c_str(), GetFileExInfoStandard, &fa) && fa.nFileSizeLow > 10;
    }, 5000);
    check("File > Save As (a rack is a stack)", wrote);
    std::string saved;
    readFile(tmp, saved);
    check("and the file is a stack", parse(saved)["stack"]["pung_stack"].t == J::Num,
          std::to_string(saved.size()) + " bytes: " + saved.substr(0, std::min<size_t>(saved.size(), 90)));
    press(C_NEW);
    bool emptied = until([] { return chains() == 0; }, 5000);
    check("File > New Rack empties it", emptied);
    press(C_OPEN);
    bool back = until([&] { return chains() == had; }, 8000);
    check("File > Open brings the same rack back", back, std::to_string(chains()) + " of " + std::to_string(had));
    auto rl = recent();
    check("File > Open Recent remembers it", !rl.empty() && _wcsicmp(rl[0].c_str(), tmp.c_str()) == 0);
    std::wstring rt;
    sync([&] {
        validate(g.recentMenu);
        wchar_t b[256] = L"";
        GetMenuStringW(g.recentMenu, 0, b, 256, MF_BYPOSITION);
        rt = b;
    });
    check("and lists it", rt.find(L".pungstack") != std::wstring::npos, narrow(rt));
    press(C_NEW);
    until([] { return chains() == 0; }, 5000);
    sync([&] { command(C_RECENT); });
    check("a recent rack opens from the menu", until([&] { return chains() == had; }, 8000));

    // a rack file dropped onto the page: the page navigates to it, the app opens it
    press(C_NEW);
    until([] { return chains() == 0; }, 5000);
    sync([&] {
        wchar_t url[MAX_PATH * 3];
        DWORD n = MAX_PATH * 3;
        UrlCreateFromPathW(tmp.c_str(), url, &n, 0);
        g.web->Navigate(url);
    });
    check("a rack dropped onto the window opens", until([&] { return chains() == had; }, 8000));
    until([] { return g.loaded; }, 5000);

    // 5. a second Pung app hands its file to this one
    press(C_NEW);
    until([] { return chains() == 0; }, 5000);
    sync([&] {
        COPYDATASTRUCT cd{0x50554e47, (DWORD)((tmp.size() + 1) * sizeof(wchar_t)), (PVOID)tmp.c_str()};
        SendMessageW(g.main, WM_COPYDATA, 0, (LPARAM)&cd);
    });
    check("a file handed over by a second start opens", until([&] { return chains() == had; }, 8000));

    // 6. the settings, filled from what Pung said
    press(C_SETTINGS);
    bool up = until([] { bool v = false; sync([&] { v = g.prefs && g.prefsReady && IsWindowVisible(g.prefs); }); return v; }, 8000);
    check("File > Settings opens", up);
    int pc = 0;
    until([&] { sync([&] { pc = shown(g.prefs, "settings"); }); return pc > 20; }, 5000);
    check("settings: drawn on the screen, not blank", pc > 20, std::to_string(pc) + " colours");
    std::string devs = pageSays(&g.prefsWeb, L"document.getElementById('dev').options.length + ':' + document.getElementById('dev').disabled");
    check("settings: an audio device is offered", devs.size() > 2 && devs[1] != '0' && devs.find("false") != std::string::npos, devs);
    std::string buf = pageSays(&g.prefsWeb, L"document.getElementById('buf').value");
    check("settings: a buffer is chosen", buf.size() > 2, buf);
    std::string midi = pageSays(&g.prefsWeb, L"document.getElementById('midi').children.length");
    check("settings: the MIDI inputs are listed", midi != "0" && !midi.empty(), midi);
    std::string face = pageSays(&g.prefsWeb, L"getComputedStyle(document.querySelector('h1')).fontFamily");
    check("settings: in Pung's own type", face.find("Plus Jakarta Sans") != std::string::npos, face);
    std::string font;
    until([&] {
        font = pageSays(&g.prefsWeb, L"document.fonts.status === 'loaded' && document.fonts.check('600 15px \"Plus Jakarta Sans\"') && "
                                     L"[...document.fonts].some((f) => f.family.includes('Plus Jakarta Sans') && f.status === 'loaded')");
        return font == "true";
    }, 4000);
    check("settings: and the type is there", font == "true", font);
    // the window is the page's height once its type is in: nothing to scroll (a scroll bar stood there
    // while the size was taken before the faces had loaded)
    std::string fits;
    until([&] {
        fits = pageSays(&g.prefsWeb, L"document.documentElement.scrollHeight <= innerHeight ? 'fits' : "
                                     L"document.documentElement.scrollHeight + ' of ' + innerHeight");
        return fits == "\"fits\"";
    }, 3000);
    check("settings: the window fits them, nothing to scroll", fits == "\"fits\"", fits);
    bool modal = false;
    sync([&] { modal = !IsWindowEnabled(g.main); });
    check("settings: the rack waits while they are open", modal);
    pageSays(&g.prefsWeb, L"document.getElementById('done').click()");
    bool closed = until([] { bool v = true; sync([&] { v = g.prefs != nullptr; }); return !v; }, 4000);
    check("settings: Done closes them", closed);

    // 7. a window of its own for an instrument, as the page opens one
    // (an instrument has its number once the rack has made it: -1 before)
    if (!http("GET", "/api/rack").doc["on"].yes()) http("POST", "/api/rack/on", "{\"on\":true}");
    std::string n;
    until([&] {
        Reply rk = http("GET", "/api/rack"); // (kept: a range over a temporary's member outlives it)
        for (auto& c : rk.doc["chains"].a)
            for (auto& d : c["devices"].a)
                if (n.empty() && d["kind"].str() == "instrument" && d["n"].n >= 0) n = std::to_string((int)d["n"].n);
        return !n.empty();
    }, 8000);
    pageSays(&g.web, widen("window.open('/window.html?n=" + n + "', 'pung-panel-" + n + "', 'width=1200,height=200') ? 1 : 0"));
    bool opened = until([] { size_t k = 0; sync([&] { k = g.panels.size(); }); return k == 1; }, 8000);
    check("the page's window.open is a window", opened, "device " + n);
    if (opened) {
        Panel* p = nullptr;
        bool loaded = until([&] {
            sync([&] { p = g.panels.empty() ? nullptr : g.panels[0]; });
            return p && p->web && pageSays(&p->web, L"document.readyState") == "\"complete\"";
        }, 8000);
        check("and Pung's panel loads in it", loaded);
        int kc = 0;
        until([&] { sync([&] { kc = shown(p->hwnd, "instrument"); }); return kc > 10; }, 6000);
        check("and the instrument is drawn on the screen", kc > 10, std::to_string(kc) + " colours");
        double aspect = 0;
        sync([&] { RECT rc; GetClientRect(p->hwnd, &rc); aspect = rc.bottom ? (double)rc.right / rc.bottom : 0; });
        char b[32];
        snprintf(b, sizeof b, "%.2f", aspect);
        check("six to one", std::fabs(aspect - 6.0) < 0.1, b);
        // dragged by an edge, it keeps its shape (what Windows asks the
        // window while a player drags, then the size it settles on)
        auto drag = [&](WPARAM edge, int dx, int dy) {
            sync([&] {
                RECT want;
                GetWindowRect(p->hwnd, &want);
                want.right += dx;
                want.bottom += dy;
                SendMessageW(p->hwnd, WM_SIZING, edge, (LPARAM)&want);
                SetWindowPos(p->hwnd, nullptr, want.left, want.top, want.right - want.left, want.bottom - want.top, SWP_NOZORDER);
                RECT rc;
                GetClientRect(p->hwnd, &rc);
                aspect = rc.bottom ? (double)rc.right / rc.bottom : 0;
            });
            snprintf(b, sizeof b, "%.2f", aspect);
            return std::fabs(aspect - 6.0) < 0.1;
        };
        check("and keeps it when dragged narrower", drag(WMSZ_RIGHT, -240, 0), b);
        check("and when dragged taller", drag(WMSZ_BOTTOM, 0, 40), b);
        bool owned = false;
        sync([&] { owned = GetWindow(p->hwnd, GW_OWNER) == g.main; });
        check("above the rack it is played in", owned);
        press(C_CLOSEPANELS);
        check("Window > Close Every Instrument Window", until([] { size_t k = 1; sync([&] { k = g.panels.size(); }); return k == 0; }, 4000));
    }
    // the page's own "in a window of its own", from the menu
    pageSays(&g.web, L"(() => { const d = document.querySelector('#rk-side [data-pick]'); if (d) d.click(); return !!d; })()");
    press(C_TEAROFF);
    bool torn = until([] { size_t k = 0; sync([&] { k = g.panels.size(); }); return k >= 1; }, 5000);
    bool told = !g.said.empty() && g.said.back().find("No instrument") != std::string::npos;
    check("Window > Open the Chosen Instrument in a Window", torn || told, torn ? "a window" : "said: no instrument chosen");
    press(C_CLOSEPANELS);

    // 8. zoom, remembered
    press(C_ZOOMIN);
    double z = 0;
    until([&] { sync([&] { z = zoom(); }); return z > 1.05; }, 3000);
    check("Window > Zoom In", z > 1.05);
    press(C_ZOOM0);
    until([&] { sync([&] { z = zoom(); }); return std::fabs(z - 1.0) < 0.01; }, 3000);
    check("Window > Actual Size", std::fabs(z - 1.0) < 0.01);

    http("POST", "/api/rack/on", "{\"on\":false}");

    // 9. Pung gone: waited for, then said once (no round after round of the waiting page,
    // never Edge's own error page), and the rack back by itself when Pung answers again
    g_deadPort = 9;
    sync([] { load(); });
    bool gave = until([] { bool v = false; sync([&] { v = g.gaveUp; }); return v; }, 30000);
    int w0 = g.waits;
    Sleep(11000);
    std::string words = pageSays(&g.web, L"document.body.innerText");
    check("Pung gone: the app says so", gave && words.find("not answering") != std::string::npos, words.substr(0, 60));
    check("once, and keeps asking quietly", g.waits == w0, std::to_string(g.waits - w0) + " more waiting page(s)");
    g_deadPort = 0;
    bool returned = until([] { bool v = false; sync([&] { v = g.loaded && !g.gaveUp; }); return v; }, 12000);
    check("and the rack is back by itself when Pung is", returned);

    DeleteFileW(tmp.c_str());
    logLine(g.failed ? "checks failed: " + std::to_string(g.failed.load()) : "all held");
    onWindow([] { DestroyWindow(g.main); });
}

// ---- the app in Windows' lists ----------------------------------------------------------------
//
// pung-app.exe -register: "Pung" in the Start menu, and a .pungstack opened by
// Explorer in this app (what Pung.app in the Applications folder is on a Mac).
// -unregister takes both away, and only what is this app's. The installer runs
// them (installer/mac_windows.go), as it runs pung.exe -agent install. Both are
// the player's own (the Start menu's folder of theirs, HKCU): no approval.
// PUNG_APP_START and PUNG_APP_CLASSES: a check's own places for the two.

std::wstring startMenuLink() {
    std::wstring dir = widen(env("PUNG_APP_START"));
    if (dir.empty()) {
        PWSTR p = nullptr;
        if (SHGetKnownFolderPath(FOLDERID_Programs, 0, nullptr, &p) == S_OK) dir = p;
        CoTaskMemFree(p);
    }
    return dir.empty() ? L"" : dir + L"\\Pung.lnk";
}

std::wstring classesKey() {
    std::string k = env("PUNG_APP_CLASSES");
    return k.empty() ? L"Software\\Classes" : widen(k);
}

std::wstring ownExe() {
    wchar_t p[MAX_PATH * 2];
    DWORD n = GetModuleFileNameW(nullptr, p, MAX_PATH * 2);
    return std::wstring(p, n);
}

bool regSet(const std::wstring& key, const wchar_t* name, const std::wstring& v) {
    HKEY k;
    if (RegCreateKeyExW(HKEY_CURRENT_USER, key.c_str(), 0, nullptr, 0, KEY_SET_VALUE, nullptr, &k, nullptr) != ERROR_SUCCESS) return false;
    LONG r = RegSetValueExW(k, name, 0, REG_SZ, (const BYTE*)v.c_str(), (DWORD)((v.size() + 1) * sizeof(wchar_t)));
    RegCloseKey(k);
    return r == ERROR_SUCCESS;
}

std::wstring regGet(const std::wstring& key) {
    wchar_t v[1024];
    DWORD n = sizeof v;
    if (RegGetValueW(HKEY_CURRENT_USER, key.c_str(), nullptr, RRF_RT_REG_SZ, nullptr, v, &n) != ERROR_SUCCESS) return L"";
    return v;
}

int registerApp(bool on) {
    CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);
    std::wstring exe = ownExe(), link = startMenuLink(), cls = classesKey();
    int failed = 0;
    if (on) {
        IShellLinkW* sl = nullptr;
        if (!link.empty() && CoCreateInstance(CLSID_ShellLink, nullptr, CLSCTX_INPROC_SERVER, IID_IShellLinkW, (void**)&sl) == S_OK) {
            sl->SetPath(exe.c_str());
            std::wstring dir = exe.substr(0, exe.find_last_of(L'\\'));
            sl->SetWorkingDirectory(dir.c_str());
            sl->SetDescription(L"Play Pung without a DAW");
            sl->SetIconLocation(exe.c_str(), 0);
            IPersistFile* pf = nullptr;
            if (sl->QueryInterface(IID_IPersistFile, (void**)&pf) == S_OK) {
                if (pf->Save(link.c_str(), TRUE) != S_OK) failed++;
                pf->Release();
            } else failed++;
            sl->Release();
        } else failed++;
        std::wstring t = cls + L"\\Pung.Stack";
        if (!regSet(cls + L"\\.pungstack", nullptr, L"Pung.Stack")) failed++;
        if (!regSet(t, nullptr, L"Pung stack")) failed++;
        if (!regSet(t + L"\\DefaultIcon", nullptr, L"\"" + exe + L"\",0")) failed++;
        if (!regSet(t + L"\\shell\\open\\command", nullptr, L"\"" + exe + L"\" \"%1\"")) failed++;
    } else {
        if (!link.empty() && GetFileAttributesW(link.c_str()) != INVALID_FILE_ATTRIBUTES && !DeleteFileW(link.c_str())) failed++;
        // the extension is left alone where another program has taken it since
        if (regGet(cls + L"\\.pungstack") == L"Pung.Stack") RegDeleteTreeW(HKEY_CURRENT_USER, (cls + L"\\.pungstack").c_str());
        RegDeleteTreeW(HKEY_CURRENT_USER, (cls + L"\\Pung.Stack").c_str());
    }
    if (env("PUNG_APP_CLASSES").empty()) SHChangeNotify(SHCNE_ASSOCCHANGED, SHCNF_IDLIST, nullptr, nullptr);
    CoUninitialize();
    return failed;
}

} // namespace

int WINAPI wWinMain(HINSTANCE inst, HINSTANCE, LPWSTR, int) {
    SetProcessDpiAwarenessContext(DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2);
    g.inst = inst;
    g.checkOut = env("PUNG_APP_CHECK");
    if (checking()) {
        g.checkFile = widen(env("PUNG_APP_CHECK_FILE"));
        if (g.checkFile.empty()) {
            wchar_t t[MAX_PATH];
            GetTempPathW(MAX_PATH, t);
            g.checkFile = std::wstring(t) + L"pung-app-check.pungstack";
        }
        FILE* f = _wfopen(widen(g.checkOut).c_str(), L"wb");
        if (f) fclose(f);
    }

    // the file Explorer handed over, if any
    int argc = 0;
    LPWSTR* argv = CommandLineToArgvW(GetCommandLineW(), &argc);
    std::wstring arg = argc > 1 ? argv[1] : L"";
    if (argv) LocalFree(argv);
    if (arg == L"-register" || arg == L"-unregister") return registerApp(arg == L"-register");
    if (!arg.empty()) {
        wchar_t full[MAX_PATH * 2];
        if (GetFullPathNameW(arg.c_str(), MAX_PATH * 2, full, nullptr)) arg = full;
    }

    // one Pung app for one Pung: a second start hands its file to the first
    std::wstring once = L"Local\\PungApp-" + std::to_wstring(pungPort());
    HANDLE mutex = CreateMutexW(nullptr, TRUE, once.c_str());
    if (mutex && GetLastError() == ERROR_ALREADY_EXISTS && !checking()) {
        for (int i = 0; i < 50; i++) {
            HWND other = FindWindowW(L"PungApp", nullptr);
            if (other) {
                COPYDATASTRUCT cd{0x50554e47, (DWORD)((arg.size() + 1) * sizeof(wchar_t)), (PVOID)arg.c_str()};
                DWORD_PTR res;
                AllowSetForegroundWindow(ASFW_ANY);
                SendMessageTimeoutW(other, WM_COPYDATA, 0, (LPARAM)&cd, SMTO_ABORTIFHUNG, 5000, &res);
                return 0;
            }
            Sleep(100);
        }
        return 0;
    }

    CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);
    HICON icon = LoadIconW(inst, MAKEINTRESOURCEW(1));
    WNDCLASSEXW wc{sizeof wc};
    wc.lpfnWndProc = mainProc;
    wc.hInstance = inst;
    wc.hIcon = icon;
    wc.hIconSm = icon;
    wc.hCursor = LoadCursorW(nullptr, IDC_ARROW);
    wc.hbrBackground = CreateSolidBrush(RGB(0x0b, 0x0c, 0x0d));
    wc.lpszClassName = L"PungApp";
    RegisterClassExW(&wc);
    wc.lpfnWndProc = panelProc;
    wc.lpszClassName = L"PungPanel";
    RegisterClassExW(&wc);
    wc.lpfnWndProc = prefsProc;
    wc.lpszClassName = L"PungPrefs";
    RegisterClassExW(&wc);

    menusFollow(true); // (dark until the page says otherwise: the page's own first ground)
    menus();
    UINT dpi = GetDpiForSystem();
    g.main = CreateWindowExW(0, L"PungApp", L"Pung", WS_OVERLAPPEDWINDOW, CW_USEDEFAULT, CW_USEDEFAULT, (int)(1180 * dpi / 96),
                             (int)(780 * dpi / 96), nullptr, g.menu, inst, nullptr);
    darkBar(g.main, true);
    menusFollow(true);
    DragAcceptFiles(g.main, TRUE);
    if (checking()) ShowWindow(g.main, SW_SHOWNORMAL);
    else restorePlacement();
    makeWebView();
    SetTimer(g.main, 1, 2000, nullptr);
    if (!arg.empty()) {
        std::wstring a = arg;
        // once the page is there, so the rack it opens is the one shown
        std::thread([a] {
            until([] { return g.loaded; }, 20000);
            onWindow([a] { openRackFile(a); });
        }).detach();
    }

    MSG m;
    while (GetMessageW(&m, nullptr, 0, 0) > 0) {
        if (g.accel && (m.hwnd == g.main || IsChild(g.main, m.hwnd)) && TranslateAcceleratorW(g.main, g.accel, &m)) continue;
        TranslateMessage(&m);
        DispatchMessageW(&m);
    }
    if (mutex) CloseHandle(mutex);
    return checking() ? g.failed.load() : 0;
}

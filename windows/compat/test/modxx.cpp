// The C++ library's own file calls (std::ifstream, std::ofstream): reached by the link's wrapping, which a
// macro in a header never could.
#include <cstdio>
#include <fstream>
#include <string>

// a thread named as gearmulator names its threads (JE-8086): the debuggers' exception, under MSVC's __try. The
// host stands in for Go, whose handler ends the process on it unless the module's own handler lets it pass.
#include <windows.h>
static void name_this_thread_the_msvc_way(const char *name) {
#pragma pack(push, 8)
    struct { DWORD type; LPCSTR name; DWORD id; DWORD flags; } info = {0x1000, name, (DWORD)-1, 0};
#pragma pack(pop)
    __try {
        RaiseException(0x406D1388, 0, sizeof(info) / sizeof(ULONG_PTR), reinterpret_cast<ULONG_PTR *>(&info));
    }
    __except (EXCEPTION_EXECUTE_HANDLER) {
    }
}

extern "C" __declspec(dllexport) int cxx_calls(char *why, int n) {
    name_this_thread_the_msvc_way("pung-test");
    {
        std::ofstream o("/data/UserData/schwung/Ström.txt");
        if (!o) { std::snprintf(why, n, "ofstream did not open"); return -1; }
        o << "hello\n";
    }
    std::ifstream i("/data/UserData/schwung/Ström.txt");
    std::string line;
    if (!std::getline(i, line) || line != "hello") { std::snprintf(why, n, "ifstream read '%s'", line.c_str()); return -1; }
    i.close();
    std::remove("/data/UserData/schwung/Ström.txt");
    return 0;
}

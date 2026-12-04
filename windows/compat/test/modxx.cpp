// The C++ library's own file calls (std::ifstream, std::ofstream): reached by the link's wrapping, which a
// macro in a header never could.
#include <cstdio>
#include <fstream>
#include <string>

extern "C" __declspec(dllexport) int cxx_calls(char *why, int n) {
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

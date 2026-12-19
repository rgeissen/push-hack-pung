#define _GNU_SOURCE
#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
int main(int c, char **v) {
  void *h = dlopen(v[1], RTLD_NOW); if (!h) { printf("%s\n", dlerror()); return 2; }
  void (*set)(const char *) = dlsym(RTLD_DEFAULT, "pung_paths_set_root"); if (!set) { puts("library not preloaded"); return 3; }
  set(v[2]);
  int (*run)(void) = dlsym(h, "run"); int bad = run(); printf("bad=%d\n", bad); return bad;
}

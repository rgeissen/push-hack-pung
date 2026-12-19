#include <stdio.h>
#include <sys/stat.h>
#include <dirent.h>
#include <fcntl.h>
#include <unistd.h>
#include <string.h>
#include <stdlib.h>
int run(void) {
  int bad = 0;
  mkdir("/data/UserData/schwung/presets", 0755);
  FILE *f = fopen("/data/UserData/schwung/presets/a.txt", "w"); if (!f) { puts("fopen failed"); return 1; }
  fputs("hello", f); fclose(f);
  struct stat st; if (stat("/data/UserData/schwung/presets/a.txt", &st) || st.st_size != 5) { puts("stat"); bad++; }
  int fd = open("/data/UserData/UserLibrary/s.wav", O_CREAT|O_WRONLY, 0644); if (fd < 0) { puts("open"); bad++; } else close(fd);
  DIR *d = opendir("/data/UserData"); int n = 0; struct dirent *e; while (d && (e = readdir(d))) n++; if (d) closedir(d); if (n < 4) { puts("opendir"); bad++; }
  char rp[4096]; if (!realpath("/data/UserData/schwung", rp)) { puts("realpath"); bad++; } else printf("realpath -> %s\n", rp);
  if (access("/data/UserData/nothing", F_OK) == 0) { puts("access"); bad++; }
  if (rename("/data/UserData/schwung/presets/a.txt", "/data/UserData/schwung/presets/b.txt")) { puts("rename"); bad++; }
  return bad;
}

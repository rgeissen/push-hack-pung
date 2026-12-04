/* A module's file calls as Linux code makes them (windows/compat/test/run.sh): every one names a Move path
 * and a name outside ASCII. Built as a module is (-include the compat header, wrapped at the link). */
#include <dirent.h>
#include <errno.h>
#include <fcntl.h>
#include <stdio.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>
#include <dlfcn.h>
#include <stdlib.h>

#define CHECK(c) do { if (getenv("PUNG_COMPAT_TRACE")) { fprintf(stderr, "line %d\n", __LINE__); fflush(stderr); } if (!(c)) { snprintf(why, n, "%s:%d: %s (errno %d)", __FILE__, __LINE__, #c, errno); return -1; } } while (0)

__declspec(dllexport) int c_calls(char *why, int n) {
    CHECK(mkdir("/data/UserData/schwung/Grüße", 0755) == 0 || errno == EEXIST);
    FILE *f = fopen("/data/UserData/schwung/Grüße/Ünï.txt", "w");
    CHECK(f);
    CHECK(fputs("12345\n", f) >= 0);
    fclose(f);
    struct stat st;
    CHECK(stat("/data/UserData/schwung/Grüße/Ünï.txt", &st) == 0 && st.st_size == 6); /* "w" writes the bytes given, as on Linux (text mode would add a \r) */
    CHECK(access("/data/UserData/schwung/Grüße/Ünï.txt", F_OK) == 0);
    CHECK(access("/data/UserData/schwung/Grüße/none", F_OK) != 0);
    int fd = open("/data/UserData/schwung/Grüße/bin.dat", O_CREAT | O_WRONLY | O_TRUNC, 0644);
    CHECK(fd >= 0);
    CHECK(write(fd, "a\nb\n", 4) == 4);
    close(fd);
    CHECK(stat("/data/UserData/schwung/Grüße/bin.dat", &st) == 0 && st.st_size == 4); /* open(): binary, as on Linux */
    /* rename over a file that is there (POSIX replaces) */
    f = fopen("/data/UserData/schwung/Grüße/new.tmp", "wb");
    CHECK(f);
    fputs("new", f);
    fclose(f);
    CHECK(rename("/data/UserData/schwung/Grüße/new.tmp", "/data/UserData/schwung/Grüße/bin.dat") == 0);
    CHECK(stat("/data/UserData/schwung/Grüße/bin.dat", &st) == 0 && st.st_size == 3);
    /* the listing, in UTF-8, with its types */
    DIR *d = opendir("/data/UserData/schwung/Grüße");
    CHECK(d);
    int seen = 0;
    struct dirent *e;
    while ((e = readdir(d))) {
        if (strcmp(e->d_name, "Ünï.txt") == 0 && e->d_type == DT_REG) seen |= 1;
        if (strcmp(e->d_name, "bin.dat") == 0 && e->d_type == DT_REG) seen |= 2;
        if (strcmp(e->d_name, ".") == 0 && e->d_type == DT_DIR) seen |= 4;
    }
    closedir(d);
    CHECK(seen == 7);
    /* each of Move's folders */
    f = fopen("/data/UserData/UserLibrary/lib.txt", "wb"); CHECK(f); fclose(f);
    f = fopen("/data/UserData/other.txt", "wb"); CHECK(f); fclose(f);
    f = fopen("/dev/shm/shm.txt", "wb"); CHECK(f); fclose(f);
    char tmpname[64];
    snprintf(tmpname, sizeof tmpname, "/tmp/pung-compat-%d.txt", (int)getpid());
    f = fopen(tmpname, "wb"); CHECK(f); fclose(f);
    CHECK(unlink(tmpname) == 0);
    /* realpath through the mapping */
    char *r = realpath("/data/UserData/schwung/Grüße/bin.dat", NULL);
    CHECK(r && strstr(r, "Grüße") && strstr(r, "bin.dat"));
    free(r);
    /* removal */
    CHECK(unlink("/data/UserData/schwung/Grüße/bin.dat") == 0);
    CHECK(remove("/data/UserData/schwung/Grüße/Ünï.txt") == 0);
    CHECK(rmdir("/data/UserData/schwung/Grüße") == 0);
    /* dlopen of a Move path that does not exist says why */
    CHECK(dlopen("/data/UserData/schwung/none.so", RTLD_NOW) == NULL);
    const char *de = dlerror();
    CHECK(de && strstr(de, "none.so"));
    return 0;
}

/* dirent.h for modules on Windows (windows/compat): a directory is listed through Windows' wide calls and
 * its names given back in UTF-8 (pungcompat.c). It stands in for mingw's, which has no d_type and room for
 * 259 bytes of a name (a name of 255 characters is up to 1020 bytes in UTF-8). */
#ifndef PUNG_DIRENT_H
#define PUNG_DIRENT_H
#include <sys/types.h>
#ifdef __cplusplus
extern "C" {
#endif
#define DT_UNKNOWN 0
#define DT_FIFO 1
#define DT_CHR 2
#define DT_DIR 4
#define DT_BLK 6
#define DT_REG 8
#define DT_LNK 10
#define DT_SOCK 12
struct dirent {
    long d_ino;              /* always 0 */
    long d_off;              /* the entry's number in the listing */
    unsigned short d_reclen; /* always 0 */
    unsigned short d_namlen;
    unsigned char d_type;
    char d_name[1024];
};
typedef struct pung_dir DIR;
DIR *opendir(const char *path);
struct dirent *readdir(DIR *d);
int readdir_r(DIR *d, struct dirent *e, struct dirent **out);
void rewinddir(DIR *d);
int closedir(DIR *d);
long telldir(DIR *d);
void seekdir(DIR *d, long pos);
int dirfd(DIR *d);
int scandir(const char *path, struct dirent ***list, int (*keep)(const struct dirent *),
            int (*order)(const struct dirent **, const struct dirent **));
int alphasort(const struct dirent **a, const struct dirent **b);
#ifdef __cplusplus
}
#endif
#endif

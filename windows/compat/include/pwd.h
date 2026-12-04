/* pwd.h for modules on Windows (windows/compat): there are no Unix users; nobody is found by name. */
#ifndef PUNG_PWD_H
#define PUNG_PWD_H
#include <sys/types.h>
#ifdef __cplusplus
extern "C" {
#endif
struct passwd { char *pw_name, *pw_passwd; int pw_uid, pw_gid; char *pw_gecos, *pw_dir, *pw_shell; };
static inline struct passwd *getpwnam(const char *name) { (void)name; return 0; }
static inline struct passwd *getpwuid(int uid) { (void)uid; return 0; }
#ifdef __cplusplus
}
#endif
#endif

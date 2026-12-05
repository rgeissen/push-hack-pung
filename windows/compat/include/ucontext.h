/* ucontext.h for modules built on Windows (windows/compat): coroutines as Linux's makecontext and
 * swapcontext make them, over Windows' fibers (pungcompat.c). Frodhes runs the FM-1's main loop as a
 * coroutine resumed by the audio callback this way.
 *
 * What a fiber cannot do and these do not: getcontext captures nothing to return to later (a context is
 * entered through makecontext, or recorded by swapcontext as the side that switched away), and the stack a
 * module hands over (uc_stack.ss_sp) is not used: the fiber gets a stack of uc_stack.ss_size of its own.
 * makecontext passes one argument, a pointer, which is what modules use. A fiber is never freed (ucontext
 * has no call for it): one stack per coroutine a module makes. */
#ifndef PUNG_UCONTEXT_H
#define PUNG_UCONTEXT_H
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif

typedef struct {
    void *ss_sp;
    size_t ss_size;
    int ss_flags;
} stack_t;

typedef struct ucontext {
    struct ucontext *uc_link;
    stack_t uc_stack;
    void *pung_fiber;          /* the fiber this context runs on, once it has one */
    void (*pung_fn)(void *);
    void *pung_arg;
} ucontext_t;

int pung_getcontext(ucontext_t *c);
void pung_makecontext(ucontext_t *c, void (*fn)(void), int argc, ...);
int pung_swapcontext(ucontext_t *from, const ucontext_t *to);
int pung_setcontext(const ucontext_t *to);
#define getcontext pung_getcontext
#define makecontext pung_makecontext
#define swapcontext pung_swapcontext
#define setcontext pung_setcontext

#ifdef __cplusplus
}
#endif
#endif

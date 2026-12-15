// entry.c: the whole of an instrument's Audio Unit component (src/audiounit.go).
//
// A component of Pung's holds nothing but this: the factory a host calls to
// make the unit, which loads Pung's one wrapper (its bundle's place is in this
// component's Info.plist, "Pung Wrapper") and hands the call on. So every
// instrument's component is a few kilobytes that never change, and the
// wrapper, with its Objective-C classes, is in a host once however many
// instruments a project uses (a copy of it in every component is one class
// "implemented in both" to the runtime, and a warning of crashes with it).
#include <AudioToolbox/AudioToolbox.h>
#include <CoreFoundation/CoreFoundation.h>
#include <dlfcn.h>
#include <pthread.h>
#include <string.h>
#include <sys/syslimits.h>

typedef void* (*factory_fn)(const AudioComponentDescription*);

static factory_fn wrapper_factory;
static pthread_once_t once = PTHREAD_ONCE_INIT;

__attribute__((visibility("default"))) void* PungAudioUnitFactory(const AudioComponentDescription* desc);

// own_bundle: the component this code is in (…/X.component/Contents/MacOS/<this file>)
static CFBundleRef own_bundle(void) {
    Dl_info info;
    if (!dladdr((const void*)PungAudioUnitFactory, &info) || !info.dli_fname) return NULL;
    char path[PATH_MAX];
    strlcpy(path, info.dli_fname, sizeof path);
    for (int up = 0; up < 3; up++) { // the file, MacOS, Contents
        char* slash = strrchr(path, '/');
        if (!slash) return NULL;
        *slash = 0;
    }
    CFURLRef url = CFURLCreateFromFileSystemRepresentation(NULL, (const UInt8*)path, (CFIndex)strlen(path), true);
    if (!url) return NULL;
    CFBundleRef b = CFBundleCreate(NULL, url);
    CFRelease(url);
    return b;
}

// load: once for this component. The wrapper is never unloaded: it keeps the
// plugin and its threads for as long as the host runs.
static void load(void) {
    CFBundleRef own = own_bundle();
    if (!own) return;
    CFStringRef where = (CFStringRef)CFBundleGetValueForInfoDictionaryKey(own, CFSTR("Pung Wrapper"));
    if (where && CFGetTypeID(where) == CFStringGetTypeID()) {
        CFURLRef url = CFURLCreateWithFileSystemPath(NULL, where, kCFURLPOSIXPathStyle, true);
        if (url) {
            CFBundleRef wrapper = CFBundleCreate(NULL, url); // (the same bundle for every component: loaded once)
            CFRelease(url);
            if (wrapper && CFBundleLoadExecutable(wrapper))
                wrapper_factory = (factory_fn)CFBundleGetFunctionPointerForName(wrapper, CFSTR("AUWrapperFactory"));
        }
    }
    CFRelease(own);
}

void* PungAudioUnitFactory(const AudioComponentDescription* desc) {
    pthread_once(&once, load);
    return wrapper_factory ? wrapper_factory(desc) : NULL; // (no Pung on this Mac any more: the unit cannot be made)
}

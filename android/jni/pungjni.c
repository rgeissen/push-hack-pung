// pungjni.c: between the Android app (Kotlin, live.pung.android.Pung) and Pung in its process (libpung.so;
// docs/PUNG-ANDROID.md). Three things: Pung is started and asked (PungRun, PungServe*: src/inproc.go, as the iPad's
// PungScheme.swift asks it), the Rack is rendered into the device's output by AAudio, on its realtime thread and
// without a word of Java (pung_host_render: src/rackaudio_host.c), and MIDI goes into it.
#include <aaudio/AAudio.h>
#include <android/log.h>
#include <fcntl.h>
#include <jni.h>
#include <pthread.h>
#include <stdatomic.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

#include "libpung.h"

void pung_host_format(double rate, int max_frames);
void pung_host_render(float *L, float *R, int frames);
void pung_host_midi(const uint8_t *msg, int len);

#define SAY(...) __android_log_print(ANDROID_LOG_INFO, "pung", __VA_ARGS__)
#define FN(ret, name) JNIEXPORT ret JNICALL Java_live_pung_android_Pung_##name

static char *dup_jstring(JNIEnv *e, jstring s) { /* real UTF-8 (GetStringUTFChars gives Java's own kind) */
    jclass c = (*e)->FindClass(e, "java/lang/String");
    jmethodID m = (*e)->GetMethodID(e, c, "getBytes", "(Ljava/lang/String;)[B");
    jstring cs = (*e)->NewStringUTF(e, "UTF-8");
    jbyteArray b = (*e)->CallObjectMethod(e, s, m, cs);
    jsize n = (*e)->GetArrayLength(e, b);
    char *out = malloc((size_t)n + 1);
    (*e)->GetByteArrayRegion(e, b, 0, n, (jbyte *)out);
    out[n] = 0;
    (*e)->DeleteLocalRef(e, b);
    (*e)->DeleteLocalRef(e, cs);
    (*e)->DeleteLocalRef(e, c);
    return out;
}

/* ---- Pung ---- */

FN(void, env)(JNIEnv *e, jobject o, jstring k, jstring v) {
    char *a = dup_jstring(e, k), *b = dup_jstring(e, v);
    setenv(a, b, 1);
    free(a);
    free(b);
}

/* what the chain host and the instruments print (C's stdout and stderr) into Pung's log: Android keeps neither */
FN(void, logTo)(JNIEnv *e, jobject o, jstring path) {
    char *p = dup_jstring(e, path);
    int fd = open(p, O_WRONLY | O_APPEND | O_CREAT, 0644);
    free(p);
    if (fd < 0) return;
    fflush(stdout);
    dup2(fd, 1);
    dup2(fd, 2);
    if (fd > 2) close(fd);
    setvbuf(stdout, NULL, _IOLBF, 0);
}

FN(void, runArgs)(JNIEnv *e, jobject o, jstring args) {
    char *a = dup_jstring(e, args);
    PungRun(a);
    free(a);
}

FN(void, network)(JNIEnv *e, jobject o, jstring doc) {
    char *d = dup_jstring(e, doc);
    PungNetwork(d);
    free(d);
}

FN(jint, serveStart)(JNIEnv *e, jobject o, jstring method, jstring target, jbyteArray body) {
    char *m = dup_jstring(e, method), *t = dup_jstring(e, target);
    jsize n = body ? (*e)->GetArrayLength(e, body) : 0;
    jbyte *b = n ? (*e)->GetByteArrayElements(e, body, NULL) : NULL;
    int id = PungServeStart(m, t, b, n); /* (Pung copies the body: src/inproc.go) */
    if (b) (*e)->ReleaseByteArrayElements(e, body, b, JNI_ABORT);
    free(m);
    free(t);
    return id;
}

/* the status, and the content type into type[0] */
FN(jint, serveHead)(JNIEnv *e, jobject o, jint id, jobjectArray type) {
    char *ct = NULL;
    int code = PungServeHead(id, &ct);
    if (ct) {
        (*e)->SetObjectArrayElement(e, type, 0, (*e)->NewStringUTF(e, ct));
        free(ct);
    }
    return code;
}

FN(jint, serveRead)(JNIEnv *e, jobject o, jint id, jbyteArray into, jint off, jint len) {
    char small[16384];
    if (len > (jint)sizeof small) len = sizeof small;
    int n = PungServeRead(id, small, len); /* (it waits: no Java array is held meanwhile) */
    if (n > 0) (*e)->SetByteArrayRegion(e, into, off, n, (jbyte *)small);
    return n;
}

FN(void, serveEnd)(JNIEnv *e, jobject o, jint id) { PungServeEnd(id); }

FN(void, midiIn)(JNIEnv *e, jobject o, jbyteArray msg, jint off, jint len) {
    uint8_t b[256];
    while (len > 0) {
        jint n = len < 256 ? len : 256;
        (*e)->GetByteArrayRegion(e, msg, off, n, (jbyte *)b);
        pung_host_midi(b, n);
        off += n;
        len -= n;
    }
}

/* ---- the output ---- */

#define MAX_FRAMES 4096
static pthread_mutex_t g_mu = PTHREAD_MUTEX_INITIALIZER; /* opening and closing; never taken by the callback */
static AAudioStream *g_stream;
static int g_want;                  /* the app wants to sound */
static _Atomic int g_xruns;         /* dropouts the device counted, for the app to say */
static float g_l[MAX_FRAMES], g_r[MAX_FRAMES];

static aaudio_data_callback_result_t render(AAudioStream *s, void *u, void *data, int32_t frames) {
    float *out = data;
    for (int32_t at = 0; at < frames;) {
        int32_t n = frames - at < MAX_FRAMES ? frames - at : MAX_FRAMES;
        pung_host_render(g_l, g_r, n);
        for (int32_t i = 0; i < n; i++) {
            out[2 * (at + i)] = g_l[i];
            out[2 * (at + i) + 1] = g_r[i];
        }
        at += n;
    }
    /* a dropout: one burst more between Pung and the output, as far as there is room */
    int x = AAudioStream_getXRunCount(s);
    if (x > atomic_load_explicit(&g_xruns, memory_order_relaxed)) {
        atomic_store_explicit(&g_xruns, x, memory_order_relaxed);
        int32_t size = AAudioStream_getBufferSizeInFrames(s) + AAudioStream_getFramesPerBurst(s);
        if (size <= AAudioStream_getBufferCapacityInFrames(s)) AAudioStream_setBufferSizeInFrames(s, size);
    }
    return AAUDIO_CALLBACK_RESULT_CONTINUE;
}

static int open_locked(void);

/* the output went (headphones pulled, another one plugged in): opened again on a thread of its own, as AAudio wants */
static void *reopen(void *gone) {
    pthread_mutex_lock(&g_mu);
    if (g_stream == gone) {
        AAudioStream_close(g_stream);
        g_stream = NULL;
        for (int i = 0; g_want && i < 20 && !open_locked(); i++) {
            pthread_mutex_unlock(&g_mu);
            usleep(250000);
            pthread_mutex_lock(&g_mu);
            if (g_stream) break;
        }
    }
    pthread_mutex_unlock(&g_mu);
    return NULL;
}

static void failed(AAudioStream *s, void *u, aaudio_result_t why) {
    SAY("audio: the output ended: %s", AAudio_convertResultToText(why));
    pthread_t t;
    if (!pthread_create(&t, NULL, reopen, s)) pthread_detach(t);
}

static int open_locked(void) {
    AAudioStreamBuilder *b;
    if (AAudio_createStreamBuilder(&b) != AAUDIO_OK) return 0;
    AAudioStreamBuilder_setDirection(b, AAUDIO_DIRECTION_OUTPUT);
    AAudioStreamBuilder_setPerformanceMode(b, AAUDIO_PERFORMANCE_MODE_LOW_LATENCY);
    AAudioStreamBuilder_setSharingMode(b, AAUDIO_SHARING_MODE_EXCLUSIVE);
    AAudioStreamBuilder_setFormat(b, AAUDIO_FORMAT_PCM_FLOAT);
    AAudioStreamBuilder_setChannelCount(b, 2);
    AAudioStreamBuilder_setUsage(b, AAUDIO_USAGE_MEDIA);
    AAudioStreamBuilder_setContentType(b, AAUDIO_CONTENT_TYPE_MUSIC);
    AAudioStreamBuilder_setDataCallback(b, render, NULL);
    AAudioStreamBuilder_setErrorCallback(b, failed, NULL);
    AAudioStream *s = NULL;
    aaudio_result_t r = AAudioStreamBuilder_openStream(b, &s);
    AAudioStreamBuilder_delete(b);
    if (r != AAUDIO_OK) {
        SAY("audio: no output: %s", AAudio_convertResultToText(r));
        return 0;
    }
    int burst = AAudioStream_getFramesPerBurst(s);
    AAudioStream_setBufferSizeInFrames(s, 2 * burst);
    atomic_store(&g_xruns, 0);
    pung_host_format(AAudioStream_getSampleRate(s), MAX_FRAMES);
    r = AAudioStream_requestStart(s);
    if (r != AAUDIO_OK) {
        SAY("audio: the output did not start: %s", AAudio_convertResultToText(r));
        AAudioStream_close(s);
        return 0;
    }
    SAY("audio: %d Hz, bursts of %d, %s, %s", AAudioStream_getSampleRate(s), burst,
        AAudioStream_getSharingMode(s) == AAUDIO_SHARING_MODE_EXCLUSIVE ? "exclusive" : "shared",
        AAudioStream_getPerformanceMode(s) == AAUDIO_PERFORMANCE_MODE_LOW_LATENCY ? "low latency" : "ordinary latency");
    g_stream = s;
    return 1;
}

FN(jboolean, audioStart)(JNIEnv *e, jobject o) {
    pthread_mutex_lock(&g_mu);
    g_want = 1;
    int ok = g_stream || open_locked();
    pthread_mutex_unlock(&g_mu);
    return ok != 0;
}

FN(void, audioStop)(JNIEnv *e, jobject o) {
    pthread_mutex_lock(&g_mu);
    g_want = 0;
    if (g_stream) {
        AAudioStream_requestStop(g_stream);
        AAudioStream_close(g_stream);
        g_stream = NULL;
    }
    pthread_mutex_unlock(&g_mu);
}

/* {rate, frames in a burst, frames between Pung and the output, dropouts}: zeros where there is no output */
FN(jintArray, audioFacts)(JNIEnv *e, jobject o) {
    jint v[4] = {0};
    pthread_mutex_lock(&g_mu);
    if (g_stream) {
        v[0] = AAudioStream_getSampleRate(g_stream);
        v[1] = AAudioStream_getFramesPerBurst(g_stream);
        v[2] = AAudioStream_getBufferSizeInFrames(g_stream);
        v[3] = atomic_load(&g_xruns);
    }
    pthread_mutex_unlock(&g_mu);
    jintArray a = (*e)->NewIntArray(e, 4);
    (*e)->SetIntArrayRegion(e, a, 0, 4, v);
    return a;
}

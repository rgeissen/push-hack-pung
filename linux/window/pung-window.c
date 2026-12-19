// pung-window: a device's window on a Linux computer (docs/PUNG-LINUX.md, point 11). The plugin a VST3 host loads
// starts it inside the X11 window the host gives (core's editor_linux.cpp, from Pung's patch linux/patches) and talks
// to it over a pipe; this program shows Pung's page for the device in WebKitGTK, as a Mac shows it in a web view.
//
//   pung-window --parent <X11 window> --width <w> --height <h>
//   from the plugin, on stdin, a line each:  url <address> | wait <who> | size <w> <h> | quit
//   to the plugin, on stdout, a line each:   what the page posts (window.webkit.messageHandlers.device, the same
//                                            messages as on a Mac: Pung's web/window.js) as JSON, or {"op":"failed"}
//
// Its own process: a web engine and its toolkit inside a host with a toolkit of its own can take the host down.
// It ends when the plugin says quit or closes the pipe, and when the host's window goes.
//
// WebKitGTK is taken at run time (dlopen): a desktop without it still gets a window, which says what is missing and
// opens the device's page in the browser instead. GTK 3 and X11 are all it is linked against; every VST3 host on Linux
// that shows a plugin's window has them.
//
//   cc -O2 -o pung-window pung-window.c $(pkg-config --cflags gtk+-3.0 webkit2gtk-4.1) $(pkg-config --libs gtk+-3.0 x11) -ldl
#include <dlfcn.h>
#include <gdk/gdkx.h>
#include <gtk/gtk.h>
#include <gtk/gtkx.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <webkit2/webkit2.h>
#include <X11/Xlib.h>

static GtkWidget* win;
static WebKitWebView* web;   // (NULL without WebKitGTK: then the two below)
static GtkLabel* note;
static GtkWidget* browse;
static gchar* page_url;
static Window parent_xid;
static GString* pending;

// WebKitGTK's calls, found at run time
#define WK(f) static __typeof__(f)* p_##f
WK(webkit_javascript_result_get_js_value);
WK(jsc_value_to_json);
WK(webkit_web_view_load_html);
WK(webkit_web_view_load_uri);
WK(webkit_user_content_manager_new);
WK(webkit_user_content_manager_register_script_message_handler);
WK(webkit_web_view_new_with_user_content_manager);
WK(webkit_web_view_set_background_color);
WK(webkit_web_view_get_settings);
WK(webkit_settings_set_enable_developer_extras);
WK(webkit_settings_set_hardware_acceleration_policy);
#undef WK

static int load_webkit(void) {
    void* h = dlopen("libwebkit2gtk-4.1.so.0", RTLD_NOW | RTLD_GLOBAL);
    if (!h) return 0;
#define WK(f) if (!(p_##f = (__typeof__(f)*)dlsym(h, #f))) return 0
    WK(webkit_javascript_result_get_js_value);
    WK(jsc_value_to_json);
    WK(webkit_web_view_load_html);
    WK(webkit_web_view_load_uri);
    WK(webkit_user_content_manager_new);
    WK(webkit_user_content_manager_register_script_message_handler);
    WK(webkit_web_view_new_with_user_content_manager);
    WK(webkit_web_view_set_background_color);
    WK(webkit_web_view_get_settings);
    WK(webkit_settings_set_enable_developer_extras);
    WK(webkit_settings_set_hardware_acceleration_policy);
#undef WK
    return 1;
}

static void say(const char* json) {
    fputs(json, stdout);
    fputc('\n', stdout);
    fflush(stdout);
}

// what the page posts: its JSON, a line on stdout
static void on_message(WebKitUserContentManager* m, WebKitJavascriptResult* r, gpointer u) {
    (void)m;
    (void)u;
    JSCValue* v = p_webkit_javascript_result_get_js_value(r);
    char* json = p_jsc_value_to_json(v, 0);
    if (json) {
        if (!strchr(json, '\n')) say(json);
        g_free(json);
    }
}

static gboolean on_failed(WebKitWebView* w, WebKitLoadEvent e, gchar* uri, GError* err, gpointer u) {
    (void)w;
    (void)e;
    (void)uri;
    (void)err;
    (void)u;
    say("{\"op\":\"failed\"}");
    return FALSE;
}

// the page waits for its device: a word of its own, in the screen's colours (as editor_mac.mm)
static void wait_page(const char* who) {
    gchar* esc = g_markup_escape_text(who && *who ? who : "The device's service", -1);
    gchar* page = g_strdup_printf(
        "<!doctype html><meta charset=utf-8><style>html,body{height:100%%;margin:0;background:#0e0e0f;color:#8b8b90;"
        "font:13px sans-serif;display:flex;align-items:center;justify-content:center;text-align:center}"
        "b{color:#d8d8dc;font-weight:600;display:block;margin-bottom:6px;font-size:14px}</style>"
        "<div><b>%s is not running</b>It starts by itself. This window shows the device again as soon as it is back.</div>",
        esc);
    if (web) p_webkit_web_view_load_html(web, page, NULL);
    else {
        gchar* m = g_strdup_printf("<b>%s is not running</b>\nIt starts by itself.", esc);
        gtk_label_set_markup(note, m);
        gtk_widget_set_sensitive(browse, FALSE);
        g_free(m);
    }
    g_free(page);
    g_free(esc);
}

static void resize_to(int w, int h) {
    if (w < 50 || h < 20) return;
    gtk_window_resize(GTK_WINDOW(win), w, h);
    GdkWindow* g = gtk_widget_get_window(win);
    if (g) XResizeWindow(gdk_x11_display_get_xdisplay(gdk_display_get_default()), gdk_x11_window_get_xid(g), w, h);
}

// without WebKitGTK: what is missing, and the device's window in the player's browser instead
static const char* no_webkit =
    "<b>This window needs WebKitGTK</b>\n"
    "Install it once and open the window again:\n"
    "<tt>sudo apt install libwebkit2gtk-4.1-0</tt>  (Ubuntu, Debian, Mint)\n"
    "<tt>sudo dnf install webkit2gtk4.1</tt>  (Fedora)  \u00b7  <tt>sudo pacman -S webkit2gtk-4.1</tt>  (Arch)";

static void on_browse(GtkButton* b, gpointer u) {
    (void)b;
    (void)u;
    if (!page_url) return;
    // the device's own window page, as a browser opens one (Pung's web/window.js): window.html?device=<id> at the
    // address the plugin gave (http://127.0.0.1:<port>/?embed=1&device=<id>...)
    const char* rest = strstr(page_url, "://");
    const char* slash = rest ? strchr(rest + 3, '/') : NULL;
    const char* dev = strstr(page_url, "device=");
    gchar* id = dev ? g_strndup(dev + 7, strcspn(dev + 7, "&#")) : g_strdup("");
    gchar* origin = slash ? g_strndup(page_url, (gsize)(slash - page_url)) : g_strdup(page_url);
    gchar* url = *id ? g_strdup_printf("%s/window.html?device=%s", origin, id) : g_strdup_printf("%s/", origin);
    gchar* argv[] = {"xdg-open", url, NULL};
    g_spawn_async(NULL, argv, NULL, G_SPAWN_SEARCH_PATH | G_SPAWN_STDOUT_TO_DEV_NULL | G_SPAWN_STDERR_TO_DEV_NULL, NULL, NULL,
                  NULL, NULL);
    g_free(url);
    g_free(origin);
    g_free(id);
}

static void heard(const char* line) {
    if (strncmp(line, "url ", 4) == 0) {
        g_free(page_url);
        page_url = g_strdup(line + 4);
        if (web) p_webkit_web_view_load_uri(web, line + 4);
        else {
            gtk_label_set_markup(note, no_webkit);
            gtk_widget_set_sensitive(browse, TRUE);
        }
    } else if (strncmp(line, "wait ", 5) == 0) {
        wait_page(line + 5);
    } else if (strncmp(line, "size ", 5) == 0) {
        int w = 0, h = 0;
        if (sscanf(line + 5, "%d %d", &w, &h) == 2) resize_to(w, h);
    } else if (strcmp(line, "quit") == 0) {
        gtk_main_quit();
    }
}

static gboolean on_stdin(GIOChannel* ch, GIOCondition c, gpointer u) {
    (void)u;
    if (c & (G_IO_HUP | G_IO_ERR)) { // the plugin went
        gtk_main_quit();
        return FALSE;
    }
    char buf[4096];
    gsize n = 0;
    GIOStatus st = g_io_channel_read_chars(ch, buf, sizeof buf, &n, NULL);
    if (st == G_IO_STATUS_EOF) {
        gtk_main_quit();
        return FALSE;
    }
    g_string_append_len(pending, buf, (gssize)n);
    char* nl;
    while ((nl = memchr(pending->str, '\n', pending->len))) {
        *nl = 0;
        heard(pending->str);
        g_string_erase(pending, 0, nl - pending->str + 1);
    }
    return TRUE;
}

// the host's window: when it goes, this goes too; while it stays, this fills it (a host may keep its area taller or
// wider than the size it was told: REAPER on a screen narrower than the panel left a strip of its own ground under it)
static int x_error(Display* d, XErrorEvent* e) {
    (void)d;
    (void)e;
    return 0;
}
static gboolean watch_parent(gpointer u) {
    (void)u;
    Display* d = gdk_x11_display_get_xdisplay(gdk_display_get_default());
    XWindowAttributes a;
    if (!XGetWindowAttributes(d, parent_xid, &a)) {
        gtk_main_quit();
        return FALSE;
    }
    int w = 0, h = 0;
    gtk_window_get_size(GTK_WINDOW(win), &w, &h);
    if (a.width > 0 && a.height > 0 && (a.width != w || a.height != h)) resize_to(a.width, a.height);
    return TRUE;
}

int main(int argc, char** argv) {
    int w = 1440, h = 240;
    for (int i = 1; i + 1 < argc; i += 2) {
        if (!strcmp(argv[i], "--parent")) parent_xid = (Window)strtoul(argv[i + 1], NULL, 10);
        else if (!strcmp(argv[i], "--width")) w = atoi(argv[i + 1]);
        else if (!strcmp(argv[i], "--height")) h = atoi(argv[i + 1]);
    }
    if (!parent_xid) {
        fprintf(stderr, "pung-window: no --parent window\n");
        return 2;
    }
    // WebKit draws in software: its GPU path (the DMA-BUF renderer, accelerated compositing) needs a GPU and a driver it
    // likes, and a window inside another program's drew nothing at all on a desktop without one (UTM's virtio GPU,
    // 2026-12-19). A device's panel is a 2D drawing. (Set by the player beforehand, it is the player's.)
    setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1", 0);
    setenv("WEBKIT_DISABLE_COMPOSITING_MODE", "1", 0);
    gdk_set_allowed_backends("x11"); // (the host's window is an X11 window: XWayland on a Wayland desktop)
    if (!gtk_init_check(&argc, &argv)) {
        fprintf(stderr, "pung-window: no X11 display\n");
        return 3;
    }
    XSetErrorHandler(x_error);
    pending = g_string_new("");

    GtkWidget* body;
    if (getenv("PUNG_WINDOW_NO_WEBKIT") == NULL && load_webkit()) {
        WebKitUserContentManager* ucm = p_webkit_user_content_manager_new();
        g_signal_connect(ucm, "script-message-received::device", G_CALLBACK(on_message), NULL);
        p_webkit_user_content_manager_register_script_message_handler(ucm, "device");
        web = (WebKitWebView*)p_webkit_web_view_new_with_user_content_manager(ucm);
        GdkRGBA ground = {0.055, 0.055, 0.06, 1}; // (no white while a page loads: the window's ground is the screen's)
        p_webkit_web_view_set_background_color(web, &ground);
        g_signal_connect(web, "load-failed", G_CALLBACK(on_failed), NULL);
        WebKitSettings* s = p_webkit_web_view_get_settings(web);
        p_webkit_settings_set_enable_developer_extras(s, FALSE);
        p_webkit_settings_set_hardware_acceleration_policy(s, WEBKIT_HARDWARE_ACCELERATION_POLICY_NEVER); // (no GL surprises)
        body = GTK_WIDGET(web);
    } else { // what is missing, in the screen's colours, and the way round it
        GtkCssProvider* css = gtk_css_provider_new();
        gtk_css_provider_load_from_data(css,
            "#pung{background:#0e0e0f} #pung label{color:#b4b4b9;font-size:12px} #pung label b{color:#e2e2e6}"
            " #pung button{background:#e8622c;color:#fff;border:0;border-radius:4px;padding:6px 14px;font-weight:600}"
            " #pung button:disabled{background:#3a3a3e;color:#8b8b90}", -1, NULL);
        gtk_style_context_add_provider_for_screen(gdk_screen_get_default(), GTK_STYLE_PROVIDER(css),
                                                  GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);
        body = gtk_box_new(GTK_ORIENTATION_VERTICAL, 14);
        gtk_widget_set_name(body, "pung");
        gtk_widget_set_valign(body, GTK_ALIGN_FILL);
        GtkWidget* inner = gtk_box_new(GTK_ORIENTATION_VERTICAL, 12);
        gtk_widget_set_valign(inner, GTK_ALIGN_CENTER);
        gtk_widget_set_halign(inner, GTK_ALIGN_CENTER);
        gtk_widget_set_vexpand(inner, TRUE);
        note = GTK_LABEL(gtk_label_new(NULL));
        gtk_label_set_justify(note, GTK_JUSTIFY_CENTER);
        gtk_label_set_line_wrap(note, TRUE);
        gtk_label_set_selectable(note, TRUE); // (the command can be copied)
        gtk_label_set_markup(note, no_webkit);
        browse = gtk_button_new_with_label("Open the device in the browser");
        gtk_widget_set_halign(browse, GTK_ALIGN_CENTER);
        gtk_widget_set_sensitive(browse, FALSE);
        g_signal_connect(browse, "clicked", G_CALLBACK(on_browse), NULL);
        gtk_box_pack_start(GTK_BOX(inner), GTK_WIDGET(note), FALSE, FALSE, 0);
        gtk_box_pack_start(GTK_BOX(inner), browse, FALSE, FALSE, 0);
        gtk_box_pack_start(GTK_BOX(body), inner, TRUE, TRUE, 0);
        fprintf(stderr, "pung-window: no WebKitGTK (libwebkit2gtk-4.1.so.0): the window offers the browser\n");
    }

    // a GtkPlug: GTK's own window that lives inside another program's (it reparents itself into the host's window
    // and GTK goes on drawing it; a top-level window moved in behind GTK's back stayed blank, 2026-12-19)
    win = gtk_plug_new(parent_xid);
    gtk_widget_set_size_request(body, 50, 20);
    gtk_container_add(GTK_CONTAINER(win), body);
    gtk_widget_show_all(win);
    resize_to(w, h);
    XFlush(gdk_x11_display_get_xdisplay(gdk_display_get_default()));

    GIOChannel* in = g_io_channel_unix_new(0);
    g_io_channel_set_encoding(in, NULL, NULL);
    g_io_channel_set_flags(in, G_IO_FLAG_NONBLOCK, NULL);
    g_io_add_watch(in, G_IO_IN | G_IO_HUP | G_IO_ERR, on_stdin, NULL);
    g_timeout_add(250, watch_parent, NULL);
    gtk_main();
    return 0;
}

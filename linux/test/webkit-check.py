#!/usr/bin/env python3
"""linux/test/webkit-check.py <url> <width> <height> <script.js> <folder> [dark|light]

A page of Pung's in WebKitGTK, the engine of a device's window on Linux (linux/window/pung-window.c), as
macos/webkit-check.swift does it in macOS's: the script is the body of an async function that answers "ok" or what is
wrong; "log ..." to its handler is printed, any other word is a picture's name. With macos/rack-check.js at /#rack and
macos/webkit-check.js at /strips.html?n=<n>. On a guest's desktop (linux/vm.sh), with python3-gi and gir1.2-webkit2-4.1.
"""
import sys, gi
gi.require_version("Gtk", "3.0"); gi.require_version("WebKit2", "4.1")
from gi.repository import Gtk, Gdk, WebKit2, GLib
url, w, h, script, out = sys.argv[1], int(sys.argv[2]), int(sys.argv[3]), open(sys.argv[4]).read(), sys.argv[5]
look = sys.argv[6] if len(sys.argv) > 6 else "dark"
Gtk.Settings.get_default().set_property("gtk-application-prefer-dark-theme", look == "dark")
m = WebKit2.UserContentManager(); view = WebKit2.WebView.new_with_user_content_manager(m)
s = view.get_settings(); s.set_hardware_acceleration_policy(WebKit2.HardwareAccelerationPolicy.NEVER); s.set_enable_write_console_messages_to_stdout(False)
code = [1]
def said(_, value, reply):
    t = value.to_string()
    ctx = value.get_context()
    if t.startswith("log "):
        print(t[4:], flush=True); reply.return_value(type(value).new_number(ctx, 1)); return True
    # (the window as the desktop shows it: python3-gi without python3-gi-cairo has no way to a snapshot's surface)
    try:
        g = win.get_window(); p = Gdk.pixbuf_get_from_window(g, 0, 0, g.get_width(), g.get_height())
        if p: p.savev(f"{out}/{t}.png", "png", [], [])
    except Exception as e: print("no picture:", e, flush=True)
    reply.return_value(type(value).new_number(ctx, 1))
    return True
m.connect("script-message-with-reply-received::h", said); m.register_script_message_handler_with_reply("h", None)
def done(v, r):
    try: t = v.call_async_javascript_function_finish(r).to_string()
    except GLib.Error as e: t = "ERR " + e.message
    print("  " + t, flush=True); code[0] = 0 if t == "ok" else 1; Gtk.main_quit()
def loaded(v, ev):
    if ev == WebKit2.LoadEvent.FINISHED and not loaded.once:
        loaded.once = True
        v.call_async_javascript_function(script, -1, None, None, None, None, done)
loaded.once = False
view.connect("load-changed", loaded)
win = Gtk.OffscreenWindow() if "--hidden" in sys.argv else Gtk.Window(); win.set_default_size(w, h); view.set_size_request(w, h); win.add(view); win.show_all()
view.load_uri(url); GLib.timeout_add_seconds(400, lambda: (print("late", flush=True), Gtk.main_quit())); Gtk.main(); sys.exit(code[0])

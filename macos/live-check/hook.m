// hook.m: hands for the test copy of Live (macos/live-check/run.sh, which loads this into it and nowhere else). It reads
// commands from a file, one to a line, and answers in another; a press or a key is posted to Live's own event queue, so
// it goes the way a real one does, without the permission macOS asks for and without moving anybody's pointer.
//   wins | tree <window> | first <window> | activate <window> | open <file>
//   move | down | drag | up <window> <x> <y>          in the window's points, from its lower left corner
//   keydown | keyup <window> <what it writes> <key code> [modifier flags]
//   js <window> <script>                             in the page of a plug-in's own window; its answer in j.out
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
static NSString *D; static NSMutableString *out;
static void P(NSString *f, ...) { va_list a; va_start(a, f); [out appendString:[[NSString alloc] initWithFormat:f arguments:a]]; [out appendString:@"\n"]; va_end(a); }
static void tree(NSView *v, int d, int mx) { NSRect r = [v convertRect:v.bounds toView:nil]; P(@"%*s%@ %d,%d %dx%d%@", d * 2, "", NSStringFromClass(v.class), (int)r.origin.x, (int)r.origin.y, (int)r.size.width, (int)r.size.height, v.hidden ? @" hidden" : @""); if (d < mx) for (NSView *s in v.subviews) tree(s, d + 1, mx); }
static WKWebView *page(NSView *v) { if ([v isKindOfClass:WKWebView.class]) return (WKWebView *)v; for (NSView *s in v.subviews) { WKWebView *w = page(s); if (w) return w; } return nil; }
static NSWindow *win(int n) { for (NSWindow *w in NSApp.windows) if (w.windowNumber == n) return w; return nil; }
static void give(NSEvent *e, NSWindow *w) { [NSApp postEvent:e atStart:NO]; }
static void run(NSString *line) {
    NSArray *a = [line componentsSeparatedByString:@" "]; NSString *c = a[0]; int n = a.count > 1 ? [a[1] intValue] : 0; NSWindow *w = win(n);
    double x = a.count > 2 ? [a[2] doubleValue] : 0, y = a.count > 3 ? [a[3] doubleValue] : 0; NSTimeInterval t = NSProcessInfo.processInfo.systemUptime;
    if ([c isEqual:@"wins"]) { P(@"active %d key %d", NSApp.active, (int)NSApp.keyWindow.windowNumber); for (NSWindow *q in NSApp.windows) if (q.visible) P(@"%d %@ '%@' %@ key=%d first=%@", (int)q.windowNumber, NSStringFromClass(q.class), q.title, NSStringFromRect(q.frame), q.keyWindow, NSStringFromClass(q.firstResponder.class)); }
    else if ([c isEqual:@"tree"]) tree(w.contentView.superview ?: w.contentView, 0, a.count > 2 ? (int)x : 30);
    else if ([c isEqual:@"first"]) { NSResponder *r = w.firstResponder; NSMutableString *s = [NSMutableString string]; while (r) { [s appendFormat:@"%@ > ", NSStringFromClass(r.class)]; r = r.nextResponder; } P(@"%@", s); }
    else if ([c isEqual:@"activate"]) { [NSApp activateIgnoringOtherApps:YES]; [w makeKeyAndOrderFront:nil]; }
    else if ([c isEqual:@"hide"]) [NSApp hide:nil];
    else if ([c isEqual:@"down"] || [c isEqual:@"up"] || [c isEqual:@"drag"] || [c isEqual:@"move"]) {
        NSEventType ty = [c isEqual:@"down"] ? NSEventTypeLeftMouseDown : [c isEqual:@"up"] ? NSEventTypeLeftMouseUp : [c isEqual:@"move"] ? NSEventTypeMouseMoved : NSEventTypeLeftMouseDragged; static int no = 5000;
        give([NSEvent mouseEventWithType:ty location:NSMakePoint(x, y) modifierFlags:0 timestamp:t windowNumber:n context:nil eventNumber:++no clickCount:ty == NSEventTypeMouseMoved ? 0 : 1 pressure:ty == NSEventTypeLeftMouseDown ? 1 : 0], w); }
    else if ([c isEqual:@"keydown"] || [c isEqual:@"keyup"]) { NSString *s = a[2]; int code = (int)y; if ([s isEqual:@"space"]) s = @" "; if ([s isEqual:@"esc"]) s = @"\x1b"; if ([s isEqual:@"ret"]) s = @"\r"; unsigned long f = a.count > 4 ? strtoul([a[4] UTF8String], 0, 0) : 0;
        give([NSEvent keyEventWithType:[c isEqual:@"keydown"] ? NSEventTypeKeyDown : NSEventTypeKeyUp location:NSZeroPoint modifierFlags:f timestamp:t windowNumber:n context:nil characters:s charactersIgnoringModifiers:s isARepeat:NO keyCode:code], w); }
    else if ([c isEqual:@"js"]) { WKWebView *v = page(w.contentView.superview ?: w.contentView); NSString *to = [D stringByAppendingString:@"/j.out"]; unlink(to.UTF8String);
        if (!v) { [@"no page" writeToFile:to atomically:YES encoding:NSUTF8StringEncoding error:nil]; return; }
        [v evaluateJavaScript:[line substringFromIndex:[line rangeOfString:a[1]].location + [a[1] length] + 1] completionHandler:^(id r, NSError *e) { [[NSString stringWithFormat:@"%@", e ? e.description : r] writeToFile:to atomically:YES encoding:NSUTF8StringEncoding error:nil]; }]; }
    else if ([c isEqual:@"open"]) [(id)NSApp.delegate application:NSApp openFiles:@[[line substringFromIndex:5]]];
    else P(@"? %@", line);
}
__attribute__((constructor)) static void up(void) {
    D = @DIR;
    dispatch_async(dispatch_get_main_queue(), ^{ [NSProcessInfo.processInfo beginActivityWithOptions:NSActivityUserInitiated reason:@"test"];
        NSTimer *t = [NSTimer timerWithTimeInterval:0.03 repeats:YES block:^(NSTimer *t) { NSString *p = [D stringByAppendingString:@"/h.cmd"], *s = [NSString stringWithContentsOfFile:p encoding:NSUTF8StringEncoding error:nil]; if (!s) return; unlink(p.UTF8String); out = [NSMutableString string];
            for (NSString *l in [s componentsSeparatedByString:@"\n"]) if (l.length) run(l); [out writeToFile:[D stringByAppendingString:@"/h.out"] atomically:YES encoding:NSUTF8StringEncoding error:nil]; }];
        [NSRunLoop.mainRunLoop addTimer:t forMode:NSRunLoopCommonModes]; });
}

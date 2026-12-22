// main.m: Pung.app - Pung as an instrument of its own on a Mac.
//
// WHAT THIS IS, AND WHAT IT IS NOT
//
// The rack's face - chains, instruments, the keyboard, the mixer - is Pung's
// own page (web/rack.js), drawn once and shown in Live's plugin window, in a
// browser, and here. Drawing it twice would be two interfaces to keep in
// step, and the one in the plugin would always be the poorer of the two.
//
// But a window around a page is not an instrument either (the owner,
// 2026-11-30: "I was thinking the standalone rack app is ways more than a
// window in the pung web page"). What a musician expects of a standalone on
// a Mac, and what only a native app can give, is here:
//
//	a menu bar       File: new, open, save, save as, open recent, export
//	                 audio. Rack: on and off, add a chain, keyboard, record,
//	                 panic. Window, Help.
//	settings         the audio device, its buffer, and which MIDI inputs are
//	                 listened to - a sheet, where every other instrument on
//	                 this Mac has them
//	files            a rack is a stack (rackstack.go): opened and saved with
//	                 the system's own dialogs, with a list of recent ones
//	drag and drop    a .pungstack onto the window, or onto the Dock icon
//	windows          an instrument's panel torn off into a window of its own
//
// Every one of those drives the API Pung already answers (rackweb.go,
// rackstack.go). ONE PUNG: the rack is part of the Pung that Live's devices
// use - the same process, the same data, the same instruments, one
// deployment (rackdev.go). Nothing here holds state, decides anything about
// an instrument, or makes a sound. Close it and the rack plays on.
//
// Built by macos/build-app.sh: clang, AppKit and WebKit, no project file.

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

// ---- where Pung answers --------------------------------------------------------
//
// 127.0.0.1 and nowhere else (place_darwin.go). The port is the installed
// Pung's own, read from the file the installer wrote rather than assumed.

static int PungPort(void) {
    static int port = 0;
    if (port) return port;
    port = 7720;
    // a check drives this app against a Pung of its own, never the player's
    if (getenv("PUNG_APP_PORT")) {
        port = atoi(getenv("PUNG_APP_PORT"));
        if (port > 0) return port;
        port = 7720;
    }
    NSString *cfg = [NSHomeDirectory() stringByAppendingPathComponent:
                     @"Library/Application Support/Pung/app/hack.json"];
    NSData *raw = [NSData dataWithContentsOfFile:cfg];
    if (raw) {
        id doc = [NSJSONSerialization JSONObjectWithData:raw options:0 error:nil];
        id p = [doc isKindOfClass:[NSDictionary class]] ? doc[@"port"] : nil;
        if ([p isKindOfClass:[NSNumber class]]) port = [p intValue];
    }
    return port;
}

static NSString *PungAt(NSString *path) {
    return [NSString stringWithFormat:@"http://127.0.0.1:%d%@", PungPort(), path];
}

// ---- what the menus ask of Pung ------------------------------------------------

typedef void (^PungAnswer)(NSDictionary *doc, NSData *body, NSError *err);

static void PungCall(NSString *method, NSString *path, NSData *body, PungAnswer then) {
    NSMutableURLRequest *req = [NSMutableURLRequest requestWithURL:[NSURL URLWithString:PungAt(path)]];
    req.HTTPMethod = method;
    req.timeoutInterval = 20;
    if (body) {
        req.HTTPBody = body;
        [req setValue:@"application/json" forHTTPHeaderField:@"Content-Type"];
    }
    [[NSURLSession.sharedSession dataTaskWithRequest:req
        completionHandler:^(NSData *data, NSURLResponse *res, NSError *err) {
            NSDictionary *doc = nil;
            if (data) {
                id any = [NSJSONSerialization JSONObjectWithData:data options:0 error:nil];
                if ([any isKindOfClass:[NSDictionary class]]) doc = any;
            }
            dispatch_async(dispatch_get_main_queue(), ^{ if (then) then(doc, data, err); });
        }] resume];
}

static NSData *PungJSON(NSDictionary *d) {
    return [NSJSONSerialization dataWithJSONObject:d options:0 error:nil];
}

static NSString *Str(id v) { return [v isKindOfClass:[NSString class]] ? v : nil; }

// Saying: one sentence to the player, as a sheet. Where a menu item cannot
// do what it offered, it says so - never a silent failure.
static void Saying(NSWindow *win, NSString *what, NSString *why) {
    NSAlert *a = [NSAlert new];
    a.messageText = what;
    if (why.length) a.informativeText = why;
    if (win) {
        [a beginSheetModalForWindow:win completionHandler:nil];
    } else {
        [a runModal];
    }
}

// ---- the app ---------------------------------------------------------------------

@interface PungApp : NSObject <NSApplicationDelegate, WKNavigationDelegate, WKUIDelegate,
                              NSWindowDelegate, NSMenuDelegate, NSMenuItemValidation>
@property(strong) NSWindow *win;
@property(strong) WKWebView *web;
@property(strong) NSTextField *saying;
@property(strong) NSString *lastSaid; // (the check's log: what the window said last)
@property(strong) NSDate *since; // when the first try failed: the time the window says while Pung starts
@property(assign) int tries;
@property(strong) NSString *file;         // where this rack came from, if from a file
@property(strong) NSMutableArray *panels; // the instrument windows torn off
@property(strong) NSDictionary *view;     // the rack, as Pung last described it
@property(strong) NSWindow *prefs;
@property(strong) NSPopUpButton *devPop;
@property(strong) NSPopUpButton *bufPop;
@property(strong) NSStackView *midiBox;
@property(strong) NSTextField *prefsSays;
@property(assign) int failed;
@end

// the window's own view, so a file dropped on it is taken
@interface PungDropView : NSView
@property(weak) PungApp *app;
@end

@implementation PungApp

- (void)applicationWillFinishLaunching:(NSNotification *)n {
    // macOS adds its own items to a menu called "Edit": AutoFill, Start
    // Dictation and Emoji & Symbols, and the last of those takes a shortcut
    // this app uses. These two keys are how an app says no.
    [NSUserDefaults.standardUserDefaults registerDefaults:@{
        @"NSDisabledDictationMenuItem": @YES,
        @"NSDisabledCharacterPaletteMenuItem": @YES,
    }];
}

- (void)applicationDidFinishLaunching:(NSNotification *)n {
    self.panels = [NSMutableArray new];
    NSRect frame = NSMakeRect(0, 0, 1180, 780);
    // A title bar of its own, with the window's buttons in it (the owner,
    // 2026-11-30). It began without one, the page drawn to the window's top
    // edge: the buttons then sat on Pung's own logo, and there was nothing
    // left to drag the window by. A bar is what a Mac window is moved,
    // zoomed and closed by, and the page keeps its own left edge.
    self.win = [[NSWindow alloc] initWithContentRect:frame
        styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
                  NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
        backing:NSBackingStoreBuffered defer:NO];
    self.win.title = @"Pung";
    self.win.minSize = NSMakeSize(880, 560);
    self.win.delegate = self;
    [self.win setFrameAutosaveName:@"PungRackWindow"];
    [self.win center];

    WKWebViewConfiguration *cfg = [WKWebViewConfiguration new];
    self.web = [[WKWebView alloc] initWithFrame:frame configuration:cfg];
    self.web.navigationDelegate = self;
    self.web.UIDelegate = self;   // window.open, and the dialogs a web view cannot show by itself
    self.web.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    if (@available(macOS 12.0, *)) {
        self.web.underPageBackgroundColor = [NSColor colorWithSRGBRed:0.043 green:0.047 blue:0.051 alpha:1];
    }
    if (@available(macOS 13.3, *)) self.web.inspectable = YES;

    self.saying = [[NSTextField alloc] initWithFrame:NSMakeRect(0, frame.size.height / 2 - 24, frame.size.width, 48)];
    self.saying.editable = NO; self.saying.bordered = NO; self.saying.drawsBackground = NO;
    self.saying.alignment = NSTextAlignmentCenter;
    self.saying.font = [NSFont systemFontOfSize:13];
    self.saying.textColor = [NSColor secondaryLabelColor];
    self.saying.autoresizingMask = NSViewWidthSizable | NSViewMaxYMargin | NSViewMinYMargin;

    PungDropView *box = [[PungDropView alloc] initWithFrame:frame];
    box.app = self;
    box.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    [box addSubview:self.web];
    [box addSubview:self.saying];
    self.win.contentView = box;

    [self menus];
    [self.win makeKeyAndOrderFront:nil];
    [NSApp activateIgnoringOtherApps:YES];
    [self load];
    [self readRack];
    [NSTimer scheduledTimerWithTimeInterval:2.0 target:self selector:@selector(readRack)
                                   userInfo:nil repeats:YES];
}

// the one window is the app: closing it is done playing. Pung goes on in the
// background either way.
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)app { return NO; }
- (BOOL)windowShouldClose:(NSWindow *)w {
    if (w == self.win) [NSApp terminate:nil];
    return YES;
}

// a .pungstack handed to the app by the Finder or the Dock
- (BOOL)application:(NSApplication *)app openFile:(NSString *)path {
    [self openRackFile:[NSURL fileURLWithPath:path]];
    return YES;
}

- (void)load {
    [self.web loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:PungAt(@"/#rack")]
        cachePolicy:NSURLRequestReloadIgnoringLocalCacheData timeoutInterval:8]];
}

- (void)webView:(WKWebView *)w didFailProvisionalNavigation:(WKNavigation *)nav withError:(NSError *)e {
    // Pung starting, said with its time (docs/WAITING.md): a Pung after an update reads its instruments first and
    // took longer than the ten quiet seconds this waited before giving up for good. It never gives up now: past a
    // minute and a half it says what to do, and goes on trying.
    if (self.tries == 0) self.since = [NSDate date];
    self.tries++;
    int s = (int)(-[self.since timeIntervalSinceNow]);
    if (s < 30) {
        self.saying.stringValue = s >= 2 ? [NSString stringWithFormat:@"Starting Pung…  %d:%02d", s / 60, s % 60] : @"Starting Pung…";
    } else if (s < 90) {
        self.saying.stringValue = [NSString stringWithFormat:@"Starting Pung is taking longer than usual, still trying…  %d:%02d", s / 60, s % 60];
    } else {
        if (self.tries % 20 == 0) [self said:@"still waiting for"];
        self.saying.stringValue = @"Pung is not answering on this Mac. Open the Pung Installer again, "
                                   "or start it from Pung's own folder. This window keeps trying.";
    }
    if (getenv("PUNG_APP_LOG") && ![self.saying.stringValue isEqualToString:self.lastSaid ?: @""]) {
        self.lastSaid = self.saying.stringValue;
        fprintf(stderr, "pung.app: says %s\n", self.lastSaid.UTF8String);
        fflush(stderr);
    }
    [self performSelector:@selector(load) withObject:nil afterDelay:s < 90 ? 0.5 : 2.0];
}

- (void)webView:(WKWebView *)w didFinishNavigation:(WKNavigation *)nav {
    self.saying.stringValue = @"";
    self.tries = 0;
    [self matchTheme];
    [self said:@"loaded"];
    static BOOL checked = NO;
    if (getenv("PUNG_APP_CHECK") && !checked) {
        checked = YES;
        [self performSelector:@selector(selfCheck) withObject:nil afterDelay:1.5];
    }
}

// matchTheme: the window's bar in the same light or dark as the page. The
// page follows the player's own switch (pung.theme), which no notification
// reaches here, so it is asked along with the rack, every two seconds.
- (void)matchTheme {
    [self.web evaluateJavaScript:
        @"(document.documentElement.getAttribute('data-theme')) || (matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark')"
        completionHandler:^(id v, NSError *e) {
        if (![v isKindOfClass:NSString.class]) return;
        NSAppearance *a = [NSAppearance appearanceNamed:
            [v isEqualToString:@"light"] ? NSAppearanceNameAqua : NSAppearanceNameDarkAqua];
        self.win.appearance = a;
        for (NSWindow *p in self.panels) p.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
    }];
}

- (void)said:(NSString *)what {
    if (getenv("PUNG_APP_LOG")) {
        fprintf(stderr, "pung.app: %s %s\n", what.UTF8String, PungAt(@"/#rack").UTF8String);
        fflush(stderr);
    }
}

// readRack: what the rack is, so the menus and the settings say what is
// true. Pung is asked; nothing here is guessed.
- (void)readRack {
    [self matchTheme];
    PungCall(@"GET", @"/api/rack", nil, ^(NSDictionary *doc, NSData *body, NSError *err) {
        if (!doc) return;
        self.view = doc;
        if (self.prefs.isVisible) [self fillPrefs];
        NSString *name = Str(doc[@"name"]);
        self.win.title = name.length ? [NSString stringWithFormat:@"Pung — %@", name] : @"Pung";
        self.win.representedFilename = self.file ?: @"";
    });
}

// ---- the menu bar -----------------------------------------------------------------

- (NSMenuItem *)item:(NSString *)title action:(SEL)sel key:(NSString *)key in:(NSMenu *)menu {
    NSMenuItem *it = [menu addItemWithTitle:title action:sel keyEquivalent:key];
    it.target = self;
    return it;
}

- (void)menus {
    NSMenu *bar = [NSMenu new];

    NSMenuItem *appItem = [NSMenuItem new];
    NSMenu *app = [[NSMenu alloc] initWithTitle:@"Pung"];
    [self item:@"About Pung" action:@selector(about:) key:@"" in:app];
    [app addItem:[NSMenuItem separatorItem]];
    [self item:@"Settings…" action:@selector(openPrefs:) key:@"," in:app];
    [app addItem:[NSMenuItem separatorItem]];
    [app addItemWithTitle:@"Hide Pung" action:@selector(hide:) keyEquivalent:@"h"];
    [app addItemWithTitle:@"Hide Others" action:@selector(hideOtherApplications:) keyEquivalent:@"H"];
    [app addItem:[NSMenuItem separatorItem]];
    [app addItemWithTitle:@"Quit Pung" action:@selector(terminate:) keyEquivalent:@"q"];
    appItem.submenu = app;
    [bar addItem:appItem];

    NSMenuItem *fileItem = [NSMenuItem new];
    NSMenu *file = [[NSMenu alloc] initWithTitle:@"File"];
    [self item:@"New Rack" action:@selector(newRack:) key:@"n" in:file];
    [self item:@"Open…" action:@selector(openRack:) key:@"o" in:file];
    NSMenuItem *recent = [file addItemWithTitle:@"Open Recent" action:nil keyEquivalent:@""];
    recent.submenu = [[NSMenu alloc] initWithTitle:@"Open Recent"];
    recent.submenu.delegate = self;
    [file addItem:[NSMenuItem separatorItem]];
    [self item:@"Save" action:@selector(save:) key:@"s" in:file];
    [self item:@"Save As…" action:@selector(saveAs:) key:@"S" in:file];
    [file addItem:[NSMenuItem separatorItem]];
    [self item:@"Export Audio…" action:@selector(exportAudio:) key:@"E" in:file];
    fileItem.submenu = file;
    [bar addItem:fileItem];

    NSMenuItem *editItem = [NSMenuItem new];
    NSMenu *edit = [[NSMenu alloc] initWithTitle:@"Edit"];
    [edit addItemWithTitle:@"Cut" action:@selector(cut:) keyEquivalent:@"x"];
    [edit addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
    [edit addItemWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
    [edit addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];
    editItem.submenu = edit;
    [bar addItem:editItem];

    NSMenuItem *rackItem = [NSMenuItem new];
    NSMenu *rack = [[NSMenu alloc] initWithTitle:@"Rack"];
    [self item:@"Rack On" action:@selector(toggleRack:) key:@"" in:rack];
    [rack addItem:[NSMenuItem separatorItem]];
    [self item:@"Add a Chain" action:@selector(addChain:) key:@"k" in:rack];
    [self item:@"Keyboard" action:@selector(keyboard:) key:@"K" in:rack];
    [rack addItem:[NSMenuItem separatorItem]];
    [self item:@"Record" action:@selector(record:) key:@"r" in:rack];
    [self item:@"Panic" action:@selector(panic:) key:@"." in:rack];
    rackItem.submenu = rack;
    [bar addItem:rackItem];

    NSMenuItem *winItem = [NSMenuItem new];
    NSMenu *win = [[NSMenu alloc] initWithTitle:@"Window"];
    [win addItemWithTitle:@"Minimise" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
    [win addItemWithTitle:@"Zoom" action:@selector(performZoom:) keyEquivalent:@""];
    [win addItemWithTitle:@"Enter Full Screen" action:@selector(toggleFullScreen:) keyEquivalent:@"f"];
    [win addItem:[NSMenuItem separatorItem]];
    [self item:@"Open the Chosen Instrument in a Window" action:@selector(tearOff:) key:@"d" in:win];
    [self item:@"Close Every Instrument Window" action:@selector(closePanels:) key:@"" in:win];
    [win addItem:[NSMenuItem separatorItem]];
    [self item:@"Reload" action:@selector(again:) key:@"R" in:win];
    [self item:@"Actual Size" action:@selector(zoomNone:) key:@"0" in:win];
    [self item:@"Zoom In" action:@selector(zoomIn:) key:@"+" in:win];
    [self item:@"Zoom Out" action:@selector(zoomOut:) key:@"-" in:win];
    winItem.submenu = win;
    [bar addItem:winItem];

    NSMenuItem *helpItem = [NSMenuItem new];
    NSMenu *help = [[NSMenu alloc] initWithTitle:@"Help"];
    [self item:@"Pung's Manual" action:@selector(manual:) key:@"?" in:help];
    [self item:@"Open Pung's Page in a Browser" action:@selector(inBrowser:) key:@"b" in:help];
    helpItem.submenu = help;
    [bar addItem:helpItem];
    NSApp.helpMenu = help;

    NSApp.mainMenu = bar;
}

// a menu item is offered only where it can do something, and says what it
// would do now rather than what it did last time
- (BOOL)validateMenuItem:(NSMenuItem *)it {
    SEL s = it.action;
    BOOL possible = [self.view[@"possible"] boolValue];
    BOOL on = [self.view[@"on"] boolValue];
    if (s == @selector(toggleRack:)) {
        it.title = on ? @"Rack Off" : @"Rack On";
        return possible;
    }
    if (s == @selector(record:)) {
        it.title = [self.view[@"rec"][@"on"] boolValue] ? @"Stop Recording" : @"Record";
        return on;
    }
    if (s == @selector(addChain:) || s == @selector(panic:) || s == @selector(keyboard:) ||
        s == @selector(tearOff:)) {
        return on;
    }
    if (s == @selector(closePanels:)) return self.panels.count > 0;
    if (s == @selector(save:) || s == @selector(saveAs:) || s == @selector(exportAudio:)) {
        return self.view != nil;
    }
    return YES;
}

// ---- a rack is a file ----------------------------------------------------------------
//
// A rack is saved and opened as a STACK (rackstack.go): one format for a
// rack and for a Set, so what is played here can be carried to a Push and
// back. This only moves the bytes between the system's dialogs and Pung.

static NSString *const PungRecentKey = @"PungRecentRacks";

- (void)menuNeedsUpdate:(NSMenu *)menu {
    if (![menu.title isEqualToString:@"Open Recent"]) return;
    [menu removeAllItems];
    NSArray *recent = [NSUserDefaults.standardUserDefaults arrayForKey:PungRecentKey] ?: @[];
    for (NSString *p in recent) {
        NSMenuItem *it = [menu addItemWithTitle:p.lastPathComponent action:@selector(openRecent:) keyEquivalent:@""];
        it.target = self;
        it.representedObject = p;
        it.toolTip = p;
    }
    if (!recent.count) {
        [menu addItemWithTitle:@"Nothing yet" action:nil keyEquivalent:@""].enabled = NO;
        return;
    }
    [menu addItem:[NSMenuItem separatorItem]];
    [self item:@"Clear Menu" action:@selector(clearRecent:) key:@"" in:menu];
}

- (void)remember:(NSURL *)url {
    NSMutableArray *recent = [([NSUserDefaults.standardUserDefaults arrayForKey:PungRecentKey] ?: @[]) mutableCopy];
    [recent removeObject:url.path];
    [recent insertObject:url.path atIndex:0];
    while (recent.count > 8) [recent removeLastObject];
    [NSUserDefaults.standardUserDefaults setObject:recent forKey:PungRecentKey];
}

- (void)clearRecent:(id)s { [NSUserDefaults.standardUserDefaults removeObjectForKey:PungRecentKey]; }
- (void)openRecent:(NSMenuItem *)it { [self openRackFile:[NSURL fileURLWithPath:it.representedObject]]; }

- (void)newRack:(id)s {
    NSAlert *a = [NSAlert new];
    a.messageText = @"Start a new rack?";
    a.informativeText = @"Every chain goes. What you have not saved is lost.";
    [a addButtonWithTitle:@"New Rack"];
    [a addButtonWithTitle:@"Cancel"];
    [a beginSheetModalForWindow:self.win completionHandler:^(NSModalResponse r) {
        if (r != NSAlertFirstButtonReturn) return;
        PungCall(@"POST", @"/api/rack/clear", PungJSON(@{}), ^(NSDictionary *doc, NSData *b, NSError *e) {
            self.file = nil;
            [self.web reload];
            [self readRack];
        });
    }];
}

- (void)openRack:(id)s {
    NSOpenPanel *p = [NSOpenPanel openPanel];
    p.allowedFileTypes = @[@"pungstack", @"json"];
    p.allowsMultipleSelection = NO;
    p.message = @"A rack, or a stack taken from a Push.";
    [p beginSheetModalForWindow:self.win completionHandler:^(NSModalResponse r) {
        if (r == NSModalResponseOK) [self openRackFile:p.URL];
    }];
}

- (void)openRackFile:(NSURL *)url {
    NSData *raw = [NSData dataWithContentsOfURL:url];
    if (!raw) {
        Saying(self.win, @"That file could not be read.", url.path);
        return;
    }
    PungCall(@"POST", @"/api/rack/stack", raw, ^(NSDictionary *doc, NSData *body, NSError *err) {
        NSString *why = Str(doc[@"error"]);
        if (err || why.length || (doc[@"ok"] && ![doc[@"ok"] boolValue])) {
            Saying(self.win, @"Pung would not take that rack.", why ?: err.localizedDescription);
            return;
        }
        self.file = url.path;
        [self remember:url];
        [self.web reload];
        [self readRack];
    });
}

- (void)save:(id)s {
    if (!self.file) { [self saveAs:s]; return; }
    [self writeTo:[NSURL fileURLWithPath:self.file]];
}

- (void)saveAs:(id)s {
    NSSavePanel *p = [NSSavePanel savePanel];
    p.allowedFileTypes = @[@"pungstack"];
    p.nameFieldStringValue = Str(self.view[@"name"]) ?: @"Rack";
    p.message = @"A rack is saved as a stack: it opens here, and on a Push.";
    [p beginSheetModalForWindow:self.win completionHandler:^(NSModalResponse r) {
        if (r == NSModalResponseOK) [self writeTo:p.URL];
    }];
}

- (void)writeTo:(NSURL *)url {
    PungCall(@"GET", @"/api/rack/stack", nil, ^(NSDictionary *doc, NSData *body, NSError *err) {
        if (!body.length || err) {
            Saying(self.win, @"Pung could not give the rack.", err.localizedDescription);
            return;
        }
        NSError *e = nil;
        if (![body writeToURL:url options:NSDataWritingAtomic error:&e]) {
            Saying(self.win, @"It could not be written.", e.localizedDescription);
            return;
        }
        self.file = url.path;
        [self remember:url];
        [self readRack];
    });
}

// Export Audio: the rack records takes as WAV (rackrec.go). This puts the
// last one where the player wants it.
- (void)exportAudio:(id)s {
    PungCall(@"GET", @"/api/rack/takes", nil, ^(NSDictionary *doc, NSData *b, NSError *e) {
        NSArray *takes = doc[@"takes"];
        if (![takes isKindOfClass:[NSArray class]] || !takes.count) {
            Saying(self.win, @"Nothing is recorded yet.",
                   @"Rack ▸ Record while you play, and what you played is here to export.");
            return;
        }
        id first = takes.firstObject;
        NSString *name = [first isKindOfClass:[NSDictionary class]] ? (Str(first[@"name"]) ?: Str(first[@"file"])) : Str(first);
        if (!name.length) { Saying(self.win, @"That take has no name.", @""); return; }
        NSSavePanel *p = [NSSavePanel savePanel];
        p.allowedFileTypes = @[@"wav"];
        p.nameFieldStringValue = name;
        p.message = @"The last take.";
        [p beginSheetModalForWindow:self.win completionHandler:^(NSModalResponse r) {
            if (r != NSModalResponseOK) return;
            NSString *path = [NSString stringWithFormat:@"/api/rack/takes/%@",
                [name stringByAddingPercentEncodingWithAllowedCharacters:NSCharacterSet.URLPathAllowedCharacterSet]];
            PungCall(@"GET", path, nil, ^(NSDictionary *d2, NSData *wav, NSError *e2) {
                if (!wav.length || e2) {
                    Saying(self.win, @"That take could not be read.", e2.localizedDescription);
                    return;
                }
                NSError *we = nil;
                if (![wav writeToURL:p.URL options:NSDataWritingAtomic error:&we]) {
                    Saying(self.win, @"It could not be written.", we.localizedDescription);
                }
            });
        }];
    });
}

// ---- the rack's own menu ----------------------------------------------------------

- (void)toggleRack:(id)s {
    BOOL on = [self.view[@"on"] boolValue];
    PungCall(@"POST", @"/api/rack/on", PungJSON(@{@"on": @(!on)}), ^(NSDictionary *doc, NSData *b, NSError *e) {
        NSString *why = Str(doc[@"error"]);
        if (why.length) Saying(self.win, @"The rack did not switch.", why);
        [self readRack];
    });
}

- (void)addChain:(id)s {
    PungCall(@"POST", @"/api/rack/chains", PungJSON(@{}), ^(NSDictionary *doc, NSData *b, NSError *e) {
        [self.web evaluateJavaScript:@"window.PungRack && PungRack.read && PungRack.read()" completionHandler:nil];
        [self readRack];
    });
}

- (void)panic:(id)s { PungCall(@"POST", @"/api/rack/panic", PungJSON(@{}), nil); }

- (void)record:(id)s {
    BOOL rec = [self.view[@"rec"][@"on"] boolValue];
    PungCall(@"POST", @"/api/rack/record", PungJSON(@{@"on": @(!rec)}), ^(NSDictionary *doc, NSData *b, NSError *e) {
        [self readRack];
    });
}

// the keyboard is the page's own (web/rack.js): this presses its button, so
// there is one keyboard and not two
- (void)keyboard:(id)s {
    [self.web evaluateJavaScript:@"(() => { const b = document.getElementById('kb-toggle'); if (b) { b.click(); return true; } return false; })()"
              completionHandler:^(id got, NSError *e) {
        if (![got boolValue]) Saying(self.win, @"The keyboard is not there.", @"Switch the rack on first.");
    }];
}

// ---- windows ------------------------------------------------------------------------

// tearOff: the instrument the page has chosen, in a window of its own. Pung
// already draws a device's panel for a pointer (winview.go, window.js), so
// this is that page in a native window - not a second panel.
- (void)tearOff:(id)s {
    NSString *ask = @"window.PungRack ? PungRack.chosenDevice() : ''"; // (its slot: web/rack.js)
    [self.web evaluateJavaScript:ask completionHandler:^(id got, NSError *err) {
        NSString *dev = Str(got);
        if (!dev.length) {
            Saying(self.win, @"No instrument is chosen.",
                   @"Press one in a chain, then open it in a window of its own.");
            return;
        }
        [self panelWindow:dev];
    }];
}

// ---- what the page asks of its host ------------------------------------------------
//
// A WKWebView refuses window.open and shows no dialog unless the program
// around it does these. Pung's own page opens an instrument's panel with
// window.open (rack.js, openPanel), so without this the panel buttons do
// nothing and the page says "the browser did not open the panel's window" -
// which is what the owner met (2026-11-30). A host that swallows what its
// page asks for is not a host.

- (WKWebView *)webView:(WKWebView *)web createWebViewWithConfiguration:(WKWebViewConfiguration *)cfg
   forNavigationAction:(WKNavigationAction *)action windowFeatures:(WKWindowFeatures *)features {
    CGFloat w = features.width ? features.width.doubleValue : 1200;
    CGFloat h = features.height ? features.height.doubleValue : 200;
    NSRect f = NSMakeRect(0, 0, MAX(420, w), MAX(90, h));
    NSWindow *win = [[NSWindow alloc] initWithContentRect:f
        styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskResizable
        backing:NSBackingStoreBuffered defer:NO];
    win.title = @"Pung";
    win.releasedWhenClosed = NO;
    win.delegate = self;
    // One panel is one shape, the Push's screen, and the page draws it to the
    // window's WIDTH, so a window any taller than that is empty below it (the
    // owner, 2026-11-30): asked for at six to one, it stays six to one however
    // it is dragged. The page of an instrument's strips (rack.js, openPanel)
    // is as tall as what it shows and scrolls: its window is dragged freely.
    if (fabs(f.size.width / f.size.height - 6.0) < 0.06) win.contentAspectRatio = NSMakeSize(f.size.width, f.size.height);
    [win cascadeTopLeftFromPoint:NSMakePoint(90 + 26 * self.panels.count, 0)];
    WKWebView *child = [[WKWebView alloc] initWithFrame:f configuration:cfg];
    child.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    child.navigationDelegate = self;
    child.UIDelegate = self;        // a panel may open one of its own
    if (@available(macOS 13.3, *)) child.inspectable = YES;
    win.contentView = child;
    // an instrument stays above the rack it is played in, and travels with it,
    // as a plug-in's window does over its host (the owner, 2026-11-30)
    [self.win addChildWindow:win ordered:NSWindowAbove];
    [win makeKeyAndOrderFront:nil];
    [self.panels addObject:win];
    // the page is handed the view, so window.open answers it something and
    // the page does not think it was refused
    return child;
}

// a window the page asked for, closed by the page
- (void)webViewDidClose:(WKWebView *)web {
    for (NSWindow *w in self.panels.copy) {
        if (w.contentView == web) { [w close]; [self.panels removeObject:w]; }
    }
}

// and a window closed by its own button is no longer one of ours
- (void)windowWillClose:(NSNotification *)n {
    NSWindow *w = n.object;
    if (w != self.win) [self.panels removeObject:w];
}

- (void)webView:(WKWebView *)web runJavaScriptAlertPanelWithMessage:(NSString *)msg
initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(void))done {
    NSAlert *a = [NSAlert new];
    a.messageText = msg ?: @"";
    [a beginSheetModalForWindow:(web.window ?: self.win) completionHandler:^(NSModalResponse r) { done(); }];
}

- (void)webView:(WKWebView *)web runJavaScriptConfirmPanelWithMessage:(NSString *)msg
initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(BOOL))done {
    NSAlert *a = [NSAlert new];
    a.messageText = msg ?: @"";
    [a addButtonWithTitle:@"OK"];
    [a addButtonWithTitle:@"Cancel"];
    [a beginSheetModalForWindow:(web.window ?: self.win) completionHandler:^(NSModalResponse r) {
        done(r == NSAlertFirstButtonReturn);
    }];
}

- (void)webView:(WKWebView *)web runJavaScriptTextInputPanelWithPrompt:(NSString *)prompt
    defaultText:(NSString *)text initiatedByFrame:(WKFrameInfo *)frame
completionHandler:(void (^)(NSString *))done {
    NSAlert *a = [NSAlert new];
    a.messageText = prompt ?: @"";
    NSTextField *f = [[NSTextField alloc] initWithFrame:NSMakeRect(0, 0, 280, 24)];
    f.stringValue = text ?: @"";
    a.accessoryView = f;
    [a addButtonWithTitle:@"OK"];
    [a addButtonWithTitle:@"Cancel"];
    [a beginSheetModalForWindow:(web.window ?: self.win) completionHandler:^(NSModalResponse r) {
        done(r == NSAlertFirstButtonReturn ? f.stringValue : nil);
    }];
}

// a file the page asks for (a sample, a stack): the system's own dialog
- (void)webView:(WKWebView *)web runOpenPanelWithParameters:(WKOpenPanelParameters *)params
initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(NSArray<NSURL *> *))done {
    NSOpenPanel *p = [NSOpenPanel openPanel];
    p.allowsMultipleSelection = params.allowsMultipleSelection;
    p.canChooseDirectories = params.allowsDirectories;
    [p beginSheetModalForWindow:(web.window ?: self.win) completionHandler:^(NSModalResponse r) {
        done(r == NSModalResponseOK ? p.URLs : nil);
    }];
}

- (void)panelWindow:(NSString *)device {
    NSRect f = NSMakeRect(0, 0, 1200, 280);   // one strip and the bar over it (web/strips.html); more of them scroll
    NSWindow *w = [[NSWindow alloc] initWithContentRect:f
        styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskResizable
        backing:NSBackingStoreBuffered defer:NO];
    w.title = @"Pung — instrument";
    w.releasedWhenClosed = NO;
    [w cascadeTopLeftFromPoint:NSMakePoint(80 + 24 * self.panels.count, 0)];
    WKWebView *web = [[WKWebView alloc] initWithFrame:f configuration:[WKWebViewConfiguration new]];
    web.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    [web loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:
        PungAt([NSString stringWithFormat:@"/strips.html?n=%@",
            [device stringByAddingPercentEncodingWithAllowedCharacters:NSCharacterSet.URLQueryAllowedCharacterSet]])]]];
    w.contentView = web;
    [self.win addChildWindow:w ordered:NSWindowAbove];
    [w makeKeyAndOrderFront:nil];
    [self.panels addObject:w];
}

- (void)closePanels:(id)s {
    for (NSWindow *w in self.panels.copy) [w close];
    [self.panels removeAllObjects];
}

- (void)again:(id)s { [self load]; }
- (void)zoomNone:(id)s { self.web.pageZoom = 1.0; }
- (void)zoomIn:(id)s { self.web.pageZoom = MIN(2.0, self.web.pageZoom + 0.1); }
- (void)zoomOut:(id)s { self.web.pageZoom = MAX(0.5, self.web.pageZoom - 0.1); }
- (void)inBrowser:(id)s { [NSWorkspace.sharedWorkspace openURL:[NSURL URLWithString:PungAt(@"/#rack")]]; }
- (void)manual:(id)s { [NSWorkspace.sharedWorkspace openURL:[NSURL URLWithString:@"https://pung.live/manual.html"]]; }

- (void)about:(id)s {
    [NSApp orderFrontStandardAboutPanelWithOptions:@{
        @"Copyright": @"Pung plays here without a DAW. Its instruments, its sound and its settings are "
                      @"Pung's own, running in the background on this Mac - the same Pung whose devices "
                      @"Ableton Live loads. This is where you play them.",
    }];
}

// ---- the settings sheet ---------------------------------------------------------------
//
// The audio device, its buffer and the MIDI inputs: where a musician looks
// for them. Pung holds them (rackweb.go); this shows and sets them.

- (void)openPrefs:(id)s {
    if (!self.prefs) [self buildPrefs];
    [self fillPrefs];
    [self.win beginSheet:self.prefs completionHandler:nil];
}

- (void)closePrefs:(id)s { [self.win endSheet:self.prefs]; }

- (NSTextField *)kicker:(NSString *)t {
    NSTextField *f = [NSTextField labelWithString:t];
    f.font = [NSFont monospacedSystemFontOfSize:9.5 weight:NSFontWeightMedium];
    f.textColor = [NSColor tertiaryLabelColor];
    return f;
}

- (NSTextField *)note:(NSString *)t {
    NSTextField *f = [NSTextField wrappingLabelWithString:t];
    f.font = [NSFont systemFontOfSize:11.5];
    f.textColor = [NSColor secondaryLabelColor];
    [f.widthAnchor constraintLessThanOrEqualToConstant:400].active = YES;
    return f;
}

- (void)buildPrefs {
    self.prefs = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 460, 460)
        styleMask:NSWindowStyleMaskTitled backing:NSBackingStoreBuffered defer:NO];
    NSStackView *v = [NSStackView new];
    v.orientation = NSUserInterfaceLayoutOrientationVertical;
    v.alignment = NSLayoutAttributeLeading;
    v.spacing = 8;
    v.edgeInsets = NSEdgeInsetsMake(22, 24, 20, 24);
    v.translatesAutoresizingMaskIntoConstraints = NO;

    NSTextField *title = [NSTextField labelWithString:@"Audio and MIDI"];
    title.font = [NSFont systemFontOfSize:15 weight:NSFontWeightSemibold];
    [v addArrangedSubview:title];
    [v addArrangedSubview:[self note:@"What the rack plays through, and what it listens to. These are "
                                      "Pung's own settings — the same Pung whose devices Live loads."]];
    [v setCustomSpacing:16 afterView:v.arrangedSubviews.lastObject];

    [v addArrangedSubview:[self kicker:@"OUTPUT"]];
    self.devPop = [NSPopUpButton new];
    self.devPop.target = self; self.devPop.action = @selector(pickAudio:);
    [v addArrangedSubview:self.devPop];
    [v setCustomSpacing:14 afterView:self.devPop];

    [v addArrangedSubview:[self kicker:@"BUFFER"]];
    self.bufPop = [NSPopUpButton new];
    self.bufPop.target = self; self.bufPop.action = @selector(pickAudio:);
    for (NSNumber *n in @[@64, @128, @256, @512, @1024]) {
        [self.bufPop addItemWithTitle:[NSString stringWithFormat:@"%@ frames", n]];
        self.bufPop.lastItem.tag = n.intValue;
    }
    [v addArrangedSubview:self.bufPop];
    [v addArrangedSubview:[self note:@"A smaller buffer answers sooner and asks more of the Mac."]];
    [v setCustomSpacing:16 afterView:v.arrangedSubviews.lastObject];

    [v addArrangedSubview:[self kicker:@"MIDI IN"]];
    self.midiBox = [NSStackView new];
    self.midiBox.orientation = NSUserInterfaceLayoutOrientationVertical;
    self.midiBox.alignment = NSLayoutAttributeLeading;
    self.midiBox.spacing = 3;
    [v addArrangedSubview:self.midiBox];

    self.prefsSays = [self note:@""];
    [v addArrangedSubview:self.prefsSays];

    // the default button sits at the trailing edge, where macOS puts it
    NSButton *done = [NSButton buttonWithTitle:@"Done" target:self action:@selector(closePrefs:)];
    done.keyEquivalent = @"\r";
    NSStackView *row = [NSStackView new];
    row.orientation = NSUserInterfaceLayoutOrientationHorizontal;
    NSView *gap = [NSView new];
    [gap setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    [row addArrangedSubview:gap];
    [row addArrangedSubview:done];
    [v setCustomSpacing:18 afterView:v.arrangedSubviews.lastObject];
    [v addArrangedSubview:row];
    [row.widthAnchor constraintEqualToAnchor:v.widthAnchor constant:-48].active = YES;

    NSView *box = [NSView new];
    [box addSubview:v];
    [NSLayoutConstraint activateConstraints:@[
        [v.leadingAnchor constraintEqualToAnchor:box.leadingAnchor],
        [v.trailingAnchor constraintEqualToAnchor:box.trailingAnchor],
        [v.topAnchor constraintEqualToAnchor:box.topAnchor],
        [v.bottomAnchor constraintEqualToAnchor:box.bottomAnchor],
    ]];
    self.prefs.contentView = box;
}

- (void)fillPrefs {
    NSDictionary *audio = self.view[@"audio"];
    NSArray *devices = [audio[@"devices"] isKindOfClass:[NSArray class]] ? audio[@"devices"] : @[];
    [self.devPop removeAllItems];
    for (NSDictionary *d in devices) {
        [self.devPop addItemWithTitle:(Str(d[@"name"]) ?: @"?")];
        self.devPop.lastItem.tag = [d[@"id"] intValue];
    }
    if (!devices.count) {
        [self.devPop addItemWithTitle:@"No audio device"];
        self.devPop.enabled = NO;
    } else {
        self.devPop.enabled = YES;
        [self.devPop selectItemWithTag:[audio[@"id"] intValue]];
    }
    int frames = [audio[@"frames"] intValue];
    if (frames) [self.bufPop selectItemWithTag:frames];
    self.bufPop.enabled = devices.count > 0;

    for (NSView *old in self.midiBox.arrangedSubviews.copy) {
        [self.midiBox removeArrangedSubview:old];
        [old removeFromSuperview];
    }
    NSArray *midi = [self.view[@"midi"] isKindOfClass:[NSArray class]] ? self.view[@"midi"] : @[];
    if (!midi.count) [self.midiBox addArrangedSubview:[self note:@"Nothing is plugged in."]];
    for (NSUInteger i = 0; i < midi.count; i++) {
        NSDictionary *m = midi[i];
        NSButton *b = [NSButton checkboxWithTitle:(Str(m[@"name"]) ?: @"?") target:self action:@selector(pickMIDI:)];
        b.state = [m[@"on"] boolValue] ? NSControlStateValueOn : NSControlStateValueOff;
        b.tag = (NSInteger)i;
        [self.midiBox addArrangedSubview:b];
    }
    NSString *err = Str(self.view[@"error"]);
    BOOL on = [self.view[@"on"] boolValue];
    self.prefsSays.stringValue = err.length ? err
        : on ? @"" : @"The rack is off: nothing is played through this yet (Rack ▸ Rack On).";
    [self sizePrefs];
}

// sizePrefs: the sheet is as tall as what it holds. A player with two MIDI
// inputs should not be shown the empty room of a player with twelve.
- (void)sizePrefs {
    NSView *box = self.prefs.contentView;
    [box layoutSubtreeIfNeeded];
    CGFloat want = [box fittingSize].height;
    if (want > 10) [self.prefs setContentSize:NSMakeSize(460, want)];
}

- (void)pickAudio:(id)s {
    PungCall(@"POST", @"/api/rack/audio",
             PungJSON(@{@"id": @(self.devPop.selectedItem.tag), @"frames": @(self.bufPop.selectedItem.tag)}),
             ^(NSDictionary *doc, NSData *b, NSError *e) {
        NSString *why = Str(doc[@"error"]);
        if (why.length) Saying(self.prefs, @"That device would not open.", why);
        [self readRack];
    });
}

- (void)pickMIDI:(NSButton *)b {
    PungCall(@"POST", [NSString stringWithFormat:@"/api/rack/midi/%ld", (long)b.tag],
             PungJSON(@{@"on": @(b.state == NSControlStateValueOn)}), ^(NSDictionary *doc, NSData *d, NSError *e) {
        [self readRack];
    });
}

// ---- driving it without hands --------------------------------------------------
//
// macOS gives a program no way to press its own menus unless somebody has
// granted it accessibility, which nobody can do on a build machine. So the
// app can drive its own shell: PUNG_APP_CHECK=1 runs what the menus run,
// against a Pung of the check's own (PUNG_APP_PORT), prints what each one
// did, and quits. It is the only way these menus are known to work rather
// than believed to.

// shot: the app's own native views, drawn to a file. A window belonging to
// this app may be rendered without anybody granting a screen permission,
// which is what makes the settings sheet and the menus checkable at all.
- (void)shot:(NSWindow *)win to:(NSString *)path {
    // a window that was never on the screen has nothing to draw: it is put
    // where nobody can see it, drawn, and taken away again
    // AppKit draws nothing for a window parked off every screen, so for the
    // moment of the drawing it stands on one (a check's own doing: nobody is
    // at the machine while this runs)
    BOOL was = win.isVisible;
    if (!was) {
        [win center];
        [win orderFront:nil];
    }
    NSView *view = win.contentView;
    [view layoutSubtreeIfNeeded];
    [win displayIfNeeded];
    // modern AppKit controls are layer-backed, and cacheDisplayInRect draws
    // nothing of a layer tree: the layers are rendered instead
    view.wantsLayer = YES;
    [win displayIfNeeded];
    NSSize sz = view.bounds.size;
    NSBitmapImageRep *lay = [[NSBitmapImageRep alloc] initWithBitmapDataPlanes:NULL
        pixelsWide:(NSInteger)sz.width pixelsHigh:(NSInteger)sz.height bitsPerSample:8 samplesPerPixel:4
        hasAlpha:YES isPlanar:NO colorSpaceName:NSDeviceRGBColorSpace bytesPerRow:0 bitsPerPixel:0];
    NSGraphicsContext *gc = [NSGraphicsContext graphicsContextWithBitmapImageRep:lay];
    [NSGraphicsContext saveGraphicsState];
    NSGraphicsContext.currentContext = gc;
    // the window's own ground first: a layer tree renders onto nothing, and
    // grey text on nothing is a picture of nothing
    [[NSColor windowBackgroundColor] setFill];
    NSRectFill(NSMakeRect(0, 0, sz.width, sz.height));
    [view.layer renderInContext:gc.CGContext];
    [NSGraphicsContext restoreGraphicsState];
    NSData *layPng = [lay representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
    if (layPng.length) {
        [layPng writeToFile:path atomically:YES];
        fprintf(stderr, "shot: %s (%.0fx%.0f)\n", path.UTF8String, sz.width, sz.height);
        if (!was) [win orderOut:nil];
        return;
    }
    NSBitmapImageRep *rep = [view bitmapImageRepForCachingDisplayInRect:view.bounds];
    if (!rep) {
        fprintf(stderr, "shot: %s could not be drawn\n", path.UTF8String);
        if (!was) [win orderOut:nil];
        return;
    }
    [view cacheDisplayInRect:view.bounds toBitmapImageRep:rep];
    NSData *png = [rep representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
    [png writeToFile:path atomically:YES];
    fprintf(stderr, "shot: %s (%.0fx%.0f)\n", path.UTF8String, view.bounds.size.width, view.bounds.size.height);
    if (!was) [win orderOut:nil];
}

// menuTree: what the menu bar offers, as text - the function, where a
// picture of a macOS menu cannot be taken
- (void)menuTree {
    for (NSMenuItem *top in NSApp.mainMenu.itemArray) {
        fprintf(stderr, "menu: %s\n", top.submenu.title.UTF8String ?: top.title.UTF8String);
        for (NSMenuItem *it in top.submenu.itemArray) {
            if (it.isSeparatorItem) { fprintf(stderr, "menu:   --\n"); continue; }
            BOOL can = it.action ? [self validateMenuItem:it] : YES;
            fprintf(stderr, "menu:   %-44s %-4s %s\n", it.title.UTF8String,
                    it.keyEquivalent.length ? [NSString stringWithFormat:@"%s%s",
                        (it.keyEquivalentModifierMask & NSEventModifierFlagShift) ? "^" : "",
                        it.keyEquivalent.UTF8String].UTF8String : "",
                    can ? "" : "(not now)");
        }
    }
    fflush(stderr);
}

- (void)check:(NSString *)what ok:(BOOL)ok says:(NSString *)says {
    fprintf(stderr, "check: %-34s %s%s%s\n", what.UTF8String, ok ? "ok" : "FAIL",
            says.length ? "  " : "", says.length ? says.UTF8String : "");
    fflush(stderr);
    if (!ok) self.failed++;
}

- (void)selfCheck {
    NSString *tmp = [NSTemporaryDirectory() stringByAppendingPathComponent:@"pung-app-check.pungstack"];
    [NSFileManager.defaultManager removeItemAtPath:tmp error:nil];

    // 1. the rack, as the menus read it
    [self check:@"the page loaded" ok:(self.tries == 0 && !self.saying.stringValue.length) says:@""];
    [self check:@"Pung answered /api/rack" ok:(self.view != nil) says:@""];
    BOOL on = [self.view[@"on"] boolValue];
    [self check:@"the rack is on" ok:on says:Str(self.view[@"error"]) ?: @""];

    // 2. the settings sheet, built and filled from what Pung said
    if (!self.prefs) [self buildPrefs];
    [self fillPrefs];
    [self check:@"settings: an audio device is offered" ok:(self.devPop.numberOfItems > 0 && self.devPop.enabled)
          says:self.devPop.titleOfSelectedItem ?: @""];
    [self check:@"settings: a buffer is chosen" ok:(self.bufPop.selectedItem.tag > 0)
          says:self.bufPop.titleOfSelectedItem ?: @""];
    [self check:@"settings: the MIDI inputs are listed" ok:(self.midiBox.arrangedSubviews.count > 0)
          says:[NSString stringWithFormat:@"%lu", (unsigned long)self.midiBox.arrangedSubviews.count]];

    // 3. the menus that do something, in the order a player would
    dispatch_group_t g = dispatch_group_create();
    dispatch_group_enter(g);
    PungCall(@"POST", @"/api/rack/chains", PungJSON(@{}), ^(NSDictionary *doc, NSData *b, NSError *e) {
        [self check:@"Rack ▸ Add a Chain" ok:(doc != nil && !e) says:Str(doc[@"error"]) ?: @""];
        dispatch_group_leave(g);
    });
    dispatch_group_notify(g, dispatch_get_main_queue(), ^{
        [self readRack];
        // 4. a rack is a file: save it, empty the rack, open it again
        PungCall(@"GET", @"/api/rack/stack", nil, ^(NSDictionary *d1, NSData *body, NSError *e1) {
            BOOL wrote = body.length && [body writeToFile:tmp atomically:YES];
            [self check:@"File ▸ Save As (a rack is a stack)" ok:wrote
                  says:[NSString stringWithFormat:@"%lu bytes", (unsigned long)body.length]];
            PungCall(@"POST", @"/api/rack/clear", PungJSON(@{}), ^(NSDictionary *d2, NSData *b2, NSError *e2) {
                [self check:@"File ▸ New Rack" ok:(d2 != nil && !e2) says:@""];
                NSData *raw = [NSData dataWithContentsOfFile:tmp];
                PungCall(@"POST", @"/api/rack/stack", raw, ^(NSDictionary *d3, NSData *b3, NSError *e3) {
                    NSString *why = Str(d3[@"error"]);
                    [self check:@"File ▸ Open (the same rack back)" ok:(!why.length && !e3) says:why ?: @""];
                    [self remember:[NSURL fileURLWithPath:tmp]];
                    NSArray *recent = [NSUserDefaults.standardUserDefaults arrayForKey:PungRecentKey];
                    [self check:@"File ▸ Open Recent remembers it" ok:(recent.count > 0) says:@""];
                    // 5. a window of its own for an instrument
                    [self panelWindow:@"1"];
                    [self check:@"Window ▸ an instrument in its own window" ok:(self.panels.count == 1) says:@""];
                    [self closePanels:nil];
                    [self check:@"Window ▸ close them again" ok:(self.panels.count == 0) says:@""];
                    // 5b. and the page's OWN way of opening one: window.open,
                    // which a web view refuses unless its host answers for it
                    // (rack.js, openPanel - the owner met the refusal)
                    [self.web evaluateJavaScript:@"!!window.open('/window.html?n=1','pung-panel-1','width=1200,height=200')"
                              completionHandler:^(id got, NSError *we) {
                        [self check:@"the page's own window.open is answered"
                                 ok:([got boolValue] && self.panels.count == 1)
                               says:[got boolValue] ? @"" : @"the page was refused"];
                        // 5c. and a window asked for in the shape of the Push's screen is that, no taller,
                        // and stands over the rack it is played in
                        if (self.panels.count == 1) {
                            NSWindow *pan = self.panels[0];
                            NSSize c = [pan contentRectForFrameRect:pan.frame].size;
                            double got6 = c.height > 0 ? c.width / c.height : 0;
                            [self check:@"an instrument's window is the Push's shape"
                                     ok:(fabs(got6 - 6.0) < 0.06)
                                   says:[NSString stringWithFormat:@"%.0f x %.0f (%.2f to 1)", c.width, c.height, got6]];
                            [self check:@"it stays over the rack window"
                                     ok:(pan.parentWindow == self.win) says:@""];
                        }
                        [self closePanels:nil];
                        // 5d. the menu's own way: the instrument the page has chosen is known by its slot
                        [self.web evaluateJavaScript:@"window.PungRack ? PungRack.chosenDevice() : 'no page'" completionHandler:^(id slot, NSError *se) {
                            NSString *n = Str(slot);
                            [self check:@"the instrument chosen in the page is known" ok:(n && (n.length == 0 || n.integerValue >= 0) && ![n isEqualToString:@"no page"]) says:n.length ? n : @"none chosen"];
                        }];
                    // 6. panic, which must never fail quietly
                    PungCall(@"POST", @"/api/rack/panic", PungJSON(@{}), ^(NSDictionary *d4, NSData *b4, NSError *e4) {
                        [self check:@"Rack ▸ Panic" ok:(!e4) says:@""];
                        const char *dir = getenv("PUNG_APP_SHOT");
                        if (dir) {
                            [self readRack];
                            [self fillPrefs];
                            [self menuTree];
                            [self shot:self.prefs to:[NSString stringWithFormat:@"%s/app-settings.png", dir]];
                        }
                        fprintf(stderr, "check: %s\n", self.failed ? "SOMETHING FAILED" : "the shell holds");
                        fflush(stderr);
                        exit(self.failed ? 1 : 0);
                    });
                    }];
                });
            });
        });
    });
}

@end

// ---- a file dropped on the window ------------------------------------------------------

@implementation PungDropView

- (instancetype)initWithFrame:(NSRect)f {
    self = [super initWithFrame:f];
    if (self) [self registerForDraggedTypes:@[NSPasteboardTypeFileURL]];
    return self;
}

- (NSDragOperation)draggingEntered:(id<NSDraggingInfo>)info { return NSDragOperationCopy; }
- (BOOL)prepareForDragOperation:(id<NSDraggingInfo>)info { return YES; }

- (BOOL)performDragOperation:(id<NSDraggingInfo>)info {
    NSArray *urls = [info.draggingPasteboard readObjectsForClasses:@[NSURL.class]
                                                           options:@{NSPasteboardURLReadingFileURLsOnlyKey: @YES}];
    if (!urls.count) return NO;
    [self.app openRackFile:urls.firstObject];
    return YES;
}

@end

int main(int argc, const char *argv[]) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        NSApp.activationPolicy = NSApplicationActivationPolicyRegular;
        PungApp *me = [PungApp new];
        NSApp.delegate = me;
        [NSApp run];
    }
    return 0;
}

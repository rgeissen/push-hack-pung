// Pung inside an iPad's process (docs/PUNG-IOS.md): the Pung Rack's AUv3 extension and the Pung app each start Pung
// once (libpung.a, PungRun) with a data folder of their own in the App Group's container, so two Pungs running at once
// never write the same state; what a player keeps (presets, stacks, racks, samples, collections, which strips an instrument shows) is one place for both.
import Foundation

enum PungEngine {
    private static var started = false

    static var group: URL {
        let fm = FileManager.default
        return fm.containerURL(forSecurityApplicationGroupIdentifier: "group.live.pung")
            ?? fm.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
    }

    /// what the player keeps, shared by every Pung of this iPad: <group>/Pung/<name>, linked into a Pung's own folder
    static let shared = ["presets", "stacks", "racks", "samples", "collections", "views"]

    /// starts Pung once in this process. data: its folder's name in the group (the extension's "Pung", the app's
    /// "PungApp"); appBundle: the Pung app's bundle (its modules and Frameworks); port: Pung's number, which opens no
    /// port for the page (pung://, PungScheme.swift) and gives the peers theirs (+2); offline: Pung calls nothing and
    /// nobody (the extension: the app synchronizes for it); playsDefaultRack: this process plays Pung's own rack (the
    /// app, through the iPad's output), where the extension plays one rack per instance instead.
    static func start(data name: String, appBundle: URL, port p: Int, offline: Bool, playsDefaultRack: Bool) {
        if started { return }
        started = true
        let fm = FileManager.default
        let keep = group.appendingPathComponent("Pung", isDirectory: true)
        let data = group.appendingPathComponent(name, isDirectory: true)
        try? fm.createDirectory(at: data, withIntermediateDirectories: true)
        for s in shared {
            let real = keep.appendingPathComponent(s, isDirectory: true)
            try? fm.createDirectory(at: real, withIntermediateDirectories: true)
            if name != "Pung" {
                let link = data.appendingPathComponent(s)
                if (try? fm.destinationOfSymbolicLink(atPath: link.path)) == nil {
                    // (what an earlier build kept in a folder of its own there: moved over, the shared one's own going first)
                    for f in (try? fm.contentsOfDirectory(atPath: link.path)) ?? [] {
                        try? fm.moveItem(at: link.appendingPathComponent(f), to: real.appendingPathComponent(f))
                    }
                    try? fm.removeItem(at: link)
                    try? fm.createSymbolicLink(at: link, withDestinationURL: real)
                }
            }
        }
        if playsDefaultRack && !fm.fileExists(atPath: data.appendingPathComponent("rack.json").path) {
            try? "the Pung Rack on an iPad plays from the start\n".write(to: data.appendingPathComponent("rack-on"),
                                                                        atomically: true, encoding: .utf8)
        }
        let config = data.appendingPathComponent("hack.json")
        try? "{\"id\":\"pung\",\"name\":\"Pung\",\"port\":\(p)}".write(to: config, atomically: true, encoding: .utf8)
        let modules = appBundle.appendingPathComponent("modules").path
        let sock = (NSTemporaryDirectory() as NSString).appendingPathComponent("d.sock")
        // what the chain host and the instruments print (C's stdout and stderr) into Pung's log: an iPad keeps neither
        let logPath = data.appendingPathComponent("pung.log").path
        let fd = open(logPath, O_WRONLY | O_APPEND | O_CREAT, 0o644)
        if fd >= 0 { fflush(stdout); dup2(fd, 1); dup2(fd, 2); close(fd); setvbuf(stdout, nil, _IOLBF, 0) }
        setenv("PUNG_DATA", data.path, 1)
        // the instruments' libraries: the app's Frameworks (src/iosdl.h; they run from a mirror in the App Group)
        setenv("PUNG_FRAMEWORKS", appBundle.appendingPathComponent("Frameworks").path, 1)
        setenv("PUNG_NO_SUPERVISOR", "1", 1)
        let args = (["-config", config.path, "-modules", modules, "-data", data.path, "-presets", "", "-socket", sock,
                     "-log", logPath] + (offline ? ["-offline"] : [])).joined(separator: "\u{1f}")
        args.withCString { PungRun(UnsafeMutablePointer(mutating: $0)) }
    }
}

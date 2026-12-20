// Pung's own picture on an iPad (the mockups of 2026-12-20, "Pung on iPad: identity"): the logo and its mark drawn from
// their geometry, never a picture (site/brand/make.py; the big logo of site/build.py biglogo(), viewBox 0 -250 2770
// 958), and the dot's ride exactly as pung.live's front page plays it (site/ride.js PungRide, ported line by line: the
// same way, the same speeds, the same twist on the P). One Pung: the Push shows this ride as it starts, the installer
// and pung.live show it; the app shows it once per new Pung (LaunchRide), and the mark's dot is alive in the rail
// (PungMark): it turns down the P's bowl with the master level as a hand turns an encoder, rides while Pung works, and
// dims when the player's other Pungs are out of reach. Never a sound: the first sound is the player's.
import SwiftUI
import UIKit

/// the logo's inks: the brand's own (site/brand: P #ff8a1f / #d6600a, dot #4fcbe6 / #08809f, word #eeece7 / #15171a)
enum PungInk {
    private static func pair(_ dark: UInt32, _ light: UInt32) -> Color {
        Color(UIColor { $0.userInterfaceStyle == .dark ? UIColor(hex: dark) : UIColor(hex: light) })
    }
    static let p = pair(0xff8a1f, 0xd6600a)
    static let dot = pair(0x4fcbe6, 0x08809f)
    static let word = pair(0xeeece7, 0x15171a)
}

/// an SVG path of the brand's files (absolute M L H V C Q Z only: all the logo uses), as a CGPath and, for the ride, a
/// way that answers "where after this length" as SVG's getPointAtLength does
struct BrandPath {
    let cg: CGPath
    private var pts: [CGPoint] = []
    private var len: [CGFloat] = []
    var length: CGFloat { len.last ?? 0 }

    init(_ d: String) {
        let p = CGMutablePath()
        var toks = [String]()
        var cur = ""
        for ch in d {
            if ch.isLetter { if !cur.isEmpty { toks.append(cur); cur = "" }; toks.append(String(ch)) }
            else if ch == " " || ch == "," { if !cur.isEmpty { toks.append(cur); cur = "" } }
            else if ch == "-" && !cur.isEmpty && !cur.hasSuffix("e") { toks.append(cur); cur = "-" }
            else { cur.append(ch) }
        }
        if !cur.isEmpty { toks.append(cur) }
        var i = 0, cmd = "M"
        var at = CGPoint.zero, start = CGPoint.zero
        func n() -> CGFloat { defer { i += 1 }; return CGFloat(Double(toks[i]) ?? 0) }
        var poly: [CGPoint] = []
        func flat(_ f: (CGFloat) -> CGPoint, _ steps: Int) { for s in 1...steps { poly.append(f(CGFloat(s) / CGFloat(steps))) } }
        while i < toks.count {
            if toks[i].first!.isLetter { cmd = toks[i]; i += 1; if cmd == "Z" { p.closeSubpath(); poly.append(start); at = start; continue } }
            switch cmd {
            case "M": at = CGPoint(x: n(), y: n()); start = at; p.move(to: at); poly.append(at); cmd = "L"
            case "L": at = CGPoint(x: n(), y: n()); p.addLine(to: at); poly.append(at)
            case "H": at = CGPoint(x: n(), y: at.y); p.addLine(to: at); poly.append(at)
            case "V": at = CGPoint(x: at.x, y: n()); p.addLine(to: at); poly.append(at)
            case "C":
                let a = at, c1 = CGPoint(x: n(), y: n()), c2 = CGPoint(x: n(), y: n()), e = CGPoint(x: n(), y: n())
                p.addCurve(to: e, control1: c1, control2: c2)
                flat({ t in let u = 1 - t
                    return CGPoint(x: u*u*u*a.x + 3*u*u*t*c1.x + 3*u*t*t*c2.x + t*t*t*e.x,
                                   y: u*u*u*a.y + 3*u*u*t*c1.y + 3*u*t*t*c2.y + t*t*t*e.y) }, 64)
                at = e
            case "Q":
                let a = at, c = CGPoint(x: n(), y: n()), e = CGPoint(x: n(), y: n())
                p.addQuadCurve(to: e, control: c)
                flat({ t in let u = 1 - t
                    return CGPoint(x: u*u*a.x + 2*u*t*c.x + t*t*e.x, y: u*u*a.y + 2*u*t*c.y + t*t*e.y) }, 48)
                at = e
            default: i += 1
            }
        }
        cg = p
        pts = poly
        var acc: CGFloat = 0
        len = poly.indices.map { k in if k > 0 { acc += hypot(poly[k].x - poly[k-1].x, poly[k].y - poly[k-1].y) }; return acc }
    }

    /// the point this far along (SVG's getPointAtLength)
    func point(at s: CGFloat) -> CGPoint {
        guard pts.count > 1 else { return pts.first ?? .zero }
        let s = min(max(0, s), length)
        var lo = 0, hi = len.count - 1
        while hi - lo > 1 { let m = (lo + hi) / 2; if len[m] <= s { lo = m } else { hi = m } }
        let q = (s - len[lo]) / max(1e-9, len[hi] - len[lo])
        return CGPoint(x: pts[lo].x + (pts[hi].x - pts[lo].x) * q, y: pts[lo].y + (pts[hi].y - pts[lo].y) * q)
    }
}

/// the logo's geometry, in the big logo's units (viewBox 0 -250 2770 958; the mark's own units scaled by S and moved)
enum PungGeometry {
    static let S: CGFloat = 11.9304, MX: CGFloat = -187.9, MY: CGFloat = -44.7, UX: CGFloat = 524.1
    static func m(_ p: CGPoint) -> CGPoint { CGPoint(x: p.x * S + MX, y: p.y * S + MY) }
    /// the P, one stroke (the mark's units), and its width there
    static let p = BrandPath("M20 57 V8 H36 C55.5 8 55.5 34 36 34 H20")
    static let pStroke: CGFloat = 8.5
    /// the bowl the dot turns on, the twist's way (the mark's units; biglogo()'s #pride)
    static let bowl = BrandPath("M24 8 H36 C55.5 8 55.5 34 36 34 H24")
    /// U, N and G, filled (the logo's units, moved right by UX)
    static let ung = BrandPath("M362.978271484375 698.0Q274.95654296875 698.0 211.6051025390625 669.659423828125Q148.253662109375 641.31884765625 114.4130859375 581.159423828125Q80.572509765625 521.0 80.572509765625 428.04345703125V0.0H185.8441162109375V433.934814453125Q185.8441162109375 520.5181884765625 232.289794921875 564.3153076171875Q278.7354736328125 608.1124267578125 362.978271484375 608.1124267578125Q448.210205078125 608.1124267578125 496.15045166015625 564.3153076171875Q544.0906982421875 520.5181884765625 544.0906982421875 433.934814453125V0.0H648.702880859375V428.04345703125Q648.702880859375 521.0 614.3623046875 581.159423828125Q580.021728515625 641.31884765625 516.1757202148438 669.659423828125Q452.3297119140625 698.0 362.978271484375 698.0Z M842.253662109375 686.0V0.0H943.5035400390625L1264.8587646484375 438.630615234375Q1270.1884765625 444.9603271484375 1277.847900390625 456.28460693359375Q1285.50732421875 467.60888671875 1292.826171875 478.927734375Q1300.14501953125 490.24658203125 1304.123291015625 497.8951416015625H1308.7935791015625Q1308.7935791015625 482.5762939453125 1308.7935791015625 467.927734375Q1308.7935791015625 453.2791748046875 1308.7935791015625 438.630615234375V0.0H1410.384033203125V686.0H1313.760986328125L988.76806640625 240.7425537109375Q981.0977783203125 229.731689453125 968.4546508789062 210.41827392578125Q955.8115234375 191.1048583984375 948.514404296875 180.1483154296875H943.8441162109375Q943.8441162109375 195.1265869140625 943.8441162109375 210.11029052734375Q943.8441162109375 225.093994140625 943.8441162109375 240.7425537109375V686.0Z M1916.9456787109375 698.0Q1753.0 698 1665.9891357421875 611.5108642578125Q1578.978271484375 525.021728515625 1578.978271484375 343.0Q1578.978271484375 223.978271484375 1619.4891357421875 145.31341552734375Q1660.0 66.6485595703125 1738.0054321289062 27.32427978515625Q1816.0108642578125 -12.0 1927.9891357421875 -12.0Q1996.297119140625 -12.0 2053.6376953125 3.16485595703125Q2110.978271484375 18.3297119140625 2153.5 48.8297119140625Q2196.021728515625 79.3297119140625 2219.2083129882812 125.3297119140625Q2242.3948974609375 171.3297119140625 2242.3948974609375 234.0H2135.1015625Q2135.1015625 193.0869140625 2119.28271484375 163.46551513671875Q2103.4638671875 133.8441162109375 2075.326171875 114.53070068359375Q2047.1884765625 95.21728515625 2009.9022216796875 86.3875732421875Q1972.615966796875 77.557861328125 1930.0108642578125 77.557861328125Q1871.7137451171875 77.557861328125 1826.4220581054688 92.55242919921875Q1781.13037109375 107.5469970703125 1750.1683959960938 139.0252685546875Q1719.2064208984375 170.5035400390625 1703.3984375 218.62493896484375Q1687.5904541015625 266.746337890625 1687.5904541015625 333.0V354.0Q1687.5904541015625 443.9022216796875 1714.3821411132812 500.1884765625Q1741.173828125 556.4747314453125 1793.1140747070312 582.4584350585938Q1845.0543212890625 608.442138671875 1919.3297119140625 608.442138671875Q1991.1884765625 608.442138671875 2039.4801635742188 587.804443359375Q2087.7718505859375 567.166748046875 2112.6124267578125 525.7427978515625Q2137.4530029296875 484.31884765625 2137.4530029296875 422.44921875V411.49267578125H1901.9674072265625V323.275390625H2242.724609375V686.0H2165.2210693359375L2154.8804931640625 602.4166259765625Q2127.1884765625 635.7137451171875 2090.8804931640625 656.8623046875Q2054.572509765625 678.0108642578125 2011.0996704101562 688.0054321289062Q1967.6268310546875 698.0 1916.9456787109375 698.0Z")
    /// where the dot rests, and its size and the gap round it (the logo's units)
    static let rest = CGPoint(x: 372.8, y: 99.7)
    static let dotR: CGFloat = 65.6, gapR: CGFloat = 97.8
    /// the drawing's box (the room above the letters is the ride's)
    static let box = CGRect(x: 0, y: -250, width: 2770, height: 958)
    /// the letters alone, for the logo where nothing rides (the rail's head)
    static let still = CGRect(x: 0, y: -12, width: 2770, height: 722)
    /// where the bowl's way puts the dot at rest (site/ride.js REST_AT)
    static let restAt: CGFloat = 0.345
}

/// the ride, as site/ride.js plays it: the dot comes to be in the G, rides each letter and hops to the next (a ball on a
/// track: slower the higher it is), lands in its place on the P's bowl and turns down it and back, as a hand turns an
/// encoder and lets it come back
struct PungRide {
    struct Frame { let at: CGPoint; let r: CGFloat; let gap: CGFloat }
    private let way: BrandPath
    private var P: [CGPoint] = []
    private var T: [Double] = []
    let run: Double
    static let IN = 0.35, TWIST = 1.55
    var duration: Double { Self.IN + run + Self.TWIST }
    var landing: Double { Self.IN + run }

    init() {
        let UX = PungGeometry.UX, R = PungGeometry.rest
        func gx(_ x: CGFloat) -> String { String(format: "%.1f", UX + x) }
        let d = ["M \(gx(1960)) 367", "H \(gx(2190))",
                 "V 500", "C \(gx(2190)) 600 \(gx(2080)) 653 \(gx(1911)) 653",
                 "C \(gx(1740)) 653 \(gx(1633)) 540 \(gx(1633)) 343",
                 "C \(gx(1633)) 40 \(gx(1560)) -170 \(gx(1480)) -170",
                 "C \(gx(1400)) -170 \(gx(1360)) -80 \(gx(1360)) 40",
                 "V 600", "Q \(gx(1360)) 650 \(gx(1325)) 608",
                 "L \(gx(915)) 78",
                 "C \(gx(840)) -20 \(gx(770)) -170 \(gx(690)) -170",
                 "C \(gx(630)) -170 \(gx(596.5)) -80 \(gx(596.5)) 40",
                 "V 430", "C \(gx(596.5)) 590 \(gx(500)) 653 \(gx(363)) 653",
                 "C \(gx(226)) 653 \(gx(133.5)) 590 \(gx(133.5)) 430", "V 60",
                 "C \(gx(133.5)) -150 \(R.x + 150) -220 \(R.x + 60) -120",
                 "Q \(R.x + 10) -40 \(R.x) \(R.y)"].joined(separator: " ")
        way = BrandPath(d)
        let L = way.length, N = Int((L / 6).rounded(.up))
        let TOP: Double = -170, V0: Double = 620, G: Double = 6200
        var t = 0.0
        P.reserveCapacity(N + 1); T.reserveCapacity(N + 1)
        for i in 0...N {
            let p = way.point(at: L * CGFloat(i) / CGFloat(N))
            if i > 0 {
                let y = Double(P[i - 1].y + p.y) / 2, s = Double(L) * Double(i - 1) / Double(N)
                var v = (V0 * V0 + 2 * G * max(0, y - TOP)).squareRoot()
                v *= min(1, 0.25 + s / 360)                    // it sets off gently
                t += Double(L) / Double(N) / v
            }
            P.append(p); T.append(t)
        }
        run = t
    }

    private static func inOut(_ u: Double) -> Double { u < 0.5 ? 4 * u * u * u : 1 - pow(-2 * u + 2, 3) / 2 }
    private static func out(_ u: Double) -> Double { 1 - pow(1 - u, 3) }
    /// after landing: down the bowl with what it landed with, and back up to where it rests
    private static let turn: [(Double, Double, (Double) -> Double)] = [(0, 0.345, inOut), (0.6, 0.9, out), (0.74, 0.9, inOut), (1.5, 0.345, inOut), (TWIST, 0.345, inOut)]
    private static func turned(_ s: Double) -> Double {
        for i in 1..<turn.count where s <= turn[i].0 {
            let (t0, f0, _) = turn[i - 1], (t1, f1, how) = turn[i]
            return f0 + (f1 - f0) * how((s - t0) / max(1e-9, t1 - t0))
        }
        return 0.345
    }

    /// where the dot is this long after the ride began (after its end: at rest)
    func frame(_ time: Double) -> Frame {
        let r = PungGeometry.dotR, gap = PungGeometry.gapR
        if time <= Self.IN {
            var k = max(0, time / Self.IN); k = 1 - pow(1 - k, 3)
            return Frame(at: P[0], r: r * k, gap: gap * k)
        }
        if time < Self.IN + run {
            let tt = time - Self.IN
            var lo = 0, hi = T.count - 1
            while hi - lo > 1 { let m = (lo + hi) / 2; if T[m] <= tt { lo = m } else { hi = m } }
            let q = CGFloat((tt - T[lo]) / max(1e-9, T[hi] - T[lo]))
            return Frame(at: CGPoint(x: P[lo].x + (P[hi].x - P[lo].x) * q, y: P[lo].y + (P[hi].y - P[lo].y) * q), r: r, gap: gap)
        }
        if time < duration {
            let b = PungGeometry.bowl
            return Frame(at: PungGeometry.m(b.point(at: b.length * CGFloat(Self.turned(time - Self.IN - run)))), r: r, gap: gap)
        }
        return Frame(at: PungGeometry.rest, r: r, gap: gap)
    }

    static let shared = PungRide()
}

/// the logo (the P, U N G, the dot in its gap), drawn into a rect of the logo's own units; `dot` is where the dot is
struct PungLogoDrawing {
    var dot: PungRide.Frame = .init(at: PungGeometry.rest, r: PungGeometry.dotR, gap: PungGeometry.gapR)
    var box = PungGeometry.box
    var dotOpacity: Double = 1

    func draw(_ ctx: inout GraphicsContext, in size: CGSize, inks: (p: Color, word: Color, dot: Color)) {
        let k = min(size.width / box.width, size.height / box.height)
        let ox = (size.width - box.width * k) / 2 - box.minX * k, oy = (size.height - box.height * k) / 2 - box.minY * k
        let t = CGAffineTransform(a: k, b: 0, c: 0, d: k, tx: ox, ty: oy)
        ctx.drawLayer { l in
            let mk = CGAffineTransform(a: PungGeometry.S, b: 0, c: 0, d: PungGeometry.S, tx: PungGeometry.MX, ty: PungGeometry.MY).concatenating(t)
            l.stroke(Path(PungGeometry.p.cg).applying(mk), with: .color(inks.p),
                     style: StrokeStyle(lineWidth: PungGeometry.pStroke * PungGeometry.S * k, lineCap: .round, lineJoin: .round))
            l.fill(Path(PungGeometry.ung.cg).applying(CGAffineTransform(translationX: PungGeometry.UX, y: 0).concatenating(t)), with: .color(inks.word))
            if dot.gap > 0.5 {
                l.blendMode = .destinationOut
                let g = dot.gap * k, c = dot.at.applying(t)
                l.fill(Path(ellipseIn: CGRect(x: c.x - g, y: c.y - g, width: 2 * g, height: 2 * g)), with: .color(.black))
            }
        }
        if dot.r > 0.5 {
            let r = dot.r * k, c = dot.at.applying(t)
            ctx.fill(Path(ellipseIn: CGRect(x: c.x - r, y: c.y - r, width: 2 * r, height: 2 * r)), with: .color(inks.dot.opacity(dotOpacity)))
        }
    }
}

/// the big logo, riding (`playing` from a moment) or at rest; where motion is turned down it stands as drawn
struct PungRideLogo: View {
    /// when the ride began (nil: at rest)
    var began: Date?
    var box = PungGeometry.box
    var players = true
    @Environment(\.accessibilityReduceMotion) private var still

    var body: some View {
        TimelineView(.animation(minimumInterval: nil, paused: began == nil || still)) { tl in
            Canvas { ctx, size in
                let t = began.map { tl.date.timeIntervalSince($0) } ?? .infinity
                var d = PungLogoDrawing(box: box)
                if !still, t.isFinite { d.dot = PungRide.shared.frame(t) }
                d.draw(&ctx, in: size, inks: players ? (PungInk.p, PungInk.word, PungInk.dot) : (PungInk.dot, PungInk.word, PungInk.p))
            }
        }
        .aspectRatio(box.width / box.height, contentMode: .fit)
        .accessibilityElement()
        .accessibilityLabel("Pung")
        .accessibilityAddTraits(.isImage)
    }
}

/// the mark (the P and its dot) at any size: below 24 points the small mark's heavier stroke and bigger dot, so it never
/// goes to mush (site/brand/pung-mark-small.svg). Its dot is alive: `turn` (0..1) turns it down the bowl from where it
/// rests, as the master level does; `working` rides it down and back while Pung works; `dim` when out of reach.
struct PungMark: View {
    var size: CGFloat = 28
    var turn: Double = 0
    var working = false
    var dim = false
    @Environment(\.accessibilityReduceMotion) private var still

    var body: some View {
        TimelineView(.animation(minimumInterval: 1.0 / 30, paused: !working)) { tl in
            Canvas { ctx, sz in
                let small = size < 24
                // the mark's own units (viewBox 3.3 0 64 64)
                let k = min(sz.width, sz.height) / 64, ox = (sz.width - 64 * k) / 2 - 3.3 * k, oy = (sz.height - 64 * k) / 2
                let t = CGAffineTransform(a: k, b: 0, c: 0, d: k, tx: ox, ty: oy)
                // where on the bowl: at rest 0.345 (its shoulder), turned down by the level, riding while Pung works
                var f = PungGeometry.restAt + (0.9 - PungGeometry.restAt) * CGFloat(min(1, max(0, turn)))
                var alpha = dim ? 0.35 : 1.0
                if working {
                    let s = tl.date.timeIntervalSinceReferenceDate
                    if still { alpha = 0.55 + 0.45 * (0.5 + 0.5 * cos(s * 2 * .pi / 1.6)) }
                    else { let u = 0.5 - 0.5 * cos(s * 2 * .pi / 1.6); f = PungGeometry.restAt + (0.9 - PungGeometry.restAt) * CGFloat(u) }
                }
                let b = PungGeometry.bowl
                // the rest point of the mark's own files is (47.0, 12.1); the bowl's way at 0.345 is a hair off it: moved there
                let at0 = b.point(at: b.length * PungGeometry.restAt)
                let at = b.point(at: b.length * f).applying(CGAffineTransform(translationX: 47.0 - at0.x, y: 12.1 - at0.y)).applying(t)
                let gap = (small ? 10.5 : 8.2) * k, r = (small ? 8 : 5.5) * k
                ctx.drawLayer { l in
                    l.stroke(Path(PungGeometry.p.cg).applying(t), with: .color(PungInk.p),
                             style: StrokeStyle(lineWidth: (small ? 10 : 8.5) * k, lineCap: .round, lineJoin: .round))
                    l.blendMode = .destinationOut
                    l.fill(Path(ellipseIn: CGRect(x: at.x - gap, y: at.y - gap, width: 2 * gap, height: 2 * gap)), with: .color(.black))
                }
                ctx.fill(Path(ellipseIn: CGRect(x: at.x - r, y: at.y - r, width: 2 * r, height: 2 * r)), with: .color(PungInk.dot.opacity(alpha)))
            }
        }
        .frame(width: size, height: size)
        .animation(.easeOut(duration: 0.12), value: turn)
        .accessibilityHidden(true)
    }
}

/// a wait in Pung's own motion, where iOS would spin: the small mark with its dot riding, and what it waits for
struct PungWait: View {
    var size: CGFloat = 18
    var body: some View { PungMark(size: size, working: true) }
}

/// the logo for a bar or a rail (the letters alone, no room above for a ride), its dot alive as the mark's is
struct PungRailLogo: View {
    var turn: Double = 0
    var working = false
    var dim = false
    @Environment(\.accessibilityReduceMotion) private var still

    var body: some View {
        TimelineView(.animation(minimumInterval: 1.0 / 30, paused: !working)) { tl in
            Canvas { ctx, size in
                var f = PungGeometry.restAt + (0.9 - PungGeometry.restAt) * CGFloat(min(1, max(0, turn)))
                var alpha = dim ? 0.35 : 1.0
                if working {
                    let s = tl.date.timeIntervalSinceReferenceDate
                    if still { alpha = 0.55 + 0.45 * (0.5 + 0.5 * cos(s * 2 * .pi / 1.6)) }
                    else { f = PungGeometry.restAt + (0.9 - PungGeometry.restAt) * CGFloat(0.5 - 0.5 * cos(s * 2 * .pi / 1.6)) }
                }
                let b = PungGeometry.bowl
                let p0 = PungGeometry.m(b.point(at: b.length * PungGeometry.restAt)), p = PungGeometry.m(b.point(at: b.length * f))
                let at = CGPoint(x: p.x + PungGeometry.rest.x - p0.x, y: p.y + PungGeometry.rest.y - p0.y)
                var d = PungLogoDrawing(dot: .init(at: at, r: PungGeometry.dotR, gap: PungGeometry.gapR), box: PungGeometry.still)
                d.dotOpacity = alpha
                d.draw(&ctx, in: size, inks: (PungInk.p, PungInk.word, PungInk.dot))
            }
        }
        .aspectRatio(PungGeometry.still.width / PungGeometry.still.height, contentMode: .fit)
        .accessibilityHidden(true)
    }
}

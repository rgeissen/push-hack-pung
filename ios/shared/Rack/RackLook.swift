// The Pung Rack's look on an iPad: Pung's own colours (src/web/app.css, the mockups of 2026-12-20), light and dark as
// the iPad is set; an instrument's screen stays dark in both, as every picture of one does (CLAUDE.md). The three kinds
// keep their colours everywhere: Sound orange, Audio FX green, MIDI FX violet; live signals cyan; Pung's modulation
// magenta. Every colour that carries words holds 4.5 to 1 or more on every ground it stands on, in both looks (checked
// by Apple's accessibility audit in ios/rack-uitests; the light accents are darker than the dark ones for that).
import SwiftUI
import UIKit

enum RackLook {
    private static func pair(_ dark: UInt32, _ light: UInt32) -> Color {
        Color(UIColor { $0.userInterfaceStyle == .dark ? UIColor(hex: dark) : UIColor(hex: light) })
    }
    static let ground = pair(0x0b0c0d, 0xf6f5f2)
    static let panel = pair(0x121416, 0xffffff)
    static let raise = pair(0x181b1e, 0xefeee9)
    static let raise2 = pair(0x1f2327, 0xe6e4de)
    static let line = pair(0x2a2f34, 0xdcd9d2)
    static let line2 = pair(0x3a4047, 0xc8c4bb)
    static let fg = pair(0xeceef0, 0x17181a)
    static let muted = pair(0x8b929b, 0x595d63)
    static let soft = pair(0xc3c8ce, 0x3d4146)
    static let sound = pair(0xff8a1f, 0x9a4703)
    static let soundInk = pair(0xffb36b, 0x8f4203)
    static let soundBack = pair(0x1f1710, 0xfff1e3)
    static let midi = pair(0xa391ff, 0x5a43cc)
    static let audio = pair(0x33d1a4, 0x0a6e52)
    static let live = pair(0x3cc8e6, 0x0a6579)
    static let warn = pair(0xff5a4e, 0xa8271d)
    static let screen = Color(UIColor(hex: 0x0b0c0d))
    /// words on an orange fill (a switch that is on)
    static let onSound = pair(0x1a0e02, 0xffffff)

    /// words on a cyan fill (Solo on)
    static let onLive = pair(0x04161b, 0xffffff)
    /// the level meters' top, where a chain comes near its limit
    static let hot = pair(0xf2c94c, 0x7a5700)

    /// a chain's own hue, for its band on the keyboard and its note dots (the Rack overview, the owner's choice of
    /// 2026-12-20): eight, then again; the first is the Sound's orange
    private static let hues: [Color] = [pair(0xff8a1f, 0x9a4703), pair(0x3cc8e6, 0x0a6579), pair(0xa391ff, 0x5a43cc),
                                        pair(0x33d1a4, 0x0a6e52), pair(0xf2c94c, 0x7a5700), pair(0x6ea8ff, 0x2a56b4),
                                        pair(0xff7a7a, 0xa8271d), pair(0x9be15d, 0x3f6e12)]
    static func hue(_ i: Int) -> Color { hues[((i % hues.count) + hues.count) % hues.count] }

    static func kind(_ k: String) -> Color { k == "midi_fx" ? midi : k == "audio_fx" ? audio : sound }
    static func kindTitle(_ k: String) -> String { RackKind(rawValue: k)?.title ?? k }
}

extension UIColor {
    convenience init(hex: UInt32) {
        self.init(red: CGFloat((hex >> 16) & 0xff) / 255, green: CGFloat((hex >> 8) & 0xff) / 255,
                  blue: CGFloat(hex & 0xff) / 255, alpha: 1)
    }
}

/// a level meter: two thin bars in their track, as the mockups have it (the rack has one level per chain: both show it)
struct RackMeter: View {
    let level: Double
    var height: CGFloat = 30
    var body: some View {
        let h = CGFloat(min(1, sqrt(max(0, level)))) * height
        HStack(alignment: .bottom, spacing: 2) {
            ForEach(0..<2, id: \.self) { _ in
                ZStack(alignment: .bottom) {
                    RoundedRectangle(cornerRadius: 1.5).fill(RackLook.line.opacity(0.45))   // (faint at rest: not a handle)
                    RoundedRectangle(cornerRadius: 1.5).fill(RackLook.live).frame(height: h)
                }
                .frame(width: 3, height: height)
            }
        }
        .frame(height: height, alignment: .bottom)
        .animation(.linear(duration: 0.08), value: h)
        .accessibilityHidden(true)
    }
}

/// a coloured dot for a kind
struct KindDot: View {
    let kind: String
    var body: some View { Circle().fill(RackLook.kind(kind)).frame(width: 7, height: 7).accessibilityHidden(true) }
}

/// a slider with a detent: a haptic tick and a little pull where it passes its centre value (0 dB, the middle), and a
/// double tap puts it back there
struct DetentSlider: View {
    @Binding var value: Double
    let range: ClosedRange<Double>
    let detent: Double
    let label: String
    let text: (Double) -> String
    /// every value under the finger, as it moves (the owner, 2026-12-29: the level changed only once the slider was let go)
    var onSlide: (Double) -> Void = { _ in }
    var onCommit: (Double) -> Void

    @State private var dragging = false
    private let tick = UISelectionFeedbackGenerator()

    var body: some View {
        Slider(value: Binding(get: { value }, set: { nv in
            let near = abs(nv - detent) < (range.upperBound - range.lowerBound) * 0.015
            let v = near ? detent : nv
            if (value - detent).sign != (v - detent).sign || (v == detent && value != detent) { tick.selectionChanged() }
            value = v
            if dragging { onSlide(v) }
        }), in: range, onEditingChanged: { editing in
            dragging = editing
            if editing { onSlide(value) } else { onCommit(value) }
        })
        .tint(RackLook.sound)
        .onTapGesture(count: 2) { value = detent; tick.selectionChanged(); onCommit(detent) }
        .accessibilityLabel(label)
        .accessibilityValue(text(value))
    }
}

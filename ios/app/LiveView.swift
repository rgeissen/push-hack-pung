// Live in the Pung app on an iPad (RackLive.swift says why and how): each Pung Rack open in a host, what it holds and
// whether it sounds, read from the notes the plugin keeps. Nothing here reaches into a host: the rack is played and
// changed in the host's own window. The app's own Rack is under Rack.
import SwiftUI

struct LiveView: View {
    @State private var notes: [LiveNote] = []
    @State private var now = Date()
    let openRack: () -> Void

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                VStack(alignment: .leading, spacing: 6) {
                    Text("LIVE").font(.caption.monospaced().weight(.semibold)).foregroundStyle(RackLook.soundInk)
                    Text(notes.isEmpty ? "Nothing open in a host" : notes.count == 1 ? "One Pung Rack in a host"
                                                                            : "\(notes.count) Pung Racks in hosts")
                        .font(.largeTitle.weight(.heavy)).fixedSize(horizontal: false, vertical: true)
                    Text("Every Pung Rack open in an app on this iPad, as it plays now. Each is played and changed in its host's own window.")
                        .font(.body).foregroundStyle(RackLook.soft).fixedSize(horizontal: false, vertical: true)
                }
                if notes.isEmpty { howTo } else {
                    ForEach(notes) { n in card(n) }
                }
                Button(action: openRack) {
                    Label("This app's own Rack", systemImage: SectionRail.rackSymbol).font(.headline).frame(minHeight: 36)
                }
                .buttonStyle(.bordered).tint(RackLook.sound)
                .accessibilityHint("Plays here, without a host")
            }
            .padding(.horizontal, 28).padding(.vertical, 24)
            .frame(maxWidth: 820, alignment: .leading)
            .frame(maxWidth: .infinity)
        }
        .background(RackLook.ground)
        .task {
            while !Task.isCancelled {
                let n = await Task.detached(priority: .utility) { LiveNotes.read() }.value
                if n != notes { withAnimation(.snappy(duration: 0.2)) { notes = n } }
                now = Date()
                try? await Task.sleep(nanoseconds: 1_000_000_000)
            }
        }
    }

    private var howTo: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Open the Pung Rack in a music app").font(.headline)
            step(1, "In GarageBand, add an instrument track from Audio Unit Extensions; in AUM, add an instrument. Choose Pung Rack.")
            step(2, "Give it its instruments in its window, as here under Rack. Each Pung Rack in a host is a rack of its own, kept in that host's project.")
            step(3, "It shows here while it is open, with what it holds and which of its chains sound.")
        }
        .padding(20)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(RoundedRectangle(cornerRadius: 14).strokeBorder(RackLook.line2, style: StrokeStyle(lineWidth: 1.5, dash: [6, 5])))
    }

    private func step(_ n: Int, _ s: String) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 10) {
            Text("\(n).").font(.body.monospaced().weight(.semibold)).foregroundStyle(RackLook.soundInk)
            Text(s).font(.body).foregroundStyle(RackLook.fg).fixedSize(horizontal: false, vertical: true)
        }
        .accessibilityElement(children: .combine)
    }

    private func card(_ n: LiveNote) -> some View {
        let sounding = n.chains.filter { $0.meter > 0.01 && !$0.mute }.count
        return VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .firstTextBaseline) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(n.name).font(.title3.weight(.bold))
                    Text(opened(n)).font(.caption.monospaced()).foregroundStyle(RackLook.muted)
                }
                Spacer(minLength: 8)
                Label(sounding > 0 ? "Sounding" : "Quiet", systemImage: sounding > 0 ? "waveform" : "waveform.slash")
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(sounding > 0 ? RackLook.live : RackLook.muted)
            }
            if n.chains.isEmpty {
                Text("No chain yet").font(.subheadline).foregroundStyle(RackLook.muted)
            } else {
                VStack(spacing: 0) {
                    ForEach(Array(n.chains.enumerated()), id: \.offset) { i, c in
                        HStack(spacing: 10) {
                            Circle().fill(c.meter > 0.01 && !c.mute ? RackLook.hue(i) : RackLook.line2).frame(width: 8, height: 8)
                            Text(String(format: "%02d", i + 1)).font(.caption.monospaced()).foregroundStyle(RackLook.muted)
                            Text(c.name).font(.body.weight(.medium))
                            if let s = c.sound, s != c.name { Text(s).font(.subheadline).foregroundStyle(RackLook.soft) }
                            if c.sound == nil { Text("no instrument yet").font(.subheadline).foregroundStyle(RackLook.muted) }
                            Spacer(minLength: 8)
                            if c.mute { Text("muted").font(.caption.monospaced().weight(.semibold)).foregroundStyle(RackLook.soundInk) }
                            RackHMeter(level: c.mute ? 0 : c.meter).frame(width: 80)
                        }
                        .padding(.vertical, 8)
                        .accessibilityElement(children: .ignore)
                        .accessibilityLabel("\(c.name)\(c.sound.map { $0 != c.name ? ", " + $0 : "" } ?? ", no instrument yet")\(c.mute ? ", muted" : "")\(c.meter > 0.01 && !c.mute ? ", sounding" : "")")
                        if i < n.chains.count - 1 { RackLook.line.frame(height: 1) }
                    }
                }
            }
        }
        .padding(18)
        .background(RackLook.panel, in: RoundedRectangle(cornerRadius: 14))
        .overlay(RoundedRectangle(cornerRadius: 14).strokeBorder(RackLook.line))
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("live.rack")
    }

    private func opened(_ n: LiveNote) -> String {
        let m = Int(now.timeIntervalSince(n.since) / 60)
        let chains = n.chains.count == 1 ? "1 chain" : "\(n.chains.count) chains"
        return "in a host · \(chains) · " + (m < 1 ? "opened just now" : m < 60 ? "open \(m) min" : "open \(m / 60) h \(m % 60) min")
    }
}

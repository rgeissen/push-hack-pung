// The Pung app on an iPad (docs/PUNG-IOS.md): the Rack's door, as Pung.app is on a Mac. For now a page that says what
// it is; the Rack, Pung's page and the account come in the route's later steps.
import SwiftUI

@main
struct PungApp: App {
    var body: some Scene {
        WindowGroup {
            VStack(spacing: 12) {
                Text("Pung").font(.largeTitle.bold())
                Text("The Pung Rack is an Audio Unit: open AUM, Loopy Pro, Cubasis or GarageBand and add Pung Rack as an instrument.")
                    .multilineTextAlignment(.center).padding(.horizontal, 40)
            }
        }
    }
}

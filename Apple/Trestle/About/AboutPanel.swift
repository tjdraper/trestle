#if os(macOS)
import AppKit
import SwiftUI

/// The standard About panel, with the notices the licenses of the software in the app require: the
/// app's own, and those of the trestle command and the Claude adapter it carries.
@MainActor
enum AboutPanel {
    static func show() {
        // Built here rather than left to a Credits.rtf, whose text keeps a fixed color and turns
        // unreadable in dark mode.
        NSApp.orderFrontStandardAboutPanel(options: [.credits: NSAttributedString(string: notices, attributes: [
            .font: NSFont.systemFont(ofSize: NSFont.smallSystemFontSize),
            .foregroundColor: NSColor.secondaryLabelColor
        ])])
    }

    static var notices: String {
        [
            Bundle.main.url(forResource: "ThirdPartyNotices", withExtension: "txt"),
            Bundle.main.url(forResource: "RunnerThirdPartyNotices", withExtension: "txt"),
            Bundle.main.url(forResource: "ThirdPartyNotices", withExtension: "txt", subdirectory: "lines/claude")
        ]
        .compactMap { $0.flatMap { try? String(contentsOf: $0, encoding: .utf8) } }
        .joined(separator: "\n--\n\n")
    }
}

struct AboutMenu: Commands {
    var body: some Commands {
        CommandGroup(replacing: .appInfo) {
            Button("About Trestle", action: AboutPanel.show)
        }
    }
}
#endif

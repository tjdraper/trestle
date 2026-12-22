import SwiftUI

extension View {
    /// The controls over a session's tab, and over a new session's, so the tab bar below them stays
    /// where it is from one tab to the next. `widthChoice` is the window's own conversation width, or
    /// empty to follow the device's default.
    func sessionToolbar(status: SessionStatus = .none, widthChoice: Binding<String>) -> some View {
        modifier(SessionToolbar(status: status, widthChoice: widthChoice))
    }
}

private struct SessionToolbar: ViewModifier {
    let status: SessionStatus
    @Binding var widthChoice: String
    @AppStorage(TranscriptWidth.defaultKey) private var defaultWidth = TranscriptWidth.standard
    #if os(macOS)
    @Environment(SessionTabs.self) private var tabs
    @Environment(\.openWindow) private var openWindow
    #else
    /// Whether the window is wide enough for the width pills beside the title and the other
    /// controls, which a narrow one squeezes until they can't be read.
    @State private var fitsWidthPills = true
    @Environment(\.horizontalSizeClass) private var sizeClass
    #endif

    private var width: Binding<TranscriptWidth> {
        Binding(get: { TranscriptWidth(rawValue: widthChoice) ?? defaultWidth }, set: { widthChoice = $0.rawValue })
    }

    func body(content: Content) -> some View {
        content
            .toolbar { items }
            .focusedSceneValueInFront(\.transcriptWidth, $widthChoice)
            #if os(iOS)
            .onGeometryChange(for: Bool.self, of: { $0.size.width >= 760 }, action: { fitsWidthPills = $0 })
            #endif
    }

    @ToolbarContentBuilder private var items: some ToolbarContent {
        #if os(macOS)
        ToolbarItem(placement: .navigation) {
            Button("Show Dashboard", systemImage: "rectangle.stack") { tabs.showDashboard(with: openWindow) }
                .help("Show the dashboard (⌘0)")
        }
        #endif
        ToolbarItem(placement: .primaryAction) {
            WindowStatus(status: status)
        }
        .sharedBackgroundVisibility(.hidden)
        ToolbarItem(placement: .primaryAction) {
            NoticesButton()
        }
        #if os(macOS)
        ToolbarItem(placement: .primaryAction) {
            TranscriptWidthPills(width: width)
                .labelsHidden()
                .help("How wide the conversation runs in this window")
        }
        ToolbarItem(placement: .primaryAction) {
            TranscriptTextSizeControl()
        }
        #else
        // A compact width is narrower than any width there is to choose, and the quick
        // switcher's menu has the text size.
        if sizeClass != .compact {
            // Each its own pill, as on the Mac, rather than one glass shape around them all.
            ToolbarSpacer(.fixed, placement: .primaryAction)
            ToolbarItem(placement: .primaryAction) {
                if fitsWidthPills {
                    // Each segment at its own size, rather than spread across whatever room is left.
                    TranscriptWidthPills(width: width).labelsHidden().fixedSize()
                } else {
                    TranscriptWidthChoice(width: width)
                }
            }
            ToolbarSpacer(.fixed, placement: .primaryAction)
            ToolbarItem(placement: .primaryAction) {
                TranscriptTextSizeControl()
            }
        }
        #endif
    }
}

/// The session's status as a symbol, since the tab that shows it is hidden when the window has
/// only one.
private struct WindowStatus: View {
    let status: SessionStatus

    var body: some View {
        Group {
            switch status {
            case .working:
                ProgressView().controlSize(.small)
            case .needsYou, .inTerminal, .problem, .unread:
                if let name = status.name {
                    Image(systemName: name.systemImage).foregroundStyle(status.color)
                }
            case .none:
                EmptyView()
            }
        }
        .help(status.name?.title ?? "")
        .accessibilityElement()
        .accessibilityLabel(status.name?.title ?? "")
    }
}

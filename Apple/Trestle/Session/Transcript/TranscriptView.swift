import SwiftUI
import WebKit

/// The transcript's web view, with the platform's appearance passed in and a button to jump to the
/// end while it's out of view.
struct TranscriptView: View {
    let bridge: TranscriptBridge
    let width: TranscriptWidth
    @Environment(\.colorScheme) private var colorScheme
    @AppStorage(TranscriptTextSize.key) private var textSize = TranscriptTextSize.standard

    var body: some View {
        TranscriptWebView(webView: bridge.webView)
            .overlay(alignment: .bottomTrailing) {
                if !bridge.isAtEnd {
                    Button("Jump to End", systemImage: "arrow.down") { bridge.scroll("end") }
                        .labelStyle(.iconOnly)
                        .font(.body.weight(.semibold))
                        .buttonStyle(.glass)
                        .buttonBorderShape(.circle)
                        .controlSize(.large)
                        .help("Jump to the end (⌘↓)")
                        .padding()
                }
            }
            .onAppear(perform: sendAppearance)
            .onChange(of: colorScheme, sendAppearance)
            .onChange(of: width, sendAppearance)
            .onChange(of: textSize, sendAppearance)
            #if os(macOS)
            // The accent color is the system's, and changes without the color scheme changing.
            .onReceive(NotificationCenter.default.publisher(for: NSColor.systemColorsDidChangeNotification)) { _ in
                sendAppearance()
            }
            #endif
    }

    private func sendAppearance() {
        bridge.setAppearance(TranscriptAppearance(colorScheme: colorScheme, width: width, textSize: textSize))
    }
}

#if os(macOS)
private struct TranscriptWebView: NSViewRepresentable {
    let webView: WKWebView

    func makeNSView(context _: Context) -> WKWebView { webView }
    func updateNSView(_: WKWebView, context _: Context) {
        // The bridge drives the page.
    }
}
#else
private struct TranscriptWebView: UIViewRepresentable {
    let webView: WKWebView

    func makeUIView(context _: Context) -> WKWebView { webView }
    func updateUIView(_: WKWebView, context _: Context) {
        // The bridge drives the page.
    }
}
#endif

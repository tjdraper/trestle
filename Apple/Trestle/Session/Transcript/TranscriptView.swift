import SwiftUI
import WebKit

/// The transcript's web view, with the platform's appearance passed in and a button to jump to the
/// end while it's out of view.
struct TranscriptView: View {
    let bridge: TranscriptBridge
    @Environment(\.colorScheme) private var colorScheme

    var body: some View {
        TranscriptWebView(webView: bridge.webView)
            .overlay(alignment: .bottomTrailing) {
                if !bridge.isAtEnd {
                    Button("Jump to End", systemImage: "arrow.down") { bridge.scroll("end") }
                        .labelStyle(.iconOnly)
                        .buttonBorderShape(.circle)
                        .controlSize(.large)
                        .help("Jump to the end (⌘↓)")
                        .padding()
                }
            }
            .onAppear { bridge.setAppearance(TranscriptAppearance(colorScheme: colorScheme)) }
            .onChange(of: colorScheme) { _, scheme in bridge.setAppearance(TranscriptAppearance(colorScheme: scheme)) }
            #if os(macOS)
            // The accent color is the system's, and changes without the color scheme changing.
            .onReceive(NotificationCenter.default.publisher(for: NSColor.systemColorsDidChangeNotification)) { _ in
                bridge.setAppearance(TranscriptAppearance(colorScheme: colorScheme))
            }
            #endif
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

import SwiftUI
import WebKit

/// The transcript's web view, with the platform's appearance passed in and a button to jump to the
/// end while it's out of view.
struct TranscriptView: View {
    let bridge: TranscriptBridge
    let width: TranscriptWidth
    /// How much of the transcript's foot something floats over.
    var bottomInset: CGFloat = 0
    @Environment(\.colorScheme) private var colorScheme
    @AppStorage(TranscriptTextSize.key) private var textSize = TranscriptTextSize.standard
    @AppStorage(CodeBlockWrapping.key) private var wrapsCode = false
    @State private var showsLoading = false

    var body: some View {
        #if os(macOS)
        let page = TranscriptWebView(webView: bridge.webView)
        #else
        let page = TranscriptWebView(webView: bridge.webView, bottomInset: bottomInset)
        #endif
        page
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
                        .padding(.bottom, bottomInset)
                }
            }
            .overlay {
                // The delay below can end just as the wait does, and turn the sign on after it.
                if showsLoading, bridge.isWaiting {
                    ProgressView("Loading…")
                        .padding()
                        .background(.regularMaterial, in: .rect(cornerRadius: 12))
                }
            }
            // Most sessions show before a person would notice, where a sign would only flicker.
            .task(id: bridge.isWaiting) {
                showsLoading = false
                guard bridge.isWaiting, (try? await Task.sleep(for: .milliseconds(400))) != nil else { return }
                showsLoading = true
            }
            .onAppear(perform: sendAppearance)
            .onChange(of: colorScheme, sendAppearance)
            .onChange(of: width, sendAppearance)
            .onChange(of: textSize, sendAppearance)
            .onChange(of: wrapsCode, sendAppearance)
            .onChange(of: bottomInset, sendAppearance)
            #if os(macOS)
            // The accent color is the system's, and changes without the color scheme changing.
            .onReceive(NotificationCenter.default.publisher(for: NSColor.systemColorsDidChangeNotification)) { _ in
                sendAppearance()
            }
            #endif
    }

    private func sendAppearance() {
        bridge.setAppearance(TranscriptAppearance(
            colorScheme: colorScheme, width: width, textSize: textSize, wrapsCode: wrapsCode, bottomInset: bottomInset
        ))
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
    let bottomInset: CGFloat

    func makeUIView(context _: Context) -> TranscriptHost { TranscriptHost() }

    func updateUIView(_ host: TranscriptHost, context _: Context) {
        host.bottomInset = bottomInset
        host.show(webView)
    }
}

/// Holds the transcript's web view, which the window keeps while the session's screen comes and
/// goes. A screen made again for the same session takes the web view while the old one is still
/// being taken down, and taking that down would pull the web view out of the new screen, so a host
/// on screen takes it back. A screen showing another session, as the quick switcher's, shows that
/// session's web view in place of the last one.
final class TranscriptHost: UIView, UIGestureRecognizerDelegate {
    /// How much of the foot the composer floats over.
    var bottomInset: CGFloat = 0
    private var webView: WKWebView?
    /// The host each web view belongs in: the newest one given it, or one on screen once that one
    /// has left, so two hosts on screen during a push don't take it from each other.
    private static let owners = NSMapTable<WKWebView, TranscriptHost>.weakToWeakObjects()

    override init(frame: CGRect) {
        super.init(frame: frame)
        let pan = UIPanGestureRecognizer(target: self, action: #selector(dragged))
        pan.cancelsTouchesInView = false
        pan.delegate = self
        addGestureRecognizer(pan)
    }

    @available(*, unavailable)
    required init?(coder _: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    /// Puts the keyboard away once a finger dragging the transcript down reaches the composer, as in
    /// Messages, so scrolling back to read while typing leaves it. The web view's own setting for it
    /// needs the page to scroll, and the transcript scrolls inside the page.
    @objc private func dragged(_ pan: UIPanGestureRecognizer) {
        guard pan.state == .changed, pan.translation(in: self).y > 0,
              pan.location(in: self).y > bounds.height - bottomInset + 16 else { return }
        window?.endEditing(true)
    }

    func gestureRecognizer(_: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith _: UIGestureRecognizer) -> Bool {
        true
    }

    func show(_ webView: WKWebView) {
        if self.webView !== webView { Self.owners.setObject(self, forKey: webView) }
        self.webView = webView
        adopt()
    }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        guard let webView else { return }
        let owner = Self.owners.object(forKey: webView)
        if window != nil, owner?.window == nil {
            Self.owners.setObject(self, forKey: webView)
        } else if window == nil, owner === self {
            Self.owners.removeObject(forKey: webView)
        }
        adopt()
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        adopt()
        webView?.frame = bounds
    }

    private func adopt() {
        guard window != nil, let webView, webView.superview !== self, Self.owners.object(forKey: webView) === self else { return }
        for view in subviews { view.removeFromSuperview() }
        webView.frame = bounds
        webView.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        addSubview(webView)
    }
}
#endif

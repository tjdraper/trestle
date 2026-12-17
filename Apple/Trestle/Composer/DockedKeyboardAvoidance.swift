#if os(iOS)
import SwiftUI
import UIKit

extension View {
    /// Makes room for the keyboard only while it's docked along the bottom. SwiftUI moves a view out
    /// of a floating keyboard's way too, lifting the composer into the middle of the transcript. So
    /// SwiftUI is told to ignore the keyboard, and UIKit's keyboard layout guide, which stays at the
    /// bottom while the keyboard is undocked, says how much room to make.
    func avoidsOnlyDockedKeyboard() -> some View {
        modifier(DockedKeyboardAvoidance())
    }
}

private struct DockedKeyboardAvoidance: ViewModifier {
    @State private var overlap: CGFloat = 0
    @State private var height: CGFloat = 0

    func body(content: Content) -> some View {
        content
            .safeAreaPadding(.bottom, overlap)
            // From where UIKit put the view, which SwiftUI measuring the content can't change, so
            // what's sized from it can't feed back into it.
            .environment(\.composerRoomHeight, max(0, height - overlap))
            .background {
                DockedKeyboardReader { overlap, height in
                    self.height = height
                    withAnimation(.smooth(duration: 0.25)) { self.overlap = overlap }
                }
            }
            .ignoresSafeArea(.keyboard)
    }
}

private struct DockedKeyboardReader: UIViewRepresentable {
    let changed: (_ overlap: CGFloat, _ height: CGFloat) -> Void

    func makeUIView(context _: Context) -> DockedKeyboardReaderView {
        let view = DockedKeyboardReaderView()
        view.changed = changed
        return view
    }

    func updateUIView(_ view: DockedKeyboardReaderView, context _: Context) {
        view.changed = changed
    }
}

private final class DockedKeyboardReaderView: UIView {
    var changed: ((_ overlap: CGFloat, _ height: CGFloat) -> Void)?
    private var overlap: CGFloat = 0
    private var height: CGFloat = 0

    override init(frame: CGRect) {
        super.init(frame: frame)
        isUserInteractionEnabled = false
        // From the view's own bottom, which already stops above the home indicator.
        keyboardLayoutGuide.usesBottomSafeArea = false
        // Something held by the guide, so the view lays out again whenever the guide moves.
        let marker = UIView()
        marker.translatesAutoresizingMaskIntoConstraints = false
        addSubview(marker)
        NSLayoutConstraint.activate([
            marker.topAnchor.constraint(equalTo: keyboardLayoutGuide.topAnchor),
            marker.leadingAnchor.constraint(equalTo: leadingAnchor),
            marker.widthAnchor.constraint(equalToConstant: 0),
            marker.heightAnchor.constraint(equalToConstant: 0),
        ])
    }

    @available(*, unavailable)
    required init?(coder _: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        let overlap = max(0, bounds.maxY - keyboardLayoutGuide.layoutFrame.minY)
        let height = bounds.height
        guard overlap != self.overlap || height != self.height else { return }
        self.overlap = overlap
        self.height = height
        // Not during the layout SwiftUI is in the middle of.
        DispatchQueue.main.async { [weak self] in self?.changed?(overlap, height) }
    }
}
#endif

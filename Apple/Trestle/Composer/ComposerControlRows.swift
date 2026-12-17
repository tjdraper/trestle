import SwiftUI

/// The composer's controls under the text: attach, the mode, and the context on the left, the
/// model and effort and send on the right. On iPhone and iPad they go on two rows when one doesn't
/// fit, with the pickers above.
struct ComposerControlRows<Attach: View, Mode: View, Ring: View, Pickers: View, Send: View>: View {
    let isHeld: Bool
    /// While the software keyboard is up at a compact width, such as on iPhone, whose keyboard has
    /// no key to put it away and no bar above its keys for one.
    let hideKeyboard: (() -> Void)?
    @ViewBuilder let attach: Attach
    @ViewBuilder let mode: Mode
    @ViewBuilder let ring: Ring
    @ViewBuilder let pickers: Pickers
    @ViewBuilder let send: Send
    #if os(iOS)
    @Environment(\.horizontalSizeClass) private var sizeClass
    #endif

    #if os(macOS)
    private static var spacing: CGFloat { 2 }
    #else
    private static var spacing: CGFloat { 8 }
    #endif

    var body: some View {
        #if os(macOS)
        oneRow.font(.callout).controlSize(.small)
        #else
        ViewThatFits(in: .horizontal) {
            oneRow
            VStack(alignment: .leading, spacing: 8) {
                HStack(spacing: Self.spacing) {
                    mode
                    Spacer(minLength: 0)
                    pickers
                }
                HStack(spacing: Self.spacing) {
                    attach
                    ring
                    Spacer(minLength: 8)
                    hideKeyboardButton
                    send
                }
            }
        }
        #endif
    }

    private var oneRow: some View {
        HStack(spacing: Self.spacing) {
            attach
            mode
            ring
            Spacer(minLength: 8)
            pickers
            #if os(macOS)
            Button("Dictate", systemImage: "mic") {
                NSApp.sendAction(Selector(("startDictation:")), to: nil, from: nil)
            }
            .labelStyle(.iconOnly)
            .buttonStyle(.borderless)
            .foregroundStyle(.secondary)
            .padding(.horizontal, 4)
            .disabled(isHeld)
            .help("Dictate")
            #else
            hideKeyboardButton
            #endif
            send
        }
    }

    @ViewBuilder
    private var hideKeyboardButton: some View {
        #if os(iOS)
        if let hideKeyboard, sizeClass == .compact {
            Button("Hide Keyboard", systemImage: "keyboard.chevron.compact.down", action: hideKeyboard)
                .labelStyle(.iconOnly)
                .buttonStyle(.bordered)
                .buttonBorderShape(.circle)
                .tint(.secondary)
        }
        #endif
    }
}

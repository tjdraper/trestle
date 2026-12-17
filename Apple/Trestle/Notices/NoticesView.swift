import SwiftUI

/// Every notice, the latest first, each in full with its buttons, in the toolbar's panel.
struct NoticesView: View {
    let notices: [Notice]
    /// How the last button failed, when it did.
    let failure: String?
    let perform: (Notice.Action) -> Void
    #if os(iOS)
    @Environment(\.horizontalSizeClass) private var sizeClass
    #endif

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 10) {
                Text("Notices")
                    .font(.headline)
                if notices.isEmpty {
                    Text("Nothing needs attention.")
                        .font(.callout)
                        .foregroundStyle(.secondary)
                }
                if let failure {
                    Text(failure)
                        .font(.callout)
                        .foregroundStyle(.red)
                        .fixedSize(horizontal: false, vertical: true)
                }
                ForEach(notices) { notice in
                    NoticeCard(notice: notice, perform: perform)
                }
            }
            .padding(14)
        }
        #if os(iOS)
        // A phone shows it as a sheet, as wide as the screen.
        .frame(width: sizeClass == .compact ? nil : 380)
        .frame(maxWidth: sizeClass == .compact ? .infinity : nil)
        #else
        .frame(width: 380)
        #endif
        .frame(maxHeight: 520)
        .fixedSize(horizontal: false, vertical: true)
    }
}

/// One notice: its title and text wrapped to as many lines as they need, and its buttons below.
private struct NoticeCard: View {
    let notice: Notice
    let perform: (Notice.Action) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Label {
                VStack(alignment: .leading, spacing: 2) {
                    Text(notice.title)
                        .fontWeight(.semibold)
                    Text(notice.detail)
                        .foregroundStyle(.secondary)
                }
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
            } icon: {
                Image(systemName: notice.symbol)
                    .foregroundStyle(.orange)
            }
            if notice.isBusy || !notice.actions.isEmpty {
                HStack(spacing: 6) {
                    Spacer()
                    if notice.isBusy {
                        ProgressView().controlSize(.small)
                    }
                    ForEach(Array(notice.actions.enumerated()), id: \.offset) { _, action in
                        Button(action.title) { perform(action) }
                            .disabled(notice.isBusy)
                    }
                }
                .controlSize(.small)
            }
        }
        .font(.callout)
        .padding(10)
        .background(.background.secondary, in: .rect(cornerRadius: 8))
        .overlay {
            RoundedRectangle(cornerRadius: 8)
                .strokeBorder(.separator)
        }
    }
}

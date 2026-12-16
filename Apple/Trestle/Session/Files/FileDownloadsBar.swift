import SwiftUI

/// The session's downloads under its transcript, each with its progress and a way to stop it, and
/// why any file couldn't be used.
struct FileDownloadsBar: View {
    let downloads: FileDownloads
    let sessionId: String
    let width: TranscriptWidth

    var body: some View {
        let shown = downloads.downloads(of: sessionId)
        if !shown.isEmpty {
            VStack(spacing: 0) {
                Divider()
                VStack(spacing: 8) {
                    ForEach(shown) { download in
                        DownloadRow(download: download) { downloads.cancel(download.id) }
                    }
                }
                .padding(.vertical, 10)
                .transcriptColumn(width)
            }
            .background(.bar)
        }
    }
}

private struct DownloadRow: View {
    let download: FileDownload
    let dismiss: () -> Void

    var body: some View {
        HStack(spacing: 10) {
            switch download.state {
            case .running:
                Image(systemName: "arrow.down.circle").foregroundStyle(.secondary)
                VStack(alignment: .leading, spacing: 2) {
                    Text(download.name).lineLimit(1).truncationMode(.middle)
                    if let fraction = download.fractionDone {
                        ProgressView(value: fraction)
                    } else {
                        ProgressView().progressViewStyle(.linear)
                    }
                    if let size = download.size {
                        Text("\(Self.bytes(download.received)) of \(Self.bytes(size))")
                            .font(.caption).foregroundStyle(.secondary).monospacedDigit()
                    }
                }
                Button("Stop", systemImage: "xmark.circle.fill", action: dismiss)
                    .help("Stop downloading \(download.name)")
            case .failed(let message):
                Image(systemName: "exclamationmark.triangle").foregroundStyle(.orange)
                VStack(alignment: .leading, spacing: 2) {
                    Text(download.name).lineLimit(1).truncationMode(.middle)
                    Text(message).font(.callout).foregroundStyle(.secondary)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                Button("Dismiss", systemImage: "xmark.circle.fill", action: dismiss)
                    .help("Dismiss")
            }
        }
        .labelStyle(.iconOnly)
        .buttonStyle(.borderless)
        .accessibilityElement(children: .combine)
    }

    private static func bytes(_ count: Int64) -> String {
        count.formatted(.byteCount(style: .file))
    }
}

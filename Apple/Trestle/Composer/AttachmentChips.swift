#if os(macOS)
import AppKit
import QuickLook
import SwiftUI
import UniformTypeIdentifiers

/// The + at the start of the box's row, which attaches files chosen in an open panel.
struct AttachButton: View {
    let attach: ([PromptAttachment]) -> Void
    @State private var isChoosing = false

    var body: some View {
        Button("Attach Files", systemImage: "plus") { isChoosing = true }
            .labelStyle(.iconOnly)
            .buttonStyle(.borderless)
            .foregroundStyle(.secondary)
            .padding(.trailing, 4)
            .help("Attach files")
            .fileImporter(isPresented: $isChoosing, allowedContentTypes: [.item], allowsMultipleSelection: true) { result in
                attach(((try? result.get()) ?? []).compactMap(PromptAttachment.init(file:)))
            }
    }
}

/// The attachments waiting in the box, one chip each, above the text. Choosing a chip shows it in
/// Quick Look.
struct AttachmentChips: View {
    let attachments: [PromptAttachment]
    let remove: (PromptAttachment) -> Void
    @State private var previewed: URL?

    var body: some View {
        OverflowRow {
            HStack(spacing: 6) {
                ForEach(attachments) { attachment in
                    AttachmentChip(
                        attachment: attachment,
                        preview: { previewed = attachment.previewURL() },
                        remove: { remove(attachment) }
                    )
                }
            }
        }
        .quickLookPreview($previewed, in: attachments.compactMap { $0.previewURL() })
    }
}

/// A thumbnail for an image and the file's icon otherwise, with its name, and its size, its
/// upload's progress, or why the runner refused it.
private struct AttachmentChip: View {
    let attachment: PromptAttachment
    let preview: () -> Void
    let remove: () -> Void
    @State private var thumbnail: NSImage?

    var body: some View {
        HStack(spacing: 8) {
            Button(action: preview) {
                HStack(spacing: 8) {
                    Image(nsImage: thumbnail ?? NSImage())
                        .resizable()
                        .aspectRatio(contentMode: attachment.isImage ? .fill : .fit)
                        .frame(width: 32, height: 32)
                        .clipShape(.rect(cornerRadius: 5))
                    VStack(alignment: .leading, spacing: 1) {
                        Text(attachment.name).lineLimit(1).truncationMode(.middle)
                        detail.font(.caption)
                    }
                    .frame(maxWidth: attachment.failure == nil ? 180 : 320, alignment: .leading)
                }
                .contentShape(.rect)
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Quick Look \(attachment.name)")
            Button("Remove", systemImage: "xmark.circle.fill", action: remove)
                .labelStyle(.iconOnly)
                .buttonStyle(.borderless)
                .foregroundStyle(.secondary)
                .disabled(attachment.sent != nil)
                .help("Remove \(attachment.name)")
        }
        .font(.callout)
        .padding(5)
        .padding(.trailing, 2)
        .background(.quaternary.opacity(0.5), in: .rect(cornerRadius: 8))
        .overlay {
            RoundedRectangle(cornerRadius: 8)
                .strokeBorder(attachment.failure == nil ? AnyShapeStyle(.separator) : AnyShapeStyle(.red))
        }
        .help(attachment.failure ?? attachment.name)
        .contextMenu { Button("Quick Look", action: preview) }
        .task(id: attachment.id) { thumbnail = makeThumbnail() }
    }

    @ViewBuilder private var detail: some View {
        if let failure = attachment.failure {
            Text(failure).foregroundStyle(.red).lineLimit(2)
        } else if let sent = attachment.sent, attachment.size > 0 {
            ProgressView(value: Double(sent), total: Double(attachment.size))
                .progressViewStyle(.linear)
                .controlSize(.mini)
        } else {
            Text(attachment.size.formatted(.byteCount(style: .file))).foregroundStyle(.secondary)
        }
    }

    private func makeThumbnail() -> NSImage {
        switch attachment.source {
        case .image(let data):
            return NSImage(data: data) ?? NSImage()
        case .file(let url):
            if attachment.isImage, let image = NSImage(contentsOf: url) { return image }
            return NSWorkspace.shared.icon(forFile: url.path)
        }
    }
}
#endif

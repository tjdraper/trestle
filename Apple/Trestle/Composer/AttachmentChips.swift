import PhotosUI
import QuickLook
import SwiftUI
import UniformTypeIdentifiers
#if os(macOS)
import AppKit
#endif

#if os(macOS)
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
#else
/// The + at the start of the box's row, which attaches photos from the library or files from Files.
struct AttachButton: View {
    let attach: ([PromptAttachment]) -> Void
    @State private var isChoosingPhotos = false
    @State private var isChoosingFiles = false
    @State private var photos: [PhotosPickerItem] = []

    var body: some View {
        Menu {
            Button("Photo Library", systemImage: "photo.on.rectangle") { isChoosingPhotos = true }
            Button("Choose Files", systemImage: "folder") { isChoosingFiles = true }
        } label: {
            Label("Attach", systemImage: "plus")
                .labelStyle(.iconOnly)
                .font(.system(size: 17))
        }
        .menuIndicator(.hidden)
        .menuStyle(.button)
        .buttonStyle(ComposerCircleButtonStyle())
        .photosPicker(isPresented: $isChoosingPhotos, selection: $photos, matching: .images, preferredItemEncoding: .compatible)
        .onChange(of: photos) { _, chosen in
            guard !chosen.isEmpty else { return }
            photos = []
            Task { attach(await PromptAttachment.photos(chosen)) }
        }
        .fileImporter(isPresented: $isChoosingFiles, allowedContentTypes: [.item], allowsMultipleSelection: true) { result in
            attach(((try? result.get()) ?? []).compactMap(PromptAttachment.init(copying:)))
        }
    }
}
#endif

/// The attachments waiting in the box, one chip each, above the text. Choosing a chip shows it in
/// Quick Look.
struct AttachmentChips: View {
    let attachments: [PromptAttachment]
    let remove: (PromptAttachment) -> Void
    /// Puts a long paste's text in the box after all.
    let pasteAsText: (PromptAttachment) -> Void
    @State private var previewed: URL?

    var body: some View {
        OverflowRow {
            HStack(spacing: 6) {
                ForEach(attachments) { attachment in
                    AttachmentChip(
                        attachment: attachment,
                        preview: { previewed = attachment.previewURL() },
                        remove: { remove(attachment) },
                        pasteAsText: { pasteAsText(attachment) }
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
    let pasteAsText: () -> Void
    @State private var thumbnail: PlatformImage?

    var body: some View {
        HStack(spacing: 8) {
            Button(action: preview) {
                HStack(spacing: 8) {
                    Group {
                        if let thumbnail {
                            Image(platformImage: thumbnail)
                                .resizable()
                                .aspectRatio(contentMode: attachment.isImage ? .fill : .fit)
                        } else {
                            Image(systemName: "doc").font(.title3).foregroundStyle(.secondary)
                        }
                    }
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
        .contextMenu {
            Button("Quick Look", action: preview)
            if attachment.pastedText != nil, attachment.sent == nil {
                Button("Paste as Text", action: pasteAsText)
            }
        }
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

    private func makeThumbnail() -> PlatformImage? {
        switch attachment.source {
        case .pasted(let data):
            return attachment.isImage ? PlatformImage(data: data) : nil
        case .file(let url):
            if attachment.isImage, let image = PlatformImage(contentsOfFile: url.path) { return image }
            #if os(macOS)
            return NSWorkspace.shared.icon(forFile: url.path)
            #else
            return nil
            #endif
        }
    }
}

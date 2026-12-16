import Foundation
import Observation
import SwiftUI
import TrestleKit
import UniformTypeIdentifiers

/// A file or image waiting in the box to go with the next prompt. It uploads when the prompt is
/// sent, since a draft has no session to upload to before then, and keeps what the runner
/// answered, so sending again after a failed prompt doesn't upload it twice.
@MainActor
@Observable
final class PromptAttachment: Identifiable {
    enum Source: Equatable {
        case file(URL)
        /// An image pasted or dropped without a file, such as a screenshot copied to the clipboard.
        case image(Data)
    }

    let id = UUID()
    let source: Source
    let name: String
    let mimeType: String
    let size: Int64
    /// Bytes uploaded so far while it uploads.
    var sent: Int64?
    var uploaded: UploadedAttachment?
    /// Why the runner refused it, such as a file too large.
    var failure: String?

    init(source: Source, name: String, mimeType: String, size: Int64) {
        self.source = source
        self.name = name
        self.mimeType = mimeType
        self.size = size
    }

    convenience init?(file url: URL) {
        guard let values = try? url.resourceValues(forKeys: [.fileSizeKey, .isDirectoryKey]), values.isDirectory != true else {
            return nil
        }
        let type = UTType(filenameExtension: url.pathExtension)
        self.init(
            source: .file(url), name: url.lastPathComponent,
            mimeType: type?.preferredMIMEType ?? "application/octet-stream", size: Int64(values.fileSize ?? 0)
        )
    }

    convenience init(pastedPNG data: Data) {
        self.init(source: .image(data), name: "Pasted Image.png", mimeType: "image/png", size: Int64(data.count))
    }

    var isImage: Bool { UTType(mimeType: mimeType)?.conforms(to: .image) ?? false }

    /// A file Quick Look can show: the file itself, or a pasted image written out once.
    func previewURL() -> URL? {
        switch source {
        case .file(let url):
            return url
        case .image(let data):
            let url = FileManager.default.temporaryDirectory
                .appending(path: "Attachment Previews/\(id.uuidString)", directoryHint: .isDirectory)
                .appending(path: name)
            if !FileManager.default.fileExists(atPath: url.path) {
                try? FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
                guard (try? data.write(to: url)) != nil else { return nil }
            }
            return url
        }
    }

    /// The bytes to upload, read when the prompt is sent. A large file is mapped rather than read
    /// into memory.
    func data() throws -> Data {
        switch source {
        case .file(let url): try Data(contentsOf: url, options: .mappedIfSafe)
        case .image(let data): data
        }
    }
}

#if os(macOS)
import AppKit

extension PromptAttachment {
    static func canRead(_ pasteboard: NSPasteboard) -> Bool {
        pasteboard.canReadObject(forClasses: [NSURL.self], options: [.urlReadingFileURLsOnly: true])
            || (pasteboard.availableType(from: [.string]) == nil && NSImage.canInit(with: pasteboard))
    }

    /// The files, or else the image, on a pasteboard being pasted or dropped. Nil when it holds
    /// neither, or holds text, which pastes as text.
    static func reading(_ pasteboard: NSPasteboard) -> [PromptAttachment]? {
        let urls = pasteboard.readObjects(forClasses: [NSURL.self], options: [.urlReadingFileURLsOnly: true]) as? [URL] ?? []
        if !urls.isEmpty {
            let files = urls.compactMap(PromptAttachment.init(file:))
            return files.isEmpty ? nil : files
        }
        guard pasteboard.availableType(from: [.string]) == nil,
              let image = NSImage(pasteboard: pasteboard),
              let tiff = image.tiffRepresentation,
              let png = NSBitmapImageRep(data: tiff)?.representation(using: .png, properties: [:]) else { return nil }
        return [PromptAttachment(pastedPNG: png)]
    }
}
#endif

/// Attaches files dropped anywhere on a tab to the prompt, outlining the tab while they're over it.
private struct AttachmentDrop: ViewModifier {
    @Binding var attachments: [PromptAttachment]
    @State private var isTargeted = false

    func body(content: Content) -> some View {
        content
            .dropDestination(for: URL.self) { urls, _ in
                let files = urls.filter(\.isFileURL).compactMap(PromptAttachment.init(file:))
                attachments += files
                return !files.isEmpty
            } isTargeted: { isTargeted = $0 }
            .overlay {
                if isTargeted {
                    RoundedRectangle(cornerRadius: 10).strokeBorder(Color.accentColor, lineWidth: 3).padding(4)
                        .allowsHitTesting(false)
                }
            }
    }
}

extension View {
    func attachesDroppedFiles(to attachments: Binding<[PromptAttachment]>) -> some View {
        modifier(AttachmentDrop(attachments: attachments))
    }
}

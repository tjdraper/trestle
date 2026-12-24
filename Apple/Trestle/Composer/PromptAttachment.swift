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
        /// Bytes pasted or dropped without a file, such as a screenshot copied to the clipboard or a
        /// long paste of text.
        case pasted(Data)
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
        self.init(source: .pasted(data), name: "Pasted Image.png", mimeType: "image/png", size: Int64(data.count))
    }

    /// Text pasted longer than this, in UTF-16 units, attaches as a file rather than going into the
    /// box, where it would bury the prompt. The runner still gives the agent its text (spec §11).
    static let longPasteLength = 10_000

    /// The attachment for pasted text long enough to attach, or nil for text that goes in the box.
    static func longPaste(_ text: String) -> PromptAttachment? {
        guard (text as NSString).length > longPasteLength else { return nil }
        let data = Data(text.utf8)
        return PromptAttachment(source: .pasted(data), name: "Pasted Text.txt", mimeType: "text/plain", size: Int64(data.count))
    }

    var isImage: Bool { UTType(mimeType: mimeType)?.conforms(to: .image) ?? false }

    /// A file Quick Look can show: the file itself, or a pasted image written out once.
    func previewURL() -> URL? {
        switch source {
        case .file(let url):
            return url
        case .pasted(let data):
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
        case .pasted(let data): data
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

#if os(iOS)
import PhotosUI
import UIKit

extension PromptAttachment {
    /// A file chosen in Files, copied while the app may read it, since it's read again only once
    /// the prompt is sent.
    convenience init?(copying url: URL) {
        let scoped = url.startAccessingSecurityScopedResource()
        defer { if scoped { url.stopAccessingSecurityScopedResource() } }
        let copy = FileManager.default.temporaryDirectory
            .appending(path: "Attachments/\(UUID().uuidString)", directoryHint: .isDirectory)
            .appending(path: url.lastPathComponent)
        do {
            try FileManager.default.createDirectory(at: copy.deletingLastPathComponent(), withIntermediateDirectories: true)
            try FileManager.default.copyItem(at: url, to: copy)
        } catch {
            return nil
        }
        self.init(file: copy)
    }

    /// Photos and videos from the library, in the order they were chosen.
    static func fromLibrary(_ items: [PhotosPickerItem]) async -> [PromptAttachment] {
        let photoCount = items.count { !LibraryVideo.isOne($0.supportedContentTypes) }
        var photoNumber = 0
        var found: [PromptAttachment] = []
        for item in items {
            if LibraryVideo.isOne(item.supportedContentTypes) {
                guard let video = try? await item.loadTransferable(type: LibraryVideo.self),
                      let attachment = PromptAttachment(file: video.url) else { continue }
                found.append(attachment)
            } else {
                photoNumber += 1
                let name = photoCount == 1 ? "Photo.jpg" : "Photo \(photoNumber).jpg"
                if let photo = await photo(item, name: name) { found.append(photo) }
            }
        }
        return found
    }

    /// As JPEG. A photo is often HEIC, which the agent can't read, and larger than the 5 MiB the
    /// runner takes into a prompt. Claude scales an image down to about 1,600 pixels on its longest
    /// side anyway, so nothing it would see is lost.
    private static func photo(_ item: PhotosPickerItem, name: String) async -> PromptAttachment? {
        guard let data = try? await item.loadTransferable(type: Data.self), let image = UIImage(data: data) else { return nil }
        return await photo(image, name: name)
    }

    static func photo(_ image: UIImage, name: String) async -> PromptAttachment? {
        guard let jpeg = await jpeg(from: image) else { return nil }
        return PromptAttachment(source: .pasted(jpeg), name: name, mimeType: "image/jpeg", size: Int64(jpeg.count))
    }

    @concurrent
    private nonisolated static func jpeg(from image: UIImage) async -> Data? {
        let longest: CGFloat = 2048
        let scale = min(1, longest / max(image.size.width, image.size.height))
        let size = CGSize(width: (image.size.width * scale).rounded(), height: (image.size.height * scale).rounded())
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        format.opaque = true
        let resized = UIGraphicsImageRenderer(size: size, format: format).image { context in
            UIColor.white.setFill()
            context.fill(CGRect(origin: .zero, size: size))
            image.draw(in: CGRect(origin: .zero, size: size))
        }
        return resized.jpegData(compressionQuality: 0.85)
    }
}
#endif

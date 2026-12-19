#if os(iOS)
import CoreTransferable
import Foundation
import UniformTypeIdentifiers

/// A video chosen from the photo library, copied as it's handed over, since the system deletes its
/// own copy right after and the prompt reads it only once it's sent. It stays a file, so a long
/// video is never held in memory.
struct LibraryVideo: Transferable {
    let url: URL

    static var transferRepresentation: some TransferRepresentation {
        FileRepresentation(importedContentType: .movie) { received in
            let copy = FileManager.default.temporaryDirectory
                .appending(path: "Attachments/\(UUID().uuidString)", directoryHint: .isDirectory)
                .appending(path: received.file.lastPathComponent)
            try FileManager.default.createDirectory(at: copy.deletingLastPathComponent(), withIntermediateDirectories: true)
            try FileManager.default.copyItem(at: received.file, to: copy)
            return LibraryVideo(url: copy)
        }
    }

    /// A Live Photo has a movie too, and attaches as its photo.
    static func isOne(_ types: [UTType]) -> Bool {
        types.contains { $0.conforms(to: .movie) } && !types.contains { $0.conforms(to: .image) }
    }
}
#endif

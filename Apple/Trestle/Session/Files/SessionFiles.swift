import Foundation
import Observation
import TrestleKit
import UniformTypeIdentifiers
#if os(macOS)
import AppKit
#endif

/// What a person does with a file a session names: preview, open, save, or show it, and draw an
/// image it saved. A file on this Mac's runner is used where it is. One on another computer's runner
/// is read with `files/read` first, only once a person chooses to (spec §7).
@MainActor
@Observable
final class SessionFiles {
    enum Action {
        case quickLook
        case open
        case saveAs(URL)
        case showInFinder
        /// Hands the file over once it's here, such as to the share sheet on iPad.
        case handOver((URL) -> Void)
    }

    /// The file Quick Look shows, for the window's `quickLookPreview`.
    var preview: URL?

    @ObservationIgnored let link: RunnerLink
    @ObservationIgnored private let follower: SessionFollower
    @ObservationIgnored let downloads: FileDownloads

    init(link: RunnerLink, follower: SessionFollower, downloads: FileDownloads) {
        self.link = link
        self.follower = follower
        self.downloads = downloads
    }

    var isOnThisMac: Bool { link.isLocal }

    /// The absolute path on the runner, since an agent names files relative to the session's folder.
    func resolve(_ path: String) -> String {
        guard !path.hasPrefix("/"), let cwd = follower.summary?.cwd else { return path }
        return (cwd as NSString).appendingPathComponent(path)
    }

    func perform(_ action: Action, on path: String) {
        let path = resolve(path)
        if isOnThisMac {
            performHere(action, on: URL(filePath: path))
            return
        }
        guard let connection = link.connection else {
            downloads.fail(Self.name(of: path), sessionId: follower.sessionId, message: "\(link.name) isn't connected.")
            return
        }
        downloads.download(path, sessionId: follower.sessionId, from: connection) { [weak self] url in
            self?.use(url, for: action)
        }
    }

    private func performHere(_ action: Action, on url: URL) {
        var isFolder: ObjCBool = false
        guard FileManager.default.fileExists(atPath: url.path, isDirectory: &isFolder) else {
            downloads.fail(url.lastPathComponent, sessionId: follower.sessionId, message: FailureText.missingFile(at: url.path))
            return
        }
        if case .saveAs = action, isFolder.boolValue {
            downloads.fail(url.lastPathComponent, sessionId: follower.sessionId, message: "This is a folder, not a file.")
            return
        }
        use(url, for: action)
    }

    private func use(_ url: URL, for action: Action) {
        switch action {
        case .quickLook:
            preview = url
        case .open:
            #if os(macOS)
            NSWorkspace.shared.open(url)
            #endif
        case .showInFinder:
            #if os(macOS)
            NSWorkspace.shared.activateFileViewerSelecting([url])
            #endif
        case .handOver(let take):
            take(url)
        case .saveAs(let destination):
            do {
                let fileManager = FileManager.default
                if fileManager.fileExists(atPath: destination.path) { try fileManager.removeItem(at: destination) }
                // A file on this Mac stays where the agent left it. A download is moved out of the
                // downloads folder, since it's no longer needed there.
                if isOnThisMac {
                    try fileManager.copyItem(at: url, to: destination)
                } else {
                    try fileManager.moveItem(at: url, to: destination)
                }
            } catch {
                downloads.fail(destination.lastPathComponent, sessionId: follower.sessionId, message: "The file couldn't be saved there.")
            }
        }
    }

    /// Shows an image the transcript drew in Quick Look, from the bytes it already holds, written to
    /// a file Quick Look can open.
    func previewImage(_ data: Data, mimeType: String, name: String) {
        let type = mimeType == "image/jpg" ? "image/jpeg" : mimeType
        guard TranscriptImages.types.contains(type), let ext = UTType(mimeType: type)?.preferredFilenameExtension else { return }
        let base = (Self.name(of: name) as NSString).deletingPathExtension
        let folder = FileManager.default.temporaryDirectory
            .appending(path: "Image Previews/\(UUID().uuidString)", directoryHint: .isDirectory)
        let url = folder.appending(path: "\(base.isEmpty ? "Image" : base).\(ext)")
        do {
            try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
            try data.write(to: url)
            preview = url
        } catch {
            downloads.fail(url.lastPathComponent, sessionId: follower.sessionId, message: "The image couldn't be previewed.")
        }
    }

    /// The bridge's `imageLoaded` or `imageFailed` message for an image file a person chose to load.
    func loadImage(requestId: String, path: String) async -> JSONValue {
        func failed(_ message: String) -> JSONValue {
            .object(["type": .string("imageFailed"), "requestId": .string(requestId), "message": .string(message)])
        }
        func loaded(_ data: Data, _ mimeType: String) -> JSONValue {
            .object([
                "type": .string("imageLoaded"), "requestId": .string(requestId),
                "data": .string(data.base64EncodedString()), "mimeType": .string(mimeType),
            ])
        }
        let path = resolve(path)
        do {
            if isOnThisMac {
                let url = URL(filePath: path)
                let mimeType = UTType(filenameExtension: url.pathExtension)?.preferredMIMEType ?? ""
                guard TranscriptImages.types.contains(mimeType) else { return failed("That isn't a PNG, JPEG, GIF, or WebP image.") }
                let size = try url.resourceValues(forKeys: [.fileSizeKey]).fileSize ?? 0
                guard size <= TranscriptImages.limit else { return failed("The image is larger than 50 MB.") }
                return loaded(try Data(contentsOf: url), mimeType)
            }
            guard let connection = link.connection else { return failed("\(link.name) isn't connected.") }
            let file = try await connection.startReading(sessionId: follower.sessionId, path: path)
            guard TranscriptImages.types.contains(file.mimeType) else { return failed("That isn't a PNG, JPEG, GIF, or WebP image.") }
            guard file.size <= TranscriptImages.limit else { return failed("The image is larger than 50 MB.") }
            return loaded(try await connection.readData(file), file.mimeType)
        } catch let error as CocoaError where error.code == .fileReadNoSuchFile {
            return failed(FailureText.missingFile(at: path))
        } catch {
            return failed(FailureText.describe(error, readingFileAt: path))
        }
    }

    private static func name(of path: String) -> String {
        (path as NSString).lastPathComponent
    }
}

#if os(macOS)
import Foundation
import Observation
import TrestleKit

/// Has the runner on this Mac open each folder macOS guards, so the person approves each one now,
/// while they're here. A runner that first meets such a folder in a session, with nobody at the
/// Mac, waits on a prompt nobody sees (§4 of the plan). The runner credits its prompts to this app.
@MainActor
@Observable
final class FolderAccessCheck {
    struct Folder: Identifiable {
        let path: String
        let name: String
        var allowed: Bool?

        var id: String { path }
    }

    private(set) var folders: [Folder] = []
    private(set) var isChecking = false

    init() {
        folders = Self.guardedFolders()
    }

    func check(with connection: RunnerConnection) async {
        isChecking = true
        defer { isChecking = false }
        folders = Self.guardedFolders()
        for index in folders.indices {
            // Each waits for the person to answer macOS's prompt, if it asks.
            folders[index].allowed = (try? await connection.browse(folders[index].path)) != nil
        }
    }

    /// The folders in the home folder macOS asks about, and every volume other than the startup
    /// disk, such as an external drive a project lives on.
    private static func guardedFolders() -> [Folder] {
        let home = FileManager.default.homeDirectoryForCurrentUser
        var folders = ["Desktop", "Documents", "Downloads"].map {
            Folder(path: home.appending(path: $0).path(percentEncoded: false), name: $0)
        }
        let volumes = FileManager.default.mountedVolumeURLs(
            includingResourceValuesForKeys: [.volumeIsRootFileSystemKey, .volumeIsBrowsableKey],
            options: [.skipHiddenVolumes]
        ) ?? []
        for volume in volumes {
            let values = try? volume.resourceValues(forKeys: [.volumeIsRootFileSystemKey, .volumeIsBrowsableKey])
            guard values?.volumeIsRootFileSystem == false, values?.volumeIsBrowsable == true,
                  volume.path(percentEncoded: false).hasPrefix("/Volumes/")
            else { continue }
            folders.append(Folder(path: volume.path(percentEncoded: false), name: volume.lastPathComponent))
        }
        return folders
    }
}
#endif

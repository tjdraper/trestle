import SwiftUI

/// Where the session runs: the runner's name and the folder's full path, since sessions run on many
/// computers. When space is short the path loses whole folders from the left, so the folder's own
/// name stays, and its help tag has the whole path.
struct SessionPlace: View {
    let runner: String
    let path: String

    var body: some View {
        HStack(spacing: 6) {
            Text(runner).fontWeight(.medium)
            ViewThatFits(in: .horizontal) {
                ForEach(Self.shortenings(of: path), id: \.self) { Text($0) }
                Text(path).truncationMode(.head)
            }
            .help(path)
        }
        .font(.callout)
        .foregroundStyle(.secondary)
        .lineLimit(1)
    }

    /// The path, then with one more folder left off each time, down to `…/` and its last folder.
    static func shortenings(of path: String) -> [String] {
        let parts = path.split(separator: "/", omittingEmptySubsequences: false)
        guard parts.count > 2 else { return [path] }
        return [path] + (1 ..< parts.count - 1).map { dropped in
            "…/" + parts[(dropped + 1)...].joined(separator: "/")
        }
    }
}

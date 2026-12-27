import SwiftUI
import UniformTypeIdentifiers

/// Takes files dropped anywhere on a tab. While they're over it, the tab splits in two, one side
/// attaching them to the prompt and the other putting their paths in the text, even for a runner
/// elsewhere, where a path can still be a start to edit.
private struct TabFileDrop: ViewModifier {
    @Binding var attachments: [PromptAttachment]
    let editor: EditorProxy
    let isOn: Bool
    @State private var target: FileDropTarget?
    @State private var size = CGSize.zero

    func body(content: Content) -> some View {
        #if os(iOS)
        // A file from another app on iPad comes as file data, not a URL, and its path would be the
        // app's own copy, which means nothing to a person or a runner, so it only attaches.
        content
            .onDrop(
                of: isOn ? [.item] : [],
                isTargeted: Binding(get: { target != nil }, set: { target = $0 ? .attach : nil })
            ) { providers in
                Task {
                    let files = await DroppedFiles.copies(of: providers)
                    attachments += files
                }
                return true
            }
            .overlay {
                if let target { FileDropOverlay(target: target, layout: .attachOnly).allowsHitTesting(false) }
            }
        #else
        content
            .onGeometryChange(for: CGSize.self, of: \.size) { size = $0 }
            .onDrop(
                of: isOn ? [.fileURL] : [],
                delegate: FileDropDelegate(target: $target, layout: layout) { chosen, urls in
                    switch chosen {
                    case .attach: attachments += urls.compactMap(PromptAttachment.init(file:))
                    case .insertPaths: editor.insert(FileDropTarget.text(for: urls))
                    }
                }
            )
            .overlay {
                if let target { FileDropOverlay(target: target, layout: layout).allowsHitTesting(false) }
            }
        #endif
    }

    private var layout: FileDropLayout {
        size.width >= size.height * 0.8 ? .sideBySide(size) : .stacked(size)
    }
}

#if os(iOS)
/// Files dropped on an iPad session, copied in while the drop lets the app read them.
enum DroppedFiles {
    static func copies(of providers: [NSItemProvider]) async -> [PromptAttachment] {
        var files: [PromptAttachment] = []
        for provider in providers {
            if let file = await copy(of: provider) { files.append(file) }
        }
        return files
    }

    /// The provider's file, as the most specific type it offers that's stored as data.
    private static func copy(of provider: NSItemProvider) async -> PromptAttachment? {
        let types = provider.registeredTypeIdentifiers
        guard let type = types.first(where: { UTType($0)?.conforms(to: .data) == true }) ?? types.first else { return nil }
        let copied: URL? = await withCheckedContinuation { continuation in
            // The file exists only until this returns, so it's copied here.
            _ = provider.loadFileRepresentation(forTypeIdentifier: type) { url, _ in
                continuation.resume(returning: url.flatMap(temporaryCopy(of:)))
            }
        }
        return copied.flatMap(PromptAttachment.init(file:))
    }

    nonisolated private static func temporaryCopy(of url: URL) -> URL? {
        let copy = FileManager.default.temporaryDirectory
            .appending(path: "Attachments/\(UUID().uuidString)", directoryHint: .isDirectory)
            .appending(path: url.lastPathComponent)
        do {
            try FileManager.default.createDirectory(at: copy.deletingLastPathComponent(), withIntermediateDirectories: true)
            try FileManager.default.copyItem(at: url, to: copy)
            return copy
        } catch {
            return nil
        }
    }
}
#endif

enum FileDropTarget: Equatable {
    case attach, insertPaths

    /// Paths with spaces quoted, so the agent reads each as one.
    static func text(for urls: [URL]) -> String {
        urls.map { url in url.path.contains(where: \.isWhitespace) ? "\"\(url.path)\"" : url.path }
            .joined(separator: " ") + " "
    }
}

/// Where the drop area's two sides sit, chosen so each has room for its label.
enum FileDropLayout {
    case attachOnly
    case sideBySide(CGSize)
    case stacked(CGSize)

    func target(at point: CGPoint) -> FileDropTarget {
        switch self {
        case .attachOnly: .attach
        case .sideBySide(let size): point.x < size.width / 2 ? .attach : .insertPaths
        case .stacked(let size): point.y < size.height / 2 ? .attach : .insertPaths
        }
    }
}

private struct FileDropDelegate: DropDelegate {
    @Binding var target: FileDropTarget?
    let layout: FileDropLayout
    let drop: (FileDropTarget, [URL]) -> Void

    func validateDrop(info: DropInfo) -> Bool { info.hasItemsConforming(to: [.fileURL]) }

    func dropEntered(info: DropInfo) { target = layout.target(at: info.location) }

    func dropUpdated(info: DropInfo) -> DropProposal? {
        target = layout.target(at: info.location)
        return DropProposal(operation: .copy)
    }

    func dropExited(info _: DropInfo) { target = nil }

    func performDrop(info: DropInfo) -> Bool {
        let chosen = layout.target(at: info.location)
        target = nil
        let providers = info.itemProviders(for: [.fileURL])
        Task {
            var urls: [URL] = []
            for provider in providers {
                if let url = await Self.fileURL(from: provider) { urls.append(url) }
            }
            if !urls.isEmpty { drop(chosen, urls) }
        }
        return true
    }

    private static func fileURL(from provider: NSItemProvider) async -> URL? {
        await withCheckedContinuation { continuation in
            _ = provider.loadObject(ofClass: URL.self) { url, _ in
                continuation.resume(returning: url?.isFileURL == true ? url : nil)
            }
        }
    }
}

/// The outline around the tab, and with two sides, each side's label, the one under the pointer
/// in the accent color.
private struct FileDropOverlay: View {
    let target: FileDropTarget
    let layout: FileDropLayout

    var body: some View {
        switch layout {
        case .attachOnly:
            RoundedRectangle(cornerRadius: 10).strokeBorder(Color.accentColor, lineWidth: 3).padding(4)
        case .sideBySide:
            HStack(spacing: 8) { sides }.padding(8).background(.regularMaterial)
        case .stacked:
            VStack(spacing: 8) { sides }.padding(8).background(.regularMaterial)
        }
    }

    @ViewBuilder private var sides: some View {
        side(.attach, title: "Attach", systemImage: "paperclip")
        side(.insertPaths, title: "Insert Path", systemImage: "character.cursor.ibeam")
    }

    private func side(_ side: FileDropTarget, title: String, systemImage: String) -> some View {
        let isTarget = side == target
        return Label(title, systemImage: systemImage)
            .font(.title2.weight(.semibold))
            .foregroundStyle(isTarget ? AnyShapeStyle(.tint) : AnyShapeStyle(.secondary))
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(isTarget ? AnyShapeStyle(.tint.opacity(0.12)) : AnyShapeStyle(.clear), in: .rect(cornerRadius: 10))
            .overlay {
                RoundedRectangle(cornerRadius: 10)
                    .strokeBorder(isTarget ? AnyShapeStyle(.tint) : AnyShapeStyle(.separator), lineWidth: isTarget ? 3 : 1)
            }
    }
}

extension View {
    /// Files dropped anywhere on the tab attach to the prompt, or on the Mac can put their paths in
    /// it instead. `isOn` is false for a tab with no prompt.
    func takesDroppedFiles(
        attachingTo attachments: Binding<[PromptAttachment]>, editor: EditorProxy, isOn: Bool = true
    ) -> some View {
        modifier(TabFileDrop(attachments: attachments, editor: editor, isOn: isOn))
    }
}

import SwiftUI
import TrestleKit

/// The commands or files matching what's typed, above the box. The arrows move the selection, and
/// Return, Tab, or a click chooses one.
struct CompletionList: View {
    let items: [CompletionItem]
    let selected: Int
    let choose: (CompletionItem) -> Void

    var body: some View {
        ScrollViewReader { reader in
            ScrollView {
                VStack(spacing: 0) {
                    ForEach(Array(items.enumerated()), id: \.element.id) { index, item in
                        row(item)
                            .padding(.horizontal, 8)
                            .frame(maxWidth: .infinity, minHeight: Self.rowHeight, maxHeight: Self.rowHeight, alignment: .leading)
                            .background(index == selected ? Color.accentColor.opacity(0.18) : .clear, in: .rect(cornerRadius: 6))
                            .contentShape(.rect)
                            .onTapGesture { choose(item) }
                            .id(item.id)
                    }
                }
                .padding(4)
            }
            .scrollIndicators(.automatic)
            .frame(height: min(CGFloat(items.count), 8) * Self.rowHeight + 8)
            .onChange(of: selected) { _, index in
                guard items.indices.contains(index) else { return }
                reader.scrollTo(items[index].id)
            }
        }
        .background(.regularMaterial, in: .rect(cornerRadius: 10))
        .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(.separator))
        .shadow(color: .black.opacity(0.12), radius: 8, y: 2)
    }

    private static let rowHeight: CGFloat = 24

    @ViewBuilder private func row(_ item: CompletionItem) -> some View {
        switch item {
        case .command(let command):
            HStack(spacing: 10) {
                Text("/" + command.name).fontWeight(.medium)
                Text(command.description).foregroundStyle(.secondary)
            }
            .lineLimit(1)
        case .file(let file):
            let name = (file.path as NSString).lastPathComponent
            let parent = (file.path as NSString).deletingLastPathComponent
            HStack(spacing: 6) {
                Image(systemName: file.folder ? "folder" : "doc")
                    .foregroundStyle(.secondary)
                    .frame(width: 16)
                Text(name).fontWeight(.medium)
                if !parent.isEmpty {
                    Text(parent).foregroundStyle(.secondary).truncationMode(.head)
                }
            }
            .lineLimit(1)
        }
    }
}

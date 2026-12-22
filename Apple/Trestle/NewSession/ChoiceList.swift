import SwiftUI
import TrestleKit

/// One thing a new session's lists offer: a runner, an agent, or a folder.
struct Choice: Identifiable, Equatable {
    let id: String
    let title: String
    /// Where a folder is, or why a runner or an agent can't be chosen.
    var detail: String?
    let systemImage: String
    /// An agent's own icon, in place of the symbol.
    var icon: Line.Icon?
    var isEnabled = true

    /// The choices with every word typed in their title or detail, in their own order.
    static func matching(_ query: String, in choices: [Choice]) -> [Choice] {
        let words = query.split(whereSeparator: \.isWhitespace)
        return choices.filter { choice in
            words.allSatisfy { word in
                choice.title.localizedStandardContains(word) || choice.detail?.localizedStandardContains(word) == true
            }
        }
    }
}

/// A list with a search field above it. The arrows highlight a row while the field keeps focus, and
/// Return chooses it.
struct ChoiceList<Accessory: View>: View {
    let prompt: String
    let choices: [Choice]
    let selected: String?
    /// What shows when there's nothing to choose from, before anything is typed.
    let emptyText: String
    let choose: (String) -> Void
    /// Sits beside the search field.
    @ViewBuilder var accessory: Accessory
    @State private var query = ""
    @State private var highlighted: String?
    @FocusState private var isSearching: Bool

    var body: some View {
        VStack(spacing: 0) {
            ChoiceField(systemImage: "magnifyingglass") {
                TextField(prompt, text: $query)
                    .focused($isSearching)
                    .autocorrectionDisabled()
                    #if os(iOS)
                    .textInputAutocapitalization(.never)
                    #endif
                    .onSubmit { if let highlighted { pick(highlighted) } }
                    .onKeyPress(.downArrow) { move(by: 1) }
                    .onKeyPress(.upArrow) { move(by: -1) }
                    .onKeyPress(.escape) {
                        guard !query.isEmpty else { return .ignored }
                        query = ""
                        return .handled
                    }
                if !query.isEmpty {
                    Button("Clear Search", systemImage: "xmark.circle.fill") { query = "" }
                        .labelStyle(.iconOnly)
                        .buttonStyle(.plain)
                        .foregroundStyle(.secondary)
                }
                accessory
            }
            Divider()
            rows
        }
        .onChange(of: query) {
            highlighted = query.isEmpty ? nil : matches.first(where: \.isEnabled)?.id
        }
    }

    private var matches: [Choice] { Choice.matching(query, in: choices) }

    private var rows: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(spacing: 2) {
                    ForEach(matches) { choice in
                        Button { pick(choice.id) } label: {
                            ChoiceListRow(choice: choice, isSelected: choice.id == selected, isHighlighted: choice.id == highlighted)
                        }
                        .buttonStyle(.plain)
                        .disabled(!choice.isEnabled)
                        .accessibilityAddTraits(choice.id == selected ? .isSelected : [])
                    }
                }
                .padding(6)
            }
            .frame(maxHeight: .infinity)
            .overlay {
                if matches.isEmpty {
                    Text(choices.isEmpty ? emptyText : "No Matches")
                        .foregroundStyle(.secondary)
                        .multilineTextAlignment(.center)
                        .padding()
                }
            }
            .onChange(of: highlighted) { _, id in
                if let id { proxy.scrollTo(id) }
            }
            .onChange(of: query.isEmpty ? selected : nil, initial: true) { _, id in
                if let id { proxy.scrollTo(id) }
            }
        }
    }

    /// The search has done its work, and on a touch screen its keyboard covers the rest.
    private func pick(_ id: String) {
        choose(id)
        query = ""
        #if os(iOS)
        isSearching = false
        #endif
    }

    /// Moves the highlight past what can't be chosen, and stops at either end.
    private func move(by step: Int) -> KeyPress.Result {
        let ids = matches.filter(\.isEnabled).map(\.id)
        guard !ids.isEmpty else { return .ignored }
        let current = (highlighted ?? selected).flatMap(ids.firstIndex(of:))
        highlighted = ids[current.map { min(max($0 + step, 0), ids.count - 1) } ?? (step > 0 ? 0 : ids.count - 1)]
        return .handled
    }
}

extension ChoiceList where Accessory == EmptyView {
    init(prompt: String, choices: [Choice], selected: String?, emptyText: String, choose: @escaping (String) -> Void) {
        self.init(prompt: prompt, choices: choices, selected: selected, emptyText: emptyText, choose: choose) { EmptyView() }
    }
}

/// The row over a list that takes typing, with an icon before it and any buttons after it.
struct ChoiceField<Content: View>: View {
    let systemImage: String
    @ViewBuilder var content: Content

    var body: some View {
        HStack(spacing: 6) {
            Image(systemName: systemImage).foregroundStyle(.secondary)
            content.textFieldStyle(.plain)
        }
        .padding(.horizontal, 10)
        .frame(height: Self.height)
    }

    #if os(macOS)
    private static var height: CGFloat { 34 }
    #else
    private static var height: CGFloat { 46 }
    #endif
}

struct ChoiceIcon: View {
    let symbol: String
    /// Shows in place of the symbol.
    let icon: Line.Icon?

    var body: some View {
        Group {
            if let icon {
                LineIcon(icon: icon)
            } else {
                Image(systemName: symbol)
            }
        }
        .foregroundStyle(Color.accentColor)
        .frame(width: 20)
    }
}

struct ChoiceListRow: View {
    let choice: Choice
    var isSelected = false
    var isHighlighted = false

    var body: some View {
        HStack(spacing: 8) {
            ChoiceIcon(symbol: choice.systemImage, icon: choice.icon)
            VStack(alignment: .leading, spacing: 1) {
                Text(choice.title).truncationMode(.middle)
                if let detail = choice.detail {
                    Text(detail).font(.caption).foregroundStyle(.secondary).truncationMode(.middle)
                }
            }
            .lineLimit(1)
            Spacer(minLength: 0)
            if isSelected {
                Image(systemName: "checkmark").fontWeight(.semibold).foregroundStyle(Color.accentColor)
            }
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 5)
        .frame(minHeight: Self.minHeight)
        .background(background, in: .rect(cornerRadius: 6))
        .contentShape(.rect)
        .help(choice.detail ?? choice.title)
    }

    private var background: AnyShapeStyle {
        if isSelected { return AnyShapeStyle(Color.accentColor.opacity(isHighlighted ? 0.3 : 0.18)) }
        return isHighlighted ? AnyShapeStyle(.fill.secondary) : AnyShapeStyle(.clear)
    }

    #if os(macOS)
    private static let minHeight: CGFloat = 28
    #else
    private static let minHeight: CGFloat = 44
    #endif
}

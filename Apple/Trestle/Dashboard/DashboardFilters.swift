import SwiftUI
import TrestleKit

/// The toolbar's filters: line, status, and day or range of days. Runner and project are the
/// sidebar's.
struct DashboardFilters: View {
    @Environment(RunnersStore.self) private var runners
    @Bindable var model: DashboardModel
    @State private var isChoosingDays = false

    var body: some View {
        Menu {
            // Agents are a choice only once some runner has more than one.
            if lines.count > 1 {
                Picker("Agent", selection: $model.lineId) {
                    Text("Any Agent").tag(String?.none)
                    ForEach(lines, id: \.lineId) { line in
                        Text(line.name).tag(Optional(line.lineId))
                    }
                }
            }
            Picker("Status", selection: $model.status) {
                ForEach(StatusFilter.allCases) { Text($0.title).tag($0) }
            }
            Picker("Day", selection: $model.days) {
                ForEach([DayRange.any, .today, .yesterday, .lastWeek, .lastMonth], id: \.self) { Text($0.title).tag($0) }
                if case .days = model.days {
                    Text(model.days.title).tag(model.days)
                }
            }
            Button("Choose Days…") { isChoosingDays = true }
            if model.isFiltered {
                Divider()
                Button("Clear Filters") { model.clearFilters() }
            }
        } label: {
            Label("Filter", systemImage: model.isFiltered ? "line.3.horizontal.decrease.circle.fill" : "line.3.horizontal.decrease.circle")
        }
        .help(model.isFiltered ? summary : lines.count > 1 ? "Filter by agent, status, and day" : "Filter by status and day")
        .sheet(isPresented: $isChoosingDays) {
            DayRangeSheet(range: $model.days)
        }
    }

    private struct Agent {
        let lineId: String
        let name: String
    }

    /// Each line once, by ID, from every runner, then what sessions were imported from.
    private var lines: [Agent] {
        var seen = Set<String>()
        let lines = runners.links.flatMap(\.lines).map { Agent(lineId: $0.lineId, name: $0.name) }
        let imported = runners.links.flatMap(\.sessions.byID.values).compactMap { summary in
            summary.importedFrom.map { Agent(lineId: summary.lineId, name: "\($0) (Imported)") }
        }
        return (lines + imported.sorted { $0.name < $1.name }).filter { seen.insert($0.lineId).inserted }
    }

    private var summary: String {
        var parts: [String] = []
        if let lineId = model.lineId { parts.append(lines.first { $0.lineId == lineId }?.name ?? lineId) }
        if model.status != .any { parts.append(model.status.title) }
        if model.days != .any { parts.append(model.days.title) }
        return parts.joined(separator: ", ")
    }
}

private struct DayRangeSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Binding var range: DayRange
    @State private var from = Calendar.current.date(byAdding: .day, value: -7, to: .now) ?? .now
    @State private var through = Date.now

    var body: some View {
        Form {
            DatePicker("From", selection: $from, in: ...through, displayedComponents: .date)
            DatePicker("Through", selection: $through, in: from..., displayedComponents: .date)
        }
        .formStyle(.grouped)
        .sheetTitle("Choose Days")
        .toolbar {
            ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
            ToolbarItem(placement: .confirmationAction) {
                Button("Show") {
                    range = .days(from: from, through: through)
                    dismiss()
                }
            }
        }
        .frame(minWidth: 320)
        .onAppear {
            if case let .days(from, through) = range {
                self.from = from
                self.through = through
            }
        }
    }
}

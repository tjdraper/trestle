import SwiftUI
import TrestleKit

/// A form's questions, one card at a time, with a step per question above them and a summary to
/// submit from at the end. Picking a single choice moves to the next card. A form of one question
/// is a single card that submits.
struct QuestionCards: View {
    let questions: [FormQuestion]
    @Bindable var answers: FormAnswers
    let submit: ([String: JSONValue]) -> Void
    let skip: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            if !isSingle { steps }
            ScrollView {
                Group {
                    if let question = current {
                        QuestionCard(question: question, answers: answers) { advance(from: question) }
                    } else {
                        summary
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(12)
            }
            .frame(maxHeight: 340)
            .fixedSize(horizontal: false, vertical: true)
            .background(.background, in: .rect(cornerRadius: 10))
            .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(.separator))
            controls
        }
    }

    private var isSingle: Bool { questions.count == 1 }

    /// The question on the card showing, or nil on the summary.
    private var current: FormQuestion? {
        isSingle ? questions.first : questions.indices.contains(answers.card) ? questions[answers.card] : nil
    }

    private var unanswered: [FormQuestion] {
        questions.filter { $0.needsAnswer && !answers.isAnswered($0) }
    }

    private var steps: some View {
        OverflowRow(current: answers.card) {
            HStack(spacing: 6) {
                ForEach(Array(questions.enumerated()), id: \.element.id) { index, question in
                    step(
                        question.header ?? "Question \(index + 1)",
                        systemImage: answers.isAnswered(question) ? "checkmark.circle.fill" : "circle",
                        index: index
                    )
                    .id(index)
                }
                step("Review", systemImage: "list.bullet", index: questions.count)
                    .id(questions.count)
            }
            .padding(.bottom, 2)
        }
    }

    private func step(_ title: String, systemImage: String, index: Int) -> some View {
        let isCurrent = answers.card == index
        return Button { answers.card = index } label: {
            Label(title, systemImage: systemImage)
                .font(.callout)
                .padding(.horizontal, 8)
                .padding(.vertical, 4)
                .background(isCurrent ? AnyShapeStyle(.tint.opacity(0.18)) : AnyShapeStyle(.quaternary.opacity(0.5)), in: .capsule)
                .overlay(Capsule().strokeBorder(isCurrent ? AnyShapeStyle(.tint) : AnyShapeStyle(.clear)))
        }
        .buttonStyle(.plain)
        .foregroundStyle(isCurrent ? AnyShapeStyle(.tint) : AnyShapeStyle(.primary))
        .accessibilityAddTraits(isCurrent ? .isSelected : [])
    }

    private var summary: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("Review your answers").font(.headline)
            ForEach(Array(questions.enumerated()), id: \.element.id) { index, question in
                Button { answers.card = index } label: {
                    HStack(alignment: .center) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(question.text).foregroundStyle(.secondary)
                            if let answer = answers.summary(of: question) {
                                Text(answer)
                            } else {
                                Text(question.needsAnswer ? "Not answered" : "Left blank").foregroundStyle(.orange)
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                        Image(systemName: "chevron.right").foregroundStyle(.tertiary)
                    }
                    .contentShape(.rect)
                }
                .buttonStyle(.plain)
                .help("Change this answer")
                if index < questions.count - 1 { Divider() }
            }
        }
    }

    private var controls: some View {
        HStack {
            Button("Skip", action: skip)
                .keyboardShortcut(.cancelAction)
                .help("Skip the questions. The agent is told you skipped them.")
            if !isSingle, current == nil, !unanswered.isEmpty {
                Text(unanswered.count == 1 ? "1 question needs an answer" : "\(unanswered.count) questions need an answer")
                    .font(.callout)
                    .foregroundStyle(.secondary)
            }
            Spacer()
            if !isSingle {
                Button("Back", systemImage: "chevron.left") { answers.card -= 1 }
                    .keyboardShortcut("[")
                    .disabled(answers.card == 0)
                    .help("Previous question (⌘[)")
                if current != nil {
                    Button(answers.card == questions.count - 1 ? "Review" : "Next", systemImage: "chevron.right") { answers.card += 1 }
                        .labelStyle(.titleAndIcon)
                        .keyboardShortcut("]")
                        .help("Next question (⌘])")
                }
            }
            if isSingle || current == nil {
                Button("Submit") { submit(answers.content(for: questions)) }
                    .keyboardShortcut(.defaultAction)
                    .disabled(!unanswered.isEmpty)
            }
        }
    }

    /// After a moment, so the pick shows before the card changes, and only if the person is still
    /// on that card.
    private func advance(from question: FormQuestion) {
        guard !isSingle, let index = questions.firstIndex(of: question) else { return }
        Task {
            try? await Task.sleep(for: .milliseconds(250))
            if answers.card == index { answers.card = index + 1 }
        }
    }
}

/// One question: its text in full, and a row per choice with what the agent said about it.
private struct QuestionCard: View {
    let question: FormQuestion
    @Bindable var answers: FormAnswers
    let picked: () -> Void
    @FocusState private var isOtherFocused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            VStack(alignment: .leading, spacing: 2) {
                Text(question.text).font(.headline).fixedSize(horizontal: false, vertical: true)
                if question.isMultiple {
                    Text("Choose any that apply.").font(.callout).foregroundStyle(.secondary)
                }
            }
            switch question.kind {
            case .choice:
                choices
            case .text:
                TextField("Your answer", text: textBinding).textFieldStyle(.roundedBorder)
            case .number(let integer):
                TextField("A number", text: numberBinding(integer: integer)).textFieldStyle(.roundedBorder)
            case .toggle:
                Toggle("Yes", isOn: Binding(
                    get: { answers.value(question) == .bool(true) },
                    set: { answers.setValue(.bool($0), for: question) }
                ))
            }
        }
    }

    private var choices: some View {
        VStack(alignment: .leading, spacing: 4) {
            #if os(macOS)
            OptionNumberKeys(pick: pick(number:))
                .frame(width: 0, height: 0)
            #endif
            ForEach(Array(question.choices.enumerated()), id: \.element.id) { index, choice in
                ChoiceRow(
                    title: choice.title, detail: choice.detail, isMultiple: question.isMultiple,
                    isOn: answers.isPicked(choice, in: question), number: index + 1
                ) {
                    answers.pick(choice, in: question)
                    if !question.isMultiple { picked() }
                }
            }
            if question.otherID != nil {
                ChoiceRow(
                    title: "Something else…", detail: nil, isMultiple: question.isMultiple,
                    isOn: answers.isChoosingOther(question), number: question.choices.count + 1
                ) {
                    answers.chooseOther(question)
                    isOtherFocused = answers.isChoosingOther(question)
                }
                if answers.isChoosingOther(question) {
                    TextField("Your answer", text: Binding(
                        get: { answers.otherText(question) },
                        set: { answers.setOtherText($0, for: question) }
                    ), axis: .vertical)
                    .textFieldStyle(.roundedBorder)
                    .lineLimit(1 ... 4)
                    .focused($isOtherFocused)
                    .padding(.leading, 28)
                }
            }
        }
    }

    /// Picks the choice with that number, where the one after the last is "Something else…".
    private func pick(number: Int) -> Bool {
        let choices = question.choices
        if choices.indices.contains(number - 1) {
            answers.pick(choices[number - 1], in: question)
            if !question.isMultiple { picked() }
            return true
        }
        guard number == choices.count + 1, question.otherID != nil else { return false }
        answers.chooseOther(question)
        isOtherFocused = answers.isChoosingOther(question)
        return true
    }

    private var textBinding: Binding<String> {
        Binding(
            get: { if case .string(let text) = answers.value(question) { text } else { "" } },
            set: { answers.setValue($0.isEmpty ? nil : .string($0), for: question) }
        )
    }

    private func numberBinding(integer: Bool) -> Binding<String> {
        Binding(
            get: { if case .number(let number) = answers.value(question) { number.formatted() } else { "" } },
            set: { text in
                let number = Double(text).map { integer ? $0.rounded(.towardZero) : $0 }
                answers.setValue(number.map(JSONValue.number), for: question)
            }
        )
    }
}

/// A choice as a radio button, or a checkbox when several can be chosen, with its description
/// below its title, and the ⌥ and number that picks it among the first nine.
private struct ChoiceRow: View {
    let title: String
    let detail: String?
    let isMultiple: Bool
    let isOn: Bool
    let number: Int
    let toggle: () -> Void

    var body: some View {
        Button(action: toggle) {
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                Image(systemName: symbol)
                    .foregroundStyle(isOn ? AnyShapeStyle(.tint) : AnyShapeStyle(.secondary))
                    .frame(width: 18)
                VStack(alignment: .leading, spacing: 2) {
                    Text(title)
                    if let detail {
                        Text(detail).font(.callout).foregroundStyle(.secondary)
                    }
                }
                .fixedSize(horizontal: false, vertical: true)
                Spacer(minLength: 0)
                if hasShortcut {
                    Text("⌥\(number)")
                        .font(.caption.monospacedDigit())
                        .foregroundStyle(.secondary)
                        .padding(.horizontal, 5)
                        .padding(.vertical, 1)
                        .background(.quaternary.opacity(0.6), in: .rect(cornerRadius: 4))
                }
            }
            .padding(.vertical, 5)
            .padding(.horizontal, 6)
            .background(isOn ? AnyShapeStyle(.tint.opacity(0.1)) : AnyShapeStyle(.clear), in: .rect(cornerRadius: 6))
            .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(isOn ? .isSelected : [])
    }

    private var hasShortcut: Bool { number <= 9 }

    private var symbol: String {
        switch (isMultiple, isOn) {
        case (true, true): "checkmark.square.fill"
        case (true, false): "square"
        case (false, true): "largecircle.fill.circle"
        case (false, false): "circle"
        }
    }
}

#if os(macOS)
/// ⌥ and a number, for the choice with that number, wherever the focus is in the card's window. A
/// SwiftUI shortcut can't do it: AppKit sends a text view ⌥ with a number as typing, before any
/// shortcut without ⌘ or ⌃ sees it.
private struct OptionNumberKeys: NSViewRepresentable {
    let pick: (Int) -> Bool

    func makeNSView(context _: Context) -> MonitorView { MonitorView() }

    func updateNSView(_ view: MonitorView, context _: Context) {
        view.pick = pick
    }

    final class MonitorView: NSView {
        var pick: ((Int) -> Bool)?
        private var monitor: Any?

        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            if let monitor { NSEvent.removeMonitor(monitor) }
            monitor = nil
            guard window != nil else { return }
            monitor = NSEvent.addLocalMonitorForEvents(matching: .keyDown) { [weak self] event in
                guard event.modifierFlags.intersection(.deviceIndependentFlagsMask) == .option,
                      let number = event.charactersIgnoringModifiers.flatMap(Int.init), (1 ... 9).contains(number) else { return event }
                let windowNumber = event.windowNumber
                // Local monitors are called on the main thread, before the event is dispatched.
                let handled = MainActor.assumeIsolated { self?.pick(number, inWindow: windowNumber) ?? false }
                return handled ? nil : event
            }
        }

        private func pick(_ number: Int, inWindow windowNumber: Int) -> Bool {
            window?.windowNumber == windowNumber && pick?(number) == true
        }

        override func removeFromSuperview() {
            if let monitor { NSEvent.removeMonitor(monitor) }
            monitor = nil
            super.removeFromSuperview()
        }
    }
}
#endif

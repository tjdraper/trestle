import SwiftUI
import TrestleKit

/// A line on a runner that can't start sessions until someone acts, with logging in from here
/// when a login fixes it (§5 of the plan).
struct LoginProblemRow: View {
    let link: RunnerLink
    let line: Line
    let onFailure: (String) -> Void

    var body: some View {
        HStack {
            Label {
                VStack(alignment: .leading, spacing: 2) {
                    Text("\(line.name) on \(link.name)")
                    Text(line.summary)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            } icon: {
                Image(systemName: "person.crop.circle.badge.exclamationmark").foregroundStyle(.orange)
            }
            Spacer()
            if line.needsLogin {
                Button("Log In…") {
                    Task {
                        do {
                            try await link.startLogin(line)
                        } catch {
                            link.endLogin()
                            onFailure(FailureText.describe(error))
                        }
                    }
                }
            }
        }
        .padding(.vertical, 2)
    }
}

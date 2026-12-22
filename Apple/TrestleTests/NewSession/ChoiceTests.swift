import Foundation
import Testing
@testable import Trestle
import TrestleKit

/// What a new session's lists offer, and what typing in their search fields leaves.
@MainActor
struct ChoiceTests {
    @Test func everyWordTypedHasToBeInTheTitleOrTheDetail() {
        // Arrange
        let choices = [
            Choice(id: "1", title: "website", detail: "/Users/me/work/website", systemImage: "folder"),
            Choice(id: "2", title: "website", detail: "/Users/me/old/website", systemImage: "folder"),
            Choice(id: "3", title: "Café", systemImage: "folder"),
        ]

        // Act
        let both = Choice.matching("WEB work", in: choices)
        let accented = Choice.matching("cafe", in: choices)
        let blank = Choice.matching("  ", in: choices)

        // Assert
        #expect(both.map(\.id) == ["1"])
        #expect(accented.map(\.id) == ["3"])
        #expect(blank == choices)
    }

    @Test func projectsComeMostRecentFirstAfterAChosenFolderThatIsNotOne() throws {
        // Arrange
        let projects = try [project("/work/older", updated: 100), project("/work/newer", updated: 200)]

        // Act
        let browsed = FolderChoices.choices(projects: projects, chosen: "/tmp/elsewhere")
        let known = FolderChoices.choices(projects: projects, chosen: "/work/older")

        // Assert
        #expect(browsed.map(\.id) == ["/tmp/elsewhere", "/work/newer", "/work/older"])
        #expect(browsed.first?.title == "elsewhere")
        #expect(known.map(\.id) == ["/work/newer", "/work/older"])
    }

    private func project(_ path: String, updated: Double) throws -> Project {
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .secondsSince1970
        let name = (path as NSString).lastPathComponent
        let json = #"{"projectId": "\#(path)", "path": "\#(path)", "name": "\#(name)", "sessionCount": 1, "updatedAt": \#(updated)}"#
        return try decoder.decode(Project.self, from: Data(json.utf8))
    }
}

import Foundation
import Testing
@testable import Trestle
@testable import TrestleKit

struct FavoriteRowTests {
    @Test func favoritesWithTheSameProjectIDOnTwoRunnersAreDifferentRows() throws {
        // Arrange
        let project = try JSONDecoder().decode(
            Project.self,
            from: Data(#"{"projectId": "p_4", "path": "/repo/tidepool", "name": "tidepool", "sessionCount": 1}"#.utf8)
        )

        // Act
        let rows = [project[favoriteOn: "ivy"], project[favoriteOn: "clu"]]

        // Assert
        #expect(rows[0] != rows[1])
        #expect(rows[0] == .favorite(runnerID: "ivy", projectId: "p_4"))
    }
}

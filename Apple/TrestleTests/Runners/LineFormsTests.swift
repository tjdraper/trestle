import Foundation
import Testing
@testable import Trestle
@testable import TrestleKit

@MainActor
struct LineFormsTests {
    @Test func keepsEachFormOutsideAnySessionOnceUntilItsResolved() throws {
        // Arrange
        let forms = LineForms()

        // Act
        forms.receive(try notification("form/requested", #"{"lineId": "claude", "formId": "fm_1", "request": {"mode": "url"}}"#))
        forms.receive(try notification("form/requested", #"{"lineId": "claude", "formId": "fm_1", "request": {"mode": "url"}}"#))
        forms.receive(try notification("form/requested", #"{"sessionId": "claude:1", "formId": "fm_2", "request": {}}"#))
        forms.receive(try notification("form/requested", #"{"lineId": "claude", "formId": "fm_3", "request": {}}"#))
        let asked = forms.forms.map(\.formId)
        forms.receive(try notification("form/resolved", #"{"lineId": "claude", "formId": "fm_1", "completed": true}"#))

        // Assert
        #expect(asked == ["fm_1", "fm_3"])
        #expect(forms.forms.map(\.formId) == ["fm_3"])
    }

    @Test func theRunnersListReplacesFormsAnsweredWhileAway() throws {
        // Arrange
        let forms = LineForms()
        forms.receive(try notification("form/requested", #"{"lineId": "claude", "formId": "fm_1", "request": {}}"#))
        let listed = try JSONDecoder().decode(FormRequest.self, from: Data(#"{"lineId": "claude", "formId": "fm_4", "request": {}}"#.utf8))

        // Act
        forms.replace(with: [listed])

        // Assert
        #expect(forms.forms.map(\.formId) == ["fm_4"])
    }

    private func notification(_ method: String, _ params: String) throws -> RunnerNotification {
        RunnerNotification(method: method, params: try JSONDecoder().decode(JSONValue.self, from: Data(params.utf8)))
    }
}

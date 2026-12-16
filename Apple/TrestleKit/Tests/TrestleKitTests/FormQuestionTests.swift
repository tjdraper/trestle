import Foundation
import Testing
@testable import TrestleKit

struct FormQuestionTests {
    private func request(_ json: String) throws -> JSONValue {
        try JSONDecoder().decode(JSONValue.self, from: Data(json.utf8))
    }

    @Test func askUserQuestionFormReadsAsQuestionsWithTheirOwnAnswers() throws {
        // Arrange
        let form = try request("""
        {"mode": "form", "message": "Please answer the following questions.", "requestedSchema": {"type": "object", "properties": {
          "question_10": {"type": "string", "title": "Last", "description": "Eleventh?", "oneOf": [{"const": "A", "title": "A"}]},
          "question_0": {"type": "string", "title": "Color", "description": "Favorite color?",
            "oneOf": [{"const": "Blue", "title": "Blue", "description": "Like the sea"}, {"const": "Red", "title": "Red"}]},
          "question_0_custom": {"type": "string", "title": "Other"},
          "question_1": {"type": "array", "title": "Pets", "description": "Which pets?",
            "items": {"anyOf": [{"const": "Cat", "title": "Cat"}, {"const": "Dog", "title": "Dog"}]}},
          "question_1_custom": {"type": "string", "title": "Other"},
          "question_2": {"type": "string", "title": "Note"}
        }}}
        """)

        // Act
        let questions = FormQuestion.all(in: form)

        // Assert
        #expect(questions.map(\.id) == ["question_0", "question_1", "question_2", "question_10"])
        #expect(questions[0].text == "Favorite color?")
        #expect(questions[0].header == "Color")
        #expect(questions[0].choices.first == FormQuestion.Choice(id: "Blue", title: "Blue", detail: "Like the sea"))
        #expect(questions[0].otherID == "question_0_custom")
        #expect(questions[1].isMultiple)
        #expect(questions[1].otherID == "question_1_custom")
        #expect(questions[2].kind == .text)
        #expect(questions[2].otherID == nil)
        #expect(questions[2].needsAnswer == false)
        #expect(questions[0].needsAnswer)
    }

    @Test func aSingleQuestionTakesItsTextFromTheMessage() throws {
        // Arrange
        let form = try request("""
        {"mode": "form", "message": "Favorite fruit?", "requestedSchema": {"type": "object", "required": ["question_0"], "properties": {
          "question_0": {"type": "string", "title": "Fruit", "enum": ["apple", "pear"], "enumNames": ["Apple", "Pear"]}
        }}}
        """)

        // Act
        let questions = FormQuestion.all(in: form)

        // Assert
        #expect(questions.count == 1)
        #expect(questions[0].text == "Favorite fruit?")
        #expect(questions[0].choices.map(\.title) == ["Apple", "Pear"])
        #expect(questions[0].choices.map(\.id) == ["apple", "pear"])
        #expect(questions[0].isRequired)
    }
}

import Foundation
import Testing
@testable import TrestleKit

struct FramingAndCodeTests {
    @Test func messagesSplitAcrossReadsComeOutWhole() throws {
        // Arrange
        let first = try Frame.encode(Data(#"{"a":1}"#.utf8))
        let second = try Frame.encode(Data(#"{"bb":22}"#.utf8))
        let stream = first + second
        var reader = Frame.Reader()

        // Act
        let fromHead = try reader.append(stream.prefix(3))
        let fromMiddle = try reader.append(stream.dropFirst(3).prefix(first.count))
        let fromTail = try reader.append(stream.dropFirst(3 + first.count))

        // Assert
        #expect(fromHead.isEmpty)
        #expect(fromMiddle == [Data(#"{"a":1}"#.utf8)])
        #expect(fromTail == [Data(#"{"bb":22}"#.utf8)])
    }

    @Test func aMessageOverTheLimitIsRefusedFromItsLengthAlone() {
        // Arrange
        var reader = Frame.Reader()
        let length = UInt32(Frame.maxMessageSize + 1).bigEndian
        let prefix = withUnsafeBytes(of: length) { Data($0) }

        // Act, Assert
        #expect(throws: Frame.Failure.tooLarge(Frame.maxMessageSize + 1)) { _ = try reader.append(prefix) }
        #expect(throws: Frame.Failure.empty) { _ = try Frame.encode(Data()) }
    }

    @Test func aPairingCodeReadsAsTheRunnerWritesIt() throws {
        // Arrange
        let keyHash = Data(repeating: 9, count: 32).base64EncodedString()
        let json = #"{"name":"Clu","addresses":["[fd7a::2]:4485","100.64.0.3:4485"],"keyHash":"\#(keyHash)","#
            + #""token":"tok","expiresAt":"2026-12-14T16:05:00.123Z"}"#
        let base64url = Data(json.utf8).base64EncodedString()
            .replacingOccurrences(of: "+", with: "-").replacingOccurrences(of: "/", with: "_").replacingOccurrences(of: "=", with: "")

        // Act
        let code = try #require(PairingCode("  trestle-pair-1.\(base64url)\n"))

        // Assert
        #expect(code.name == "Clu")
        #expect(code.pin == Data(repeating: 9, count: 32))
        #expect(code.addresses.compactMap(NetworkTransport.endpoint).count == 2)
    }

    @Test func aPairingCodeWithoutAKeyToPinIsRefused() throws {
        // Arrange: the fixture's code carries "example" where the key hash goes.
        let fixture = try Fixture.load("09-pairing.json")
        let opened = try #require(fixture.exchange.first { $0.message["result"]?["code"] != nil })
        guard case .string(let text) = opened.message["result"]?["code"] else {
            Issue.record("the fixture has no code")
            return
        }

        // Act, Assert
        #expect(PairingCode(text) == nil)
        #expect(PairingCode("not a code") == nil)
    }

    @Test func addressesNeedAHostAndAPort() {
        #expect(NetworkTransport.endpoint("100.64.0.2:4485") != nil)
        #expect(NetworkTransport.endpoint("[::1]:4485") != nil)
        #expect(NetworkTransport.endpoint("100.64.0.2") == nil)
        #expect(NetworkTransport.endpoint("[::1]4485") == nil)
        #expect(NetworkTransport.endpoint(":4485") == nil)
        #expect(NetworkTransport.endpoint("host:99999") == nil)
    }

    @Test func parsedJSONKeepsBooleansApartFromOneAndZero() throws {
        // Arrange
        let json = Data(#"{"yes": true, "no": false, "one": 1, "zero": 0, "half": 1.5, "none": null, "list": ["1", [true]]}"#.utf8)

        // Act
        let value = try JSONValue(parsing: json)

        // Assert
        #expect(value == .object([
            "yes": .bool(true), "no": .bool(false), "one": .number(1), "zero": .number(0), "half": .number(1.5),
            "none": .null, "list": .array([.string("1"), .array([.bool(true)])]),
        ]))
    }
}

import Foundation
import Testing
@testable import Trestle
import TrestleKit

/// Which tab a session link opens, among this device's runners.
struct SessionLinkTargetTests {
    private let ivy = Data(repeating: 1, count: 32)
    private let clu = Data(repeating: 2, count: 32)

    @Test func aLinkOpensTheSessionOnTheRunnerWithItsKey() throws {
        // Arrange
        let link = try #require(SessionLink(pin: clu, sessionId: "claude:4f9d"))

        // Act
        let target = SessionLinkTarget(link, among: [
            LinkRunner(id: "local", pin: ivy, isConnecting: false),
            LinkRunner(id: "clu", pin: clu, isConnecting: false),
        ])

        // Assert
        #expect(target == .open(SessionReference(runnerID: "clu", sessionId: "claude:4f9d")))
    }

    @Test func aLinkWaitsWhileThisMacsRunnerHasntReportedItsKey() throws {
        // Arrange
        let link = try #require(SessionLink(pin: ivy, sessionId: "claude:4f9d"))

        // Act
        let target = SessionLinkTarget(link, among: [
            LinkRunner(id: "local", pin: nil, isConnecting: true),
            LinkRunner(id: "clu", pin: clu, isConnecting: false),
        ])

        // Assert
        #expect(target == .waiting)
    }

    @Test func aLinkForARunnerThisDeviceDoesntKnowOpensNothing() throws {
        // Arrange
        let link = try #require(SessionLink(pin: Data(repeating: 3, count: 32), sessionId: "claude:4f9d"))

        // Act
        let unreachableHere = SessionLinkTarget(link, among: [
            LinkRunner(id: "local", pin: nil, isConnecting: false),
            LinkRunner(id: "clu", pin: clu, isConnecting: true),
        ])
        let noRunners = SessionLinkTarget(link, among: [])

        // Assert
        #expect(unreachableHere == .unknownRunner)
        #expect(noRunners == .unknownRunner)
    }
}

import Foundation
import Testing
@testable import Trestle

struct ComputerUseTests {
    @Test func pushesAreHeldBackUntilSomeoneTurnsThatOff() throws {
        // Arrange
        let suite = "ComputerUseTests-\(UUID().uuidString)"
        let defaults = try #require(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }

        // Act
        let atFirst = ComputerUse.holdsPushes(in: defaults)
        defaults.set(false, forKey: ComputerUse.holdsPushesKey)

        // Assert
        #expect(atFirst)
        #expect(!ComputerUse.holdsPushes(in: defaults))
    }

    @Test(arguments: [
        (unusedFor: 0.0, isLocked: false, isOnScreen: true, isInUse: true),
        (unusedFor: 119, isLocked: false, isOnScreen: true, isInUse: true),
        (unusedFor: 120, isLocked: false, isOnScreen: true, isInUse: false),
        (unusedFor: 0, isLocked: true, isOnScreen: true, isInUse: false),
        (unusedFor: 0, isLocked: false, isOnScreen: false, isInUse: false),
    ])
    func aMacIsInUseUntilItsLeftAloneLockedOrGivenToAnotherAccount(
        unusedFor: Double, isLocked: Bool, isOnScreen: Bool, isInUse: Bool
    ) {
        // Act
        let found = ComputerUse.isInUse(unusedFor: unusedFor, isLocked: isLocked, isOnScreen: isOnScreen)

        // Assert
        #expect(found == isInUse)
    }
}

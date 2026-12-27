#if os(macOS)
import Testing
@testable import Trestle

@MainActor
struct AboutPanelTests {
    @Test func showsTheNoticesOfEverythingTheAppCarries() {
        // Act
        let notices = AboutPanel.notices

        // Assert
        for software in ["\nSparkle ", "\nmarkdown-it ", "\ngithub.com/yuin/goldmark ", "\nclaude-agent-acp "] {
            #expect(notices.contains(software), "The notices leave out \(software)")
        }
    }
}
#endif

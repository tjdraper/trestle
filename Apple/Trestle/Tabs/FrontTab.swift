import SwiftUI

extension EnvironmentValues {
    /// False for an iPad tab behind another. Always true on the Mac, whose tabs are windows.
    @Entry var isFrontTab = true
}

extension View {
    /// Publishes a value for the menu bar only from the tab in front, since an iPad keeps the tabs
    /// behind it in the window too.
    func focusedSceneValueInFront<Value>(_ key: WritableKeyPath<FocusedValues, Value?>, _ value: Value?) -> some View {
        modifier(FrontTabSceneValue(key: key, value: value))
    }
}

private struct FrontTabSceneValue<Value>: ViewModifier {
    let key: WritableKeyPath<FocusedValues, Value?>
    let value: Value?
    @Environment(\.isFrontTab) private var isFrontTab

    func body(content: Content) -> some View {
        content.focusedSceneValue(key, isFrontTab ? value : nil)
    }
}

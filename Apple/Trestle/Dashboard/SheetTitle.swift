import SwiftUI

extension View {
    /// A sheet's title above its content, since a Mac sheet doesn't show `navigationTitle`.
    func sheetTitle(_ title: String) -> some View {
        safeAreaInset(edge: .top, spacing: 0) {
            Text(title)
                .font(.title2)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding([.horizontal, .top], 20)
        }
    }
}

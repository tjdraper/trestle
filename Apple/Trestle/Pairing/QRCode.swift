import CoreImage
import CoreImage.CIFilterBuiltins
import SwiftUI
import Vision

/// A pairing code drawn as a QR code, and read back from a picture of one.
enum QRCode {
    /// Drawn dark on light whatever the appearance, since a scanner needs the contrast.
    static func image(for text: String) -> CGImage? {
        let filter = CIFilter.qrCodeGenerator()
        filter.message = Data(text.utf8)
        filter.correctionLevel = "M"
        guard let output = filter.outputImage?.transformed(by: CGAffineTransform(scaleX: 8, y: 8)) else { return nil }
        return CIContext().createCGImage(output, from: output.extent)
    }

    /// The text of the first QR code in a picture, such as a screenshot of another device's code.
    static func read(from url: URL) async -> String? {
        let request = DetectBarcodesRequest()
        guard let results = try? await request.perform(on: url) else { return nil }
        return results.first { $0.symbology == .qr }?.payloadString
    }
}

struct QRCodeView: View {
    let text: String

    var body: some View {
        if let image = QRCode.image(for: text) {
            Image(decorative: image, scale: 1)
                .interpolation(.none)
                .resizable()
                .scaledToFit()
                .padding(12)
                .background(.white, in: .rect(cornerRadius: 8))
                .accessibilityLabel("Pairing code as a QR code")
        }
    }
}

#if os(iOS)
import AVFoundation
import SwiftUI
import UIKit

/// The system's camera, over the whole screen, for one photo to attach. The photo is only attached,
/// never saved to the photo library.
struct CameraPhoto: UIViewControllerRepresentable {
    static var isAvailable: Bool { UIImagePickerController.isSourceTypeAvailable(.camera) }

    /// Asks the first time. Without access the system's camera opens anyway, as a black screen that
    /// doesn't say why.
    static func isAllowed() async -> Bool {
        await AVCaptureDevice.requestAccess(for: .video)
    }

    let taken: (UIImage) -> Void
    @Environment(\.dismiss) private var dismiss

    func makeCoordinator() -> Coordinator { Coordinator() }

    func makeUIViewController(context: Context) -> UIImagePickerController {
        let camera = UIImagePickerController()
        camera.sourceType = .camera
        camera.delegate = context.coordinator
        return camera
    }

    func updateUIViewController(_: UIImagePickerController, context: Context) {
        context.coordinator.finished = { image in
            if let image { taken(image) }
            dismiss()
        }
    }

    final class Coordinator: NSObject, UIImagePickerControllerDelegate, UINavigationControllerDelegate {
        var finished: ((UIImage?) -> Void)?

        func imagePickerController(
            _: UIImagePickerController, didFinishPickingMediaWithInfo info: [UIImagePickerController.InfoKey: Any]
        ) {
            finished?(info[.originalImage] as? UIImage)
        }

        func imagePickerControllerDidCancel(_: UIImagePickerController) {
            finished?(nil)
        }
    }
}
#endif

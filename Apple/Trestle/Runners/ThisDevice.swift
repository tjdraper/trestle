import Foundation
import TrestleKit
#if os(iOS)
import UIKit
#endif

/// How this device names itself to runners.
@MainActor
enum ThisDevice {
    static var hello: ClientHello {
        ClientHello(name: "Trestle", version: version, platform: platform, app: app)
    }

    static var app: AppBuild {
        AppBuild(version: version, build: build, expiresAt: expiresAt)
    }

    static var build: String {
        Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "0"
    }

    /// When TestFlight stops opening this build, 90 days after it was uploaded, from the date the
    /// release script stamps, which every other build leaves empty.
    static var expiresAt: Date? {
        guard let stamped = Bundle.main.object(forInfoDictionaryKey: "TrestleBuildDate") as? String,
              let built = try? Date(stamped, strategy: .iso8601)
        else { return nil }
        return built.addingTimeInterval(90 * 24 * 60 * 60)
    }

    static var newDevice: NewDevice {
        NewDevice(name: name, platform: platform)
    }

    static var version: String {
        Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "0"
    }

    /// The Apple Developer team that signed the app, which its push key belongs to.
    static var teamID: String {
        Bundle.main.object(forInfoDictionaryKey: "TrestleTeamID") as? String ?? ""
    }

    static var platform: String {
        #if os(macOS)
        "macOS"
        #else
        UIDevice.current.userInterfaceIdiom == .pad ? "iPadOS" : "iOS"
        #endif
    }

    static var name: String {
        #if os(macOS)
        Host.current().localizedName ?? "Mac"
        #else
        UIDevice.current.name
        #endif
    }
}

#if os(macOS)
/// Where the runner on this Mac keeps its socket (§4 of the plan).
enum LocalRunnerPaths {
    static var socket: String {
        FileManager.default.homeDirectoryForCurrentUser
            .appending(path: "Library/Application Support/Trestle/runner.sock")
            .path(percentEncoded: false)
    }
}
#endif

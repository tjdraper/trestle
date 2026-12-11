// swift-tools-version: 6.2

import PackageDescription

// The same concurrency behavior as the app target's SWIFT_APPROACHABLE_CONCURRENCY and member import visibility.
let swiftSettings: [SwiftSetting] = [
    .enableUpcomingFeature("NonisolatedNonsendingByDefault"),
    .enableUpcomingFeature("InferIsolatedConformances"),
    .enableUpcomingFeature("MemberImportVisibility"),
]

let swiftLint: Target.PluginUsage = .plugin(name: "SwiftLintBuildToolPlugin", package: "SwiftLintPlugins")

let package = Package(
    name: "TrestleKit",
    platforms: [.macOS(.v26), .iOS(.v26)],
    products: [
        .library(name: "TrestleKit", targets: ["TrestleKit"]),
    ],
    dependencies: [
        .package(url: "https://github.com/SimplyDanny/SwiftLintPlugins", exact: "0.63.2"),
    ],
    targets: [
        .target(name: "TrestleKit", swiftSettings: swiftSettings, plugins: [swiftLint]),
        .testTarget(
            name: "TrestleKitTests",
            dependencies: ["TrestleKit"],
            swiftSettings: swiftSettings,
            plugins: [swiftLint]
        ),
    ]
)

// swift-tools-version:6.0
import PackageDescription

// The macOS app: a menu bar app that runs the prosemend server and opens a
// panel for the selected text. ProsemendKit holds what is tested without a
// screen; Prosemend is the app around it.
let package = Package(
    name: "Prosemend",
    platforms: [.macOS(.v14)],
    targets: [
        .target(name: "ProsemendKit"),
        .executableTarget(name: "Prosemend", dependencies: ["ProsemendKit"]),
        .testTarget(name: "ProsemendKitTests", dependencies: ["ProsemendKit"]),
    ],
    swiftLanguageModes: [.v5]
)

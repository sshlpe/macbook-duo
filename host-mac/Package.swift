// swift-tools-version: 6.0
import PackageDescription

// Host del Mac. Por ahora es el emisor mínimo del spike de latencia:
// ScreenCaptureKit → libwebrtc (H.264 por VideoToolbox) → Safari en el Duo.
let package = Package(
    name: "DuoHost",
    platforms: [.macOS(.v14)],
    dependencies: [
        .package(url: "https://github.com/stasel/WebRTC.git", exact: "159.0.0"),
    ],
    targets: [
        .executableTarget(
            name: "DuoHost",
            dependencies: [.product(name: "WebRTC", package: "WebRTC")],
            swiftSettings: [.swiftLanguageMode(.v5)],
            // SwiftPM copia WebRTC.framework junto al ejecutable pero no agrega el rpath para encontrarlo.
            linkerSettings: [.unsafeFlags(["-Xlinker", "-rpath", "-Xlinker", "@executable_path"])]
        ),
    ]
)

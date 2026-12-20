// swift-tools-version: 6.0
import PackageDescription

// - DuoCore: captura de pantalla, protocolo generado, utilidades compartidas.
// - DuoHost: la app de barra de menú (se empaqueta como .app con scripts/bundle.sh).
// - DuoLatency: el emisor del spike de latencia, para volver a medir (spikes/README.md §3b).
let rpath: [LinkerSetting] = [
    // SwiftPM copia WebRTC.framework junto al ejecutable pero no agrega el rpath. En el .app va en Frameworks/.
    .unsafeFlags(["-Xlinker", "-rpath", "-Xlinker", "@executable_path",
                  "-Xlinker", "-rpath", "-Xlinker", "@executable_path/../Frameworks"]),
]

let package = Package(
    name: "DuoHost",
    platforms: [.macOS(.v14)],
    dependencies: [
        .package(url: "https://github.com/stasel/WebRTC.git", exact: "159.0.0"),
    ],
    targets: [
        // Declaraciones de la API privada CGVirtualDisplay (pantalla virtual del tamaño del Duo, E4).
        .target(name: "CGVirtualDisplayBridge"),
        // Header del ADM inyectable de WebRTC, que el paquete no publica para macOS (audio del Mac, E6).
        .target(name: "WebRTCAudioShim", dependencies: [.product(name: "WebRTC", package: "WebRTC")]),
        .target(
            name: "DuoCore",
            dependencies: ["CGVirtualDisplayBridge", .product(name: "WebRTC", package: "WebRTC")],
            swiftSettings: [.swiftLanguageMode(.v5)]
        ),
        .executableTarget(
            name: "DuoHost",
            dependencies: ["DuoCore", "WebRTCAudioShim", .product(name: "WebRTC", package: "WebRTC")],
            swiftSettings: [.swiftLanguageMode(.v5)],
            linkerSettings: rpath
        ),
        .executableTarget(
            name: "DuoDisplayProbe",
            dependencies: ["DuoCore", "CGVirtualDisplayBridge"],
            swiftSettings: [.swiftLanguageMode(.v5)],
            linkerSettings: rpath
        ),
        .executableTarget(
            name: "DuoLatency",
            dependencies: ["DuoCore", .product(name: "WebRTC", package: "WebRTC")],
            swiftSettings: [.swiftLanguageMode(.v5)],
            linkerSettings: rpath
        ),
    ]
)

// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "OpenKyrozenDesktop",
    platforms: [.macOS(.v15)],
    products: [.executable(name: "OpenKyrozenDesktop", targets: ["OpenKyrozenDesktop"])],
    targets: [
        .executableTarget(name: "OpenKyrozenDesktop"),
        .testTarget(name: "DesktopTests", dependencies: ["OpenKyrozenDesktop"]),
    ],
    swiftLanguageModes: [.v5]
)

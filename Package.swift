// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "MovieStats",
    platforms: [
        .macOS(.v14)
    ],
    dependencies: [
        .package(path: "Vendor/swift-markdown-ui"),
    ],
    targets: [
        .executableTarget(
            name: "MovieStats",
            dependencies: [
                .product(name: "MarkdownUI", package: "swift-markdown-ui"),
            ],
            path: "Sources/MovieStats"
        ),
        .testTarget(
            name: "MovieStatsTests",
            dependencies: ["MovieStats"],
            path: "Tests/MovieStatsTests"
        ),
    ]
)

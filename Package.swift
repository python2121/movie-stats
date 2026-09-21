// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "MovieStats",
    platforms: [
        .macOS(.v14),
        .iOS(.v17),
    ],
    products: [
        // Platform-neutral library: models, the SQLite store, the
        // classifier/parser services, and the snapshot contract. Consumed by
        // the Mac executable below and by the iPhone app in MovieStatsPhone/.
        .library(name: "MovieStatsCore", targets: ["MovieStatsCore"]),
    ],
    dependencies: [
        .package(path: "Vendor/swift-markdown-ui"),
    ],
    targets: [
        .target(
            name: "MovieStatsCore",
            path: "Sources/MovieStatsCore"
        ),
        .executableTarget(
            name: "MovieStats",
            dependencies: [
                "MovieStatsCore",
                .product(name: "MarkdownUI", package: "swift-markdown-ui"),
            ],
            path: "Sources/MovieStats"
        ),
        .testTarget(
            name: "MovieStatsTests",
            dependencies: ["MovieStats", "MovieStatsCore"],
            path: "Tests/MovieStatsTests"
        ),
    ]
)

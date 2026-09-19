// swift-tools-version:5.9
import PackageDescription

let package = Package(
  name: "swift-markdown-ui",
  platforms: [.macOS(.v12), .iOS(.v15), .tvOS(.v15), .macCatalyst(.v15), .watchOS(.v8)],
  products: [.library(name: "MarkdownUI", targets: ["MarkdownUI"])],
  dependencies: [
    .package(path: "../NetworkImage"),
    .package(url: "https://github.com/swiftlang/swift-cmark", from: "0.4.0"),
  ],
  targets: [
    .target(
      name: "MarkdownUI",
      dependencies: [
        .product(name: "cmark-gfm", package: "swift-cmark"),
        .product(name: "cmark-gfm-extensions", package: "swift-cmark"),
        .product(name: "NetworkImage", package: "NetworkImage"),
      ]
    )
  ]
)

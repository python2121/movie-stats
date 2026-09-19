// swift-tools-version:5.9
import PackageDescription

let package = Package(
  name: "NetworkImage",
  platforms: [.macOS(.v11), .iOS(.v14), .tvOS(.v14), .watchOS(.v7)],
  products: [.library(name: "NetworkImage", targets: ["NetworkImage"])],
  targets: [.target(name: "NetworkImage")]
)

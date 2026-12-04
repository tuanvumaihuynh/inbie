// swift-tools-version: 6.2
import PackageDescription

let package = Package(
    name: "InbieKit",
    platforms: [.macOS(.v26)],
    products: [
        .library(name: "InbieKit", targets: ["InbieKit"])
    ],
    dependencies: [
        .package(url: "https://github.com/connectrpc/connect-swift.git", exact: "1.2.3"),
        .package(url: "https://github.com/apple/swift-nio.git", exact: "2.105.3"),
        .package(url: "https://github.com/apple/swift-protobuf.git", exact: "1.42.1"),
    ],
    targets: [
        .target(
            name: "InbieKit",
            dependencies: [
                .product(name: "Connect", package: "connect-swift"),
                .product(name: "NIOCore", package: "swift-nio"),
                .product(name: "NIOHTTP1", package: "swift-nio"),
                .product(name: "NIOPosix", package: "swift-nio"),
                .product(name: "SwiftProtobuf", package: "swift-protobuf"),
            ]
        ),
        .testTarget(
            name: "InbieKitTests",
            dependencies: [
                "InbieKit",
                .product(name: "Connect", package: "connect-swift"),
                .product(name: "NIOCore", package: "swift-nio"),
                .product(name: "NIOHTTP1", package: "swift-nio"),
                .product(name: "NIOPosix", package: "swift-nio"),
                .product(name: "SwiftProtobuf", package: "swift-protobuf"),
            ]
        ),
    ],
    swiftLanguageModes: [.v6]
)

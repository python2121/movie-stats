import Testing
@testable import MovieStats
@testable import MovieStatsCore

@Test func smokeTestTargetIsWired() {
    #expect(MovieType.uhdRemux.rawValue == "4K UHD Remux")
}

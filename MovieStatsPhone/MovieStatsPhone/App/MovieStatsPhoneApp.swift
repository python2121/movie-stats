import MovieStatsCore
import SwiftUI

@main
struct MovieStatsPhoneApp: App {
    @State private var library = LibraryModel()
    @State private var playback = PlaybackSettings()
    @Environment(\.scenePhase) private var scenePhase

    init() {
        // Posters come straight from TMDB's CDN and are cached by URL, so a
        // generous disk cap keeps the wall instant after the first scroll
        // without the app storing artwork of its own. Must run before
        // anything touches URLSession.shared — it captures the cache once.
        URLCache.shared = URLCache(memoryCapacity: 32 << 20, diskCapacity: 160 << 20)
    }

    var body: some Scene {
        WindowGroup {
            RootView()
                .environment(library)
                .environment(playback)
                .onChange(of: scenePhase) { _, phase in
                    if phase == .active {
                        Task { await library.refresh() }
                    }
                }
                .onChange(of: library.manifest, initial: true) { _, manifest in
                    if let manifest { playback.seed(from: manifest) }
                }
        }
    }
}

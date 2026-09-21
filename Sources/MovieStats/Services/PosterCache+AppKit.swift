import AppKit
import MovieStatsCore

extension PosterCache {
    /// Reads a cached poster back as an `NSImage`. Returns nil if absent.
    static func loadPoster(forTMDBID id: Int) -> NSImage? {
        cachedPosterURL(forTMDBID: id).flatMap { NSImage(contentsOf: $0) }
    }
}

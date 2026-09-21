import Foundation

/// One auxiliary video file (a deleted scene, featurette, behind-the-
/// scenes clip, etc.) living in a Plex-style extras subfolder inside a
/// movie's wrapper. Persisted in the `extras` table so future sessions
/// can surface the bonus content alongside the main movie.
///
/// Two writers: the import wizard's Multiple Videos step (user marks a
/// video as Extra, the renamer parks it in `Other/`), and the rescan
/// pass (`ExtrasScanner` + `MovieStore.reconcileExtras`), which
/// discovers hand-placed extras folders and keeps rows in sync with
/// disk.
public struct ExtraFile: Identifiable, Hashable, Sendable {
    /// Final on-disk path inside the library, e.g.
    /// `<library>/Movie (Year) {tmdb-N}/Other/Deleted Scene 01.mkv`.
    public let path: String
    /// The parent movie's library path, when we could identify it
    /// (the parent had a confirmed TMDB match at import time).
    public let parentMoviePath: String?
    /// The parent movie's TMDB id. Kept on the row even when
    /// `parentMoviePath` is nil so a future rescan can re-attribute.
    public let parentTMDBId: Int?
    /// The Plex/Jellyfin extras-folder name the file lives in, display-
    /// cased ("Other", "Featurettes", "Behind The Scenes"). Import-time
    /// rows are always "Other"; rescan discovery derives it from the
    /// nearest extras-named folder component.
    public let category: String
    public let filename: String
    public let size: Int64
    /// First-time-recorded timestamp. Not touched by future updates.
    public let addedAt: TimeInterval

    public var id: String { path }

    public init(
        path: String,
        parentMoviePath: String?,
        parentTMDBId: Int?,
        category: String,
        filename: String,
        size: Int64,
        addedAt: TimeInterval
    ) {
        self.path = path
        self.parentMoviePath = parentMoviePath
        self.parentTMDBId = parentTMDBId
        self.category = category
        self.filename = filename
        self.size = size
        self.addedAt = addedAt
    }
}


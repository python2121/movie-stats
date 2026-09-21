import Foundation

/// On-disk cache of TMDB poster artwork, one JPEG per TMDB id. The Mac
/// matcher writes here at confirm time; the detail views read. Platform-
/// neutral: callers turn the URL / bytes into an image themselves.
public enum PosterCache {
    /// `<Application Support>/MovieStats/posters`, created lazily.
    public static func directoryURL() -> URL? {
        let fm = FileManager.default
        guard let support = try? fm.url(
            for: .applicationSupportDirectory,
            in: .userDomainMask,
            appropriateFor: nil,
            create: true
        ) else { return nil }
        let dir = support
            .appendingPathComponent("MovieStats", isDirectory: true)
            .appendingPathComponent("posters", isDirectory: true)
        try? fm.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir
    }

    /// File URL for a given TMDB id. Suffix is fixed `.jpg` because TMDB
    /// always serves JPEGs at /t/p/.
    public static func posterURL(forTMDBID id: Int) -> URL? {
        directoryURL()?.appendingPathComponent("\(id).jpg")
    }

    public static func hasPoster(forTMDBID id: Int) -> Bool {
        guard let url = posterURL(forTMDBID: id) else { return false }
        return FileManager.default.fileExists(atPath: url.path)
    }

    /// Saves the given image bytes to disk for `tmdbID`. No-ops on nil/empty.
    public static func savePoster(_ data: Data?, forTMDBID id: Int) {
        guard let data, !data.isEmpty, let url = posterURL(forTMDBID: id) else { return }
        try? data.write(to: url, options: .atomic)
    }

    /// URL of the cached poster if one exists on disk, else nil.
    public static func cachedPosterURL(forTMDBID id: Int) -> URL? {
        guard let url = posterURL(forTMDBID: id),
              FileManager.default.fileExists(atPath: url.path) else { return nil }
        return url
    }

    /// Downloads a poster for `tmdbID` from TMDB and writes it locally, but
    /// only if the path is non-nil and we don't already have it.
    @discardableResult
    public static func downloadIfNeeded(tmdbID: Int, posterPath: String?) async -> Bool {
        guard let posterPath, !posterPath.isEmpty else { return false }
        if hasPoster(forTMDBID: tmdbID) { return true }
        do {
            let data = try await TMDBService.downloadImage(path: posterPath)
            savePoster(data, forTMDBID: tmdbID)
            return data != nil
        } catch {
            return false
        }
    }
}

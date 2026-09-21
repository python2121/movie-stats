import Foundation

/// Recursively finds movie files in a directory, including subfolders.
public enum DirectoryScanner {
    /// File extensions we consider to be "movies". Lowercased for comparison.
    public static let movieExtensions: Set<String> = [
        "mp4", "mkv", "avi", "mov", "m4v", "wmv",
        "flv", "webm", "mpg", "mpeg", "m2ts", "ts", "vob", "ogv",
    ]

    /// Plex/Jellyfin-recognized extras subfolder names. A video nested
    /// underneath any of these (anywhere between the scan root and the
    /// file) is bonus content, not a main movie — gets filtered out
    /// of the library catalog so it doesn't end up in `movies`
    /// alongside the matched titles. The `extras` table still tracks
    /// them by their full path.
    ///
    /// Match is case-insensitive on the whole path component, so
    /// `Other/foo.mkv` is an extra but a movie literally titled
    /// `The Others (2001) {tmdb-...}` (wrapper basename is the whole
    /// canonical title, not "Other") doesn't false-positive.
    public static let extrasFolderNames: Set<String> = [
        "behind the scenes",
        "deleted scenes",
        "extras",
        "featurettes",
        "interviews",
        "scenes",
        "shorts",
        "trailers",
        "other",
        // Not Plex-recognized, but a scene-release sample carries the full
        // Title.Year release name, so it confident-matches TMDB and imports
        // as a main movie unless its folder is filtered here.
        "sample",
        "samples",
    ]

    /// One walk, both halves: the main movies the catalog tracks and the
    /// extras-folder videos the catalog filters out. The rescan pass needs
    /// the second half too — it feeds the `extras` discovery/reconcile.
    public struct WalkResult: Sendable {
        public var mains: [ScannedFile] = []
        public var extras: [ScannedFile] = []

        public init(mains: [ScannedFile] = [], extras: [ScannedFile] = []) {
            self.mains = mains
            self.extras = extras
        }
    }

    /// `onFound` fires synchronously on the walking thread with the running
    /// count of main movies (extras already excluded, so the number matches
    /// `mains.count`) — drives the strip's live counter.
    public static func scanPartitioned(
        directory url: URL,
        onFound: ((Int) -> Void)? = nil
    ) -> WalkResult {
        let rootPath = url.standardizedFileURL.path
        let rootPrefix = rootPath.hasSuffix("/") ? rootPath : rootPath + "/"
        var found = 0
        let all = FileScanner.scan(directory: url, extensions: movieExtensions) { file in
            guard let onFound, isMainMovie(file.path, rootPrefix: rootPrefix) else { return }
            found += 1
            onFound(found)
        }
        var result = WalkResult()
        for file in all {
            if isMainMovie(file.path, rootPrefix: rootPrefix) {
                result.mains.append(file)
            } else {
                result.extras.append(file)
            }
        }
        return result
    }

    public static func scan(
        directory url: URL,
        onFound: ((Int) -> Void)? = nil
    ) -> [ScannedFile] {
        scanPartitioned(directory: url, onFound: onFound).mains
    }

    /// Whether a file at `path` would be cataloged by a scan rooted at
    /// `rootPrefix`: movie extension and not nested in an extras folder.
    /// Used by the reconcile sweep (`MovieStore.replaceAll`) to distinguish
    /// a row renamed mid-walk (file exists AND still qualifies → spare)
    /// from one the scan filters by design, like a legacy row under an
    /// `Extras/` dir (file exists but no longer qualifies → sweep).
    public static func wouldCatalog(path: String, rootPrefix: String) -> Bool {
        movieExtensions.contains((path as NSString).pathExtension.lowercased())
            && isMainMovie(path, rootPrefix: rootPrefix)
    }

    /// Whether a file at `path` would land in the walk's `extras` half:
    /// movie extension, under the root, and nested in an extras folder.
    /// The extras-reconcile sweep uses this the way `replaceAll` uses
    /// `wouldCatalog` — to spare a row the walk missed only because the
    /// file moved into place mid-walk.
    public static func wouldTrackAsExtra(path: String, rootPrefix: String) -> Bool {
        movieExtensions.contains((path as NSString).pathExtension.lowercased())
            && path.hasPrefix(rootPrefix)
            && !isMainMovie(path, rootPrefix: rootPrefix)
    }

    /// Whether `path` is a main library movie rather than a video nested in
    /// a Plex-style extras folder (see `extrasFolderNames`).
    private static func isMainMovie(_ path: String, rootPrefix: String) -> Bool {
        guard path.hasPrefix(rootPrefix) else { return true }
        let relative = String(path.dropFirst(rootPrefix.count))
        // Drop the filename itself — only intermediate folder
        // components are relevant to the extras check.
        let folders = relative.split(separator: "/").dropLast()
        return !folders.contains { extrasFolderNames.contains($0.lowercased()) }
    }
}

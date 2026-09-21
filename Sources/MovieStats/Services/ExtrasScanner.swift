import MovieStatsCore
import Foundation

/// Builds `extras` rows from the videos a library walk filtered out as
/// extras-folder content, attributing each to the movie whose wrapper
/// contains it. Pure — safe off the main actor.
///
/// Until this existed the `extras` table had exactly one writer (the import
/// wizard's Extra marks), so a hand-placed `Other/` or `Featurettes/` folder
/// inside a library wrapper was invisible to the app forever. Now every
/// rescan discovers them; `MovieStore.reconcileExtras` handles persistence
/// (added_at preservation, TMDB-id resolution, stale-row sweep).
enum ExtrasScanner {
    static func scan(extras: [ScannedFile], mains: [ScannedFile], root: String) -> [ExtraFile] {
        guard !extras.isEmpty else { return [] }

        var videosByDir: [String: [ScannedFile]] = [:]
        for video in mains {
            let dir = (video.path as NSString).deletingLastPathComponent
            videosByDir[dir, default: []].append(video)
        }

        let now = Date().timeIntervalSince1970
        return extras.map { file in
            ExtraFile(
                path: file.path,
                parentMoviePath: owningMovie(
                    extraPath: file.path,
                    extraFilename: file.filename,
                    root: root,
                    videosByDir: videosByDir
                ),
                // Resolved from the movies table at reconcile time — the
                // walk is pure and has no view of TMDB matches.
                parentTMDBId: nil,
                category: category(forPath: file.path),
                filename: file.filename,
                size: file.size,
                addedAt: now
            )
        }
    }

    /// Walks up from the extra's folder toward the scan root until a
    /// directory directly containing main videos is found — the wrapper.
    /// Same contract as `SubtitleScanner.owningVideo`: a video whose
    /// basename prefixes the extra's filename wins; otherwise a sole video
    /// wins; with several videos and no prefix match the extra stays
    /// unattributed rather than guessing.
    private static func owningMovie(
        extraPath: String,
        extraFilename: String,
        root: String,
        videosByDir: [String: [ScannedFile]]
    ) -> String? {
        let extraLower = extraFilename.lowercased()
        var dir = (extraPath as NSString).deletingLastPathComponent
        while true {
            if let candidates = videosByDir[dir] {
                if let prefixed = candidates.first(where: { video in
                    let base = (video.filename as NSString).deletingPathExtension.lowercased()
                    return !base.isEmpty && extraLower.hasPrefix(base)
                }) {
                    return prefixed.path
                }
                if candidates.count == 1 { return candidates[0].path }
                return nil
            }
            if dir == root || !dir.hasPrefix(root) { return nil }
            dir = (dir as NSString).deletingLastPathComponent
        }
    }

    /// The extras-folder component nearest the file, in display casing —
    /// `Movie/Extras/Featurettes/a.mkv` reads as "Featurettes", not
    /// "Extras". `.capitalized` instead of a parallel display-name map so
    /// `DirectoryScanner.extrasFolderNames` stays the single source of truth.
    private static func category(forPath path: String) -> String {
        let folders = path.split(separator: "/").dropLast()
        for component in folders.reversed()
        where DirectoryScanner.extrasFolderNames.contains(component.lowercased()) {
            return component.capitalized
        }
        return "Other"
    }
}

import Foundation

/// Sort orders for the grouped library list. Raw values are the menu labels
/// (and the persisted form), so keep them stable.
public enum MovieSortMode: String, CaseIterable, Identifiable, Sendable {
    case sizeDescending = "Largest First"
    case titleAscending = "Title A→Z"
    case ratingDescending = "Highest Rated"
    case personalRatingDescending = "My Rating"
    case bitrateDescending = "Highest Bitrate"
    case runtimeAscending = "Shortest Runtime"
    case yearDescending = "Newest First"
    case recentlyAdded = "Recently Added"
    case recentlyWatched = "Recently Watched"

    public var id: String { rawValue }
}

/// One library row, possibly representing several on-disk files (different
/// qualities or parts of the same TMDB id + edition). The representative is
/// the largest file in the group and drives most of the row's appearance;
/// the aggregated accessors merge attributes across every file so the user
/// sees the full quality picture without duplicate rows.
public struct MovieRow: Identifiable, Sendable {
    public let rank: Int
    public let representative: MovieFile
    public let allFiles: [MovieFile]
    /// Bonus videos attributed to this movie's TMDB id (unioned across
    /// editions — extras belong to the *movie*, not a cut). Sorted by
    /// filename for stable ordering.
    public let extras: [ExtraFile]

    public var id: String { representative.id }
    public var fileCount: Int { allFiles.count }
    public var totalSize: Int64 { allFiles.reduce(Int64(0)) { $0 + $1.size } }
    /// Identical across every file in the group because edition is part of
    /// the grouping key.
    public var customEdition: String? { representative.customEdition }

    /// Distinct classifier buckets present, in `MovieType.allCases` order so
    /// the chip cluster reads best-quality-first. "Unknown" means "not probed
    /// yet" and is excluded.
    public var movieTypes: [String] {
        let present = Set(allFiles.compactMap(\.movieType))
            .filter { $0 != MovieType.unknown.rawValue }
        return MovieType.allCases.map(\.rawValue).filter { present.contains($0) }
    }
    public var anyDolbyVision: Bool { allFiles.contains(where: { $0.hasDolbyVision }) }
    public var hdrFormats: [String] {
        Array(Set(allFiles.compactMap(\.hdrFormat))).sorted()
    }
    public var any10Bit: Bool { allFiles.contains(where: { $0.is10Bit }) }

    /// Distinct disc / part numbers present, sorted. `[]` for single-file
    /// movies; `[1, 2]` for a 2-disc set.
    public var partNumbers: [Int] {
        Array(Set(allFiles.compactMap(\.partNumber))).sorted()
    }
    public var isMultiPart: Bool { partNumbers.count >= 2 }

    /// Number of distinct quality buckets present. Unprobed rows contribute
    /// nothing.
    public var qualityVariantCount: Int {
        Set(allFiles.compactMap(\.movieType))
            .filter { $0 != MovieType.unknown.rawValue }
            .count
    }

    /// Best quality bucket present, by `MovieType.allCases` order. nil when
    /// nothing in the group has been probed yet.
    public var bestMovieType: String? {
        let present = Set(allFiles.compactMap(\.movieType))
            .filter { $0 != MovieType.unknown.rawValue }
        return MovieType.allCases
            .map(\.rawValue)
            .first(where: { present.contains($0) })
    }

    /// Files at the row's best quality bucket — the answer to "how big is
    /// this movie on disk?" excluding redundant lower-quality copies. Falls
    /// back to every file when nothing has been probed.
    public var bestQualityFiles: [MovieFile] {
        guard let best = bestMovieType else { return allFiles }
        return allFiles.filter { $0.movieType == best }
    }

    /// Sum of every part of the row's best quality variant.
    public var bestQualityTotalSize: Int64 {
        bestQualityFiles.reduce(Int64(0)) { $0 + $1.size }
    }

    public init(rank: Int, representative: MovieFile, allFiles: [MovieFile], extras: [ExtraFile]) {
        self.rank = rank
        self.representative = representative
        self.allFiles = allFiles
        self.extras = extras
    }
}

extension MovieRow {
    /// Collapses files into `(tmdbId, customEdition)` rows, sorts at the row
    /// level, and ranks 1…N by sorted position. Size sorts use each row's
    /// best-quality total rather than any one file's size, so multi-part
    /// movies sit at the rank their on-disk footprint warrants.
    public static func build(
        from movies: [MovieFile],
        extras: [ExtraFile],
        sortedBy sortMode: MovieSortMode
    ) -> [MovieRow] {
        var groups: [String: [MovieFile]] = [:]
        var order: [String] = []
        for movie in movies {
            let key: String
            if let id = movie.tmdbId {
                let edition = (movie.customEdition ?? "")
                    .trimmingCharacters(in: .whitespacesAndNewlines)
                    .lowercased()
                key = "tmdb:\(id)|\(edition)"
            } else {
                // Unmatched files can't be canonically grouped — one bucket
                // per path keeps iteration stable across renders.
                key = "unmatched:\(movie.path)"
            }
            if groups[key] == nil {
                groups[key] = []
                order.append(key)
            }
            groups[key]!.append(movie)
        }

        let extrasByTMDB: [Int: [ExtraFile]] = Dictionary(
            grouping: extras.filter { $0.parentTMDBId != nil },
            by: { $0.parentTMDBId! }
        )

        // Intra-row file order is quality-major: best bucket first, parts
        // ascending within a bucket, size descending as the tiebreak — so a
        // 2-disc 4K + 2-disc 1080p row reads Part 1 (4K), Part 2 (4K),
        // Part 1 (1080p), Part 2 (1080p).
        let typeOrder: [String: Int] = Dictionary(
            uniqueKeysWithValues: MovieType.allCases.enumerated().map { ($1.rawValue, $0) }
        )
        let unranked: [MovieRow] = order.map { key in
            let files = groups[key]!
            let rep = files.max(by: { $0.size < $1.size }) ?? files[0]
            let sorted = files.sorted { a, b in
                let ai = a.movieType.flatMap { typeOrder[$0] } ?? Int.max
                let bi = b.movieType.flatMap { typeOrder[$0] } ?? Int.max
                if ai != bi { return ai < bi }
                switch (a.partNumber, b.partNumber) {
                case let (lhs?, rhs?) where lhs != rhs: return lhs < rhs
                case (nil, _?): return false
                case (_?, nil): return true
                default: return a.size > b.size
                }
            }
            let rowExtras = rep.tmdbId.flatMap { extrasByTMDB[$0] } ?? []
            let sortedExtras = rowExtras.sorted {
                $0.filename.localizedStandardCompare($1.filename) == .orderedAscending
            }
            return MovieRow(rank: 0, representative: rep, allFiles: sorted, extras: sortedExtras)
        }

        let sorted: [MovieRow]
        switch sortMode {
        case .sizeDescending:
            sorted = unranked.sorted { $0.bestQualityTotalSize > $1.bestQualityTotalSize }
        case .titleAscending:
            sorted = unranked.sorted {
                $0.representative.sortTitle
                    .localizedStandardCompare($1.representative.sortTitle) == .orderedAscending
            }
        case .ratingDescending:
            sorted = unranked.sorted { a, b in
                let ar = a.representative.imdbRating ?? -1
                let br = b.representative.imdbRating ?? -1
                if ar != br { return ar > br }
                return a.bestQualityTotalSize > b.bestQualityTotalSize
            }
        case .personalRatingDescending:
            sorted = unranked.sorted { a, b in
                let ar = a.representative.personalRating ?? 0
                let br = b.representative.personalRating ?? 0
                if ar != br { return ar > br }
                let ai = a.representative.imdbRating ?? -1
                let bi = b.representative.imdbRating ?? -1
                if ai != bi { return ai > bi }
                return a.bestQualityTotalSize > b.bestQualityTotalSize
            }
        case .bitrateDescending:
            // Unprobed files (bitrate nil) sink to the bottom.
            sorted = unranked.sorted { a, b in
                let ab = a.representative.bitrate ?? -1
                let bb = b.representative.bitrate ?? -1
                if ab != bb { return ab > bb }
                return a.bestQualityTotalSize > b.bestQualityTotalSize
            }
        case .runtimeAscending:
            // Unknown runtimes (unmatched movies) sink to the bottom.
            sorted = unranked.sorted { a, b in
                let ar = a.representative.runtimeMinutes ?? Int.max
                let br = b.representative.runtimeMinutes ?? Int.max
                if ar != br { return ar < br }
                return a.bestQualityTotalSize > b.bestQualityTotalSize
            }
        case .yearDescending:
            sorted = unranked.sorted { a, b in
                let ay = a.representative.effectiveYear ?? 0
                let by = b.representative.effectiveYear ?? 0
                if ay != by { return ay > by }
                return a.bestQualityTotalSize > b.bestQualityTotalSize
            }
        case .recentlyAdded:
            sorted = unranked.sorted {
                ($0.representative.firstSeenAt ?? .distantPast)
                    > ($1.representative.firstSeenAt ?? .distantPast)
            }
        case .recentlyWatched:
            sorted = unranked.sorted { a, b in
                let aw = a.representative.watchedAt ?? .distantPast
                let bw = b.representative.watchedAt ?? .distantPast
                if aw != bw { return aw > bw }
                return (a.representative.firstSeenAt ?? .distantPast)
                    > (b.representative.firstSeenAt ?? .distantPast)
            }
        }

        return sorted.enumerated().map { idx, row in
            MovieRow(rank: idx + 1, representative: row.representative,
                     allFiles: row.allFiles, extras: row.extras)
        }
    }
}

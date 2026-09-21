import Foundation
import MovieStatsCore
import Observation

/// The phone's read-only view of the library: a local copy of the Mac's
/// snapshot, refreshed from iCloud Drive on launch, on foreground, and on
/// pull-to-refresh. Nothing here writes back to the Mac.
@Observable
@MainActor
final class LibraryModel {
    private(set) var movies: [MovieFile] = []
    private(set) var extras: [ExtraFile] = []
    /// Every grouped row, keyed by representative path. Rebuilt whenever the
    /// database is (re)opened so navigation lookups are O(1).
    private(set) var rowsByID: [String: MovieRow] = [:]
    /// Any file path → its row's id. A filtered list can surface a group
    /// whose largest file was filtered out, so the visible row's id is a
    /// smaller file's path; this maps it back to the full row.
    private var rowIDByPath: [String: String] = [:]
    /// Bumped only when a fresh database actually landed — the thing worth
    /// a haptic, unlike a routine "nothing changed" check.
    private(set) var updateCount = 0
    private(set) var manifest: SnapshotManifest?
    private(set) var source: SnapshotSource?
    private(set) var isSyncing = false
    private(set) var syncError: String?
    private(set) var lastSyncedAt: Date?
    private var store: MovieStore?
    private var refreshTask: Task<Void, Never>?

    init() {
        source = SnapshotSync.currentSource()
        manifest = SnapshotSync.storedManifest()
        openLocalDatabase()
    }

    /// True until a snapshot has actually been opened. A chosen source that
    /// hasn't produced a database yet keeps the welcome screen (and its
    /// instructions) up, with the error shown there.
    var needsSetup: Bool { store == nil }
    var hasLibrary: Bool { store != nil }
    var hasWatchData: Bool { movies.contains { $0.watchedAt != nil } }
    var hasPersonalRatings: Bool { movies.contains { $0.personalRating != nil } }

    var totalSize: Int64 { movies.reduce(Int64(0)) { $0 + $1.size } }
    var matchedCount: Int { movies.filter { $0.tmdbId != nil }.count }
    var watchedCount: Int { movies.filter { $0.watchedAt != nil }.count }
    var movieCount: Int { rowsByID.count }

    // MARK: - Sync

    /// Pulls the snapshot if it changed. A call that lands while a refresh is
    /// already running waits for that one rather than returning at once —
    /// pull-to-refresh during the launch sync should still end with fresh
    /// data on screen.
    func refresh() async {
        if let refreshTask {
            await refreshTask.value
            return
        }
        await runRefresh()
    }

    /// Waits out any in-flight refresh, then pulls again — for a source
    /// change, where the running pull is against the old folder.
    private func refreshAfterInFlight() async {
        while let refreshTask {
            await refreshTask.value
        }
        await runRefresh()
    }

    private func runRefresh() async {
        let task = Task { await performRefresh() }
        refreshTask = task
        await task.value
        refreshTask = nil
    }

    private func performRefresh() async {
        guard let source else { return }
        isSyncing = true
        defer { isSyncing = false }

        // A missing local database forces a full copy even if the manifest
        // hasn't moved (first run, or the app's container was cleared).
        let known = store == nil ? nil : manifest
        do {
            let pull = try await SnapshotSync.pullAsync(from: source, known: known)
            lastSyncedAt = Date()
            if pull.updated {
                store?.close()
                store = nil
                do {
                    try SnapshotSync.promoteIncoming()
                } catch {
                    // Whatever is on disk now is what we have; reopen it so
                    // the arrays never outlive the store they came from.
                    openLocalDatabase()
                    throw error
                }
                openLocalDatabase()
                updateCount += 1
            }
            // Only remember the manifest once its database is the one on
            // disk; otherwise the next refresh would skip the copy.
            if store != nil {
                manifest = pull.manifest
                SnapshotSync.storeManifest(pull.manifest)
                syncError = nil
            }
        } catch {
            syncError = error.localizedDescription
        }
    }

    /// Points the app at a folder the user picked (the `MovieStats` folder in
    /// iCloud Drive) and pulls from it immediately.
    func useFolder(_ url: URL) async {
        do {
            try SnapshotSync.saveBookmark(for: url)
        } catch {
            syncError = "Couldn't keep access to that folder: \(error.localizedDescription)"
            return
        }
        source = .iCloudFolder
        manifest = nil
        await refreshAfterInFlight()
    }

    func useDocuments() async {
        source = .documents
        manifest = nil
        await refreshAfterInFlight()
    }

    func reportPickerFailure(_ error: Error) {
        syncError = "Couldn't open the folder picker: \(error.localizedDescription)"
    }

    /// Drops the folder bookmark. The local copy stays browsable until a new
    /// source is chosen.
    func forgetFolder() {
        SnapshotSync.clearBookmark()
        source = SnapshotSync.currentSource()
    }

    // MARK: - Reads

    func row(forID id: String) -> MovieRow? {
        rowsByID[id] ?? rowIDByPath[id].flatMap { rowsByID[$0] }
    }

    func detail(forTMDBID id: Int) -> TMDBMovieDetail? {
        try? store?.tmdbDetail(forID: id)
    }

    func subtitles(forMoviePath path: String) -> [SubtitleFile] {
        (try? store?.subtitleFiles(forMoviePath: path)) ?? []
    }

    func imdbDatasetDate() -> Date? {
        store?.imdbMetadata().lastDownloadedAt
    }

    private func openLocalDatabase() {
        let url = SnapshotSync.localDatabaseURL
        guard FileManager.default.fileExists(atPath: url.path) else {
            store = nil
            movies = []
            extras = []
            rowsByID = [:]
            rowIDByPath = [:]
            return
        }
        do {
            var opened = try MovieStore(url: url, readOnly: true)
            do {
                movies = try opened.allMovies()
            } catch {
                // A phone build newer than the Mac's snapshot may SELECT a
                // column the snapshot doesn't have. Migrate the local copy
                // (additive columns only), then go back to read-only.
                opened.close()
                try MovieStore(url: url).close()
                opened = try MovieStore(url: url, readOnly: true)
                movies = try opened.allMovies()
            }
            extras = (try? opened.allExtras()) ?? []
            let rows = MovieRow.build(from: movies, extras: extras, sortedBy: .titleAscending)
            rowsByID = Dictionary(rows.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
            rowIDByPath = Dictionary(
                rows.flatMap { row in row.allFiles.map { ($0.path, row.id) } },
                uniquingKeysWith: { first, _ in first }
            )
            store = opened
        } catch {
            store = nil
            movies = []
            extras = []
            rowsByID = [:]
            rowIDByPath = [:]
            syncError = "Couldn't open the library copy: \(error)"
        }
    }
}

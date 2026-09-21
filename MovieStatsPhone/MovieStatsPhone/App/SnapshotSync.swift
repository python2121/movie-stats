import Foundation
import MovieStatsCore

/// Where the phone gets its library snapshot from.
enum SnapshotSource: String, Sendable {
    /// The `MovieStats` folder in iCloud Drive, reached through a security-
    /// scoped bookmark the user granted once via the folder picker.
    case iCloudFolder
    /// `library.sqlite` dropped into this app's Documents folder via Files
    /// (file sharing is on). Handy for a one-off copy or the simulator.
    case documents
}

enum SnapshotSyncError: LocalizedError {
    case noBookmark
    case accessDenied
    case missing(String)
    case unreadable(String, Error)
    case newerSchema(Int)
    /// The manifest and database disagree — iCloud has delivered one but
    /// not yet the other. Transient; the next refresh usually resolves it.
    case stillSyncing(got: Int, expected: Int)
    case timedOut(String)
    case invalidDatabase(String)

    var errorDescription: String? {
        switch self {
        case .noBookmark:
            return "The iCloud Drive folder hasn't been chosen yet."
        case .accessDenied:
            return "iOS wouldn't grant access to the chosen folder. Pick it again in Settings."
        case .missing(let name):
            return "\(name) isn't in this folder. Pick the “MovieStats” folder inside iCloud Drive, or publish from the Mac app (Settings → iPhone) if it hasn't been yet."
        case .unreadable(let name, let error):
            return "Couldn't read \(name): \(error.localizedDescription)"
        case .newerSchema(let version):
            return "The snapshot was written by a newer Mac app (format \(version)). Update this app."
        case .stillSyncing:
            return "iCloud is still delivering the latest snapshot — the database and manifest don't match yet. Try again in a moment."
        case .timedOut(let name):
            return "Still downloading \(name) from iCloud. It keeps downloading in the background — try again in a minute."
        case .invalidDatabase(let detail):
            return "The downloaded snapshot couldn't be opened (\(detail)). It will be re-copied on the next refresh."
        }
    }
}

struct SnapshotPull: Sendable {
    let manifest: SnapshotManifest
    /// True when a fresh, verified database was copied to
    /// `SnapshotSync.incomingDatabaseURL`.
    let updated: Bool
}

/// File plumbing for fetching the snapshot into local storage. Every call
/// here blocks on disk or iCloud, so `LibraryModel` runs `pull` through
/// `pullAsync`, which hops to a GCD queue rather than parking a thread of
/// the cooperative pool.
enum SnapshotSync {
    static let bookmarkKey = "snapshotFolderBookmark"
    static let manifestKey = "snapshotManifest"
    /// A coordinated read of an undownloaded iCloud item blocks until the
    /// bytes arrive. Past this, give up so the UI can recover.
    static let downloadTimeout: TimeInterval = 90

    // MARK: - Locations

    /// The app's private copy lives here. Excluded from backups — it's
    /// derived data the Mac can always republish.
    static let supportDirectory: URL = {
        let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
        var dir = base.appendingPathComponent("MovieStatsPhone", isDirectory: true)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        var values = URLResourceValues()
        values.isExcludedFromBackup = true
        try? dir.setResourceValues(values)
        return dir
    }()

    /// The database the app actually opens.
    static var localDatabaseURL: URL {
        supportDirectory.appendingPathComponent(LibrarySnapshot.databaseFilename)
    }

    /// Where a freshly pulled copy lands before it's swapped in — so the
    /// live database is never overwritten while a store has it open.
    static var incomingDatabaseURL: URL {
        supportDirectory.appendingPathComponent("library.incoming.sqlite")
    }

    static var documentsDirectory: URL {
        FileManager.default.urls(for: .documentDirectory, in: .userDomainMask)[0]
    }

    static var documentsDatabaseURL: URL {
        LibrarySnapshot.databaseURL(in: documentsDirectory)
    }

    // MARK: - Source bookkeeping

    static func currentSource() -> SnapshotSource? {
        if UserDefaults.standard.data(forKey: bookmarkKey) != nil { return .iCloudFolder }
        if FileManager.default.fileExists(atPath: documentsDatabaseURL.path) { return .documents }
        return nil
    }

    static func hasDocumentsDatabase() -> Bool {
        FileManager.default.fileExists(atPath: documentsDatabaseURL.path)
    }

    /// Persists access to a folder the user picked. `url` must be the
    /// security-scoped URL the document picker handed back.
    static func saveBookmark(for url: URL) throws {
        let granted = url.startAccessingSecurityScopedResource()
        defer { if granted { url.stopAccessingSecurityScopedResource() } }
        let data = try url.bookmarkData(options: [], includingResourceValuesForKeys: nil, relativeTo: nil)
        UserDefaults.standard.set(data, forKey: bookmarkKey)
    }

    static func clearBookmark() {
        UserDefaults.standard.removeObject(forKey: bookmarkKey)
    }

    /// Resolves the saved bookmark, refreshing it (inside the security
    /// scope, as required) when iOS reports it stale.
    static func resolveBookmark() throws -> URL {
        guard let data = UserDefaults.standard.data(forKey: bookmarkKey) else {
            throw SnapshotSyncError.noBookmark
        }
        var stale = false
        let url = try URL(resolvingBookmarkData: data, options: [], relativeTo: nil, bookmarkDataIsStale: &stale)
        if stale {
            let granted = url.startAccessingSecurityScopedResource()
            defer { if granted { url.stopAccessingSecurityScopedResource() } }
            if let fresh = try? url.bookmarkData(options: [], includingResourceValuesForKeys: nil, relativeTo: nil) {
                UserDefaults.standard.set(fresh, forKey: bookmarkKey)
            }
        }
        return url
    }

    /// A human-readable name for the chosen folder, for Settings.
    static func bookmarkedFolderDescription() -> String? {
        guard let url = try? resolveBookmark() else { return nil }
        let components = url.pathComponents
        if let idx = components.firstIndex(where: { $0.hasPrefix("com~apple~CloudDocs") }) {
            return "iCloud Drive/" + components[(idx + 1)...].joined(separator: "/")
        }
        return url.lastPathComponent
    }

    static func storedManifest() -> SnapshotManifest? {
        UserDefaults.standard.data(forKey: manifestKey).flatMap { try? LibrarySnapshot.decodeManifest($0) }
    }

    static func storeManifest(_ manifest: SnapshotManifest?) {
        if let manifest, let data = try? LibrarySnapshot.encodeManifest(manifest) {
            UserDefaults.standard.set(data, forKey: manifestKey)
        } else {
            UserDefaults.standard.removeObject(forKey: manifestKey)
        }
    }

    // MARK: - Pull

    /// `pull` on a global queue, so the blocking file coordination never
    /// occupies a cooperative-pool thread.
    static func pullAsync(from source: SnapshotSource, known: SnapshotManifest?) async throws -> SnapshotPull {
        try await withCheckedThrowingContinuation { continuation in
            DispatchQueue.global(qos: .userInitiated).async {
                continuation.resume(with: Result { try pull(from: source, known: known) })
            }
        }
    }

    /// Reads the manifest at `source` and, when it's newer than `known` (or
    /// `known` is nil), copies the database to `incomingDatabaseURL` and
    /// verifies it against the manifest before reporting it as ready.
    static func pull(from source: SnapshotSource, known: SnapshotManifest?) throws -> SnapshotPull {
        switch source {
        case .iCloudFolder:
            let folder = try resolveBookmark()
            guard folder.startAccessingSecurityScopedResource() else {
                throw SnapshotSyncError.accessDenied
            }
            defer { folder.stopAccessingSecurityScopedResource() }
            return try pull(fromFolder: folder, known: known, ubiquitous: true)
        case .documents:
            return try pull(fromFolder: documentsDirectory, known: known, ubiquitous: false)
        }
    }

    private static func pull(fromFolder folder: URL, known: SnapshotManifest?, ubiquitous: Bool) throws -> SnapshotPull {
        let fm = FileManager.default
        let manifestURL = LibrarySnapshot.manifestURL(in: folder)
        let databaseURL = LibrarySnapshot.databaseURL(in: folder)

        let manifest: SnapshotManifest
        if fm.fileExists(atPath: manifestURL.path) || ubiquitous {
            do {
                manifest = try LibrarySnapshot.decodeManifest(try readFile(manifestURL, ubiquitous: ubiquitous))
            } catch let error as SnapshotSyncError {
                throw error
            } catch {
                throw SnapshotSyncError.unreadable(LibrarySnapshot.manifestFilename, error)
            }
        } else if fm.fileExists(atPath: databaseURL.path) {
            // A bare database copied into Documents — describe it from the
            // file itself so the rest of the app has something to show.
            // movieCount 0 means "unknown" to the verification below.
            let modified = (try? fm.attributesOfItem(atPath: databaseURL.path)[.modificationDate] as? Date) ?? Date()
            manifest = SnapshotManifest(publishedAt: modified, movieCount: 0, libraryRoot: "")
        } else {
            throw SnapshotSyncError.missing(LibrarySnapshot.databaseFilename)
        }
        guard manifest.schemaVersion <= LibrarySnapshot.schemaVersion else {
            throw SnapshotSyncError.newerSchema(manifest.schemaVersion)
        }

        if let known, known.publishedAt == manifest.publishedAt, fm.fileExists(atPath: localDatabaseURL.path) {
            return SnapshotPull(manifest: manifest, updated: false)
        }

        let data = try readFile(databaseURL, ubiquitous: ubiquitous)
        try? fm.removeItem(at: incomingDatabaseURL)
        try data.write(to: incomingDatabaseURL, options: .atomic)
        try verifyIncoming(against: manifest)
        return SnapshotPull(manifest: manifest, updated: true)
    }

    /// The Mac writes the database before the manifest, but iCloud delivers
    /// them independently — a 300-byte manifest routinely lands before a
    /// 2 MB database. The Mac stamps the same `publishedAt` into the
    /// database it writes to the manifest, so the copy is accepted only
    /// when the stamps agree; an unstamped database (a bare copy dropped
    /// into Documents) falls back to the row count when the manifest has
    /// one. Either way a truncated download fails to open and is rejected.
    private static func verifyIncoming(against manifest: SnapshotManifest) throws {
        let stamp: Date?
        let count: Int
        do {
            let store = try MovieStore(url: incomingDatabaseURL, readOnly: true)
            stamp = store.snapshotPublishedAt()
            count = try store.movieCount()
            store.close()
        } catch {
            try? FileManager.default.removeItem(at: incomingDatabaseURL)
            throw SnapshotSyncError.invalidDatabase("\(error)")
        }
        if let stamp {
            guard stamp == manifest.publishedAt.snapshotStamp else {
                try? FileManager.default.removeItem(at: incomingDatabaseURL)
                throw SnapshotSyncError.stillSyncing(got: count, expected: manifest.movieCount)
            }
        } else if manifest.movieCount > 0, count != manifest.movieCount {
            try? FileManager.default.removeItem(at: incomingDatabaseURL)
            throw SnapshotSyncError.stillSyncing(got: count, expected: manifest.movieCount)
        }
    }

    /// Swaps the pulled copy in for the live database. The caller must have
    /// closed its store first — SQLite would otherwise keep reading the old
    /// inode while a stale `-wal` shadows the new file.
    static func promoteIncoming() throws {
        let fm = FileManager.default
        for suffix in ["-wal", "-shm", "-journal"] {
            try? fm.removeItem(atPath: localDatabaseURL.path + suffix)
        }
        if fm.fileExists(atPath: localDatabaseURL.path) {
            // Atomic swap: a failed move never leaves the app with no copy.
            _ = try fm.replaceItemAt(localDatabaseURL, withItemAt: incomingDatabaseURL)
        } else {
            try fm.moveItem(at: incomingDatabaseURL, to: localDatabaseURL)
        }
    }

    /// Distinguishes "not there" from "there but unreadable" so the error
    /// the user sees points at the right fix.
    private static func readFile(_ url: URL, ubiquitous: Bool) throws -> Data {
        if !ubiquitous, !FileManager.default.fileExists(atPath: url.path) {
            throw SnapshotSyncError.missing(url.lastPathComponent)
        }
        do {
            return try coordinatedRead(url, ubiquitous: ubiquitous)
        } catch let error as NSError where error.domain == NSCocoaErrorDomain
            && (error.code == NSFileReadNoSuchFileError || error.code == NSFileNoSuchFileError) {
            throw SnapshotSyncError.missing(url.lastPathComponent)
        } catch let error as NSError where error.domain == NSCocoaErrorDomain && error.code == NSUserCancelledError {
            // Only our own deadline cancels the coordinator.
            throw SnapshotSyncError.timedOut(url.lastPathComponent)
        } catch {
            throw SnapshotSyncError.unreadable(url.lastPathComponent, error)
        }
    }

    /// Coordinated read so a file iCloud is mid-way through replacing is read
    /// whole. For ubiquitous items the download is kicked off first; the
    /// coordinator then blocks until the bytes are local — bounded by
    /// `downloadTimeout`, after which the coordination is cancelled.
    private static func coordinatedRead(_ url: URL, ubiquitous: Bool) throws -> Data {
        if ubiquitous {
            try? FileManager.default.startDownloadingUbiquitousItem(at: url)
        }
        let coordinator = NSFileCoordinator()
        let deadline = DispatchWorkItem { coordinator.cancel() }
        DispatchQueue.global().asyncAfter(deadline: .now() + downloadTimeout, execute: deadline)
        defer { deadline.cancel() }

        var coordinationError: NSError?
        var result: Result<Data, Error> = .failure(SnapshotSyncError.missing(url.lastPathComponent))
        coordinator.coordinate(readingItemAt: url, options: [], error: &coordinationError) { target in
            result = Result { try Data(contentsOf: target) }
        }
        if let coordinationError { throw coordinationError }
        return try result.get()
    }
}

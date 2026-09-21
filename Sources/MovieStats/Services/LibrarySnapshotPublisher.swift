import Foundation
import MovieStatsCore
import Observation

/// Publishes a trimmed copy of the library database to iCloud Drive for the
/// phone app to read (see `LibrarySnapshot` for the folder contract).
///
/// The destination is the user's plain iCloud Drive folder, not an app
/// container: the Mac app is unsandboxed and ad-hoc signed, and a container
/// entitlement would force it to be Xcode-signed with a team. Writing to
/// `~/Library/Mobile Documents/com~apple~CloudDocs` needs no entitlement,
/// and the phone reaches the same folder through the document picker.
@Observable
@MainActor
final class LibrarySnapshotPublisher {
    static let enabledKey = "snapshotPublishEnabled"
    static let lastPublishedKey = "snapshotLastPublishedAt"

    var isEnabled: Bool {
        didSet { UserDefaults.standard.set(isEnabled, forKey: Self.enabledKey) }
    }
    private(set) var lastPublishedAt: Date?
    private(set) var lastError: String?
    private(set) var isPublishing = false

    /// `<iCloud Drive>/MovieStats`.
    let destination: URL

    init(destination: URL? = nil) {
        let defaults = UserDefaults.standard
        isEnabled = defaults.object(forKey: Self.enabledKey) as? Bool ?? true
        lastPublishedAt = defaults.object(forKey: Self.lastPublishedKey) as? Date
        self.destination = destination ?? Self.defaultDestination
    }

    static var defaultDestination: URL {
        FileManager.default.homeDirectoryForCurrentUser
            .appendingPathComponent("Library/Mobile Documents/com~apple~CloudDocs", isDirectory: true)
            .appendingPathComponent(LibrarySnapshot.folderName, isDirectory: true)
    }

    /// True when the folder the snapshot goes into can exist: its parent
    /// (iCloud Drive's root on the default destination) is already there.
    /// `install` never creates that parent, so a Mac without iCloud Drive
    /// can't end up with a look-alike local folder that passes this check.
    var isDestinationAvailable: Bool {
        var isDirectory: ObjCBool = false
        return FileManager.default.fileExists(
            atPath: destination.deletingLastPathComponent().path, isDirectory: &isDirectory
        ) && isDirectory.boolValue
    }

    /// Exports, trims, and copies the snapshot into `destination`, then
    /// writes the manifest. Everything runs detached: the export opens its
    /// own read-only connection to the live database (`VACUUM INTO` of a
    /// WAL db is a consistent read, and takes ~1 s on the real library —
    /// too long for the main actor), and the install touches iCloud Drive.
    /// Errors land in `lastError` rather than throwing — callers are
    /// fire-and-forget hooks at the end of a pass. `movieCount` is only a
    /// fallback; the shipped artifact's own row count is what's written.
    func publish(store: MovieStore, libraryRoot: String, movieCount: Int) async {
        guard !isPublishing else { return }
        isPublishing = true
        defer { isPublishing = false }

        guard isDestinationAvailable else {
            lastError = "iCloud Drive isn't set up on this Mac."
            return
        }

        let liveURL = store.url
        let destination = destination
        let staging = Self.stagingURL()
        let result: Result<SnapshotManifest, Error> = await Task.detached(priority: .utility) {
            defer { try? FileManager.default.removeItem(at: staging) }
            do {
                let live = try MovieStore(url: liveURL, readOnly: true)
                try live.exportSnapshot(to: staging)
                live.close()
                // One timestamp, stamped into the database and written to
                // the manifest, so the phone can tell the two files belong
                // together even when nothing about the row count changed.
                let publishedAt = Date().snapshotStamp
                try MovieStore.trimSnapshot(at: staging, publishedAt: publishedAt)
                let shipped = try MovieStore(url: staging, readOnly: true)
                let count = try shipped.movieCount()
                shipped.close()
                let manifest = Self.makeManifest(libraryRoot: libraryRoot, movieCount: count, now: publishedAt)
                try Self.install(snapshot: staging, manifest: manifest, into: destination)
                return .success(manifest)
            } catch {
                return .failure(error)
            }
        }.value

        switch result {
        case .success(let manifest):
            lastPublishedAt = manifest.publishedAt
            lastError = nil
            UserDefaults.standard.set(manifest.publishedAt, forKey: Self.lastPublishedKey)
        case .failure(let error):
            lastError = Self.describe(error)
        }
    }

    /// macOS gates iCloud Drive behind a Files and Folders permission that
    /// an ad-hoc-signed app is prompted for on first write (and again after
    /// every rebuild, since the grant is keyed by code hash). A declined
    /// prompt surfaces as a permission error; say what to do about it.
    nonisolated static func describe(_ error: Error) -> String {
        let nsError = error as NSError
        let permissionCodes = [NSFileWriteNoPermissionError, NSFileReadNoPermissionError]
        if (nsError.domain == NSCocoaErrorDomain && permissionCodes.contains(nsError.code))
            || (nsError.domain == NSPOSIXErrorDomain && nsError.code == Int(EPERM)) {
            return "macOS didn't allow writing to iCloud Drive. Allow Movie Stats under System Settings → Privacy & Security → Files and Folders (or Full Disk Access), then publish again."
        }
        return "\(error)"
    }

    // MARK: - Pieces (static so they're testable and detachable)

    nonisolated static func stagingURL() -> URL {
        FileManager.default.temporaryDirectory
            .appendingPathComponent("moviestats-snapshot-\(UUID().uuidString).sqlite")
    }

    /// Fills the manifest, including the library volume's SMB remount URL
    /// when macOS knows one, so the phone can prefill its playback settings.
    /// Stats the library root — call off the main actor.
    nonisolated static func makeManifest(libraryRoot: String, movieCount: Int, now: Date = Date()) -> SnapshotManifest {
        var mountPoint: String?
        var remote: String?
        if let values = try? URL(fileURLWithPath: libraryRoot)
            .resourceValues(forKeys: [.volumeURLForRemountingKey, .volumeURLKey]) {
            mountPoint = values.volume?.path
            remote = values.volumeURLForRemounting?.absoluteString
        }
        return SnapshotManifest(
            publishedAt: now,
            movieCount: movieCount,
            libraryRoot: libraryRoot,
            hostName: Host.current().localizedName ?? ProcessInfo.processInfo.hostName,
            volumeMountPoint: mountPoint,
            volumeRemoteURL: remote
        )
    }

    /// Moves the staged database into `folder` and writes the manifest next
    /// to it. Both writes are coordinated so the iCloud daemon sees a whole
    /// file, never a half-written one, and the database lands before the
    /// manifest so a reader that sees the new manifest also sees the new
    /// database. Only the leaf folder is created — see `isDestinationAvailable`.
    nonisolated static func install(snapshot staged: URL, manifest: SnapshotManifest, into folder: URL) throws {
        let fm = FileManager.default
        if !fm.fileExists(atPath: folder.path) {
            try fm.createDirectory(at: folder, withIntermediateDirectories: false)
        }

        let manifestData = try LibrarySnapshot.encodeManifest(manifest)
        try coordinatedReplace(at: LibrarySnapshot.databaseURL(in: folder)) { target in
            if fm.fileExists(atPath: target.path) {
                _ = try fm.replaceItemAt(target, withItemAt: staged)
            } else {
                try fm.moveItem(at: staged, to: target)
            }
            // Anything that opened the published file in WAL mode (Finder
            // quick look, a stray sqlite3 session) leaves siblings that
            // would sync to the phone and could shadow the fresh database.
            for suffix in ["-wal", "-shm", "-journal"] {
                try? fm.removeItem(atPath: target.path + suffix)
            }
        }
        try coordinatedReplace(at: LibrarySnapshot.manifestURL(in: folder)) { target in
            try manifestData.write(to: target, options: .atomic)
        }
    }

    nonisolated private static func coordinatedReplace(at url: URL, _ body: (URL) throws -> Void) throws {
        var coordinationError: NSError?
        var bodyError: Error?
        NSFileCoordinator().coordinate(writingItemAt: url, options: .forReplacing, error: &coordinationError) { target in
            do { try body(target) } catch { bodyError = error }
        }
        if let coordinationError { throw coordinationError }
        if let bodyError { throw bodyError }
    }
}

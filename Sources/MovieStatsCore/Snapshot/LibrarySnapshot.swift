import Foundation

/// The contract between the Mac app (writer) and the phone app (reader):
/// a folder in iCloud Drive holding a trimmed copy of the library database
/// plus a small manifest describing it.
///
/// ```
/// <iCloud Drive>/MovieStats/
///   library.sqlite   — movies, tmdb_movies, subtitle_files, extras, and
///                      only the imdb_ratings rows the library references
///   manifest.json    — SnapshotManifest
/// ```
///
/// The Mac writes the whole folder atomically-per-file after each scan pass
/// (and, debounced, after any catalog edit). The phone copies the database
/// into its own container before opening it, so the iCloud copy is never
/// opened by SQLite directly.
public enum LibrarySnapshot {
    public static let folderName = "MovieStats"
    public static let databaseFilename = "library.sqlite"
    public static let manifestFilename = "manifest.json"
    /// Bump when the snapshot's shape changes in a way an older reader
    /// couldn't cope with. The phone opens the copy read-only, so it never
    /// migrates; when a read fails it falls back to a one-off read-write
    /// open of its *local* copy to run `migrate()` (additive columns), then
    /// reopens read-only — so additive changes don't need a bump either.
    public static let schemaVersion = 1

    public static func databaseURL(in folder: URL) -> URL {
        folder.appendingPathComponent(databaseFilename)
    }

    public static func manifestURL(in folder: URL) -> URL {
        folder.appendingPathComponent(manifestFilename)
    }

    public static func decodeManifest(_ data: Data) throws -> SnapshotManifest {
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        return try decoder.decode(SnapshotManifest.self, from: data)
    }

    public static func encodeManifest(_ manifest: SnapshotManifest) throws -> Data {
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        encoder.outputFormatting = [.prettyPrinted, .sortedKeys]
        return try encoder.encode(manifest)
    }
}

extension Date {
    /// This date at whole-second precision — what both the manifest's
    /// ISO-8601 encoding and the database stamp preserve.
    public var snapshotStamp: Date {
        Date(timeIntervalSince1970: timeIntervalSince1970.rounded(.down))
    }
}

public struct SnapshotManifest: Codable, Sendable, Equatable {
    public var schemaVersion: Int
    public var publishedAt: Date
    public var movieCount: Int
    /// The Mac's library root, e.g. `/Volumes/Media/movies`.
    public var libraryRoot: String
    /// The Mac's hostname, for the phone's "published by" line.
    public var hostName: String?
    /// Mount point of the volume the library lives on, e.g. `/Volumes/Media`.
    /// Together with `volumeRemoteURL` this lets the phone rewrite a library
    /// path into an `smb://` URL a player can open.
    public var volumeMountPoint: String?
    /// The volume's remount URL as macOS reports it, e.g.
    /// `smb://andrew@nas/Media`. nil for local volumes.
    public var volumeRemoteURL: String?

    public init(
        schemaVersion: Int = LibrarySnapshot.schemaVersion,
        publishedAt: Date,
        movieCount: Int,
        libraryRoot: String,
        hostName: String? = nil,
        volumeMountPoint: String? = nil,
        volumeRemoteURL: String? = nil
    ) {
        self.schemaVersion = schemaVersion
        self.publishedAt = publishedAt
        self.movieCount = movieCount
        self.libraryRoot = libraryRoot
        self.hostName = hostName
        self.volumeMountPoint = volumeMountPoint
        self.volumeRemoteURL = volumeRemoteURL
    }
}

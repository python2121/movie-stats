import Foundation
import SQLite3

extension MovieStore {
    /// Writes a consistent single-file copy of the database to `url`.
    ///
    /// `VACUUM INTO` snapshots a WAL-mode database without checkpointing or
    /// blocking the live connection and preserves the exact schema and
    /// indexes. The copy still carries the full IMDb dataset; follow up with
    /// `trimSnapshot(at:)` (which only needs the path, so it can run off the
    /// store's actor) before shipping it anywhere.
    ///
    /// Any existing file at `url` is replaced. Siblings (`-wal` / `-shm`)
    /// from a previous open of that path are removed first — SQLite would
    /// otherwise treat a stale WAL as pending transactions.
    public func exportSnapshot(to url: URL) throws {
        let fm = FileManager.default
        for suffix in ["", "-wal", "-shm", "-journal"] {
            try? fm.removeItem(atPath: url.path + suffix)
        }
        // Staging paths only (a temp dir); the iCloud destination is handled
        // by the publisher, which deliberately never creates parents.
        try fm.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)

        var stmt: OpaquePointer?
        guard sqlite3_prepare_v2(connection, "VACUUM INTO ?;", -1, &stmt, nil) == SQLITE_OK else {
            throw MovieStoreError.prepare(String(cString: sqlite3_errmsg(connection)))
        }
        defer { sqlite3_finalize(stmt) }
        sqlite3_bind_text(stmt, 1, url.path, -1, SQLITE_TRANSIENT)
        guard sqlite3_step(stmt) == SQLITE_DONE else {
            throw MovieStoreError.exec(String(cString: sqlite3_errmsg(connection)))
        }
    }

    /// Shrinks an exported snapshot in place: drops the bulk IMDb dataset
    /// down to just the rows the library's TMDB records reference (the full
    /// table is ~98% of the file's bytes), stamps it with `publishedAt` so
    /// a reader can pair it with its manifest, switches to rollback-journal
    /// mode so the database travels as one file, and re-vacuums so the
    /// freed pages are actually released.
    ///
    /// `publishedAt` is stored at whole-second precision — the same
    /// precision the manifest's ISO-8601 encoding survives — so the two
    /// compare equal after a round trip.
    public static func trimSnapshot(at url: URL, publishedAt: Date) throws {
        var db: OpaquePointer?
        guard sqlite3_open_v2(url.path, &db, SQLITE_OPEN_READWRITE, nil) == SQLITE_OK else {
            let message = db.flatMap { String(cString: sqlite3_errmsg($0)) } ?? "unknown error"
            sqlite3_close(db)
            throw MovieStoreError.open(message)
        }
        defer { sqlite3_close(db) }

        let stamp = Int64(publishedAt.timeIntervalSince1970.rounded(.down))
        let sql = """
            PRAGMA journal_mode = DELETE;
            DELETE FROM imdb_ratings
             WHERE imdb_id NOT IN (
                 SELECT imdb_id FROM tmdb_movies WHERE imdb_id IS NOT NULL
             );
            CREATE TABLE IF NOT EXISTS snapshot_meta (published_at INTEGER NOT NULL);
            DELETE FROM snapshot_meta;
            INSERT INTO snapshot_meta (published_at) VALUES (\(stamp));
            VACUUM;
            """
        var errorMessage: UnsafeMutablePointer<CChar>?
        if sqlite3_exec(db, sql, nil, nil, &errorMessage) != SQLITE_OK {
            let message = errorMessage.map { String(cString: $0) } ?? "unknown error"
            sqlite3_free(errorMessage)
            throw MovieStoreError.exec(message)
        }
    }

    /// The `publishedAt` a snapshot was stamped with by `trimSnapshot`, or
    /// nil for a database that never went through it (a live db, a bare
    /// copy). Whole-second precision; compare with `Date.snapshotStamp`.
    public func snapshotPublishedAt() -> Date? {
        var stmt: OpaquePointer?
        guard sqlite3_prepare_v2(connection, "SELECT published_at FROM snapshot_meta LIMIT 1;", -1, &stmt, nil) == SQLITE_OK else {
            return nil
        }
        defer { sqlite3_finalize(stmt) }
        guard sqlite3_step(stmt) == SQLITE_ROW else { return nil }
        return Date(timeIntervalSince1970: TimeInterval(sqlite3_column_int64(stmt, 0)))
    }

    /// `SELECT COUNT(*) FROM movies`. The manifest carries this from the
    /// artifact itself rather than from UI state.
    public func movieCount() throws -> Int {
        var stmt: OpaquePointer?
        guard sqlite3_prepare_v2(connection, "SELECT COUNT(*) FROM movies;", -1, &stmt, nil) == SQLITE_OK else {
            throw MovieStoreError.prepare(String(cString: sqlite3_errmsg(connection)))
        }
        defer { sqlite3_finalize(stmt) }
        guard sqlite3_step(stmt) == SQLITE_ROW else {
            throw MovieStoreError.exec(String(cString: sqlite3_errmsg(connection)))
        }
        return Int(sqlite3_column_int64(stmt, 0))
    }
}

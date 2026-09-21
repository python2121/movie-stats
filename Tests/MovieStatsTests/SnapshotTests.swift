import Foundation
import Testing
@testable import MovieStats
@testable import MovieStatsCore

@Suite("Library snapshot")
struct SnapshotTests {
    private func makeStore(_ dir: TempDir) throws -> MovieStore {
        try MovieStore(url: dir.url.appendingPathComponent("live.sqlite"))
    }

    private func detail(id: Int, title: String, imdb: String) throws -> TMDBMovieDetail {
        let json = #"{"id":\#(id),"title":"\#(title)","imdb_id":"\#(imdb)","poster_path":"/p\#(id).jpg"}"#
        return try JSONDecoder().decode(TMDBMovieDetail.self, from: Data(json.utf8))
    }

    /// A live store with two movies, one matched to TMDB with an IMDb id,
    /// and a ratings table holding that id plus two the library never uses.
    private func seededStore(_ dir: TempDir) throws -> MovieStore {
        let store = try makeStore(dir)
        try store.replaceAll([
            ScannedFile(filename: "The.Matrix.1999.mkv", path: "/m/The.Matrix.1999.mkv", size: 100),
            ScannedFile(filename: "Loose.mkv", path: "/m/Loose.mkv", size: 50),
        ])
        try store.upsertTMDBDetail(try detail(id: 603, title: "The Matrix", imdb: "tt0133093"))
        try store.setTMDBMatch(forPath: "/m/The.Matrix.1999.mkv", tmdbID: 603, confirmedYear: 1999, customEdition: nil)
        _ = try store.replaceAllIMDbRatings([
            (imdbID: "tt0133093", rating: 8.7, votes: 2_000_000),
            (imdbID: "tt1375666", rating: 8.8, votes: 2_500_000),
            (imdbID: "tt0000001", rating: 5.0, votes: 10),
        ])
        return store
    }

    @Test("Export + trim keeps the library and only the referenced IMDb rows")
    func exportAndTrim() throws {
        let dir = TempDir()
        let store = try seededStore(dir)
        let snapshot = dir.url.appendingPathComponent("out/library.sqlite")

        try store.exportSnapshot(to: snapshot)
        try MovieStore.trimSnapshot(at: snapshot, publishedAt: Date())

        let copy = try MovieStore(url: snapshot)
        let movies = try copy.allMovies()
        #expect(movies.count == 2)
        let matrix = try #require(movies.first { $0.tmdbId == 603 })
        #expect(matrix.imdbRating == 8.7)
        #expect(matrix.posterPath == "/p603.jpg")
        #expect(copy.imdbRating(forIMDbID: "tt1375666") == nil)
        #expect(copy.imdbRating(forIMDbID: "tt0000001") == nil)
        #expect(try copy.tmdbDetail(forID: 603)?.title == "The Matrix")
    }

    @Test("Trim shrinks the file and forces rollback-journal mode even after a WAL open")
    func trimShrinksAndLeavesRollbackJournal() throws {
        let dir = TempDir()
        let store = try seededStore(dir)
        _ = try store.replaceAllIMDbRatings(
            [(imdbID: "tt0133093", rating: 8.7, votes: 2_000_000)]
            + (0..<20_000).map { (imdbID: String(format: "tt%07d", $0), rating: 5.0, votes: 1) }
        )
        let snapshot = dir.url.appendingPathComponent("library.sqlite")
        try store.exportSnapshot(to: snapshot)
        let before = try FileManager.default.attributesOfItem(atPath: snapshot.path)[.size] as! Int

        // A read-write open switches the copy to WAL (as the store's init
        // does); trim must undo that so the snapshot travels as one file.
        try MovieStore(url: snapshot).close()
        try MovieStore.trimSnapshot(at: snapshot, publishedAt: Date())

        let after = try FileManager.default.attributesOfItem(atPath: snapshot.path)[.size] as! Int
        #expect(after * 4 < before)
        // SQLite header bytes 18/19 are the read/write format versions:
        // 1 = legacy (rollback), 2 = WAL.
        let header = try Data(contentsOf: snapshot).prefix(20)
        #expect(header[18] == 1)
        #expect(header[19] == 1)
        #expect(!FileManager.default.fileExists(atPath: snapshot.path + "-wal"))
        let copy = try MovieStore(url: snapshot, readOnly: true)
        #expect(copy.imdbRating(forIMDbID: "tt0133093") != nil)
        #expect(copy.imdbRating(forIMDbID: "tt0000005") == nil)
    }

    @Test("Trim stamps the database with the manifest's publishedAt at second precision")
    func trimStampsPublishedAt() throws {
        let dir = TempDir()
        let store = try seededStore(dir)
        let snapshot = dir.url.appendingPathComponent("library.sqlite")
        try store.exportSnapshot(to: snapshot)
        #expect(try MovieStore(url: snapshot, readOnly: true).snapshotPublishedAt() == nil)

        let now = Date(timeIntervalSince1970: 1_800_000_000.7)
        try MovieStore.trimSnapshot(at: snapshot, publishedAt: now)
        let stamped = try MovieStore(url: snapshot, readOnly: true).snapshotPublishedAt()
        #expect(stamped == now.snapshotStamp)
        // Survives the manifest's ISO-8601 round trip.
        let manifest = SnapshotManifest(publishedAt: now.snapshotStamp, movieCount: 2, libraryRoot: "/m")
        let decoded = try LibrarySnapshot.decodeManifest(try LibrarySnapshot.encodeManifest(manifest))
        #expect(decoded.publishedAt.snapshotStamp == stamped)
    }

    @Test("A read-only open leaves the file untouched and refuses writes")
    func readOnlyOpen() throws {
        let dir = TempDir()
        let store = try seededStore(dir)
        let snapshot = dir.url.appendingPathComponent("library.sqlite")
        try store.exportSnapshot(to: snapshot)
        try MovieStore.trimSnapshot(at: snapshot, publishedAt: Date())
        let bytes = try Data(contentsOf: snapshot)

        let copy = try MovieStore(url: snapshot, readOnly: true)
        #expect(try copy.allMovies().count == 2)
        #expect(throws: (any Error).self) {
            try copy.setWatched(path: "/m/Loose.mkv", watchedAt: Date())
        }
        copy.close()
        #expect(try Data(contentsOf: snapshot) == bytes)
        #expect(!FileManager.default.fileExists(atPath: snapshot.path + "-wal"))
    }

    @Test("A path with a quote exports fine")
    func exportPathWithQuote() throws {
        let dir = TempDir()
        let store = try seededStore(dir)
        let snapshot = dir.url.appendingPathComponent("it's here/library.sqlite")
        try store.exportSnapshot(to: snapshot)
        #expect(try MovieStore(url: snapshot, readOnly: true).allMovies().count == 2)
    }

    @Test("Export replaces a previous snapshot and its WAL siblings")
    func exportReplacesStaleFiles() throws {
        let dir = TempDir()
        let store = try seededStore(dir)
        let snapshot = dir.url.appendingPathComponent("library.sqlite")
        try Data("stale".utf8).write(to: snapshot)
        try Data("stale".utf8).write(to: URL(fileURLWithPath: snapshot.path + "-wal"))

        try store.exportSnapshot(to: snapshot)
        #expect(!FileManager.default.fileExists(atPath: snapshot.path + "-wal"))
        #expect(try MovieStore(url: snapshot).allMovies().count == 2)
    }

    @Test("Manifest round-trips through JSON with ISO-8601 dates")
    func manifestRoundTrip() throws {
        let manifest = SnapshotManifest(
            publishedAt: Date(timeIntervalSince1970: 1_800_000_000),
            movieCount: 547,
            libraryRoot: "/Volumes/Media/movies",
            hostName: "Studio",
            volumeMountPoint: "/Volumes/Media",
            volumeRemoteURL: "smb://andrew@nas/Media"
        )
        let data = try LibrarySnapshot.encodeManifest(manifest)
        #expect(String(decoding: data, as: UTF8.self).contains("2027-01-15T08:00:00Z"))
        let decoded = try LibrarySnapshot.decodeManifest(data)
        #expect(decoded == manifest)
        #expect(decoded.schemaVersion == LibrarySnapshot.schemaVersion)
    }

    @Test("makeManifest reports a local volume without a remote URL")
    func manifestForLocalVolume() {
        let manifest = LibrarySnapshotPublisher.makeManifest(libraryRoot: "/Users", movieCount: 1)
        #expect(manifest.volumeRemoteURL == nil)
        #expect(manifest.volumeMountPoint != nil)
        #expect(manifest.movieCount == 1)
    }

    @Test("install sweeps stale WAL siblings at the destination")
    func installSweepsSiblings() throws {
        let dir = TempDir()
        let store = try seededStore(dir)
        let folder = dir.url.appendingPathComponent("iCloud/MovieStats", isDirectory: true)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let db = LibrarySnapshot.databaseURL(in: folder)
        try Data("old".utf8).write(to: db)
        try Data("stale".utf8).write(to: URL(fileURLWithPath: db.path + "-wal"))
        try Data("stale".utf8).write(to: URL(fileURLWithPath: db.path + "-shm"))

        let staged = dir.url.appendingPathComponent("staged.sqlite")
        try store.exportSnapshot(to: staged)
        try LibrarySnapshotPublisher.install(
            snapshot: staged, manifest: SnapshotManifest(publishedAt: Date(), movieCount: 2, libraryRoot: "/m"),
            into: folder
        )
        #expect(!FileManager.default.fileExists(atPath: db.path + "-wal"))
        #expect(!FileManager.default.fileExists(atPath: db.path + "-shm"))
        #expect(try MovieStore(url: db, readOnly: true).allMovies().count == 2)
    }

    @Test("install refuses to fabricate the destination's parent")
    func installNeedsParent() throws {
        let dir = TempDir()
        let store = try seededStore(dir)
        let staged = dir.url.appendingPathComponent("staged.sqlite")
        try store.exportSnapshot(to: staged)
        let folder = dir.url.appendingPathComponent("missing-parent/MovieStats", isDirectory: true)
        #expect(throws: (any Error).self) {
            try LibrarySnapshotPublisher.install(
                snapshot: staged, manifest: SnapshotManifest(publishedAt: Date(), movieCount: 2, libraryRoot: "/m"),
                into: folder
            )
        }
        #expect(!FileManager.default.fileExists(atPath: folder.deletingLastPathComponent().path))
    }

    @Test("publish writes the folder end to end and reports status")
    @MainActor
    func publishEndToEnd() async throws {
        let dir = TempDir()
        let store = try seededStore(dir)
        let parent = dir.url.appendingPathComponent("iCloud", isDirectory: true)
        try FileManager.default.createDirectory(at: parent, withIntermediateDirectories: true)
        let publisher = LibrarySnapshotPublisher(destination: parent.appendingPathComponent("MovieStats"))

        await publisher.publish(store: store, libraryRoot: dir.path, movieCount: 2)

        #expect(publisher.lastError == nil)
        #expect(publisher.lastPublishedAt != nil)
        #expect(!publisher.isPublishing)
        let manifest = try LibrarySnapshot.decodeManifest(
            try Data(contentsOf: LibrarySnapshot.manifestURL(in: publisher.destination))
        )
        #expect(manifest.movieCount == 2)
        #expect(manifest.libraryRoot == dir.path)
        let copy = try MovieStore(url: LibrarySnapshot.databaseURL(in: publisher.destination), readOnly: true)
        #expect(try copy.allMovies().count == 2)
        #expect(copy.imdbRating(forIMDbID: "tt1375666") == nil)
        #expect(copy.snapshotPublishedAt() == manifest.publishedAt.snapshotStamp)
    }

    @Test("publish without iCloud Drive fails cleanly and creates nothing")
    @MainActor
    func publishWithoutICloud() async throws {
        let dir = TempDir()
        let store = try seededStore(dir)
        let destination = dir.url.appendingPathComponent("no-cloud/MovieStats")
        let publisher = LibrarySnapshotPublisher(destination: destination)
        // lastPublishedAt is persisted in UserDefaults, so another test may
        // have stamped it; assert it doesn't move rather than that it's nil.
        let before = publisher.lastPublishedAt

        await publisher.publish(store: store, libraryRoot: dir.path, movieCount: 2)

        #expect(publisher.lastError?.contains("iCloud Drive") == true)
        #expect(publisher.lastPublishedAt == before)
        #expect(!FileManager.default.fileExists(atPath: destination.deletingLastPathComponent().path))
    }

    @Test("install moves the database into the folder and writes the manifest after it")
    func installWritesBothFiles() throws {
        let dir = TempDir()
        let store = try seededStore(dir)
        let folder = dir.url.appendingPathComponent("iCloud/MovieStats", isDirectory: true)
        try FileManager.default.createDirectory(at: folder.deletingLastPathComponent(), withIntermediateDirectories: true)

        for round in 1...2 {
            let staged = dir.url.appendingPathComponent("staged-\(round).sqlite")
            try store.exportSnapshot(to: staged)
            try MovieStore.trimSnapshot(at: staged, publishedAt: Date())
            let manifest = SnapshotManifest(
                publishedAt: Date(timeIntervalSince1970: TimeInterval(round)),
                movieCount: round,
                libraryRoot: "/m"
            )
            try LibrarySnapshotPublisher.install(snapshot: staged, manifest: manifest, into: folder)

            #expect(!FileManager.default.fileExists(atPath: staged.path))
            let db = LibrarySnapshot.databaseURL(in: folder)
            #expect(try MovieStore(url: db).allMovies().count == 2)
            let decoded = try LibrarySnapshot.decodeManifest(
                try Data(contentsOf: LibrarySnapshot.manifestURL(in: folder))
            )
            #expect(decoded.movieCount == round)
        }
    }
}

@Suite("AppModel snapshot publishing")
@MainActor
struct AppModelPublishTests {
    /// A model over a temp library + a publisher aimed at a temp "iCloud"
    /// folder, with the debounce shortened so the tests stay fast.
    private func makeModel(_ dir: TempDir) throws -> (AppModel, LibrarySnapshotPublisher) {
        let store = try MovieStore(url: dir.url.appendingPathComponent("live.sqlite"))
        try store.replaceAll([ScannedFile(filename: "a.mkv", path: dir.absolute("a.mkv"), size: 1)])
        let parent = dir.url.appendingPathComponent("iCloud", isDirectory: true)
        try FileManager.default.createDirectory(at: parent, withIntermediateDirectories: true)
        let publisher = LibrarySnapshotPublisher(destination: parent.appendingPathComponent("MovieStats"))
        let model = AppModel(store: store, snapshotPublisher: publisher)
        model.directoryPath = dir.path
        model.snapshotPublishDebounce = .milliseconds(50)
        return (model, publisher)
    }

    private func manifest(_ publisher: LibrarySnapshotPublisher) throws -> SnapshotManifest? {
        let url = LibrarySnapshot.manifestURL(in: publisher.destination)
        guard FileManager.default.fileExists(atPath: url.path) else { return nil }
        return try LibrarySnapshot.decodeManifest(try Data(contentsOf: url))
    }

    @Test("A bulk edit holds every publish path until it ends, then publishes once")
    func bulkEditSuppressesPublish() async throws {
        let dir = TempDir()
        let (model, publisher) = try makeModel(dir)

        model.beginBulkEdit()
        await model.publishSnapshot()
        model.scheduleSnapshotPublish()
        try await Task.sleep(for: .milliseconds(200))
        #expect(try manifest(publisher) == nil)

        model.endBulkEdit()
        try await Task.sleep(for: .milliseconds(400))
        #expect(try manifest(publisher)?.movieCount == 1)
    }

    @Test("The manifest's count comes from the shipped artifact, not the model")
    func manifestCountFromArtifact() async throws {
        let dir = TempDir()
        let (model, publisher) = try makeModel(dir)
        // Drift the model's view away from the table: the table has one row.
        try model.store?.replaceAll([
            ScannedFile(filename: "a.mkv", path: dir.absolute("a.mkv"), size: 1),
            ScannedFile(filename: "b.mkv", path: dir.absolute("b.mkv"), size: 1),
        ])
        #expect(model.movies.count == 1)

        await model.publishSnapshot()
        #expect(try manifest(publisher)?.movieCount == 2)
    }

    @Test("A publish requested during a publish is folded into one follow-up")
    func republishCoalesces() async throws {
        let dir = TempDir()
        let (model, publisher) = try makeModel(dir)

        async let first: Void = model.publishSnapshot()
        await Task.yield()
        // Lands while the first export/install is in flight.
        model.scheduleSnapshotPublish()
        await first
        try await Task.sleep(for: .milliseconds(400))
        #expect(publisher.lastError == nil)
        #expect(try manifest(publisher)?.movieCount == 1)
        #expect(!publisher.isPublishing)
    }
}

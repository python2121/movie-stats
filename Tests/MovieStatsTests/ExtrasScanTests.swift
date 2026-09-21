import Foundation
import Testing
@testable import MovieStats
@testable import MovieStatsCore

/// The rescan-time extras discovery pipeline: `ExtrasScanner` attribution,
/// `MovieStore.reconcileExtras` persistence, and the end-to-end `AppModel`
/// pass. Before this pipeline the `extras` table had exactly one writer
/// (the import wizard) — hand-placed `Other/` folders were invisible.
@Suite("Extras discovery")
struct ExtrasScannerTests {
    private func file(_ path: String, size: Int64 = 100) -> ScannedFile {
        ScannedFile(filename: (path as NSString).lastPathComponent, path: path, size: size)
    }

    @Test("An Other/ video attributes to the sole movie in the wrapper")
    func attributesToSoleVideo() {
        let main = file("/lib/Heat (1995) {tmdb-949}/Heat (1995) {tmdb-949}.mkv")
        let extra = file("/lib/Heat (1995) {tmdb-949}/Other/making-of.mkv")
        let result = ExtrasScanner.scan(extras: [extra], mains: [main], root: "/lib")
        #expect(result.count == 1)
        #expect(result[0].parentMoviePath == main.path)
        #expect(result[0].category == "Other")
    }

    @Test("Category is the extras folder nearest the file, display-cased")
    func categoryFromNearestFolder() {
        let main = file("/lib/Heat (1995)/Heat (1995).mkv")
        let nested = file("/lib/Heat (1995)/extras/featurettes/doc.mkv")
        let result = ExtrasScanner.scan(extras: [nested], mains: [main], root: "/lib")
        #expect(result[0].category == "Featurettes")
        #expect(result[0].parentMoviePath == main.path)
    }

    @Test("A multi-video wrapper with no prefix match stays unattributed")
    func ambiguousWrapperIsUnattributed() {
        let mains = [
            file("/lib/Trilogy/Movie.One.1977.mkv"),
            file("/lib/Trilogy/Movie.Two.1980.mkv"),
        ]
        let extra = file("/lib/Trilogy/Other/bonus.mkv")
        let result = ExtrasScanner.scan(extras: [extra], mains: mains, root: "/lib")
        #expect(result[0].parentMoviePath == nil)
    }

    @Test("A basename-prefix match wins in a multi-video wrapper")
    func prefixMatchWins() {
        let mains = [
            file("/lib/Wrapper/Movie.One.1977.mkv"),
            file("/lib/Wrapper/Movie.Two.1980.mkv"),
        ]
        let extra = file("/lib/Wrapper/Trailers/Movie.Two.1980.trailer.mkv")
        let result = ExtrasScanner.scan(extras: [extra], mains: mains, root: "/lib")
        #expect(result[0].parentMoviePath == mains[1].path)
    }
}

@Suite("MovieStore extras reconcile")
struct ReconcileExtrasTests {
    private func makeStore() throws -> (store: MovieStore, dir: TempDir) {
        let dir = TempDir()
        let store = try MovieStore(url: dir.url.appendingPathComponent("test.sqlite"))
        return (store, dir)
    }

    private func discovered(
        path: String, parent: String?, category: String = "Other", addedAt: TimeInterval = 1000
    ) -> ExtraFile {
        ExtraFile(
            path: path,
            parentMoviePath: parent,
            parentTMDBId: nil,
            category: category,
            filename: (path as NSString).lastPathComponent,
            size: 100,
            addedAt: addedAt
        )
    }

    @Test("Discovery resolves parent_tmdb_id from the movies table")
    func resolvesTMDBId() throws {
        let (store, dir) = try makeStore()
        let root = dir.absolute("library")
        let moviePath = dir.makeFile("library/Heat (1995)/Heat (1995).mkv")
        try store.replaceAll([ScannedFile(filename: "Heat (1995).mkv", path: moviePath, size: 100)])
        try store.setTMDBMatch(forPath: moviePath, tmdbID: 949, confirmedYear: 1995, customEdition: nil)

        let extraPath = dir.makeFile("library/Heat (1995)/Other/making-of.mkv")
        try store.reconcileExtras([discovered(path: extraPath, parent: moviePath)], underRoot: root)

        let extras = try store.allExtras()
        #expect(extras.count == 1)
        #expect(extras[0].parentTMDBId == 949)
        #expect(extras[0].parentMoviePath == moviePath)
    }

    @Test("Re-reconcile preserves added_at and import-time attribution")
    func preservesAddedAtAndAttribution() throws {
        let (store, dir) = try makeStore()
        let root = dir.absolute("library")
        let extraPath = dir.makeFile("library/Movie/Other/clip.mkv")

        // Import-time row: attributed, stamped early.
        try store.addExtra(ExtraFile(
            path: extraPath, parentMoviePath: dir.absolute("library/Movie/Movie.mkv"),
            parentTMDBId: 7, category: "Other",
            filename: "clip.mkv", size: 100, addedAt: 500
        ))

        // Fresh discovery couldn't attribute (say, a multi-video wrapper)
        // and carries a later timestamp.
        try store.reconcileExtras(
            [discovered(path: extraPath, parent: nil, addedAt: 9999)],
            underRoot: root
        )

        let extras = try store.allExtras()
        #expect(extras.count == 1)
        #expect(extras[0].addedAt == 500)
        #expect(extras[0].parentTMDBId == 7)
        #expect(extras[0].parentMoviePath == dir.absolute("library/Movie/Movie.mkv"))
    }

    @Test("Sweep removes rows whose file is gone, spares mid-walk arrivals and other roots")
    func sweepSemantics() throws {
        let (store, dir) = try makeStore()
        let root = dir.absolute("library")

        // Row whose file vanished: swept.
        try store.addExtra(discovered(path: dir.absolute("library/A/Other/gone.mkv"), parent: nil))
        // Row missing from the walk but still on disk under an extras
        // folder (moved into place mid-walk): spared.
        let survivor = dir.makeFile("library/B/Other/late-arrival.mkv")
        try store.addExtra(discovered(path: survivor, parent: nil))
        // Row under a different root entirely: untouched.
        let elsewhere = discovered(path: "/somewhere/else/Other/keep.mkv", parent: nil)
        try store.addExtra(elsewhere)

        try store.reconcileExtras([], underRoot: root)

        let remaining = Set(try store.allExtras().map(\.path))
        #expect(remaining == [survivor, elsewhere.path])
    }

    @Test("setTMDBMatch refreshes parent_tmdb_id on attributed extras")
    func matchRefreshesExtras() throws {
        let (store, dir) = try makeStore()
        let moviePath = dir.makeFile("library/Movie/Movie.mkv")
        try store.replaceAll([ScannedFile(filename: "Movie.mkv", path: moviePath, size: 100)])
        try store.addExtra(discovered(path: dir.absolute("library/Movie/Other/clip.mkv"), parent: moviePath))

        try store.setTMDBMatch(forPath: moviePath, tmdbID: 42, confirmedYear: 2000, customEdition: nil)
        #expect(try store.allExtras()[0].parentTMDBId == 42)
    }
}

@MainActor
@Suite("AppModel extras discovery pass")
struct AppModelExtrasTests {
    @Test("rescan discovers a hand-placed Other/ featurette and sweeps it when deleted")
    func rescanDiscoversExtras() async throws {
        let dir = TempDir()
        let store = try MovieStore(url: dir.url.appendingPathComponent("moviestats.sqlite"))
        let model = AppModel(store: store)
        let moviePath = dir.makeFile("library/Heat (1995)/Heat (1995).mkv")
        let featurette = dir.makeFile("library/Heat (1995)/Other/making-of.mkv")
        model.directoryPath = dir.absolute("library")

        await model.rescan()
        #expect(model.movies.count == 1)
        #expect(model.movies[0].path == moviePath)
        #expect(model.extras.count == 1)
        #expect(model.extras[0].path == featurette)
        #expect(model.extras[0].parentMoviePath == moviePath)
        #expect(model.extras[0].category == "Other")

        try FileManager.default.removeItem(atPath: featurette)
        await model.rescan()
        #expect(model.extras.isEmpty)
    }
}

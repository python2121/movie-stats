import Foundation
import Testing
@testable import MovieStats
@testable import MovieStatsCore

/// Integration tests for the scan/probe pass queue: a real `AppModel` with a
/// temp-file store scanning a real temp directory. ffprobe isn't found in the
/// test process, so probes resolve to nil quickly — the pass structure
/// (reconcile → probe → state reset) still runs end to end.
@MainActor
@Suite("AppModel scan pipeline")
struct AppModelScanTests {
    private func makeModel() throws -> (model: AppModel, dir: TempDir) {
        let dir = TempDir()
        let store = try MovieStore(url: dir.url.appendingPathComponent("moviestats.sqlite"))
        let model = AppModel(store: store)
        return (model, dir)
    }

    /// Lets an `async let` rescan child actually start its pass: child tasks
    /// only get the main actor when the test suspends, so without this every
    /// "mid-pass" test would degenerate to sequential passes. Bounded so a
    /// pass that completes between yields can't hang the test.
    private func yieldUntilScanning(_ model: AppModel) async {
        var spins = 0
        while !model.isScanning, spins < 10_000 {
            await Task.yield()
            spins += 1
        }
    }

    @Test("rescan populates movies and reconciles removals on the next pass")
    func rescanReconciles() async throws {
        let (model, dir) = try makeModel()
        dir.makeFile("library/The.Matrix.1999/The.Matrix.1999.mkv")
        dir.makeFile("library/Heat.1995/Heat.1995.mkv")
        let looseName = "Inception.2010.mkv"
        let loosePath = dir.makeFile("library/\(looseName)")
        model.directoryPath = dir.absolute("library")

        await model.rescan()
        #expect(model.movies.count == 3)
        #expect(model.scanFoundCount == 3)
        #expect(!model.isScanning)
        #expect(!model.isProbing)

        try FileManager.default.removeItem(atPath: loosePath)
        await model.rescan()
        #expect(model.movies.count == 2)
        #expect(model.scanFoundCount == 2)
        #expect(!model.movies.contains { $0.filename == looseName })
    }

    @Test("rescan without a directory or store is a clean no-op")
    func rescanNoDirectory() async throws {
        let (model, dir) = try makeModel()
        _ = dir
        await model.rescan()
        #expect(model.movies.isEmpty)
        #expect(!model.isScanning)

        let storeless = AppModel(store: nil)
        storeless.directoryPath = "/nonexistent"
        await storeless.rescan()
        #expect(!storeless.isScanning)
    }

    @Test("simultaneous requests before a pass starts coalesce into one pass")
    func requestsCoalesce() async throws {
        let (model, dir) = try makeModel()
        for i in 0..<4 {
            dir.makeFile("library/Movie.\(2000 + i)/Movie.\(2000 + i).mkv")
        }
        model.directoryPath = dir.absolute("library")
        let baseline = model.passGeneration

        async let first: Void = model.rescan()
        async let second: Void = model.rescan()
        async let third: Void = model.rescan()
        _ = await (first, second, third)

        #expect(model.movies.count == 4)
        #expect(model.passGeneration == baseline + 1)
        #expect(!model.isScanning)
        #expect(!model.isProbing)
    }

    @Test("requests during a running pass queue one follow-up and coalesce into it")
    func midPassRequestsCoalesce() async throws {
        let (model, dir) = try makeModel()
        for i in 0..<8 {
            dir.makeFile("library/Movie.\(2000 + i)/Movie.\(2000 + i).mkv")
        }
        model.directoryPath = dir.absolute("library")
        let baseline = model.passGeneration

        async let first: Void = model.rescan()
        await yieldUntilScanning(model)
        async let second: Void = model.rescan()
        async let third: Void = model.rescan()
        _ = await (first, second, third)

        #expect(model.movies.count == 8)
        // Pass 1 plus at most one queued follow-up — the third request rides
        // along with the second instead of adding a third full walk.
        #expect(model.passGeneration <= baseline + 2)
        #expect(!model.isScanning)
        #expect(!model.isProbing)
        #expect(Set(model.movies.map(\.path)).count == 8)
    }

    @Test("a rescan queued behind a running pass sees the current directory")
    func queuedRescanSeesLatestDirectory() async throws {
        let (model, dir) = try makeModel()
        dir.makeFile("first/Old.Movie.1990/Old.Movie.1990.mkv")
        for i in 0..<3 {
            dir.makeFile("second/New.Movie.\(2020 + i)/New.Movie.\(2020 + i).mkv")
        }

        model.directoryPath = dir.absolute("first")
        async let initial: Void = model.rescan()
        await yieldUntilScanning(model)
        // Mid-pass directory switch: the queued pass must reconcile the DB
        // to the new root, not the one the first pass started with.
        model.directoryPath = dir.absolute("second")
        async let switched: Void = model.rescan()
        _ = await (initial, switched)

        #expect(model.movies.count == 3)
        #expect(model.movies.allSatisfy { $0.path.hasPrefix(dir.absolute("second")) })
        #expect(!model.isScanning)
        #expect(!model.isProbing)
    }

    @Test("reprobeAll clears metadata and queues like a scan pass")
    func reprobeAllQueues() async throws {
        let (model, dir) = try makeModel()
        dir.makeFile("library/Solo.2018/Solo.2018.mkv")
        model.directoryPath = dir.absolute("library")

        await model.rescan()
        #expect(model.movies.count == 1)

        async let scan: Void = model.rescan()
        async let reprobe: Void = model.reprobeAll()
        _ = await (scan, reprobe)

        #expect(model.movies.count == 1)
        #expect(!model.isScanning)
        #expect(!model.isProbing)
    }

    @Test("cancelScan mid-pass still commits the reconcile and resets state")
    func cancelDuringPass() async throws {
        let (model, dir) = try makeModel()
        for i in 0..<5 {
            dir.makeFile("library/Movie.\(2000 + i)/Movie.\(2000 + i).mkv")
        }
        model.directoryPath = dir.absolute("library")

        async let pass: Void = model.rescan()
        await yieldUntilScanning(model)
        model.cancelScan()
        _ = await pass

        // Cancel during the walk skips the probe phase, not the reconcile.
        #expect(model.movies.count == 5)
        #expect(!model.isScanning)
        #expect(!model.isProbing)
    }

    @Test("a scan of a vanished root aborts instead of wiping the library")
    func vanishedRootAborts() async throws {
        let (model, dir) = try makeModel()
        for i in 0..<3 {
            dir.makeFile("library/Movie.\(2000 + i)/Movie.\(2000 + i).mkv")
        }
        model.directoryPath = dir.absolute("library")
        await model.rescan()
        #expect(model.movies.count == 3)

        // The volume "unmounts": the root itself is gone. The reconcile must
        // not run — an empty walk would delete every row.
        try FileManager.default.removeItem(atPath: dir.absolute("library"))
        await model.rescan()
        #expect(model.movies.count == 3)
        #expect(model.lastError?.contains("isn't reachable") == true)
    }
}

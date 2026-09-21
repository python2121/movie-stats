import Foundation
import Testing
@testable import MovieStatsCore

@Suite("MovieRow.build")
struct MovieRowTests {
    private func movie(
        _ path: String,
        size: Int64,
        tmdb: Int? = nil,
        edition: String? = nil,
        type: MovieType? = nil,
        part: Int? = nil,
        rating: Double? = nil
    ) -> MovieFile {
        var m = MovieFile(path: path, filename: (path as NSString).lastPathComponent,
                          size: size, dateScanned: Date())
        m.tmdbId = tmdb
        m.customEdition = edition
        m.movieType = type?.rawValue
        m.partNumber = part
        m.imdbRating = rating
        return m
    }

    @Test("Files sharing a TMDB id and edition collapse into one row")
    func groupsByTMDBAndEdition() {
        let rows = MovieRow.build(from: [
            movie("/a-4k.mkv", size: 60, tmdb: 1, type: .uhdRemux),
            movie("/a-1080.mkv", size: 20, tmdb: 1, type: .fullHDEncode),
            movie("/a-cut.mkv", size: 30, tmdb: 1, edition: "Director's Cut"),
            movie("/b.mkv", size: 10, tmdb: 2),
            movie("/loose.mkv", size: 5),
        ], extras: [], sortedBy: .sizeDescending)

        #expect(rows.map(\.id) == ["/a-4k.mkv", "/a-cut.mkv", "/b.mkv", "/loose.mkv"])
        #expect(rows[0].fileCount == 2)
        #expect(rows[0].movieTypes == [MovieType.uhdRemux.rawValue, MovieType.fullHDEncode.rawValue])
        #expect(rows[0].bestQualityTotalSize == 60)
        #expect(rows[0].totalSize == 80)
        #expect(rows.map(\.rank) == [1, 2, 3, 4])
    }

    @Test("Multi-part movies rank by the sum of their parts")
    func multiPartSizeSort() {
        let rows = MovieRow.build(from: [
            movie("/big.mkv", size: 45, tmdb: 9, type: .bluRayRemux),
            movie("/two-cd2.mkv", size: 25, tmdb: 7, type: .bluRayRemux, part: 2),
            movie("/two-cd1.mkv", size: 30, tmdb: 7, type: .bluRayRemux, part: 1),
        ], extras: [], sortedBy: .sizeDescending)

        #expect(rows[0].representative.tmdbId == 7)
        #expect(rows[0].isMultiPart)
        #expect(rows[0].partNumbers == [1, 2])
        #expect(rows[0].allFiles.map(\.partNumber) == [1, 2])
        #expect(rows[0].bestQualityTotalSize == 55)
    }

    @Test("Extras attach to every row for their TMDB id, sorted by filename")
    func extrasAttribution() {
        let extras = [
            ExtraFile(path: "/x/Other/z.mkv", parentMoviePath: nil, parentTMDBId: 1,
                      category: "Other", filename: "z.mkv", size: 1, addedAt: 0),
            ExtraFile(path: "/x/Other/a.mkv", parentMoviePath: nil, parentTMDBId: 1,
                      category: "Other", filename: "a.mkv", size: 1, addedAt: 0),
            ExtraFile(path: "/y/Other/n.mkv", parentMoviePath: nil, parentTMDBId: nil,
                      category: "Other", filename: "n.mkv", size: 1, addedAt: 0),
        ]
        let rows = MovieRow.build(from: [
            movie("/x.mkv", size: 10, tmdb: 1),
            movie("/x-cut.mkv", size: 5, tmdb: 1, edition: "Cut"),
        ], extras: extras, sortedBy: .titleAscending)

        #expect(rows.allSatisfy { $0.extras.map(\.filename) == ["a.mkv", "z.mkv"] })
    }

    @Test("Rating sort sinks unrated rows and tiebreaks on size")
    func ratingSort() {
        let rows = MovieRow.build(from: [
            movie("/unrated.mkv", size: 99, tmdb: 1),
            movie("/eight.mkv", size: 1, tmdb: 2, rating: 8.0),
            movie("/nine-small.mkv", size: 1, tmdb: 3, rating: 9.0),
            movie("/nine-big.mkv", size: 2, tmdb: 4, rating: 9.0),
        ], extras: [], sortedBy: .ratingDescending)

        #expect(rows.map(\.id) == ["/nine-big.mkv", "/nine-small.mkv", "/eight.mkv", "/unrated.mkv"])
    }
}

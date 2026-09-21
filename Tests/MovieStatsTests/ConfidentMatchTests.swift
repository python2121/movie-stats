import Foundation
import Testing
@testable import MovieStats
@testable import MovieStatsCore

/// The shared auto-match confidence rule (`MatcherModel.Row.isConfidentMatch`)
/// used by the interactive matcher's auto-include and the background
/// `SmartImportScanner`.
@Suite("Confident match rule")
struct ConfidentMatchTests {
    private func confident(
        filename: String = "movie.mkv",
        title: String, year: Int?,
        candidateTitle: String, candidateYear: String?
    ) -> Bool {
        let display = year.map { "\(title) (\($0))" } ?? title
        return MatcherModel.Row.isConfidentMatch(
            filename: filename,
            parsedTitle: title,
            parsedYear: year,
            fileDisplayTitle: display,
            candidateTitle: candidateTitle,
            candidateYear: candidateYear
        )
    }

    @Test("Exact title + year is confident")
    func exactTitleAndYear() {
        #expect(confident(title: "Heat", year: 1995, candidateTitle: "Heat", candidateYear: "1995"))
    }

    @Test("Fuzzy title with the same year is confident")
    func fuzzySameYear() {
        #expect(confident(
            title: "Mr & Mrs Smith", year: 2005,
            candidateTitle: "Mr. and Mrs. Smith", candidateYear: "2005"
        ))
    }

    @Test("A yearless file never auto-matches a dateless candidate (Outtakes.mkv regression)")
    func bothYearlessIsNotConfident() {
        // Pre-fix, "Outtakes" == "Outtakes" compared as bare titles and a
        // bonus-disc extra auto-imported as a TMDB movie.
        #expect(!confident(title: "Outtakes", year: nil, candidateTitle: "Outtakes", candidateYear: nil))
    }

    @Test("A year on only one side is not confident")
    func oneSidedYearIsNotConfident() {
        #expect(!confident(title: "Outtakes", year: nil, candidateTitle: "Outtakes", candidateYear: "2012"))
        #expect(!confident(title: "Heat", year: 1995, candidateTitle: "Heat", candidateYear: nil))
    }

    @Test("Same title with different years is not confident")
    func differentYearsNotConfident() {
        #expect(!confident(title: "Heat", year: 1995, candidateTitle: "Heat", candidateYear: "1972"))
    }

    @Test("A sample filename never auto-matches (Deer Hunter regression)")
    func sampleFilenameIsNotConfident() {
        // The `-sample` token lives in the post-year junk TitleParser
        // discards, so the parse is an exact title+year match — the filename
        // guard is the only thing standing between a 300 MB clip and the
        // library.
        #expect(!confident(
            filename: "the.deer.hunter.1978.2160p.uhd.bluray.x265-iamable-sample.mkv",
            title: "The Deer Hunter", year: 1978,
            candidateTitle: "The Deer Hunter", candidateYear: "1978"
        ))
        #expect(!confident(
            filename: "SAMPLE.mkv",
            title: "The Deer Hunter", year: 1978,
            candidateTitle: "The Deer Hunter", candidateYear: "1978"
        ))
    }

    @Test("Sample-named folders are filtered from the scan catalog")
    func sampleFolderIsNotCataloged() {
        #expect(!DirectoryScanner.wouldCatalog(
            path: "/movies/Release.Name/Sample/release.name-sample.mkv",
            rootPrefix: "/movies/"
        ))
        #expect(DirectoryScanner.wouldCatalog(
            path: "/movies/Release.Name/release.name.mkv",
            rootPrefix: "/movies/"
        ))
    }
}

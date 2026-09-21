import Foundation
import Testing
@testable import MovieStatsCore

@Suite("MediaLabels")
struct MediaLabelsTests {
    private func movie(
        audioTracks: Int = 0, audioCodecs: [String] = [], audioChannels: [Int] = [], audioLanguages: [String] = [],
        subtitleTracks: Int = 0, subtitleCodecs: [String] = [], subtitleLanguages: [String] = []
    ) -> MovieFile {
        var m = MovieFile(path: "/m/a.mkv", filename: "a.mkv", size: 1, dateScanned: Date())
        m.audioTracks = audioTracks
        m.audioCodecs = audioCodecs
        m.audioChannels = audioChannels
        m.audioLanguages = audioLanguages
        m.subtitleTracks = subtitleTracks
        m.subtitleCodecs = subtitleCodecs
        m.subtitleLanguages = subtitleLanguages
        return m
    }

    @Test("Short audio lists are itemized with language, codec, and channels")
    func itemizedAudio() {
        let m = movie(audioTracks: 2, audioCodecs: ["truehd", "ac3"], audioChannels: [8, 6], audioLanguages: ["eng", "und"])
        #expect(MediaLabels.audioTracksSummary(for: m) == "2 — English TrueHD 7.1, AC-3 5.1")
    }

    @Test("Long lists group by language when any track has one")
    func groupedByLanguage() {
        let codecs = Array(repeating: "subrip", count: 7)
        let langs = ["eng", "eng", "fre", "eng", "und", "fre", "eng"]
        let m = movie(subtitleTracks: 7, subtitleCodecs: codecs, subtitleLanguages: langs)
        #expect(MediaLabels.subtitleTracksSummary(for: m) == "7 — English ×4, French ×2, Unknown ×1")
    }

    @Test("Long lists with no known language group by codec")
    func groupedByCodec() {
        let codecs = ["subrip", "subrip", "hdmv_pgs_subtitle", "subrip", "hdmv_pgs_subtitle", "dvd_subtitle"]
        let m = movie(subtitleTracks: 6, subtitleCodecs: codecs, subtitleLanguages: Array(repeating: "und", count: 6))
        #expect(MediaLabels.subtitleTracksSummary(for: m) == "6 — SRT ×3, PGS ×2, VobSub ×1")
    }

    @Test("Track counts survive missing codec data")
    func countOnly() {
        #expect(MediaLabels.audioTracksSummary(for: movie(audioTracks: 3)) == "3")
        #expect(MediaLabels.audioTracksSummary(for: movie()) == "0")
    }

    @Test("Resolution label follows the classifier's buckets")
    func resolutionLabel() {
        #expect(MediaLabels.resolutionLabel(width: 3840, height: 2160) == "2160p")
        #expect(MediaLabels.resolutionLabel(width: 1920, height: 800) == "1080p")
        #expect(MediaLabels.resolutionLabel(width: 1440, height: 1080) == "720p")
        #expect(MediaLabels.resolutionLabel(width: 720, height: 576) == "720×576")
        #expect(MediaLabels.resolutionLabel(width: nil, height: 1080) == nil)
        // Same inputs, same bucket as the chip.
        #expect(MovieClassifier.classify(width: 1440, height: 1080, codec: "h264", size: 1) == .hdEncode)
    }

    @Test("Runtime, duration, and bitrate labels")
    func numericLabels() {
        #expect(MediaLabels.runtimeLabel(minutes: 134) == "2h 14m")
        #expect(MediaLabels.runtimeLabel(minutes: 120) == "2h")
        #expect(MediaLabels.runtimeLabel(minutes: 45) == "45m")
        #expect(MediaLabels.runtimeLabel(minutes: 0) == nil)
        #expect(MediaLabels.durationLabel(seconds: 3723) == "1h 2m 3s")
        #expect(MediaLabels.durationLabel(seconds: 59.4) == "59s")
        #expect(MediaLabels.bitrateLabel(24_500_000) == "24.5 Mbps")
        #expect(MediaLabels.bitrateLabel(0) == nil)
    }

    @Test("Codec and language labels")
    func codecLabels() {
        #expect(MediaLabels.videoCodecLabel("hevc") == "HEVC")
        #expect(MediaLabels.videoCodecLabel("h264") == "H.264")
        #expect(MediaLabels.videoCodecLabel("weird") == "WEIRD")
        #expect(MediaLabels.audioCodecLabel("pcm_s24le") == "PCM")
        #expect(MediaLabels.localizedLanguage(code: "jpn") == "Japanese")
        #expect(MediaLabels.localizedLanguage(code: "und") == "Unknown")
        #expect(MediaLabels.channelLabel(6) == "5.1")
        #expect(MediaLabels.channelLabel(3) == "3ch")
    }
}

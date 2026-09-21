import Foundation

/// Display strings for the raw values ffprobe stores on a `MovieFile`.
/// Shared by the Mac detail sheet and the phone app so both read the same.
public enum MediaLabels {
    /// Up to this many tracks, list each one individually with its codec;
    /// past it, fall back to a grouped count so long lists stay readable.
    static let detailedListThreshold = 5

    public static func audioTracksSummary(for movie: MovieFile) -> String {
        tracksDetail(
            total: movie.audioTracks,
            codecs: movie.audioCodecs,
            languages: movie.audioLanguages,
            codecLabeler: audioCodecLabel,
            perTrackSuffix: { idx in
                let ch = idx < movie.audioChannels.count ? movie.audioChannels[idx] : 0
                return channelLabel(ch)
            }
        )
    }

    public static func subtitleTracksSummary(for movie: MovieFile) -> String {
        tracksDetail(
            total: movie.subtitleTracks,
            codecs: movie.subtitleCodecs,
            languages: movie.subtitleLanguages,
            codecLabeler: subtitleCodecLabel,
            perTrackSuffix: { _ in "" }
        )
    }

    /// Short lists are shown per-track; long lists are grouped — by language
    /// when at least one track has a known language, otherwise by codec.
    static func tracksDetail(
        total: Int,
        codecs: [String],
        languages: [String],
        codecLabeler: (String) -> String,
        perTrackSuffix: (Int) -> String
    ) -> String {
        guard total > 0 else { return "0" }
        guard !codecs.isEmpty else { return "\(total)" }

        if codecs.count <= detailedListThreshold {
            let parts = codecs.enumerated().map { idx, codec in
                let lang = localizedLanguage(at: idx, in: languages)
                let codecLabel = codecLabeler(codec)
                let suffix = perTrackSuffix(idx)
                var bits: [String] = []
                if lang != "Unknown" { bits.append(lang) }
                bits.append(codecLabel)
                if !suffix.isEmpty { bits.append(suffix) }
                return bits.joined(separator: " ")
            }
            return "\(total) — \(parts.joined(separator: ", "))"
        }

        let hasKnownLanguage = languages.contains { code in
            let lower = code.lowercased()
            return !lower.isEmpty && lower != "und" && lower != "unknown"
        }
        let grouped = hasKnownLanguage
            ? groupedByLanguage(languages, totalTracks: codecs.count)
            : groupedByCodec(codecs, labeler: codecLabeler)
        return "\(total) — \(grouped)"
    }

    /// "English ×40, French ×12, Unknown ×3", descending by count. When
    /// `languages` is shorter than `totalTracks` (legacy rows) the remainder
    /// counts as Unknown.
    static func groupedByLanguage(_ languages: [String], totalTracks: Int) -> String {
        var counts: [String: Int] = [:]
        for i in 0..<totalTracks {
            let code = i < languages.count ? languages[i] : "und"
            counts[localizedLanguage(code: code), default: 0] += 1
        }
        return counts
            .sorted { ($0.value, $0.key) > ($1.value, $1.key) }
            .map { "\($0.key) ×\($0.value)" }
            .joined(separator: ", ")
    }

    static func groupedByCodec(_ codecs: [String], labeler: (String) -> String) -> String {
        var counts: [String: Int] = [:]
        for codec in codecs {
            counts[labeler(codec), default: 0] += 1
        }
        return counts
            .sorted { ($0.value, $0.key) > ($1.value, $1.key) }
            .map { "\($0.key) ×\($0.value)" }
            .joined(separator: ", ")
    }

    public static func subtitleCodecLabel(_ codec: String) -> String {
        switch codec.lowercased() {
        case "subrip":             return "SRT"
        case "hdmv_pgs_subtitle":  return "PGS"
        case "dvd_subtitle":       return "VobSub"
        case "ass":                return "ASS"
        case "ssa":                return "SSA"
        case "mov_text":           return "MOV Text"
        case "webvtt":             return "WebVTT"
        case "":                   return "?"
        default:                   return codec
        }
    }

    public static func audioCodecLabel(_ codec: String) -> String {
        switch codec.lowercased() {
        case "truehd":             return "TrueHD"
        case "dts":                return "DTS"
        case "eac3":               return "E-AC-3"
        case "ac3":                return "AC-3"
        case "aac":                return "AAC"
        case "flac":               return "FLAC"
        case "mp3":                return "MP3"
        case "opus":               return "Opus"
        case "vorbis":             return "Vorbis"
        case "pcm_s16le", "pcm_s24le", "pcm_s32le", "pcm_f32le":
            return "PCM"
        case "":                   return "?"
        default:                   return codec.uppercased()
        }
    }

    public static func videoCodecLabel(_ codec: String) -> String {
        switch codec.lowercased() {
        case "hevc":       return "HEVC"
        case "h264":       return "H.264"
        case "av1":        return "AV1"
        case "vc1":        return "VC-1"
        case "mpeg2video": return "MPEG-2"
        case "mpeg4":      return "MPEG-4"
        case "vp9":        return "VP9"
        case "":           return "?"
        default:           return codec.uppercased()
        }
    }

    public static func localizedLanguage(at index: Int, in languages: [String]) -> String {
        let code = index < languages.count ? languages[index] : "und"
        return localizedLanguage(code: code)
    }

    public static func localizedLanguage(code: String) -> String {
        let normalized = code.lowercased()
        guard !normalized.isEmpty, normalized != "und" else { return "Unknown" }
        if let name = Locale(identifier: "en_US").localizedString(forLanguageCode: normalized) {
            return name.capitalized
        }
        return normalized.uppercased()
    }

    public static func channelLabel(_ count: Int) -> String {
        switch count {
        case 0: return ""
        case 1: return "1.0"
        case 2: return "2.0"
        case 6: return "5.1"
        case 7: return "6.1"
        case 8: return "7.1"
        default: return "\(count)ch"
        }
    }

    /// "2160p" / "1080p" / "720p" by the classifier's own buckets, or
    /// "W×H" for anything below 720p.
    public static func resolutionLabel(width: Int?, height: Int?) -> String? {
        guard let resolution = MovieClassifier.resolution(width: width, height: height) else { return nil }
        if resolution == .sd, let width, let height { return "\(width)×\(height)" }
        return resolution.rawValue
    }

    public static func bitrateLabel(_ bitrate: Int?) -> String? {
        guard let bitrate, bitrate > 0 else { return nil }
        return String(format: "%.1f Mbps", Double(bitrate) / 1_000_000)
    }

    /// "2h 14m" for a runtime in minutes.
    public static func runtimeLabel(minutes: Int?) -> String? {
        guard let minutes, minutes > 0 else { return nil }
        let h = minutes / 60
        let m = minutes % 60
        if h > 0 { return m > 0 ? "\(h)h \(m)m" : "\(h)h" }
        return "\(m)m"
    }

    /// "1h 52m 3s" for a probed duration in seconds.
    public static func durationLabel(seconds: Double?) -> String? {
        guard let seconds, seconds > 0 else { return nil }
        let total = Int(seconds.rounded())
        let h = total / 3600
        let m = (total % 3600) / 60
        let s = total % 60
        if h > 0 { return "\(h)h \(m)m \(s)s" }
        if m > 0 { return "\(m)m \(s)s" }
        return "\(s)s"
    }
}

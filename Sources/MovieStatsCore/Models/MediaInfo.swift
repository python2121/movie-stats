import Foundation

/// Container for everything we extract from one file via `ffprobe`. Optional
/// numeric fields are nil when ffprobe doesn't report them (the file might
/// be audio-only, or the header didn't include the info).
public struct MediaInfo: Sendable {
    public var width: Int?
    public var height: Int?
    public var durationSeconds: Double?
    public var bitrate: Int?
    public var videoCodec: String?
    public var container: String?
    public var pixFmt: String?
    public var is10Bit: Bool
    /// "HDR10", "HLG", or nil. Dolby Vision is orthogonal (a row can be both
    /// HDR10 and DV at the same time on a UHD disc).
    public var hdrFormat: String?
    public var hasDolbyVision: Bool
    public var videoTracks: Int
    public var audioTracks: Int
    public var subtitleTracks: Int
    /// Per-track audio codec names, in stream order (e.g. `["truehd", "ac3"]`).
    public var audioCodecs: [String]
    /// Per-track audio channel counts, matched to `audioCodecs` by index.
    public var audioChannels: [Int]
    /// Per-track audio language codes (ISO 639), matched to `audioCodecs` by
    /// index. `"und"` when ffprobe couldn't determine one.
    public var audioLanguages: [String]
    public var subtitleCodecs: [String]
    /// Per-track subtitle language codes, matched to `subtitleCodecs` by index.
    public var subtitleLanguages: [String]

    public init(
        width: Int?,
        height: Int?,
        durationSeconds: Double?,
        bitrate: Int?,
        videoCodec: String?,
        container: String?,
        pixFmt: String?,
        is10Bit: Bool,
        hdrFormat: String?,
        hasDolbyVision: Bool,
        videoTracks: Int,
        audioTracks: Int,
        subtitleTracks: Int,
        audioCodecs: [String],
        audioChannels: [Int],
        audioLanguages: [String],
        subtitleCodecs: [String],
        subtitleLanguages: [String]
    ) {
        self.width = width
        self.height = height
        self.durationSeconds = durationSeconds
        self.bitrate = bitrate
        self.videoCodec = videoCodec
        self.container = container
        self.pixFmt = pixFmt
        self.is10Bit = is10Bit
        self.hdrFormat = hdrFormat
        self.hasDolbyVision = hasDolbyVision
        self.videoTracks = videoTracks
        self.audioTracks = audioTracks
        self.subtitleTracks = subtitleTracks
        self.audioCodecs = audioCodecs
        self.audioChannels = audioChannels
        self.audioLanguages = audioLanguages
        self.subtitleCodecs = subtitleCodecs
        self.subtitleLanguages = subtitleLanguages
    }
}


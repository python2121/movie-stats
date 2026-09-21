import Foundation

/// A sidecar subtitle file discovered during a library scan. Embedded
/// subtitle *tracks* live on `MovieFile` (from ffprobe); this is the
/// on-disk `.srt` / `.sup` / `.idx` inventory.
public struct SubtitleFile: Identifiable, Hashable, Sendable {
    public var path: String
    /// Path of the movie this subtitle belongs to, or nil when the scanner
    /// couldn't attribute it to a single video (orphan).
    public var moviePath: String?
    public var filename: String
    public var size: Int64
    /// ISO 639-1 code parsed from the filename, nil when untagged.
    public var language: String?
    /// Same-language disambiguator ("commentary", "traditional", …).
    public var descriptor: String?
    public var isSDH: Bool
    public var isForced: Bool
    /// Lowercased extension ("srt", "sup", "idx", …).
    public var format: String

    public var id: String { path }

    public init(
        path: String,
        moviePath: String?,
        filename: String,
        size: Int64,
        language: String?,
        descriptor: String?,
        isSDH: Bool,
        isForced: Bool,
        format: String
    ) {
        self.path = path
        self.moviePath = moviePath
        self.filename = filename
        self.size = size
        self.language = language
        self.descriptor = descriptor
        self.isSDH = isSDH
        self.isForced = isForced
        self.format = format
    }
}


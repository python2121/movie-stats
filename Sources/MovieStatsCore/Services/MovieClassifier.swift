import Foundation

/// The library category we assign to a movie based on its resolution, video
/// codec, and file size. Stored as `rawValue` text in the database so future
/// search queries are simple `WHERE movie_type = ?` lookups.
public enum MovieType: String, CaseIterable, Sendable {
    case uhdRemux = "4K UHD Remux"
    case bluRayRemux = "1080p Blu-ray Remux"
    case uhdEncode = "4K Encode"
    case fullHDEncode = "1080p Encode"
    case hdEncode = "720p Encode"
    case sd = "SD"
    case unknown = "Unknown"
}

/// Pure classification rules. Tweak the thresholds and codec set here — every
/// other layer of the app reads through this one function.
public enum MovieClassifier {
    /// Codec names (ffprobe's `codec_name`) that real Blu-ray / UHD Blu-ray
    /// discs use. Anything outside this set, even at remux-like sizes, is
    /// treated as a re-encode.
    public static let remuxCodecs: Set<String> = ["h264", "hevc", "vc1", "mpeg2video"]

    /// Minimum size for a 1080p file in a remux-grade codec to count as a
    /// Blu-ray Remux. Real-world 1080p remuxes are usually 20–35 GB; we set the
    /// floor a bit lower to be forgiving of short runtimes.
    public static let bluRayRemuxMinSize: Int64 = 15 * 1024 * 1024 * 1024

    /// Minimum size for a 4K file in a remux-grade codec to count as a UHD
    /// Remux. Real-world 4K UHD remuxes are 50–80 GB; 30 GB floor accommodates
    /// shorter films.
    public static let uhdRemuxMinSize: Int64 = 30 * 1024 * 1024 * 1024

    /// The resolution family a frame size belongs to. Width is the more
    /// reliable dimension — a cinemascope 1080p movie has height 800 but
    /// width 1920 — so the long side decides. `classify` and every display
    /// label read through this so a chip and a caption can't disagree.
    public enum Resolution: String, Sendable {
        case uhd = "2160p"
        case fullHD = "1080p"
        case hd = "720p"
        case sd = "SD"
    }

    public static func resolution(width: Int?, height: Int?) -> Resolution? {
        guard let width, let height, width > 0, height > 0 else { return nil }
        let longSide = max(width, height)
        if longSide >= 3000 { return .uhd }       // UHD (3840) and DCI 4K (4096)
        if longSide >= 1700 { return .fullHD }    // 1920 and ~2K cinema
        if longSide >= 1100 { return .hd }        // 1280
        return .sd
    }

    public static func classify(width: Int?, height: Int?, codec: String?, size: Int64) -> MovieType {
        guard let resolution = resolution(width: width, height: height) else {
            return .unknown
        }
        let isRemuxCodec = remuxCodecs.contains(codec?.lowercased() ?? "")
        switch resolution {
        case .uhd:
            return isRemuxCodec && size >= uhdRemuxMinSize ? .uhdRemux : .uhdEncode
        case .fullHD:
            return isRemuxCodec && size >= bluRayRemuxMinSize ? .bluRayRemux : .fullHDEncode
        case .hd:
            return .hdEncode
        case .sd:
            return .sd
        }
    }
}

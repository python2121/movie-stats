import MovieStatsCore
import SwiftUI

/// Small capsule tag for a classification or flag. `.solid` is for the one
/// chip that carries the row's headline (quality); `.tint` for secondary
/// flags (HDR, parts, edition) so they don't compete with it.
struct Chip: View {
    enum Style { case solid, tint }

    let text: String
    let color: Color
    var style: Style = .tint

    var body: some View {
        Text(text)
            .font(.caption2.weight(.semibold))
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .background(background, in: Capsule())
            .foregroundStyle(style == .solid ? Color.white : color)
            .fixedSize()
    }

    private var background: AnyShapeStyle {
        switch style {
        case .solid: return AnyShapeStyle(color.gradient)
        case .tint: return AnyShapeStyle(color.opacity(0.18))
        }
    }
}

/// Colors for the classifier buckets — the same mapping the Mac's donut
/// charts use, so a "4K UHD Remux" is orange on both screens.
enum TypeStyle {
    static func color(for type: String?) -> Color {
        switch type {
        case MovieType.uhdRemux.rawValue:     return .orange
        case MovieType.bluRayRemux.rawValue:  return .blue
        case MovieType.uhdEncode.rawValue:    return .red
        case MovieType.fullHDEncode.rawValue: return .teal
        case MovieType.hdEncode.rawValue:     return .green
        case MovieType.sd.rawValue:           return .brown
        default:                              return .gray
        }
    }

    /// Short form for tight spaces: "4K Remux", "1080p Remux", …
    static func shortLabel(for type: String) -> String {
        switch type {
        case MovieType.uhdRemux.rawValue:     return "4K Remux"
        case MovieType.bluRayRemux.rawValue:  return "1080p Remux"
        case MovieType.uhdEncode.rawValue:    return "4K"
        case MovieType.fullHDEncode.rawValue: return "1080p"
        case MovieType.hdEncode.rawValue:     return "720p"
        default:                              return type
        }
    }
}

/// A TMDB poster or backdrop fetched on demand and cached by URL. Falls
/// back to a quiet placeholder while loading or when the movie is unmatched.
/// Decorative: the surrounding row carries the accessible label.
struct TMDBImage: View {
    let path: String?
    let size: TMDBService.ImageSize
    var placeholderIcon: String? = "film"
    /// Only the large detail backdrop earns a spinner; a grid of tiny
    /// thumbnails all spinning at once is noise.
    var showsProgress = false

    var body: some View {
        Group {
            if let url = TMDBService.imageURL(path: path, size: size) {
                AsyncImage(url: url, transaction: Transaction(animation: .easeOut(duration: 0.2))) { phase in
                    switch phase {
                    case .success(let image):
                        image.resizable().scaledToFill()
                    case .empty where showsProgress:
                        placeholder.overlay(ProgressView().controlSize(.small))
                    default:
                        placeholder
                    }
                }
            } else {
                placeholder
            }
        }
        .clipped()
        .accessibilityHidden(true)
    }

    private var placeholder: some View {
        Rectangle()
            .fill(Color(.tertiarySystemFill))
            .overlay {
                if let placeholderIcon {
                    Image(systemName: placeholderIcon)
                        .font(.title3)
                        .foregroundStyle(.tertiary)
                }
            }
    }
}

struct StatTile: View {
    let title: String
    let value: String
    let icon: String

    var body: some View {
        HStack(spacing: 10) {
            Image(systemName: icon)
                .font(.body)
                .foregroundStyle(.tint)
                .frame(width: 24)
            VStack(alignment: .leading, spacing: 1) {
                Text(title)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                Text(value)
                    .font(.system(.body, design: .rounded).weight(.semibold))
                    .monospacedDigit()
                    .lineLimit(1)
                    .minimumScaleFactor(0.8)
            }
            Spacer(minLength: 0)
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color(.secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 12))
        .accessibilityElement(children: .combine)
    }
}

struct RatingBadge: View {
    let rating: Double

    var body: some View {
        HStack(spacing: 3) {
            Image(systemName: "star.fill")
                .font(.caption2)
                .foregroundStyle(.yellow)
            Text(String(format: "%.1f", rating))
                .font(.caption.monospacedDigit().weight(.medium))
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("IMDb \(String(format: "%.1f", rating))")
    }
}

struct WatchedBadge: View {
    var body: some View {
        Image(systemName: "checkmark.circle.fill")
            .font(.caption)
            .foregroundStyle(.white, .green)
            .accessibilityLabel("Watched")
    }
}

enum Format {
    /// Full precision, for detail screens: "141.64 GB".
    static func bytes(_ count: Int64) -> String {
        ByteCountFormatter.string(fromByteCount: count, countStyle: .file)
    }

    /// One fraction digit, for lists: "141.6 GB", "12.9 TB".
    static func compactBytes(_ count: Int64) -> String {
        let units = ["B", "KB", "MB", "GB", "TB", "PB"]
        var value = Double(count)
        var index = 0
        while value >= 1000, index < units.count - 1 {
            value /= 1000
            index += 1
        }
        let digits = index == 0 ? 0 : 1
        return String(format: "%.\(digits)f %@", value, units[index])
    }

    static func votes(_ count: Int) -> String {
        switch count {
        case 1_000_000...: return String(format: "%.1fM", Double(count) / 1_000_000)
        case 1_000...: return "\(count / 1_000)K"
        default: return "\(count)"
        }
    }
}

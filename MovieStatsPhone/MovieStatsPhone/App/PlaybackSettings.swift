import Foundation
import MovieStatsCore
import Observation

/// Turns a library path from the snapshot (`/Volumes/Media/movies/…`) into
/// an `smb://` URL and hands it to VLC or Infuse through their x-callback
/// schemes. The player speaks SMB itself; this app never touches the share.
///
/// Host / share / user are prefilled from the manifest's remount URL the
/// first time a snapshot arrives; the password is the one thing the Mac
/// can't tell us. Over Tailscale, just set the host to the tailnet name.
@Observable
@MainActor
final class PlaybackSettings {
    enum Player: String, CaseIterable, Identifiable, Sendable {
        case vlc
        case infuse

        var id: String { rawValue }

        var name: String {
            switch self {
            case .vlc: return "VLC"
            case .infuse: return "Infuse"
            }
        }

        var appStoreURL: URL {
            switch self {
            case .vlc: return URL(string: "https://apps.apple.com/app/id650377962")!
            case .infuse: return URL(string: "https://apps.apple.com/app/id1136220934")!
            }
        }
    }

    private static let playerKey = "playbackPlayer"
    private static let hostKey = "playbackHost"
    private static let shareKey = "playbackShare"
    private static let usernameKey = "playbackUsername"
    private static let mountPointKey = "playbackMountPoint"
    private static let seededKey = "playbackSeededFrom"
    private static let passwordAccount = "smb-password"

    var player: Player { didSet { defaults.set(player.rawValue, forKey: Self.playerKey) } }
    var host: String { didSet { defaults.set(host, forKey: Self.hostKey) } }
    var share: String { didSet { defaults.set(share, forKey: Self.shareKey) } }
    var username: String { didSet { defaults.set(username, forKey: Self.usernameKey) } }
    var mountPoint: String { didSet { defaults.set(mountPoint, forKey: Self.mountPointKey) } }
    var password: String {
        didSet {
            if password != oldValue {
                passwordStoreFailed = !Keychain.set(password, for: Self.passwordAccount)
            }
        }
    }
    /// True when the Keychain refused the last write — the field looks
    /// saved but won't survive a relaunch, so Settings says so.
    private(set) var passwordStoreFailed = false
    /// The remount URL the fields were last prefilled from, so a changed
    /// share on the Mac re-seeds but the user's own edits aren't clobbered.
    private(set) var seededFrom: String? { didSet { defaults.set(seededFrom, forKey: Self.seededKey) } }

    private let defaults = UserDefaults.standard

    init() {
        player = Player(rawValue: defaults.string(forKey: Self.playerKey) ?? "") ?? .vlc
        host = defaults.string(forKey: Self.hostKey) ?? ""
        share = defaults.string(forKey: Self.shareKey) ?? ""
        username = defaults.string(forKey: Self.usernameKey) ?? ""
        mountPoint = defaults.string(forKey: Self.mountPointKey) ?? ""
        password = Keychain.string(for: Self.passwordAccount) ?? ""
        seededFrom = defaults.string(forKey: Self.seededKey)
    }

    var isConfigured: Bool {
        !host.trimmingCharacters(in: .whitespaces).isEmpty
            && !share.trimmingCharacters(in: CharacterSet(charactersIn: "/ ")).isEmpty
            && !normalizedMountPoint.isEmpty
    }

    /// Fills empty fields from the Mac's view of the library volume. Runs
    /// once per distinct remount URL; fields the user already typed win.
    func seed(from manifest: SnapshotManifest) {
        guard let remote = manifest.volumeRemoteURL, remote != seededFrom,
              let parsed = Self.parseRemote(remote) else { return }
        if host.isEmpty { host = parsed.host }
        if share.isEmpty { share = parsed.share }
        if username.isEmpty { username = parsed.user ?? "" }
        if mountPoint.isEmpty, let mount = manifest.volumeMountPoint { mountPoint = mount }
        seededFrom = remote
    }

    /// Re-applies the Mac's values over whatever is in the fields.
    func reseed(from manifest: SnapshotManifest) {
        guard let remote = manifest.volumeRemoteURL, let parsed = Self.parseRemote(remote) else { return }
        host = parsed.host
        share = parsed.share
        username = parsed.user ?? ""
        mountPoint = manifest.volumeMountPoint ?? mountPoint
        seededFrom = remote
    }

    /// `smb://andrew@nas/Media/movies` → host `nas`, share `Media/movies`,
    /// user `andrew`. The whole remote path is kept — a share mounted at a
    /// subfolder needs every component to rebuild a file's URL.
    nonisolated static func parseRemote(_ remote: String) -> (host: String, share: String, user: String?)? {
        guard let components = URLComponents(string: remote), let host = components.host else { return nil }
        let share = components.path.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        return (host, share, components.user)
    }

    private var normalizedMountPoint: String {
        var mount = mountPoint.trimmingCharacters(in: .whitespaces)
        while mount.count > 1, mount.hasSuffix("/") { mount.removeLast() }
        return mount
    }

    /// `smb://user:pass@host/share/<path relative to the mount point>`, or
    /// nil when the path doesn't live under the configured mount point.
    func streamURL(forLibraryPath path: String) -> URL? {
        streamURL(forLibraryPath: path, includePassword: true)
    }

    /// The same URL with the password masked, for showing in Settings.
    func displayStreamURL(forLibraryPath path: String) -> String? {
        guard let url = streamURL(forLibraryPath: path, includePassword: false) else { return nil }
        return url.absoluteString.replacingOccurrences(of: Self.passwordMask, with: "••••")
    }

    private static let passwordMask = "PASSWORD-MASK"

    private func streamURL(forLibraryPath path: String, includePassword: Bool) -> URL? {
        let mount = normalizedMountPoint
        guard isConfigured, path.hasPrefix(mount + "/") else { return nil }
        let relative = String(path.dropFirst(mount.count))
        let shareComponent = share.trimmingCharacters(in: CharacterSet(charactersIn: "/ "))
        var components = URLComponents()
        components.scheme = "smb"
        // A bare IPv6 literal (Tailscale hands out fd7a:… next to 100.x)
        // has to be bracketed or URLComponents yields nil.
        let trimmedHost = host.trimmingCharacters(in: .whitespaces)
        components.host = trimmedHost.contains(":") && !trimmedHost.hasPrefix("[") ? "[\(trimmedHost)]" : trimmedHost
        let user = username.trimmingCharacters(in: .whitespaces)
        if !user.isEmpty {
            components.user = user
            if !password.isEmpty {
                components.password = includePassword ? password : Self.passwordMask
            }
        }
        components.path = "/" + shareComponent + relative
        return components.url
    }

    /// The x-callback URL that opens the stream in the chosen player.
    func playerURL(forLibraryPath path: String) -> URL? {
        guard let stream = streamURL(forLibraryPath: path) else { return nil }
        return Self.playerURL(for: player, stream: stream)
    }

    /// This app's own scheme (declared in Info.plist), handed to the player
    /// as `x-success` so it can bounce back here when playback ends.
    nonisolated static let callbackScheme = "moviestatsphone"

    /// Both players read `url` back with a single percent-decode, so the
    /// stream URL — which already carries its own path encoding — is
    /// encoded once more, strictly, so a `&` or `=` in a title can't split
    /// the query.
    nonisolated static func playerURL(for player: Player, stream: URL) -> URL? {
        let strict = CharacterSet(charactersIn: "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~")
        guard let encoded = stream.absoluteString.addingPercentEncoding(withAllowedCharacters: strict),
              let back = "\(callbackScheme)://".addingPercentEncoding(withAllowedCharacters: strict) else {
            return nil
        }
        switch player {
        case .vlc:
            return URL(string: "vlc-x-callback://x-callback-url/stream?url=\(encoded)&x-success=\(back)")
        case .infuse:
            return URL(string: "infuse://x-callback-url/play?url=\(encoded)&x-success=\(back)")
        }
    }
}

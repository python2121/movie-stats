import MovieStatsCore
import SwiftUI

struct SettingsView: View {
    @Environment(LibraryModel.self) private var library
    @State private var showingPicker = false
    @State private var confirmForget = false

    var body: some View {
        Form {
            librarySection
            PlaybackSettingsSection()
            aboutSection
        }
        .navigationTitle("Settings")
        .fileImporter(isPresented: $showingPicker, allowedContentTypes: [.folder]) { result in
            switch result {
            case .success(let url):
                Task { await library.useFolder(url) }
            case .failure(let error):
                library.reportPickerFailure(error)
            }
        }
        .confirmationDialog("Forget the iCloud Drive folder?", isPresented: $confirmForget, titleVisibility: .visible) {
            Button("Forget Folder", role: .destructive) { library.forgetFolder() }
        } message: {
            Text("The current copy of the library stays on the phone until you choose a folder again.")
        }
    }

    // MARK: - Library

    private var librarySection: some View {
        Section {
            LabeledContent("Source") {
                Text(sourceDescription)
                    .multilineTextAlignment(.trailing)
                    .foregroundStyle(.secondary)
            }
            if let manifest = library.manifest {
                LabeledContent("Published") {
                    VStack(alignment: .trailing, spacing: 2) {
                        Text(manifest.publishedAt, format: .relative(presentation: .named))
                        if let host = manifest.hostName {
                            Text("from \(host)")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                    }
                }
                if !manifest.libraryRoot.isEmpty {
                    LabeledContent("Library") {
                        Text(manifest.libraryRoot)
                            .font(.caption.monospaced())
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                }
            }
            LabeledContent("Movies", value: "\(library.movieCount)")
            LabeledContent("Video files", value: "\(library.movies.count)")
            if let date = library.imdbDatasetDate() {
                LabeledContent("IMDb ratings updated") {
                    Text(date, format: .relative(presentation: .named))
                }
            }
            LabeledContent("Last checked") {
                if library.isSyncing {
                    HStack(spacing: 6) {
                        ProgressView().controlSize(.small)
                        Text("Syncing…")
                    }
                } else if let date = library.lastSyncedAt {
                    Text(date, format: .relative(presentation: .named))
                } else {
                    Text("Not yet")
                }
            }
            if let error = library.syncError {
                Label(error, systemImage: "exclamationmark.triangle")
                    .font(.footnote)
                    .foregroundStyle(.red)
            }
            if library.source != nil {
                Button {
                    Task { await library.refresh() }
                } label: {
                    Label("Refresh Now", systemImage: "arrow.clockwise")
                }
                .disabled(library.isSyncing)
            }
            Button {
                showingPicker = true
            } label: {
                Label(library.source == .iCloudFolder ? "Change iCloud Drive Folder" : "Choose iCloud Drive Folder",
                      systemImage: "folder.badge.gearshape")
            }
            if library.source == .iCloudFolder {
                Button(role: .destructive) {
                    confirmForget = true
                } label: {
                    Label("Forget Folder", systemImage: "folder.badge.minus")
                }
            }
        } header: {
            Text("Library Snapshot")
        } footer: {
            Text("The Mac app publishes a small copy of the library to iCloud Drive after each scan. This app copies it locally, so it works offline; posters load from TMDB as you scroll.")
        }
    }

    private var sourceDescription: String {
        switch library.source {
        case .iCloudFolder:
            return SnapshotSync.bookmarkedFolderDescription() ?? "iCloud Drive folder"
        case .documents:
            return "This app's Documents folder"
        case nil:
            return "None"
        }
    }

    // MARK: - About

    private var aboutSection: some View {
        Section("About") {
            LabeledContent("Version", value: Self.versionString)
            Link(destination: URL(string: "https://www.themoviedb.org")!) {
                Label("Metadata and artwork from TMDB", systemImage: "link")
            }
        }
    }

    private static var versionString: String {
        let info = Bundle.main.infoDictionary
        let version = info?["CFBundleShortVersionString"] as? String ?? "?"
        let build = info?["CFBundleVersion"] as? String ?? "?"
        return "\(version) (\(build))"
    }
}

/// The playback fields on their own, so the detail screen's "set up
/// playback" link lands on exactly this and nothing else.
struct PlaybackSettingsView: View {
    var body: some View {
        Form {
            PlaybackSettingsSection()
        }
        .navigationTitle("Playback")
        .navigationBarTitleDisplayMode(.inline)
    }
}

struct PlaybackSettingsSection: View {
    @Environment(LibraryModel.self) private var library
    @Environment(PlaybackSettings.self) private var playback

    var body: some View {
        @Bindable var playback = playback
        Section {
            if let manifest = library.manifest, manifest.volumeRemoteURL != nil {
                Button {
                    playback.reseed(from: manifest)
                } label: {
                    Label("Fill in from the Mac", systemImage: "wand.and.stars")
                }
            }
            Picker("Player", selection: $playback.player) {
                ForEach(PlaybackSettings.Player.allCases) { player in
                    Text(player.name).tag(player)
                }
            }
            field("Host", text: $playback.host, prompt: "nas.local or 100.x.y.z")
                .textContentType(.URL)
                .keyboardType(.URL)
            field("Share", text: $playback.share, prompt: "Media")
            field("Username", text: $playback.username, prompt: "Optional")
                .textContentType(.username)
            LabeledContent("Password") {
                SecureField("", text: $playback.password, prompt: Text("Required for most shares"))
                    .textContentType(.password)
                    .multilineTextAlignment(.trailing)
            }
            field("Mount point", text: $playback.mountPoint, prompt: "/Volumes/Media")
            if playback.passwordStoreFailed {
                Label("The password couldn't be saved to the Keychain; it will be forgotten on relaunch.", systemImage: "exclamationmark.triangle")
                    .font(.footnote)
                    .foregroundStyle(.red)
            }
        } header: {
            Text("Playback")
        } footer: {
            VStack(alignment: .leading, spacing: 8) {
                Text("Files stream straight from the share to the player, on your home network or over Tailscale (use the tailnet name as the host). Host, share, username, and mount point are prefilled from the Mac — only the password needs typing. The mount point is where the share is mounted on the Mac; it's what turns a library path into a share path.")
                if let example = exampleURL {
                    Text("Example: \(example)")
                        .font(.caption.monospaced())
                }
            }
        }
    }

    private func field(_ label: String, text: Binding<String>, prompt: String) -> some View {
        LabeledContent(label) {
            TextField("", text: text, prompt: Text(prompt))
                .multilineTextAlignment(.trailing)
                .autocorrectionDisabled()
                .textInputAutocapitalization(.never)
        }
    }

    private var exampleURL: String? {
        guard let movie = library.movies.first(where: { $0.tmdbId != nil }) ?? library.movies.first else {
            return nil
        }
        return playback.displayStreamURL(forLibraryPath: movie.path)
    }
}

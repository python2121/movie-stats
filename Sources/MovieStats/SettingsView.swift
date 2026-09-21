import MovieStatsCore
import AppKit
import SwiftUI

/// The standard macOS Settings window (⌘,). Holds the TMDB API key — which
/// used to live behind a File-menu NSAlert — plus pointers to the app's
/// on-disk data.
struct SettingsView: View {
    @Environment(AppModel.self) private var appModel
    @Environment(SmartImportMonitor.self) private var smartImport
    @ViewState private var apiKey = TMDBService.apiKey ?? ""

    private var supportDirectory: URL {
        FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
            .appendingPathComponent("MovieStats", isDirectory: true)
    }

    var body: some View {
        Form {
            Section {
                SecureField("API Key", text: $apiKey)
                    .onChange(of: apiKey) { _, newValue in
                        TMDBService.setAPIKey(newValue)
                    }
                LabeledContent("Status") {
                    if TMDBService.apiKey != nil {
                        Label("Key saved", systemImage: "checkmark.circle.fill")
                            .foregroundStyle(.green)
                    } else {
                        Label("No key — TMDB matching is disabled", systemImage: "xmark.circle")
                            .foregroundStyle(.secondary)
                    }
                }
                Link("Get a key at themoviedb.org → Settings → API",
                     destination: URL(string: "https://www.themoviedb.org/settings/api")!)
            } header: {
                Text("TMDB")
            } footer: {
                Text("Accepts either a v3 API key or a v4 read-access token.")
            }

            Section {
                LabeledContent("Watch directory") {
                    Text(smartImport.hasWatchDirectory ? smartImport.watchDirectory : "Not set")
                        .lineLimit(1)
                        .truncationMode(.middle)
                        .foregroundStyle(.secondary)
                }
                Button("Choose…") { chooseWatchDirectory() }
            } header: {
                Text("Smart Import")
            } footer: {
                Text("The folder Smart Import watches for downloads. It's scanned about once an hour while the app is open; the toolbar button turns blue when something confidently matches TMDB.")
            }

            if let publisher = appModel.snapshotPublisher {
                snapshotSection(publisher)
            }

            Section("Data") {
                LabeledContent("Database & posters") {
                    Text(supportDirectory.path)
                        .lineLimit(1)
                        .truncationMode(.middle)
                        .foregroundStyle(.secondary)
                }
                Button("Show in Finder") {
                    NSWorkspace.shared.activateFileViewerSelecting([supportDirectory])
                }
            }
        }
        .formStyle(.grouped)
        .frame(width: 480)
        .fixedSize(horizontal: false, vertical: true)
    }

    @ViewBuilder
    private func snapshotSection(_ publisher: LibrarySnapshotPublisher) -> some View {
        @Bindable var publisher = publisher
        Section {
            Toggle("Publish automatically", isOn: $publisher.isEnabled)
            LabeledContent("Folder") {
                Text(publisher.destination.path)
                    .lineLimit(1)
                    .truncationMode(.middle)
                    .foregroundStyle(.secondary)
            }
            LabeledContent("Last published") {
                if publisher.isPublishing {
                    HStack(spacing: 6) {
                        ProgressView().controlSize(.small)
                        Text("Publishing…")
                    }
                    .foregroundStyle(.secondary)
                } else if let date = publisher.lastPublishedAt {
                    Text(date, format: .relative(presentation: .named))
                        .foregroundStyle(.secondary)
                } else {
                    Text("Never").foregroundStyle(.secondary)
                }
            }
            if let error = publisher.lastError {
                Label(error, systemImage: "exclamationmark.triangle")
                    .foregroundStyle(.red)
                    .font(.callout)
            } else if !publisher.isDestinationAvailable {
                Label("iCloud Drive isn't set up on this Mac.", systemImage: "icloud.slash")
                    .foregroundStyle(.secondary)
                    .font(.callout)
            }
            HStack {
                Button("Publish Now") { Task { await appModel.publishSnapshot() } }
                    .disabled(!appModel.hasDirectory || publisher.isPublishing)
                Button("Show in Finder") {
                    NSWorkspace.shared.activateFileViewerSelecting([publisher.destination])
                }
                .disabled(!FileManager.default.fileExists(atPath: publisher.destination.path))
            }
        } header: {
            Text("iPhone")
        } footer: {
            Text("A trimmed copy of the library (a few MB) is written to iCloud Drive after each scan and shortly after catalog edits — matches, renames, watch state. The Movie Stats iPhone app reads it from there; pick this folder once in the phone's setup screen.")
        }
    }

    private func chooseWatchDirectory() {
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = false
        panel.allowsMultipleSelection = false
        panel.title = "Choose Watch Directory"
        panel.prompt = "Select"
        if panel.runModal() == .OK, let url = panel.url {
            smartImport.setWatchDirectory(url.path)
        }
    }
}

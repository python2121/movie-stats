import SwiftUI

struct RootView: View {
    @Environment(LibraryModel.self) private var library
    @State private var selectedTab = Tab.library
    @State private var libraryPath = NavigationPath()

    enum Tab: String {
        case library, posters, insights, settings
    }

    var body: some View {
        if library.needsSetup {
            WelcomeView()
        } else {
            TabView(selection: $selectedTab) {
                NavigationStack(path: $libraryPath) { LibraryListView() }
                    .tabItem { Label("Library", systemImage: "list.bullet") }
                    .tag(Tab.library)
                NavigationStack { PosterWallView() }
                    .tabItem { Label("Posters", systemImage: "square.grid.2x2") }
                    .tag(Tab.posters)
                NavigationStack { InsightsView() }
                    .tabItem { Label("Insights", systemImage: "chart.bar") }
                    .tag(Tab.insights)
                NavigationStack { SettingsView() }
                    .tabItem { Label("Settings", systemImage: "gearshape") }
                    .tag(Tab.settings)
            }
            .onAppear { applyDebugScreen() }
        }
    }

    /// Debug builds honor `-debugScreen <tab|detail>` as a launch argument
    /// (simctl launch … -debugScreen insights) so screens can be captured
    /// without driving the simulator by hand. No-op in release.
    private func applyDebugScreen() {
        #if DEBUG
        guard let screen = UserDefaults.standard.string(forKey: "debugScreen") else { return }
        if screen == "detail" {
            selectedTab = .library
            if libraryPath.isEmpty,
               let largest = library.movies.max(by: { $0.size < $1.size }),
               let row = library.row(forID: largest.path) {
                libraryPath.append(row.id)
            }
        } else if let tab = Tab(rawValue: screen) {
            selectedTab = tab
        }
        #endif
    }
}

/// First-run screen: explains the Mac → iCloud Drive → phone flow and
/// collects the one thing the app needs, the folder. Stays up until a
/// snapshot has actually opened, so a wrong folder or a sync error is
/// shown here next to the instructions rather than on an empty tab.
struct WelcomeView: View {
    @Environment(LibraryModel.self) private var library
    @State private var showingPicker = false

    var body: some View {
        ScrollView {
            VStack(spacing: 0) {
                Image(systemName: "film.stack")
                    .font(.system(size: 56, weight: .light))
                    .foregroundStyle(.tint)
                    .padding(.top, 72)
                    .padding(.bottom, 20)
                    .accessibilityHidden(true)
                Text("Movie Stats")
                    .font(.largeTitle.bold())
                Text("Your library, from the Mac, in your pocket.")
                    .font(.body)
                    .foregroundStyle(.secondary)
                    .padding(.top, 4)

                VStack(alignment: .leading, spacing: 18) {
                    step(1, "On the Mac, open Movie Stats → Settings → iPhone. Publishing is on by default; the folder is “MovieStats” in iCloud Drive.")
                    step(2, "Choose that folder below. The phone keeps its own copy and refreshes it whenever you open the app.")
                    step(3, "Set up playback in Settings if you want to stream to VLC over your network.")
                }
                .padding(.horizontal, 28)
                .padding(.top, 36)
                .padding(.bottom, 24)
            }
        }
        .safeAreaInset(edge: .bottom) {
            VStack(spacing: 12) {
                if let error = library.syncError {
                    Text(error)
                        .font(.footnote)
                        .foregroundStyle(.red)
                        .multilineTextAlignment(.center)
                }
                Button {
                    showingPicker = true
                } label: {
                    Text(library.source == .iCloudFolder ? "Choose a Different Folder" : "Choose iCloud Drive Folder")
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.large)
                .disabled(library.isSyncing)

                if library.source == .iCloudFolder {
                    Button("Try Again") { Task { await library.refresh() } }
                        .font(.subheadline)
                        .disabled(library.isSyncing)
                }
                if SnapshotSync.hasDocumentsDatabase() {
                    Button("Use the copy in this app's Documents") {
                        Task { await library.useDocuments() }
                    }
                    .font(.subheadline)
                    .disabled(library.isSyncing)
                }
            }
            .padding(.horizontal, 24)
            .padding(.vertical, 16)
            .background(.bar)
        }
        .overlay {
            if library.isSyncing {
                ProgressView("Copying library…")
                    .padding(20)
                    .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 14))
            }
        }
        .fileImporter(isPresented: $showingPicker, allowedContentTypes: [.folder]) { result in
            switch result {
            case .success(let url):
                Task { await library.useFolder(url) }
            case .failure(let error):
                library.reportPickerFailure(error)
            }
        }
    }

    private func step(_ number: Int, _ text: String) -> some View {
        HStack(alignment: .top, spacing: 14) {
            Text("\(number)")
                .font(.subheadline.weight(.semibold))
                .frame(width: 26, height: 26)
                .background(Color.accentColor.opacity(0.15), in: Circle())
                .foregroundStyle(.tint)
                .accessibilityHidden(true)
            Text(text)
                .font(.subheadline)
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
        }
    }
}

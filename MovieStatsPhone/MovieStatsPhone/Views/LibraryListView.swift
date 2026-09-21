import MovieStatsCore
import SwiftUI

struct LibraryListView: View {
    @Environment(LibraryModel.self) private var library
    @AppStorage("librarySortMode") private var sortModeRaw = MovieSortMode.sizeDescending.rawValue
    @AppStorage("libraryTypeFilter") private var typeFilter = ""
    @AppStorage("libraryWatchFilter") private var watchFilter = WatchFilter.all.rawValue
    @State private var searchText = ""

    enum WatchFilter: String, CaseIterable, Identifiable {
        case all = "All"
        case unwatched = "Unwatched"
        case watched = "Watched"
        var id: String { rawValue }
    }

    private var sortMode: MovieSortMode {
        MovieSortMode(rawValue: sortModeRaw) ?? .sizeDescending
    }

    /// Sorts that would be no-ops for this library are hidden rather than
    /// offered as buttons that appear to do nothing.
    private var availableSorts: [MovieSortMode] {
        MovieSortMode.allCases.filter { mode in
            switch mode {
            case .recentlyWatched: return library.hasWatchData
            case .personalRatingDescending: return library.hasPersonalRatings
            default: return true
            }
        }
    }

    private var isFiltering: Bool { !typeFilter.isEmpty || watchFilter != WatchFilter.all.rawValue }

    private func buildRows() -> [MovieRow] {
        let needle = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let watch = WatchFilter(rawValue: watchFilter) ?? .all
        let filtered = library.movies.filter { movie in
            if !typeFilter.isEmpty, movie.movieType != typeFilter { return false }
            switch watch {
            case .all: break
            case .unwatched: if movie.watchedAt != nil { return false }
            case .watched: if movie.watchedAt == nil { return false }
            }
            if !needle.isEmpty {
                return movie.displayTitle.lowercased().contains(needle)
                    || movie.filename.lowercased().contains(needle)
                    || movie.genres.contains { $0.lowercased().contains(needle) }
            }
            return true
        }
        return MovieRow.build(from: filtered, extras: library.extras, sortedBy: sortMode)
    }

    var body: some View {
        // Computed once per render; the list, header, and empty state all
        // read the same array.
        let rows = buildRows()
        Group {
            if rows.isEmpty {
                emptyState
            } else {
                list(rows)
            }
        }
        .navigationTitle("Library")
        .navigationDestination(for: String.self) { id in
            if let row = library.row(forID: id) {
                MovieDetailView(row: row)
            } else {
                ContentUnavailableView("Movie Not Found", systemImage: "questionmark.video")
            }
        }
        .searchable(text: $searchText, prompt: "Title, filename, or genre")
        .refreshable { await library.refresh() }
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) { sortMenu }
            ToolbarItem(placement: .topBarTrailing) { filterMenu }
        }
        .sensoryFeedback(.success, trigger: library.updateCount)
    }

    private func list(_ rows: [MovieRow]) -> some View {
        List {
            if let error = library.syncError {
                Section {
                    Label(error, systemImage: "exclamationmark.triangle")
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                }
            }

            Section {
                summary(rowCount: rows.count)
                    .listRowInsets(EdgeInsets(top: 12, leading: 16, bottom: 12, trailing: 16))
            }

            Section {
                ForEach(rows) { row in
                    NavigationLink(value: row.id) {
                        MovieRowView(row: row)
                    }
                }
            } header: {
                Text(searchText.isEmpty && !isFiltering ? sortMode.rawValue : "\(rows.count) matching · \(sortMode.rawValue)")
            }
        }
        .listStyle(.insetGrouped)
    }

    private func summary(rowCount: Int) -> some View {
        HStack(spacing: 0) {
            summaryItem(value: "\(library.movieCount)", label: "movies")
            Divider().frame(maxHeight: 28)
            summaryItem(value: Format.compactBytes(library.totalSize), label: "on disk")
            Divider().frame(maxHeight: 28)
            if library.hasWatchData {
                summaryItem(value: "\(library.watchedCount)", label: "watched")
            } else {
                summaryItem(value: matchedPercent, label: "matched")
            }
        }
        .accessibilityElement(children: .combine)
    }

    private var matchedPercent: String {
        guard !library.movies.isEmpty else { return "—" }
        return "\(library.matchedCount * 100 / library.movies.count)%"
    }

    private func summaryItem(value: String, label: String) -> some View {
        VStack(spacing: 2) {
            Text(value)
                .font(.system(.title3, design: .rounded).weight(.semibold))
                .monospacedDigit()
                .lineLimit(1)
                .minimumScaleFactor(0.7)
            Text(label)
                .font(.caption)
                .foregroundStyle(.secondary)
        }
        .frame(maxWidth: .infinity)
    }

    private var sortMenu: some View {
        Menu {
            Picker("Sort", selection: $sortModeRaw) {
                ForEach(availableSorts) { mode in
                    Text(mode.rawValue).tag(mode.rawValue)
                }
            }
            .pickerStyle(.inline)
        } label: {
            Label("Sort", systemImage: "arrow.up.arrow.down")
        }
    }

    private var filterMenu: some View {
        Menu {
            Picker("Quality", selection: $typeFilter) {
                Text("Any quality").tag("")
                ForEach(MovieType.allCases.filter { $0 != .unknown }, id: \.rawValue) { type in
                    Text(type.rawValue).tag(type.rawValue)
                }
            }
            .pickerStyle(.inline)
            if library.hasWatchData {
                Picker("Watched", selection: $watchFilter) {
                    ForEach(WatchFilter.allCases) { filter in
                        Text(filter.rawValue).tag(filter.rawValue)
                    }
                }
                .pickerStyle(.inline)
            }
            if isFiltering {
                Button("Clear Filters", role: .destructive) {
                    typeFilter = ""
                    watchFilter = WatchFilter.all.rawValue
                }
            }
        } label: {
            Label("Filter", systemImage: isFiltering
                  ? "line.3.horizontal.decrease.circle.fill"
                  : "line.3.horizontal.decrease.circle")
        }
    }

    @ViewBuilder
    private var emptyState: some View {
        if library.isSyncing && library.movies.isEmpty {
            ProgressView("Copying library…")
        } else if library.movies.isEmpty {
            ContentUnavailableView {
                Label("No Library Yet", systemImage: "externaldrive.badge.icloud")
            } description: {
                Text(library.syncError ?? "Publish a snapshot from the Mac app, then pull to refresh.")
            } actions: {
                Button("Refresh") { Task { await library.refresh() } }
                    .buttonStyle(.bordered)
            }
        } else if !searchText.isEmpty {
            ContentUnavailableView.search(text: searchText)
        } else {
            ContentUnavailableView {
                Label("Nothing Matches", systemImage: "line.3.horizontal.decrease.circle")
            } description: {
                Text("Try clearing the quality or watched filter.")
            } actions: {
                Button("Clear Filters") {
                    typeFilter = ""
                    watchFilter = WatchFilter.all.rawValue
                }
                .buttonStyle(.bordered)
            }
        }
    }
}

struct MovieRowView: View {
    let row: MovieRow
    @Environment(\.dynamicTypeSize) private var typeSize
    @ScaledMetric(relativeTo: .body) private var posterWidth: CGFloat = 46

    private var movie: MovieFile { row.representative }

    /// Year, runtime, and size on one quiet line — size lives here rather
    /// than in a trailing column so the title gets the width.
    private var subtitle: String {
        var parts: [String] = []
        if let year = movie.effectiveYear { parts.append(String(year)) }
        if let runtime = MediaLabels.runtimeLabel(minutes: movie.runtimeMinutes) { parts.append(runtime) }
        parts.append(Format.compactBytes(row.bestQualityTotalSize))
        return parts.joined(separator: " · ")
    }

    var body: some View {
        HStack(spacing: 12) {
            TMDBImage(path: movie.posterPath, size: .w185)
                .frame(width: posterWidth, height: posterWidth * 1.5)
                .clipShape(RoundedRectangle(cornerRadius: 6))

            VStack(alignment: .leading, spacing: 4) {
                Text(movie.titleOnly)
                    .font(.body.weight(.medium))
                    .lineLimit(2)
                Text(subtitle)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                if !typeSize.isAccessibilitySize {
                    chips
                }
            }
            .layoutPriority(1)

            Spacer(minLength: 8)

            VStack(alignment: .trailing, spacing: 6) {
                if let rating = movie.imdbRating {
                    RatingBadge(rating: rating)
                }
                if movie.watchedAt != nil {
                    WatchedBadge()
                }
            }
            .fixedSize()
        }
        .padding(.vertical, 2)
        .accessibilityElement(children: .combine)
    }

    /// Quality first and solid; then only the flags that add information.
    /// Dolby Vision implies an HDR base layer on practically every disc, so
    /// DV alone is shown when both are present.
    private var chips: some View {
        HStack(spacing: 4) {
            if let best = row.bestMovieType {
                Chip(text: TypeStyle.shortLabel(for: best), color: TypeStyle.color(for: best), style: .solid)
            }
            if row.qualityVariantCount > 1 {
                Chip(text: "+\(row.qualityVariantCount - 1)", color: .gray)
            }
            if row.anyDolbyVision {
                Chip(text: "DV", color: .purple)
            } else {
                ForEach(row.hdrFormats, id: \.self) { Chip(text: $0, color: .orange) }
            }
            if row.isMultiPart { Chip(text: "\(row.partNumbers.count) parts", color: .pink) }
            if let edition = row.customEdition, !edition.isEmpty {
                Chip(text: edition, color: .indigo)
            }
        }
    }
}

import MovieStatsCore
import SwiftUI

struct PosterWallView: View {
    @Environment(LibraryModel.self) private var library
    @AppStorage("posterSortMode") private var sortModeRaw = MovieSortMode.recentlyAdded.rawValue
    @State private var searchText = ""

    private var sortMode: MovieSortMode {
        MovieSortMode(rawValue: sortModeRaw) ?? .recentlyAdded
    }

    private func buildRows() -> [MovieRow] {
        let needle = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let filtered = needle.isEmpty
            ? library.movies
            : library.movies.filter { $0.displayTitle.lowercased().contains(needle) }
        return MovieRow.build(from: filtered, extras: [], sortedBy: sortMode)
    }

    private let columns = [GridItem(.adaptive(minimum: 104, maximum: 160), spacing: 12)]

    var body: some View {
        let rows = buildRows()
        ScrollView {
            LazyVGrid(columns: columns, spacing: 16) {
                ForEach(rows) { row in
                    NavigationLink(value: row.id) {
                        PosterCell(row: row)
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 12)
        }
        .background(Color(.systemGroupedBackground))
        .navigationTitle("Posters")
        .navigationDestination(for: String.self) { id in
            if let row = library.row(forID: id) {
                MovieDetailView(row: row)
            } else {
                ContentUnavailableView("Movie Not Found", systemImage: "questionmark.video")
            }
        }
        .searchable(text: $searchText, prompt: "Title")
        .refreshable { await library.refresh() }
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Menu {
                    Picker("Sort", selection: $sortModeRaw) {
                        ForEach(MovieSortMode.allCases.filter { $0 != .recentlyWatched && $0 != .personalRatingDescending }) { mode in
                            Text(mode.rawValue).tag(mode.rawValue)
                        }
                    }
                    .pickerStyle(.inline)
                } label: {
                    Label("Sort", systemImage: "arrow.up.arrow.down")
                }
            }
        }
        .overlay {
            if rows.isEmpty {
                if searchText.isEmpty {
                    ContentUnavailableView("No Movies", systemImage: "square.grid.2x2")
                } else {
                    ContentUnavailableView.search(text: searchText)
                }
            }
        }
    }
}

private struct PosterCell: View {
    let row: MovieRow

    private var movie: MovieFile { row.representative }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            TMDBImage(path: movie.posterPath, size: .w342)
                .aspectRatio(2 / 3, contentMode: .fit)
                .clipShape(RoundedRectangle(cornerRadius: 10))
                .overlay(alignment: .topTrailing) {
                    if movie.watchedAt != nil {
                        WatchedBadge()
                            .font(.subheadline)
                            .padding(6)
                    }
                }
                .overlay(alignment: .bottomLeading) {
                    if let best = row.bestMovieType {
                        Text(TypeStyle.shortLabel(for: best))
                            .font(.system(size: 9, weight: .semibold))
                            .padding(.horizontal, 5)
                            .padding(.vertical, 2)
                            .background(.ultraThinMaterial, in: Capsule())
                            .padding(6)
                    }
                }
                .shadow(color: .black.opacity(0.12), radius: 4, y: 2)

            Text(movie.titleOnly)
                .font(.caption.weight(.medium))
                .lineLimit(2, reservesSpace: true)
                .multilineTextAlignment(.leading)
                .frame(maxWidth: .infinity, alignment: .leading)
            HStack(spacing: 6) {
                if let year = movie.effectiveYear {
                    Text(String(year))
                }
                if let rating = movie.imdbRating {
                    RatingBadge(rating: rating)
                }
            }
            .font(.caption2)
            .foregroundStyle(.secondary)
        }
        .accessibilityElement(children: .combine)
    }
}

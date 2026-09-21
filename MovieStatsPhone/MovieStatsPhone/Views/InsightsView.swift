import Charts
import MovieStatsCore
import SwiftUI

/// The Mac's Insights window, stacked for a phone: headline tiles, then
/// one chart per card. Everything is computed live from the snapshot.
struct InsightsView: View {
    @Environment(LibraryModel.self) private var library

    private var movies: [MovieFile] { library.movies }

    var body: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 16) {
                statTiles
                chartCard("Library by Quality", height: barChartHeight(typeBuckets.count)) { typeChart }
                chartCard("Movies by Decade") { decadeChart }
                chartCard("Top Genres", height: barChartHeight(genreBuckets.count)) { genreChart }
                chartCard("IMDb Rating Distribution") { ratingChart }
                if library.hasWatchData {
                    chartCard("Watch Progress by Quality", height: barChartHeight(watchedTypes.count)) { watchedChart }
                }
                chartCard("Library Growth") { growthChart }
            }
            .padding(16)
        }
        .background(Color(.systemGroupedBackground))
        .navigationTitle("Insights")
        .refreshable { await library.refresh() }
        .overlay {
            if movies.isEmpty {
                ContentUnavailableView("No Library Yet", systemImage: "chart.bar")
            }
        }
    }

    /// Horizontal bar charts get room per bar so labels never collide.
    private func barChartHeight(_ bars: Int) -> CGFloat {
        CGFloat(max(bars, 1)) * 30 + 24
    }

    // MARK: - Headline stats

    private var statTiles: some View {
        LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible())], spacing: 10) {
            StatTile(title: "Total runtime", value: totalRuntimeText, icon: "clock")
            StatTile(title: "Watched", value: watchedText, icon: "checkmark.circle")
            StatTile(title: "Average IMDb", value: averageIMDbText, icon: "star")
            StatTile(title: "Matched", value: matchedText, icon: "popcorn")
            StatTile(title: "Average file size", value: averageSizeText, icon: "internaldrive")
            StatTile(title: "On disk", value: Format.bytes(library.totalSize), icon: "externaldrive")
        }
    }

    private var totalRuntimeText: String {
        let minutes = movies.compactMap(\.runtimeMinutes).reduce(0, +)
        guard minutes > 0 else { return "—" }
        let days = minutes / 1440
        let hours = (minutes % 1440) / 60
        if days > 0 { return "\(days)d \(hours)h" }
        return "\(hours)h \(minutes % 60)m"
    }

    private var watchedText: String {
        guard !movies.isEmpty else { return "—" }
        return "\(library.watchedCount) of \(library.movieCount)"
    }

    private var averageIMDbText: String {
        let ratings = movies.compactMap(\.imdbRating)
        guard !ratings.isEmpty else { return "—" }
        return String(format: "%.1f", ratings.reduce(0, +) / Double(ratings.count))
    }

    private var matchedText: String {
        guard !movies.isEmpty else { return "—" }
        return "\(library.matchedCount * 100 / movies.count)%"
    }

    private var averageSizeText: String {
        guard !movies.isEmpty else { return "—" }
        return Format.bytes(library.totalSize / Int64(movies.count))
    }

    // MARK: - Charts

    private func chartCard(_ title: String, height: CGFloat = 200, @ViewBuilder content: () -> some View) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(title)
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(.secondary)
            content()
                .frame(height: height)
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color(.secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 12))
    }

    private struct CountBucket: Identifiable {
        let label: String
        let count: Int
        var id: String { label }
    }

    private var typeBuckets: [CountBucket] {
        let byType = Dictionary(grouping: movies) { $0.movieType ?? MovieType.unknown.rawValue }
        return MovieType.allCases.compactMap { type in
            guard let group = byType[type.rawValue], !group.isEmpty else { return nil }
            return CountBucket(label: type.rawValue, count: group.count)
        }
    }

    private var typeChart: some View {
        Chart(typeBuckets) { bucket in
            BarMark(
                x: .value("Movies", bucket.count),
                y: .value("Quality", bucket.label)
            )
            .foregroundStyle(TypeStyle.color(for: bucket.label).gradient)
            .annotation(position: .trailing) {
                Text("\(bucket.count)")
                    .font(.caption2.monospacedDigit())
                    .foregroundStyle(.secondary)
            }
        }
        .chartXAxis(.hidden)
    }

    private var decadeBuckets: [CountBucket] {
        let grouped = Dictionary(grouping: movies.compactMap { movie in
            movie.effectiveYear.map { ($0 / 10) * 10 }
        }, by: { $0 })
        return grouped
            .sorted { $0.key < $1.key }
            .map { CountBucket(label: "\(String($0.key))s", count: $0.value.count) }
    }

    private var decadeChart: some View {
        Chart(decadeBuckets) { bucket in
            BarMark(
                x: .value("Decade", bucket.label),
                y: .value("Movies", bucket.count)
            )
            .foregroundStyle(.blue.gradient)
            .annotation(position: .top, alignment: .center) {
                Text("\(bucket.count)")
                    .font(.caption2.monospacedDigit())
                    .foregroundStyle(.secondary)
            }
        }
        .chartXAxis {
            AxisMarks { _ in
                AxisValueLabel()
                    .font(.caption2)
            }
        }
    }

    private var genreBuckets: [CountBucket] {
        let grouped = Dictionary(grouping: movies.flatMap(\.genres), by: { $0 })
        return grouped
            .map { CountBucket(label: $0.key, count: $0.value.count) }
            .sorted { $0.count > $1.count }
            .prefix(8)
            .map { $0 }
    }

    private var genreChart: some View {
        Chart(genreBuckets) { bucket in
            BarMark(
                x: .value("Movies", bucket.count),
                y: .value("Genre", bucket.label)
            )
            .foregroundStyle(.teal.gradient)
            .annotation(position: .trailing) {
                Text("\(bucket.count)")
                    .font(.caption2.monospacedDigit())
                    .foregroundStyle(.secondary)
            }
        }
        .chartXAxis(.hidden)
    }

    private var ratingBuckets: [CountBucket] {
        let grouped = Dictionary(grouping: movies.compactMap(\.imdbRating)) { rating in
            Int(rating.rounded(.down))
        }
        return (1...10).map { score in
            CountBucket(label: "\(score)", count: grouped[score]?.count ?? 0)
        }
    }

    private var ratingChart: some View {
        Chart(ratingBuckets) { bucket in
            BarMark(
                x: .value("Rating", bucket.label),
                y: .value("Movies", bucket.count)
            )
            .foregroundStyle(.yellow.gradient)
        }
        .chartXScale(domain: (1...10).map(String.init))
        .chartXAxisLabel("IMDb rating, rounded down")
    }

    private struct WatchedBucket: Identifiable {
        let type: String
        let status: String
        let count: Int
        var id: String { "\(type)-\(status)" }
    }

    /// Quality buckets in classifier order (unprobed last), so the axis
    /// reads the same every launch — Dictionary iteration wouldn't.
    private var watchedTypes: [String] {
        let present = Set(movies.map { $0.movieType ?? MovieType.unknown.rawValue })
        return MovieType.allCases.map(\.rawValue).filter { present.contains($0) }
    }

    private var watchedBuckets: [WatchedBucket] {
        let byType = Dictionary(grouping: movies) { $0.movieType ?? MovieType.unknown.rawValue }
        return watchedTypes.flatMap { type -> [WatchedBucket] in
            let group = byType[type] ?? []
            let watched = group.filter { $0.watchedAt != nil }.count
            return [
                WatchedBucket(type: type, status: "Watched", count: watched),
                WatchedBucket(type: type, status: "Unwatched", count: group.count - watched),
            ]
        }
        .filter { $0.count > 0 }
    }

    private var watchedChart: some View {
        Chart(watchedBuckets) { bucket in
            BarMark(
                x: .value("Movies", bucket.count),
                y: .value("Type", bucket.type)
            )
            .foregroundStyle(by: .value("Status", bucket.status))
        }
        .chartYScale(domain: watchedTypes)
        .chartForegroundStyleScale([
            "Watched": Color.green.opacity(0.8),
            "Unwatched": Color.gray.opacity(0.45),
        ])
        .chartXAxis(.hidden)
    }

    private struct GrowthPoint: Identifiable {
        let month: Date
        let cumulative: Int
        var id: Date { month }
    }

    private var growthPoints: [GrowthPoint] {
        let calendar = Calendar.current
        let months = movies.compactMap { movie in
            movie.firstSeenAt.flatMap {
                calendar.date(from: calendar.dateComponents([.year, .month], from: $0))
            }
        }
        var running = 0
        return Dictionary(grouping: months, by: { $0 })
            .sorted { $0.key < $1.key }
            .map { month, added in
                running += added.count
                return GrowthPoint(month: month, cumulative: running)
            }
    }

    @ViewBuilder
    private var growthChart: some View {
        if growthPoints.isEmpty {
            Text("No data yet")
                .font(.caption)
                .foregroundStyle(.secondary)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .center)
        } else {
            Chart(growthPoints) { point in
                AreaMark(
                    x: .value("Month", point.month, unit: .month),
                    y: .value("Movies", point.cumulative)
                )
                .foregroundStyle(.blue.opacity(0.15))
                LineMark(
                    x: .value("Month", point.month, unit: .month),
                    y: .value("Movies", point.cumulative)
                )
                .foregroundStyle(.blue)
            }
        }
    }
}

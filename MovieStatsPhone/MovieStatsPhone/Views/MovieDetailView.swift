import MovieStatsCore
import SwiftUI

struct MovieDetailView: View {
    let row: MovieRow

    @Environment(LibraryModel.self) private var library
    @Environment(PlaybackSettings.self) private var playback
    @Environment(\.openURL) private var openURL
    @ScaledMetric(relativeTo: .body) private var posterWidth: CGFloat = 96
    @State private var detail: TMDBMovieDetail?
    @State private var subtitles: [SubtitleFile] = []
    @State private var playerMissing = false
    @State private var playTrigger = 0

    private var movie: MovieFile { row.representative }

    var body: some View {
        List {
            header
                .listRowInsets(EdgeInsets())
                .listRowBackground(Color.clear)
                .listRowSeparator(.hidden)

            playSection

            if let tagline = detail?.tagline, !tagline.isEmpty {
                Section {
                    Text(tagline)
                        .font(.subheadline.italic())
                        .foregroundStyle(.secondary)
                }
            }

            if let overview = detail?.overview, !overview.isEmpty {
                Section("Overview") {
                    Text(overview)
                        .font(.subheadline)
                }
            }

            ratingsSection

            ForEach(row.allFiles) { file in
                fileSection(file)
            }

            if !row.extras.isEmpty {
                extrasSection
            }

            if !subtitles.isEmpty {
                subtitlesSection
            }

            librarySection
        }
        .listStyle(.insetGrouped)
        .navigationTitle(movie.titleOnly)
        .navigationBarTitleDisplayMode(.inline)
        .task(id: movie.id) {
            detail = movie.tmdbId.flatMap { library.detail(forTMDBID: $0) }
            subtitles = row.allFiles.flatMap { library.subtitles(forMoviePath: $0.path) }
        }
        .sensoryFeedback(.impact(weight: .light), trigger: playTrigger)
        .alert("\(playback.player.name) isn't installed", isPresented: $playerMissing) {
            Button("Get \(playback.player.name)") { openURL(playback.player.appStoreURL) }
            Button("OK", role: .cancel) {}
        } message: {
            Text("Install it from the App Store, or pick a different player in Settings.")
        }
    }

    // MARK: - Header

    private var header: some View {
        ZStack(alignment: .bottomLeading) {
            TMDBImage(path: detail?.backdropPath, size: .w780, placeholderIcon: nil, showsProgress: true)
                .frame(height: 210)
                .frame(maxWidth: .infinity)
                .overlay {
                    LinearGradient(
                        colors: [.clear, Color(.systemGroupedBackground).opacity(0.75), Color(.systemGroupedBackground)],
                        startPoint: .init(x: 0.5, y: 0.2),
                        endPoint: .init(x: 0.5, y: 0.85)
                    )
                }

            HStack(alignment: .bottom, spacing: 14) {
                TMDBImage(path: movie.posterPath, size: .w342)
                    .frame(width: posterWidth, height: posterWidth * 1.5)
                    .clipShape(RoundedRectangle(cornerRadius: 10))
                    .shadow(color: .black.opacity(0.35), radius: 8, y: 4)

                VStack(alignment: .leading, spacing: 4) {
                    Text(movie.titleOnly)
                        .font(.title2.bold())
                        .lineLimit(3)
                        .minimumScaleFactor(0.8)
                    Text(metaLine)
                        .font(.subheadline.weight(.medium))
                    if !movie.genres.isEmpty {
                        Text(movie.genres.joined(separator: " · "))
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .lineLimit(2)
                    }
                    if let edition = movie.customEdition, !edition.isEmpty {
                        Chip(text: edition, color: .indigo)
                    }
                }
                .padding(.bottom, 6)
            }
            .padding(.horizontal, 16)
        }
        .padding(.bottom, 4)
        .accessibilityElement(children: .combine)
    }

    private var metaLine: String {
        var parts: [String] = []
        if let year = movie.effectiveYear { parts.append(String(year)) }
        if let runtime = MediaLabels.runtimeLabel(minutes: movie.runtimeMinutes) { parts.append(runtime) }
        if let best = row.bestMovieType { parts.append(best) }
        return parts.joined(separator: " · ")
    }

    // MARK: - Play

    @ViewBuilder
    private var playSection: some View {
        Section {
            if playback.isConfigured {
                if row.allFiles.count == 1 {
                    playButton(for: movie, title: "Play in \(playback.player.name)")
                } else {
                    ForEach(row.allFiles) { file in
                        playButton(for: file, title: playLabel(for: file))
                    }
                }
            } else {
                NavigationLink {
                    PlaybackSettingsView()
                } label: {
                    Label("Set up playback to stream over SMB", systemImage: "play.circle")
                        .foregroundStyle(.tint)
                }
            }
        } footer: {
            if playback.isConfigured, playback.streamURL(forLibraryPath: movie.path) == nil {
                Text("This file isn't under the configured mount point (\(playback.mountPoint)), so no stream URL can be built.")
            }
        }
    }

    private func playButton(for file: MovieFile, title: String) -> some View {
        Button {
            play(file.path)
        } label: {
            Label {
                VStack(alignment: .leading, spacing: 2) {
                    Text(title)
                        .font(.body.weight(.semibold))
                    Text(file.filename)
                        .font(.caption2)
                        .foregroundStyle(Color(.secondaryLabel))
                        .lineLimit(1)
                        .truncationMode(.middle)
                }
            } icon: {
                Image(systemName: "play.fill")
            }
        }
        .disabled(playback.streamURL(forLibraryPath: file.path) == nil)
    }

    private func playLabel(for file: MovieFile) -> String {
        var parts: [String] = []
        if let part = file.partNumber { parts.append("Part \(part)") }
        if let type = file.movieType, type != MovieType.unknown.rawValue { parts.append(type) }
        parts.append(Format.compactBytes(file.size))
        return parts.joined(separator: " · ")
    }

    private func play(_ path: String) {
        guard let url = playback.playerURL(forLibraryPath: path) else { return }
        playTrigger += 1
        openURL(url) { accepted in
            if !accepted { playerMissing = true }
        }
    }

    // MARK: - Ratings

    @ViewBuilder
    private var ratingsSection: some View {
        let hasAny = movie.imdbRating != nil || (detail?.voteAverage ?? 0) > 0
            || movie.personalRating != nil || movie.watchedAt != nil
        if hasAny {
            Section("Ratings") {
                if let rating = movie.imdbRating {
                    LabeledContent {
                        HStack(spacing: 6) {
                            RatingBadge(rating: rating)
                            if let votes = movie.imdbVotes {
                                Text("\(Format.votes(votes)) votes")
                                    .font(.caption)
                                    .foregroundStyle(.secondary)
                            }
                        }
                    } label: {
                        Text("IMDb")
                    }
                }
                if let tmdb = detail?.voteAverage, tmdb > 0 {
                    LabeledContent("TMDB") {
                        Text(String(format: "%.1f", tmdb)).monospacedDigit()
                    }
                }
                if let stars = movie.personalRating {
                    LabeledContent("My rating") {
                        HStack(spacing: 2) {
                            ForEach(1...5, id: \.self) { i in
                                Image(systemName: i <= stars ? "star.fill" : "star")
                                    .font(.caption)
                                    .foregroundStyle(i <= stars ? .yellow : .secondary)
                            }
                        }
                        .accessibilityElement(children: .ignore)
                        .accessibilityLabel("\(stars) of 5 stars")
                    }
                }
                if let watched = movie.watchedAt {
                    LabeledContent("Watched") {
                        Text(watched, format: .dateTime.day().month().year())
                    }
                }
            }
        }
    }

    // MARK: - Files

    private func fileSection(_ file: MovieFile) -> some View {
        Section {
            if let type = file.movieType, type != MovieType.unknown.rawValue {
                LabeledContent("Quality") {
                    Chip(text: type, color: TypeStyle.color(for: type), style: .solid)
                }
            }
            if let resolution = MediaLabels.resolutionLabel(width: file.width, height: file.height) {
                LabeledContent("Resolution") {
                    Text("\(resolution) · \(file.width ?? 0)×\(file.height ?? 0)")
                }
            }
            if let codec = file.videoCodec {
                LabeledContent("Video") {
                    Text(videoLine(file, codec: codec))
                        .multilineTextAlignment(.trailing)
                }
            }
            if let bitrate = MediaLabels.bitrateLabel(file.bitrate) {
                LabeledContent("Bitrate", value: bitrate)
            }
            if let duration = MediaLabels.durationLabel(seconds: file.durationSeconds) {
                LabeledContent("Duration", value: duration)
            }
            if file.audioTracks > 0 {
                LabeledContent("Audio") {
                    Text(MediaLabels.audioTracksSummary(for: file))
                        .multilineTextAlignment(.trailing)
                }
            }
            if file.subtitleTracks > 0 {
                LabeledContent("Subtitles") {
                    Text(MediaLabels.subtitleTracksSummary(for: file))
                        .multilineTextAlignment(.trailing)
                }
            }
            LabeledContent("Size", value: Format.bytes(file.size))
            if let container = file.container {
                LabeledContent("Container", value: container.uppercased())
            }
            VStack(alignment: .leading, spacing: 2) {
                Text("Path")
                    .font(.footnote)
                    .foregroundStyle(.secondary)
                Text(file.path)
                    .font(.caption.monospaced())
                    .textSelection(.enabled)
            }
        } header: {
            Text(row.allFiles.count > 1 ? fileHeader(file) : "File")
        }
    }

    private func fileHeader(_ file: MovieFile) -> String {
        if let part = file.partNumber { return "Part \(part)" }
        if let type = file.movieType, type != MovieType.unknown.rawValue { return type }
        return file.filename
    }

    private func videoLine(_ file: MovieFile, codec: String) -> String {
        var parts = [MediaLabels.videoCodecLabel(codec)]
        if file.is10Bit { parts.append("10-bit") }
        if let hdr = file.hdrFormat { parts.append(hdr) }
        if file.hasDolbyVision { parts.append("Dolby Vision") }
        return parts.joined(separator: " · ")
    }

    // MARK: - Extras & subtitles

    private var extrasSection: some View {
        Section("Extras") {
            ForEach(row.extras) { extra in
                Button {
                    play(extra.path)
                } label: {
                    HStack {
                        VStack(alignment: .leading, spacing: 2) {
                            Text((extra.filename as NSString).deletingPathExtension)
                                .foregroundStyle(.primary)
                                .lineLimit(2)
                            Text("\(extra.category) · \(Format.compactBytes(extra.size))")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                        Spacer()
                        if playback.streamURL(forLibraryPath: extra.path) != nil {
                            Image(systemName: "play.circle")
                                .foregroundStyle(.tint)
                        }
                    }
                }
                .disabled(playback.streamURL(forLibraryPath: extra.path) == nil)
            }
        }
    }

    private var subtitlesSection: some View {
        Section("Subtitle Files") {
            ForEach(subtitles) { sub in
                HStack {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(subtitleTitle(sub))
                        Text(sub.filename)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                    Spacer()
                    Text(sub.format.uppercased())
                        .font(.caption2.weight(.medium))
                        .foregroundStyle(.secondary)
                }
                .accessibilityElement(children: .combine)
            }
        }
    }

    private func subtitleTitle(_ sub: SubtitleFile) -> String {
        var parts: [String] = []
        parts.append(sub.language.map { MediaLabels.localizedLanguage(code: $0) } ?? "Untagged")
        if let descriptor = sub.descriptor, !descriptor.isEmpty { parts.append(descriptor.capitalized) }
        if sub.isSDH { parts.append("SDH") }
        if sub.isForced { parts.append("Forced") }
        return parts.joined(separator: " · ")
    }

    // MARK: - Library

    private var librarySection: some View {
        Section("Library") {
            if let added = movie.firstSeenAt {
                LabeledContent("Added") {
                    Text(added, format: .dateTime.day().month().year())
                }
            }
            if let collection = movie.collectionName {
                LabeledContent("Collection", value: collection)
            }
            if let id = movie.tmdbId {
                LabeledContent("TMDB") {
                    Link("#\(id)", destination: URL(string: "https://www.themoviedb.org/movie/\(id)")!)
                }
            }
            if let imdb = movie.imdbId {
                LabeledContent("IMDb") {
                    Link(imdb, destination: URL(string: "https://www.imdb.com/title/\(imdb)/")!)
                }
            }
            if movie.tmdbId == nil {
                Label("Not matched to TMDB yet — match it in the Mac app.", systemImage: "questionmark.circle")
                    .font(.footnote)
                    .foregroundStyle(.secondary)
            }
        }
    }
}

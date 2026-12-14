import { getMovie, setWatched, setRating } from '../api.js';
import * as fmt from '../format.js';
import { back } from '../router.js';
import { PLAYERS, isConfigured, playerURL } from '../playback.js';
import { invalidate } from './filters.js';
import { loadPlayback } from './settings.js';
import { h, chip, typeChip, isRealType, poster, cell, group, emptyState, loading } from './ui.js';

let names;
export function languageName(code) {
  if (!code || /^(und|unknown|mis|mul|zxx)$/i.test(code)) return null;
  try {
    names ??= new Intl.DisplayNames(undefined, { type: 'language' });
    const n = names.of(code);
    return n && n.toLowerCase() !== code.toLowerCase() ? n : code;
  } catch {
    return code;
  }
}

const stem = f => (f || '').replace(/\.[^.]+$/, '');
const cap = s => (s ? s.charAt(0).toUpperCase() + s.slice(1) : s);

export function render(section, id) {
  const backBtn = h('button', { type: 'button', class: 'back', 'aria-label': 'Back', text: '‹', onclick: () => back() });
  const body = h('div');
  section.append(backBtn, body);
  body.append(loading());
  let alive = true;
  const ctrl = new AbortController();

  getMovie(id, { signal: ctrl.signal }).then(m => {
    if (alive && m) body.replaceChildren(...page(m));
    else if (alive) body.replaceChildren(emptyState('Movie Not Found', null));
  }).catch(e => {
    if (!alive || e.name === 'AbortError') return;
    body.replaceChildren(emptyState(e.status === 404 ? 'Movie Not Found' : "Couldn't Load This Movie",
      e.status === 404 ? 'It may have been renamed or removed since the last scan.' : e.message,
      h('a', { class: 'btn', href: '#/library', text: 'Back to Library' })));
  });

  return { destroy() { alive = false; ctrl.abort(); } };
}

function page(m) {
  const files = m.files ?? [];
  const meta = [m.year, fmt.runtime(m.runtime), isRealType(m.bestType) ? m.bestType : null].filter(Boolean).join(' · ');
  const editions = [...new Set(files.map(f => f.edition).filter(Boolean))];
  document.title = m.title ? `${m.title} – Movie Stats` : 'Movie Stats';

  const hero = h('div', { class: 'hero' },
    poster(m.backdropPath, 'w780', 'backdrop', { bare: true }),
    h('div', { class: 'hero-inner' },
      poster(m.posterPath, 'w342', 'poster'),
      h('div', { class: 'hero-text' },
        h('h1', { text: m.title || 'Untitled' }),
        meta ? h('div', { class: 'meta', text: meta }) : null,
        m.genres?.length ? h('div', { class: 'genres', text: m.genres.join(' · ') }) : null,
        editions.length ? h('div', { class: 'chips' }, editions.map(e => chip(e, 'indigo'))) : null)));

  const content = h('div', { class: 'content' },
    playSection(m, files),
    m.tagline ? h('p', { class: 'tagline', text: m.tagline }) : null,
    m.overview ? group('Overview', [h('div', { class: 'cell stack' }, h('p', { class: 'overview', text: m.overview }))]) : null,
    ratingsSection(m),
    files.map((f, i) => fileSection(f, files.length > 1 ? fileHeader(f, i) : 'File')),
    extrasSection(m.extras ?? []),
    subtitlesSection(m.subtitles ?? []),
    infoSection(m));
  return [hero, content];
}

function playSection(m, files) {
  const pb = loadPlayback();
  if (!files.length) return null;
  if (!isConfigured(pb)) {
    return h('a', { class: 'btn', href: '#/settings' }, '▶︎ Set up playback to stream over SMB');
  }
  const name = PLAYERS[pb.player]?.name ?? 'VLC';
  const button = (f, label) => h('a', { class: 'btn primary', href: playerURL(pb, f.relPath) },
    h('span', null, `▶︎ ${label}`, h('span', { class: 'sub', text: f.filename })));
  return h('div', { class: 'play-list' }, files.length === 1
    ? button(files[0], `Play in ${name}`)
    : files.map(f => button(f, [f.partNumber ? `Part ${f.partNumber}` : null, isRealType(f.movieType) ? f.movieType : null, f.edition, fmt.bytes(f.size)].filter(Boolean).join(' · '))));
}

function ratingsSection(m) {
  const watched = h('button', { type: 'button', class: 'toggle' });
  const stars = h('div', { class: 'stars', role: 'group', 'aria-label': 'My rating' });
  const watchedOn = h('span', { class: 'value' });

  function paint() {
    watched.setAttribute('aria-pressed', String(!!m.watchedAt));
    watched.textContent = m.watchedAt ? '✓ Watched' : 'Mark Watched';
    watchedOn.textContent = m.watchedAt ? fmt.date(m.watchedAt) ?? '' : '';
    stars.replaceChildren(...[1, 2, 3, 4, 5].map(i => h('button', {
      type: 'button', class: i <= (m.personalRating ?? 0) ? 'on' : null, text: i <= (m.personalRating ?? 0) ? '★' : '☆',
      'aria-label': `${i} star${i > 1 ? 's' : ''}`, 'aria-pressed': String(i === m.personalRating),
      // Tapping the current rating clears it.
      onclick: () => update(setRating(m.id, i === m.personalRating ? 0 : i)),
    })));
  }

  let busy = false;
  async function update(request) {
    if (busy) return;
    busy = true;
    try {
      const s = await request;
      if (s) { m.watchedAt = s.watchedAt ?? null; m.personalRating = s.personalRating ?? null; }
      invalidate();
      paint();
    } catch { /* toasted by api.js */ } finally {
      busy = false;
    }
  }
  watched.addEventListener('click', () => update(setWatched(m.id, !m.watchedAt)));
  paint();

  const votes = fmt.votes(m.imdbVotes);
  return group('Ratings', [
    m.imdbRating != null ? cell('IMDb', `★ ${fmt.rating(m.imdbRating)}${votes ? ` · ${votes} votes` : ''}`) : null,
    m.tmdbRating ? cell('TMDB', fmt.rating(m.tmdbRating)) : null,
    m.tmdbId != null ? h('div', { class: 'cell' }, watched, watchedOn) : null,
    m.tmdbId != null ? h('div', { class: 'cell' }, h('span', { class: 'label', text: 'My rating' }), stars) : null,
  ]);
}

function fileHeader(f, i) {
  if (f.partNumber) return `Part ${f.partNumber}`;
  if (isRealType(f.movieType)) return [f.movieType, f.edition, f.qualityTag].filter(Boolean).join(' · ');
  return `File ${i + 1}`;
}

function fileSection(f, title) {
  const chips = [
    isRealType(f.movieType) ? typeChip(f.movieType) : null,
    f.resolution ? chip(f.resolution, 'blue') : null,
    f.videoCodec ? chip(f.videoCodec) : null,
    f.is10Bit ? chip('10-bit', 'teal') : null,
    f.hdrFormat ? chip(f.hdrFormat, 'orange') : null,
    f.dolbyVision ? chip('Dolby Vision', 'purple') : null,
    f.edition ? chip(f.edition, 'indigo') : null,
    f.qualityTag ? chip(f.qualityTag) : null,
    f.partNumber ? chip(`Part ${f.partNumber}`, 'pink') : null,
  ].filter(Boolean);
  const dims = f.width && f.height ? `${f.width}×${f.height}` : null;
  const audio = f.audioTracks ?? [];
  const subs = f.subtitleTracks ?? [];
  const trackList = (items, fn) => (items.length ? h('ul', { class: 'tracks' }, items.map(t => h('li', { text: fn(t) }))) : null);

  return group(title, [
    chips.length ? h('div', { class: 'cell' }, h('div', { class: 'chips' }, chips)) : null,
    cell('Resolution', [...new Set([f.resolution, dims])].filter(Boolean).join(' · ') || null),
    cell('Video', [f.videoCodec, f.is10Bit ? '10-bit' : null, f.hdrFormat, f.dolbyVision ? 'Dolby Vision' : null].filter(Boolean).join(' · ') || null),
    cell('Pixel format', f.pixFmt),
    cell('Bitrate', f.bitrateLabel),
    cell('Duration', f.durationLabel),
    audio.length || f.audioSummary ? h('div', { class: 'cell stack' }, h('span', { class: 'label', text: `Audio${audio.length > 1 ? ` (${audio.length})` : ''}` }),
      f.audioSummary ? h('div', { text: f.audioSummary }) : null,
      trackList(audio, t => [languageName(t.language), t.codec, t.channels].filter(Boolean).join(' · ') || 'Track')) : null,
    subs.length || f.subtitleSummary ? h('div', { class: 'cell stack' }, h('span', { class: 'label', text: `Embedded subtitles${subs.length > 1 ? ` (${subs.length})` : ''}` }),
      f.subtitleSummary ? h('div', { text: f.subtitleSummary }) : null,
      trackList(subs, t => [languageName(t.language), t.codec].filter(Boolean).join(' · ') || 'Track')) : null,
    cell('Size', fmt.bytes(f.size, 2)),
    cell('Container', f.container ? f.container.toUpperCase() : null),
    f.probeError ? h('div', { class: 'cell stack' }, h('span', { class: 'label', text: 'Probe error' }), h('div', { class: 'error-text small', text: f.probeError }))
      : (!f.probedAt ? cell('Media info', 'Not probed yet') : null),
    h('div', { class: 'cell stack' }, h('span', { class: 'label', text: 'Path' }), h('div', { class: 'mono', text: f.relPath || f.filename || '' })),
  ]);
}

function extrasSection(extras) {
  if (!extras.length) return null;
  const pb = loadPlayback();
  const ok = isConfigured(pb);
  return group('Extras', extras.map(x => {
    const inner = [h('div', null, h('div', { text: stem(x.filename) }),
      h('div', { class: 'tiny muted', text: [x.category, fmt.bytes(x.size)].filter(Boolean).join(' · ') })),
    ok ? h('span', { class: 'value', text: '▶︎' }) : null];
    return ok ? h('a', { class: 'cell', href: playerURL(pb, x.relPath) }, inner) : h('div', { class: 'cell' }, inner);
  }));
}

function subtitlesSection(subs) {
  if (!subs.length) return null;
  return group('Subtitle Files', subs.map(s => h('div', { class: 'cell' },
    h('div', { style: 'min-width:0' },
      h('div', { text: [languageName(s.language) ?? 'Untagged', cap(s.descriptor), s.sdh ? 'SDH' : null, s.forced ? 'Forced' : null].filter(Boolean).join(' · ') }),
      h('div', { class: 'tiny muted mono', text: s.filename || s.relPath || '' })),
    s.format ? h('span', { class: 'value tiny', text: s.format.toUpperCase() }) : null)));
}

function infoSection(m) {
  const link = (href, text) => h('a', { class: 'value', href, target: '_blank', rel: 'noopener', text });
  return group('Library', [
    m.originalTitle && m.originalTitle !== m.title ? cell('Original title', m.originalTitle) : null,
    cell('Released', fmt.date(m.releaseDate)),
    cell('Added', fmt.date(m.addedAt)),
    cell('Collection', m.collection?.name),
    cell('Total size', m.fileCount > 1 ? fmt.bytes(m.totalSize, 2) : null),
    m.companies?.length ? cell('Studio', m.companies.join(', ')) : null,
    m.countries?.length ? cell('Country', m.countries.join(', ')) : null,
    m.tmdbId ? cell('TMDB', link(`https://www.themoviedb.org/movie/${m.tmdbId}`, `#${m.tmdbId}`)) : null,
    m.imdbId ? cell('IMDb', link(`https://www.imdb.com/title/${encodeURIComponent(m.imdbId)}/`, m.imdbId)) : null,
    m.tmdbId == null ? h('div', { class: 'cell small muted', text: 'Not matched to TMDB. Add {tmdb-N} to the folder name, or match it in the Mac app, then rescan.' }) : null,
  ]);
}

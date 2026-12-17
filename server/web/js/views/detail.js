import { getMovie, setRating } from '../api.js';
import * as fmt from '../format.js';
import { back, settled } from '../router.js';
import { patch, find } from '../library-cache.js';
import { h, chip, typeChip, isRealType, poster, corsImage, reveal, imageURL, cell, group, emptyState, loading } from './ui.js';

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
  const backBtn = h('button', { type: 'button', class: 'back', 'aria-label': 'Back', onclick: () => back() }, chevron());
  const body = h('div');
  section.append(backBtn, body);
  // The list's summary is enough for the hero, so it paints at once (and
  // the poster has somewhere to fly to) while the full record loads.
  const summary = find(id);
  const early = summary ? hero(summary) : null;
  body.append(...(early ? [early, loading()] : [loading()]));
  const earlyImg = early?.querySelector('.poster img');
  const ready = earlyImg ? earlyImg.decode().catch(() => {}) : null;
  let alive = true;
  let untint = null;
  const ctrl = new AbortController();

  getMovie(id, { signal: ctrl.signal }).then(m => {
    if (!alive) return;
    if (!m) return body.replaceChildren(emptyState('Movie Not Found', null));
    const top = hero(m);
    const kept = early?.querySelector('.hero-inner > .poster');
    if (kept && summary.posterPath === m.posterPath) top.querySelector('.hero-inner > .poster').replaceWith(kept);
    body.replaceChildren(top, content(m));
    const layer = ambientLayer(m);
    if (!layer) return;
    section.prepend(layer);
    // The layer fades in once its colours are set, so they never change under it.
    const art = layer.querySelector('img');
    tint(section, art, m).then(off => {
      if (alive) untint = off;
      else off?.();
      if (art.isConnected) reveal(art, 'on', layer);
    });
  }).catch(e => {
    if (!alive || e.name === 'AbortError') return;
    body.replaceChildren(emptyState(e.status === 404 ? 'Movie Not Found' : "Couldn't Load This Movie",
      e.status === 404 ? 'It may have been renamed or removed since the last scan.' : e.message,
      h('a', { class: 'btn', href: '#/library', text: 'Back to Library' })));
  });

  return { ready, destroy() { alive = false; ctrl.abort(); untint?.(); } };
}

function chevron() {
  const ns = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(ns, 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('aria-hidden', 'true');
  const path = document.createElementNS(ns, 'path');
  // Sits ~0.75 units left of centre: the point reads lighter than the open ends.
  path.setAttribute('d', 'M14.5 5.5 8 12l6.5 6.5');
  svg.append(path);
  return svg;
}

// A blurred copy of the art behind the whole page, fetched in CORS mode so it
// can be sampled into a canvas. w300/w154 are used by no other view: a URL
// loaded both with and without CORS shares one cache entry, which taints the
// canvas here and on iOS fails the CORS load outright (see poster in ui.js).
function ambientLayer(m) {
  const url = m.backdropPath ? imageURL(m.backdropPath, 'w300') : imageURL(m.posterPath, 'w154');
  if (!url) return null;
  const layer = h('div', { class: 'ambient', 'aria-hidden': 'true' });
  layer.append(corsImage(url));
  return layer;
}

const INK = [17, 17, 17];
const WHITE = [255, 255, 255];
const OFF_CARD_TEXT = 0.78; // matches the color-mix on .group-title/.tagline in app.css
const SCRIM_TINT = 0.16; // matches --scrim in app.css

const wait = ms => new Promise(res => setTimeout(() => res(null), ms));
const loaded = img => new Promise(res => {
  if (!img) res(false);
  else if (img.complete) res(img.naturalWidth > 0);
  else {
    img.addEventListener('load', () => res(true), { once: true });
    img.addEventListener('error', () => res(false), { once: true });
  }
});

// 16×16 RGB samples, or null when the image failed or the canvas is tainted.
async function sample(img) {
  if (!(await loaded(img))) return null;
  try {
    const c = document.createElement('canvas');
    c.width = c.height = 16;
    const ctx = c.getContext('2d', { willReadFrequently: true });
    ctx.drawImage(img, 0, 0, 16, 16);
    const d = ctx.getImageData(0, 0, 16, 16).data;
    const px = [];
    for (let i = 0; i < d.length; i += 4) px.push([d[i], d[i + 1], d[i + 2]]);
    return px;
  } catch {
    return null;
  }
}

const avg = px => [0, 1, 2].map(k => px.reduce((s, p) => s + p[k], 0) / px.length);
const mix = (a, b, t) => a.map((v, k) => v + (b[k] - v) * t);
const rgb = c => `rgb(${c.map(Math.round).join(' ')})`;
const parse = s => (s.match(/[\d.]+/g) ?? []).slice(0, 3).map(Number);
const lum = c => {
  const [r, g, b] = c.map(v => (v /= 255) <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
const contrast = (a, b) => {
  const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p);
  return (x + 0.05) / (y + 0.05);
};

// Average of the most chromatic quarter: a plain average of most posters is mud.
const dominant = px => avg([...px].sort((a, b) => (Math.max(...b) - Math.min(...b)) - (Math.max(...a) - Math.min(...a))).slice(0, px.length >> 2));

// 4×4 averages of the 16×16 sample: roughly what survives a 48px blur.
const blocks = px => [0, 1, 2, 3].flatMap(by => [0, 1, 2, 3].map(bx =>
  avg(px.filter((_, i) => (i >> 6) === by && ((i & 15) >> 2) === bx))));

// Average of the samples inside a 0–1 image-space rectangle (clamped, never empty).
function region(px, u0, u1, v0, v1) {
  const at = f => Math.min(15, Math.max(0, Math.floor(f * 16)));
  const out = px.filter((_, i) => (i & 15) >= at(u0) && (i & 15) <= at(u1) && (i >> 4) >= at(v0) && (i >> 4) <= at(v1));
  return avg(out.length ? out : px);
}

// Sets --ambient, the scrim strength and data-ambient on the detail root.
// The scrim floor is raised until text sitting straight on the layer (group
// titles, tagline) clears AA over every block of the art. The header text
// colour is picked against an estimate of what is composited behind it:
// the layer's art under the scrim (mapped through .ambient's cover/scale
// geometry), then the masked, tinted backdrop on top. Returns a cleanup, or
// null if sampling failed.
// Only CORS images can be sampled, and the displayed hero images are not
// (see poster in ui.js): the layer is the backdrop when there is one, and the
// poster colour comes from its own CORS copy at a size nothing displays.
async function tint(root, layerImg, m) {
  const posterCopy = m.backdropPath && m.posterPath ? corsImage(imageURL(m.posterPath, 'w154')) : null;
  // The poster copy only refines the colour; a slow one isn't worth waiting for.
  // settled(): the tint eases in through --ambient, which WebKit would snap
  // to its end value if the page transition finished mid-ease.
  const [art, copy] = await Promise.all([sample(layerImg), Promise.race([sample(posterCopy), wait(400)]), settled()]);
  if (!art || !root.isConnected) return null;
  const b = m.backdropPath ? art : null;
  const p = m.backdropPath ? copy : art;
  const ambient = dominant(p ?? b ?? art);
  root.style.setProperty('--ambient', rgb(ambient));
  const mq = matchMedia('(prefers-color-scheme: dark)');
  const regions = blocks(art);
  const aspect = layerImg.naturalWidth / layerImg.naturalHeight;

  function apply() {
    const cs = getComputedStyle(document.body);
    const bg = parse(cs.backgroundColor);
    const text = parse(cs.color);
    const scrim = mix(bg, ambient, SCRIM_TINT);
    const readable = a => regions.every(c => {
      const under = mix(c, scrim, a);
      return contrast(mix(under, text, OFF_CARD_TEXT), under) >= 4.6;
    });
    let top = mq.matches ? 0.55 : 0.7;
    while (top < 1 && !readable(top)) top = Math.min(1, top + 0.01);
    const bottom = Math.max(mq.matches ? 0.92 : 0.94, top);
    root.style.setProperty('--scrim-top', `${Math.ceil(top * 100)}%`);
    root.style.setProperty('--scrim-bottom', `${Math.ceil(bottom * 100)}%`);

    const textBox = root.querySelector('.hero-text')?.getBoundingClientRect();
    const drop = root.querySelector('.hero .backdrop')?.getBoundingClientRect();
    if (!textBox || !drop) return;
    const vw = innerWidth;
    const vh = innerHeight;
    // .ambient img: 120% box, scale(1.2), object-fit: cover, centred.
    const shown = aspect > vw / vh ? [1.44 * vh * aspect, 1.44 * vh] : [1.44 * vw, 1.44 * vw / aspect];
    const u = x => 0.5 + (x - vw / 2) / shown[0];
    const v = y => 0.5 + (y - vh / 2) / shown[1];
    const blur = 48;
    const behind = [0.15, 0.5, 0.85].map(f => {
      const y = textBox.top + textBox.height * f;
      const art0 = region(art, u(textBox.left - blur), u(textBox.right + blur), v(y - blur), v(y + blur));
      let c = mix(art0, scrim, top + (bottom - top) * Math.min(1, y / vh));
      const t = (y - drop.top) / drop.height; // position within the backdrop
      if (b && t < 1) {
        const under = mix(region(b, (textBox.left - drop.left) / drop.width, (textBox.right - drop.left) / drop.width, t - 0.08, t + 0.08),
          mix(bg, ambient, 0.35), 0.85 * Math.min(1, Math.max(0, (t - 0.3) / 0.7)));
        c = mix(c, under, Math.min(1, Math.max(0, 2 - 2 * t))); // mask: opaque to 50%, transparent at 100%
      }
      return c;
    });
    const worst = fg => Math.min(...behind.map(c => contrast(fg, c)));
    root.dataset.ambient = worst(WHITE) >= worst(INK) ? 'dark' : 'light';
  }
  apply();
  mq.addEventListener('change', apply);
  return () => mq.removeEventListener('change', apply);
}

// Takes a full movie or a list summary (no backdrop, no files).
function hero(m) {
  const meta = [m.year, fmt.runtime(m.runtime), isRealType(m.bestType) ? m.bestType : null].filter(Boolean).join(' · ');
  const editions = m.files ? [...new Set(m.files.map(f => f.edition).filter(Boolean))] : [];
  document.title = m.title ? `${m.title} – Movie Stats` : 'Movie Stats';
  return h('div', { class: 'hero' },
    poster(m.backdropPath, 'w780', 'backdrop', { bare: true, sync: true }),
    h('div', { class: 'hero-inner' },
      poster(m.posterPath, 'w342', 'poster', { preview: 'w92', sync: true }),
      h('div', { class: 'hero-text' },
        h('h1', { text: m.title || 'Untitled' }),
        meta ? h('div', { class: 'meta', text: meta }) : null,
        m.genres?.length ? h('div', { class: 'genres', text: m.genres.join(' · ') }) : null,
        editions.length ? h('div', { class: 'chips' }, editions.map(e => chip(e, 'indigo'))) : null)));
}

function content(m) {
  const files = m.files ?? [];
  return h('div', { class: 'content' },
    m.tagline ? h('p', { class: 'tagline', text: m.tagline }) : null,
    m.overview ? group('Overview', [h('div', { class: 'cell stack' }, h('p', { class: 'overview', text: m.overview }))]) : null,
    ratingsSection(m),
    files.map((f, i) => fileSection(f, files.length > 1 ? fileHeader(f, i) : 'File')),
    extrasSection(m.extras ?? []),
    subtitlesSection(m.subtitles ?? []),
    infoSection(m));
}

function ratingsSection(m) {
  const stars = h('div', { class: 'stars', role: 'group', 'aria-label': 'My rating' });

  function paint() {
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
      if (s) m.personalRating = s.personalRating ?? null;
      patch(s);
      paint();
    } catch { /* toasted by api.js */ } finally {
      busy = false;
    }
  }
  paint();

  const votes = fmt.votes(m.imdbVotes);
  return group('Ratings', [
    m.imdbRating != null ? cell('IMDb', `★ ${fmt.rating(m.imdbRating)}${votes ? ` · ${votes} votes` : ''}`) : null,
    m.tmdbRating ? cell('TMDB', fmt.rating(m.tmdbRating)) : null,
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
  return group('Extras', extras.map(x => h('div', { class: 'cell' },
    h('div', null, h('div', { text: stem(x.filename) }),
      h('div', { class: 'tiny muted', text: [x.category, fmt.bytes(x.size)].filter(Boolean).join(' · ') })))));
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

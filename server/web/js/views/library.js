import { getStatus } from '../api.js';
import * as fmt from '../format.js';
import * as cache from '../library-cache.js';
import * as filters from './filters.js';
import { h, poster, ratingBadge, summaryChips, keyedList, emptyState } from './ui.js';

export const movieHref = id => '#/movie/' + encodeURIComponent(id);

function row(m) {
  const meta = [m.year, fmt.runtime(m.runtime), fmt.bytes(m.totalSize)].filter(Boolean).join(' · ');
  const chips = summaryChips(m);
  return h('a', { class: 'row', href: movieHref(m.id) },
    poster(m.posterPath, 'w92', 'thumb', { observe: true }),
    h('div', { class: 'body' },
      h('div', { class: 'head' }, h('div', { class: 'title', text: m.title || 'Untitled' }), ratingBadge(m.imdbRating)),
      h('div', { class: 'line' },
        h('div', { class: 'meta', text: meta }),
        chips.length ? h('div', { class: 'chips' }, chips) : null)));
}

// Shared by Library and Posters: the right empty state for "no library
// yet" vs "a scan is running" vs "filters hide everything".
export function emptyFor(status) {
  if (filters.state.q.trim()) return emptyState('No Results', `Nothing matches “${filters.state.q.trim()}”.`);
  if (filters.isFiltering()) {
    return emptyState('Nothing Matches', 'Try clearing the quality filter.',
      h('button', { type: 'button', class: 'btn', text: 'Clear Filters', onclick: filters.clearFilters }));
  }
  if (status?.scanning) return emptyState('Scanning the Library…', 'Movies appear here as the first scan finds them.');
  return emptyState('No Movies Yet', status ? `Nothing found under ${status.libraryRoot || 'the library'}.` : null,
    h('a', { class: 'btn', href: '#/settings', text: 'Open Settings' }));
}

const BANNER_KEY = 'ms.tmdbBannerDismissed';

function tmdbBanner(status) {
  let dismissed = false;
  try { dismissed = sessionStorage.getItem(BANNER_KEY) === '1'; } catch { /* storage blocked */ }
  if (dismissed || status?.tmdbConfigured !== false) return null;
  const el = h('div', { class: 'banner dismissable', role: 'note' },
    h('a', { href: '#/settings', text: 'No TMDB key set — add it in Settings' }),
    h('button', { type: 'button', text: '×', 'aria-label': 'Dismiss',
      onclick: () => { try { sessionStorage.setItem(BANNER_KEY, '1'); } catch { /* storage blocked */ } el.parentElement.hidden = true; el.remove(); } }));
  return el;
}

export function listView(section, { title, placeholder, listClass, render: renderList, keyBanner = false }) {
  const controls = filters.controls({ placeholder });
  const banner = h('div');
  const summary = h('div', { class: 'summary' });
  const list = h('div', { class: listClass });
  const message = h('div');
  section.append(
    h('header', { class: 'topbar' }, h('h1', { text: title }), controls.el),
    h('div', { class: 'content' }, banner, summary, list, message));
  banner.hidden = true;
  const showBanner = s => {
    const b = keyBanner ? tmdbBanner(s) : null;
    banner.replaceChildren(...(b ? [b] : []));
    banner.hidden = !b;
  };

  let renderedKey = null;
  let visible = true;
  let status = null;

  function paint() {
    const key = filters.queryKey();
    if (key === renderedKey) return;
    renderedKey = key;
    const movies = cache.query(filters.state);
    const total = movies.reduce((s, m) => s + (m.totalSize || 0), 0);
    const label = filters.state.q.trim() || filters.isFiltering() ? `${fmt.count(movies.length)} matching` : `${fmt.count(movies.length)} movies`;
    summary.replaceChildren(h('span', { text: `${label} · ${fmt.bytes(total)}` }), h('span', { text: filters.sortLabel() }));
    summary.hidden = !movies.length;
    list.hidden = !movies.length;
    message.replaceChildren(...(movies.length ? [] : [emptyFor(status ?? cache.lastStatus())]));
    message.hidden = !!movies.length;
    return renderList(list, movies);
  }

  async function load() {
    const fresh = !cache.loaded();
    if (fresh) {
      summary.hidden = false;
      summary.replaceChildren(h('span', { class: 'muted', text: 'Updating…' }));
      message.hidden = true;
    }
    try {
      await cache.load();
      status = cache.lastStatus();
    } catch {
      renderedKey = null;
      summary.hidden = true;
      message.hidden = false;
      message.replaceChildren(emptyState("Couldn't Load the Library", 'Check the connection and try again.',
        h('button', { type: 'button', class: 'btn', text: 'Retry', onclick: load })));
      return;
    }
    showBanner(status);
    if (visible) paint();
    if (!fresh) recheck();
  }

  // Settings may have saved or removed the key since this view was last
  // shown; the same status answers whether a scan changed the list.
  function recheck() {
    const due = cache.recheckDue();
    if (keyBanner || due) getStatus({ quiet: true }).then(s => {
      status = s;
      showBanner(s);
      if (due) cache.noteStatus(s);
    }, () => {});
  }

  const offFilters = filters.onChange(() => {
    controls.sync();
    if (visible && cache.loaded()) { window.scrollTo(0, 0); paint(); }
  });
  const offCache = cache.onUpdate(() => { if (visible) paint(); });
  load();

  return {
    show() {
      visible = true; controls.sync();
      if (!cache.loaded()) return load();
      const painted = paint();
      recheck();
      return painted;
    },
    hide() { visible = false; },
    destroy() { offFilters(); offCache(); },
  };
}

export function render(section) {
  return listView(section, {
    title: 'Library',
    placeholder: 'Title or filename',
    listClass: 'rows',
    keyBanner: true,
    render: keyedList(row),
  });
}

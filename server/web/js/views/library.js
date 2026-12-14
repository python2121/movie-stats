import { getStatus } from '../api.js';
import * as fmt from '../format.js';
import * as filters from './filters.js';
import { h, poster, ratingBadge, watchedBadge, summaryChips, renderChunks, emptyState, loading } from './ui.js';

export const movieHref = id => '#/movie/' + encodeURIComponent(id);

function row(m) {
  const meta = [m.year, fmt.runtime(m.runtime), fmt.bytes(m.totalSize)].filter(Boolean).join(' · ');
  const chips = summaryChips(m);
  return h('a', { class: 'row', href: movieHref(m.id) },
    poster(m.posterPath, 'w92', 'thumb'),
    h('div', { class: 'body' },
      h('div', { class: 'title', text: m.title || 'Untitled' }),
      h('div', { class: 'meta', text: meta }),
      chips.length ? h('div', { class: 'chips' }, chips) : null),
    h('div', { class: 'trail' }, ratingBadge(m.imdbRating), m.watchedAt ? watchedBadge() : null));
}

// Shared by Library and Posters: the right empty state for "no library
// yet" vs "a scan is running" vs "filters hide everything".
export function emptyFor(status) {
  if (filters.state.q.trim()) return emptyState('No Results', `Nothing matches “${filters.state.q.trim()}”.`);
  if (filters.isFiltering()) {
    return emptyState('Nothing Matches', 'Try clearing the quality or watched filter.',
      h('button', { type: 'button', class: 'btn', text: 'Clear Filters', onclick: filters.clearFilters }));
  }
  if (status?.scanning) return emptyState('Scanning the Library…', 'Movies appear here as the first scan finds them.');
  return emptyState('No Movies Yet', status ? `Nothing found under ${status.libraryRoot || 'the library'}.` : null,
    h('a', { class: 'btn', href: '#/settings', text: 'Open Settings' }));
}

export function listView(section, { title, placeholder, renderList }) {
  const controls = filters.controls({ placeholder });
  const summary = h('div', { class: 'summary' });
  const body = h('div');
  section.append(
    h('header', { class: 'topbar' }, h('h1', { text: title }), controls.el),
    h('div', { class: 'content' }, summary, body));

  let renderedKey = null;
  let visible = true;
  let status = null;

  async function refresh() {
    const key = filters.queryKey();
    if (key === renderedKey) return;
    renderedKey = key;
    if (!body.firstChild || body.querySelector('.empty')) body.replaceChildren(loading());
    let movies;
    try {
      [movies, status] = await Promise.all([
        filters.loadMovies(),
        status ? Promise.resolve(status) : getStatus({ quiet: true }).catch(() => null),
      ]);
    } catch {
      if (renderedKey === key) renderedKey = null;
      body.replaceChildren(emptyState("Couldn't Load the Library", 'Check the connection and try again.',
        h('button', { type: 'button', class: 'btn', text: 'Retry', onclick: refresh })));
      return;
    }
    if (movies == null || key !== filters.queryKey()) return;
    const total = movies.reduce((s, m) => s + (m.totalSize || 0), 0);
    const label = filters.state.q.trim() || filters.isFiltering() ? `${fmt.count(movies.length)} matching` : `${fmt.count(movies.length)} movies`;
    summary.replaceChildren(h('span', { text: `${label} · ${fmt.bytes(total)}` }), h('span', { text: filters.sortLabel() }));
    summary.hidden = !movies.length;
    if (!movies.length) {
      body.replaceChildren(emptyFor(status));
      return;
    }
    await renderList(body, movies);
  }

  const off = filters.onChange(() => {
    controls.sync();
    if (visible) { window.scrollTo(0, 0); refresh(); }
  });
  refresh();

  return {
    show() { visible = true; status = null; controls.sync(); return refresh(); },
    hide() { visible = false; },
    destroy: off,
  };
}

export function render(section) {
  return listView(section, {
    title: 'Library',
    placeholder: 'Title or filename',
    renderList(body, movies) {
      const list = h('div', { class: 'rows' });
      body.replaceChildren(list);
      return renderChunks(list, movies, row);
    },
  });
}

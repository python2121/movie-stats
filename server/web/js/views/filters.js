// Sort/filter state shared by Library and Posters, plus the one movie-list
// fetch both render from. `version` bumps whenever a write (watched, rating,
// scan) may have changed the list, so a hidden view knows to refetch.
import { getMovies } from '../api.js';
import { h, TYPES, debounce } from './ui.js';

export const SORTS = [
  ['size', 'Largest First'], ['title', 'Title A→Z'], ['rating', 'Highest Rated'],
  ['myRating', 'My Rating'], ['bitrate', 'Highest Bitrate'], ['runtime', 'Shortest Runtime'],
  ['year', 'Newest First'], ['added', 'Recently Added'], ['watched', 'Recently Watched'],
];
const WATCHED = [['all', 'All'], ['no', 'Unwatched'], ['yes', 'Watched']];
const KEY = 'ms.filters';

const saved = (() => { try { return JSON.parse(localStorage.getItem(KEY)) ?? {}; } catch { return {}; } })();
export const state = {
  sort: SORTS.some(([k]) => k === saved.sort) ? saved.sort : 'size',
  type: TYPES.includes(saved.type) ? saved.type : '',
  watched: WATCHED.some(([k]) => k === saved.watched) ? saved.watched : 'all',
  q: '',
};

const listeners = new Set();
let version = 0;

export const onChange = fn => { listeners.add(fn); return () => listeners.delete(fn); };
export const queryKey = () => JSON.stringify([state.sort, state.type, state.watched, state.q.trim(), version]);
export const isFiltering = () => !!state.type || state.watched !== 'all';
export const sortLabel = () => SORTS.find(([k]) => k === state.sort)?.[1] ?? '';

export function invalidate() {
  version++;
  cache = null;
}

function set(patch) {
  Object.assign(state, patch);
  const { sort, type, watched } = state;
  localStorage.setItem(KEY, JSON.stringify({ sort, type, watched }));
  for (const fn of listeners) fn();
}

let cache = null;
let inflight = null;

// Newer queries abort older ones; a superseded call resolves to null.
export async function loadMovies() {
  const key = queryKey();
  if (cache?.key === key) return cache.movies;
  inflight?.abort();
  const ctrl = new AbortController();
  inflight = ctrl;
  try {
    const movies = await getMovies({
      sort: state.sort, q: state.q.trim(), type: state.type, watched: state.watched === 'all' ? '' : state.watched,
    }, { signal: ctrl.signal });
    const list = Array.isArray(movies) ? movies : [];
    if (key === queryKey()) cache = { key, movies: list };
    return list;
  } catch (e) {
    if (e.name === 'AbortError') return null;
    throw e;
  } finally {
    if (inflight === ctrl) inflight = null;
  }
}

// The search/sort/filter block for a view's top bar. Each view gets its own
// controls bound to the shared state; `sync` repaints them when the other
// view changed something.
export function controls({ placeholder = 'Title or filename' } = {}) {
  const search = h('input', {
    class: 'search', type: 'search', placeholder, 'aria-label': 'Search',
    autocomplete: 'off', autocorrect: 'off', autocapitalize: 'off', spellcheck: 'false', enterkeyhint: 'search',
  });
  const fire = debounce(() => set({ q: search.value }), 250);
  search.addEventListener('input', fire);
  search.addEventListener('search', () => set({ q: search.value }));

  const sort = h('select', { class: 'select', 'aria-label': 'Sort' },
    SORTS.map(([k, label]) => h('option', { value: k, text: label })));
  sort.addEventListener('change', () => set({ sort: sort.value }));

  const typeButtons = [['', 'Any'], ...TYPES.map(t => [t, t])].map(([value, label]) =>
    h('button', { type: 'button', class: 'filter-chip', dataset: { value }, text: label, onclick: () => set({ type: value }) }));

  const watchButtons = WATCHED.map(([value, label]) =>
    h('button', { type: 'button', dataset: { value }, text: label, onclick: () => set({ watched: value }) }));

  const el = [
    h('div', { class: 'topbar-row' }, h('div', { class: 'grow' }, search), sort),
    h('div', { class: 'chips-row', role: 'group', 'aria-label': 'Quality' }, typeButtons),
    h('div', { class: 'segmented', role: 'group', 'aria-label': 'Watched' }, watchButtons),
  ];

  function sync() {
    if (document.activeElement !== search && search.value !== state.q) search.value = state.q;
    sort.value = state.sort;
    for (const b of typeButtons) b.setAttribute('aria-pressed', String(b.dataset.value === state.type));
    for (const b of watchButtons) b.setAttribute('aria-pressed', String(b.dataset.value === state.watched));
  }
  sync();
  return { el, sync };
}

export function clearFilters() {
  set({ type: '', watched: 'all' });
}

// Sort/filter state shared by Library and Posters; the list itself lives
// in library-cache.js and is filtered there.
import { generation } from '../library-cache.js';
import { h, TYPES } from './ui.js';

export const SORTS = [
  ['size', 'Largest First'], ['title', 'Title A→Z'], ['rating', 'Highest Rated'],
  ['myRating', 'My Rating'], ['bitrate', 'Highest Bitrate'], ['runtime', 'Shortest Runtime'],
  ['year', 'Newest First'], ['added', 'Recently Added'],
];
const KEY = 'ms.filters';

const saved = (() => { try { return JSON.parse(localStorage.getItem(KEY)) ?? {}; } catch { return {}; } })();
export const state = {
  sort: SORTS.some(([k]) => k === saved.sort) ? saved.sort : 'size',
  type: TYPES.includes(saved.type) ? saved.type : '',
  q: '',
};

const listeners = new Set();

export const onChange = fn => { listeners.add(fn); return () => listeners.delete(fn); };
export const queryKey = () => JSON.stringify([state.sort, state.type, state.q.trim(), generation()]);
export const isFiltering = () => !!state.type;
export const sortLabel = () => SORTS.find(([k]) => k === state.sort)?.[1] ?? '';

function set(patch) {
  Object.assign(state, patch);
  const { sort, type } = state;
  localStorage.setItem(KEY, JSON.stringify({ sort, type }));
  for (const fn of listeners) fn();
}

// The search/sort/filter block for a view's top bar. Each view gets its own
// controls bound to the shared state; `sync` repaints them when the other
// view changed something.
export function controls({ placeholder = 'Title or filename' } = {}) {
  const search = h('input', {
    class: 'search', type: 'search', placeholder, 'aria-label': 'Search',
    autocomplete: 'off', autocorrect: 'off', autocapitalize: 'off', spellcheck: 'false', enterkeyhint: 'search',
  });
  // At most one filter pass per frame; the list is local, so no debounce.
  let frame = 0;
  search.addEventListener('input', () => {
    frame ||= requestAnimationFrame(() => { frame = 0; set({ q: search.value }); });
  });
  search.addEventListener('search', () => set({ q: search.value }));

  const sort = h('select', { class: 'select', 'aria-label': 'Sort' },
    SORTS.map(([k, label]) => h('option', { value: k, text: label })));
  sort.addEventListener('change', () => set({ sort: sort.value }));

  const chips = typeChips(set);

  const el = [
    h('div', { class: 'topbar-row' }, h('div', { class: 'grow' }, search), sort),
    chips.el,
  ];

  function sync() {
    if (document.activeElement !== search && search.value !== state.q) search.value = state.q;
    sort.value = state.sort;
    chips.sync();
  }
  sync();
  return { el, sync };
}

// One line at every width: chips that don't fit collapse into a trailing
// "More" menu, which takes the active type's label when that type is hidden.
function typeChips(set) {
  const options = [['', 'All'], ...TYPES.map(t => [t, t])];
  const buttons = options.map(([value, label]) =>
    h('button', { type: 'button', class: 'filter-chip', dataset: { value }, text: label, onclick: () => set({ type: value }) }));
  const moreLabel = h('span', { class: 'more-label', text: 'More' });
  const caret = h('span', { class: 'caret', text: '▾', 'aria-hidden': 'true' });
  const moreBtn = h('button', { type: 'button', class: 'filter-chip more-chip', 'aria-haspopup': 'menu', 'aria-expanded': 'false' }, moreLabel, caret);
  const menu = h('div', { class: 'chip-menu', role: 'menu', 'aria-label': 'More qualities', hidden: true });
  const more = h('div', { class: 'more' }, moreBtn, menu);
  const row = h('div', { class: 'chips-row measuring', role: 'group', 'aria-label': 'Quality' }, buttons, more);

  let widths = null; // each chip, the "More" chip, the caret plus its margin, and the gap
  let rowWidth = 0;
  let shown = -1;
  let shownLabel = null;

  const activeIndex = () => Math.max(0, options.findIndex(([v]) => v === state.type));

  function measure() {
    widths = {
      chips: buttons.map(b => b.getBoundingClientRect().width),
      more: moreBtn.getBoundingClientRect().width,
      caret: caret.getBoundingClientRect().width + (parseFloat(getComputedStyle(caret).marginLeft) || 0),
      gap: parseFloat(getComputedStyle(row).columnGap) || 0,
    };
  }

  function fit() {
    const { chips, more, caret, gap } = widths;
    const total = chips.reduce((s, w) => s + w, 0) + gap * (chips.length - 1);
    if (total <= rowWidth) return chips.length;
    const active = activeIndex();
    let used = chips.reduce((s, w) => s + w + gap, 0);
    for (let n = chips.length - 1; n >= 0; n--) {
      used -= chips[n] + gap;
      const moreW = active >= n ? chips[active] + caret : more;
      if (used + moreW <= rowWidth) return n;
    }
    return 0;
  }

  // Writes only; every read happened in measure() or came from the observer.
  function apply() {
    if (!widths || !rowWidth) return;
    const n = fit();
    const active = activeIndex();
    const label = n < buttons.length && active >= n ? options[active][1] : 'More';
    if (n === shown && label === shownLabel) return;
    if (n !== shown) closeMenu();
    shown = n;
    shownLabel = label;
    buttons.forEach((b, i) => { b.hidden = i >= n; });
    more.hidden = n >= buttons.length;
    moreLabel.textContent = label;
    moreBtn.setAttribute('aria-pressed', String(label !== 'More'));
  }

  new ResizeObserver(entries => {
    const w = entries[entries.length - 1].contentRect.width;
    if (!w) return; // the view is hidden
    rowWidth = w;
    if (!widths) {
      measure();
      row.classList.remove('measuring');
    }
    apply();
  }).observe(row);

  function items() { return [...menu.querySelectorAll('[role=menuitemradio]')]; }

  function openMenu() {
    const active = state.type;
    menu.replaceChildren(...options.slice(shown).map(([value, label]) =>
      h('button', { type: 'button', role: 'menuitemradio', tabindex: '-1', 'aria-checked': String(value === active), dataset: { value },
        onclick: () => { closeMenu(true); set({ type: value }); } }, h('span', { class: 'check', 'aria-hidden': 'true', text: '✓' }), label)));
    menu.classList.remove('flip');
    menu.hidden = false;
    moreBtn.setAttribute('aria-expanded', 'true');
    const m = menu.getBoundingClientRect();
    if (m.right > row.getBoundingClientRect().right) menu.classList.add('flip');
    (items().find(i => i.getAttribute('aria-checked') === 'true') ?? items()[0])?.focus();
    document.addEventListener('pointerdown', outside, true);
  }

  function closeMenu(refocus = false) {
    if (menu.hidden) return;
    menu.hidden = true;
    moreBtn.setAttribute('aria-expanded', 'false');
    document.removeEventListener('pointerdown', outside, true);
    if (refocus) moreBtn.focus();
  }

  function outside(e) { if (!more.contains(e.target)) closeMenu(); }

  moreBtn.addEventListener('click', () => (menu.hidden ? openMenu() : closeMenu()));
  moreBtn.addEventListener('keydown', e => {
    if ((e.key === 'ArrowDown' || e.key === 'ArrowUp') && menu.hidden) { e.preventDefault(); openMenu(); }
  });
  menu.addEventListener('keydown', e => {
    const list = items();
    const i = list.indexOf(document.activeElement);
    const go = j => { e.preventDefault(); list[(j + list.length) % list.length]?.focus(); };
    if (e.key === 'ArrowDown') go(i + 1);
    else if (e.key === 'ArrowUp') go(i - 1);
    else if (e.key === 'Home') go(0);
    else if (e.key === 'End') go(list.length - 1);
    else if (e.key === 'Tab') closeMenu();
  });
  more.addEventListener('keydown', e => {
    if (e.key === 'Escape' && !menu.hidden) { e.preventDefault(); e.stopPropagation(); closeMenu(true); }
  });

  function sync() {
    for (const b of buttons) b.setAttribute('aria-pressed', String(b.dataset.value === state.type));
    apply();
  }
  return { el: row, sync };
}

export function clearFilters() {
  set({ type: '' });
}

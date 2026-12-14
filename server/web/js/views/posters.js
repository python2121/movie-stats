import { h, poster, watchedBadge, renderChunks } from './ui.js';
import { listView, movieHref } from './library.js';

function cell(m) {
  const box = poster(m.posterPath, 'w342');
  if (m.watchedAt) box.append(h('span', { class: 'badge' }, watchedBadge()));
  return h('a', { class: 'poster-cell', href: movieHref(m.id), 'aria-label': [m.title, m.year].filter(Boolean).join(', ') },
    box,
    h('div', { class: 'cap' }, h('div', { class: 'cap-title', text: m.title || 'Untitled' }), m.year ? h('div', { class: 'muted', text: String(m.year) }) : null));
}

export function render(section) {
  return listView(section, {
    title: 'Posters',
    placeholder: 'Title',
    renderList(body, movies) {
      const grid = h('div', { class: 'poster-grid' });
      body.replaceChildren(grid);
      return renderChunks(grid, movies, cell, 60);
    },
  });
}

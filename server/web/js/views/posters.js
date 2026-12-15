import { h, poster, renderChunks } from './ui.js';
import { listView, movieHref } from './library.js';

function cell(m) {
  return h('a', { class: 'poster-cell', href: movieHref(m.id), 'aria-label': [m.title, m.year].filter(Boolean).join(', ') },
    poster(m.posterPath, 'w342'),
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

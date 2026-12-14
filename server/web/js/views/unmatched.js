import { getUnmatched } from '../api.js';
import * as fmt from '../format.js';
import { h, renderChunks, emptyState, loading } from './ui.js';

// §7 row ids for unmatched files: "f" + base64url(relPath), unpadded.
export function fileID(relPath) {
  const bin = Array.from(new TextEncoder().encode(relPath), b => String.fromCharCode(b)).join('');
  return 'f' + btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

function row(u) {
  const parsed = [u.parsedTitle, u.parsedYear ? `(${u.parsedYear})` : null].filter(Boolean).join(' ');
  return h('a', { class: 'cell', href: '#/movie/' + encodeURIComponent(u.id || fileID(u.relPath || '')) },
    h('div', { style: 'min-width:0; display:grid; gap:2px' },
      h('div', { text: parsed || u.filename || u.relPath }),
      h('div', { class: 'tiny muted mono', text: u.relPath || u.filename || '' })),
    h('span', { class: 'value tiny', text: fmt.bytes(u.size) }));
}

export function render(section) {
  const back = h('a', { href: '#/settings', class: 'small', text: '‹ Settings' });
  const body = h('div', { class: 'content' }, loading());
  section.append(h('header', { class: 'topbar' }, back, h('h1', { text: 'Unmatched' })), body);
  getUnmatched().then(list => {
    list = Array.isArray(list) ? list : [];
    if (!list.length) { body.replaceChildren(emptyState('Everything Is Matched', 'Every video file has a TMDB match.')); return; }
    const box = h('div', { class: 'group' });
    body.replaceChildren(
      h('p', { class: 'small muted', text: `${fmt.count(list.length)} files without a TMDB match. Add {tmdb-N} to the folder or file name, or rename to “Title (Year)”, then rescan.` }),
      box);
    renderChunks(box, list, row);
  }).catch(() => body.replaceChildren(emptyState("Couldn't Load Unmatched Files", null)));
}
